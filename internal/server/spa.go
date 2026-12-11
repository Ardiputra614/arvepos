package server

import (
	"bytes"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
	"posgo/web"
)

// Aplikasi web React (SPA) dari web/dist yang ditanam di binary, dengan header keamanan dan CSP ketat
// (tanpa script inline). Halaman publik diberi judul, deskripsi, canonical, dan isi HTML untuk mesin pencari.

var csp = strings.Join([]string{
	"default-src 'self'",
	"script-src 'self'",
	"style-src 'self' 'unsafe-inline'",
	"img-src 'self' data: blob: https://res.cloudinary.com",
	"font-src 'self' data:",
	// 127.0.0.1:17777 = ARVEPoS Cetak, program bantu cetak di komputer kasir Windows (cmd/cetak-windows).
	"connect-src 'self' https://api.cloudinary.com http://127.0.0.1:17777",
	"media-src 'self' blob:",
	"object-src 'none'",
	"base-uri 'self'",
	"form-action 'self'",
	"frame-ancestors 'none'",
}, "; ")

// Halaman yang sengaja dimuat di iframe tersembunyi milik ARVEPoS sendiri untuk dicetak: nota/struk (/api/receipt/...)
// dan tiket kios antrean (/queue/<id>/print). Hanya halaman ini yang boleh dibingkai, dan hanya oleh situs yang sama;
// halaman lain, API, dan media tetap tidak boleh dibingkai sama sekali.
var (
	cspFrameSelf   = strings.Replace(csp, "frame-ancestors 'none'", "frame-ancestors 'self'", 1)
	printFramePath = regexp.MustCompile(`^/(api/receipt/[^/]+|queue/[^/]+/print)/?$`)
)

func printFrameAllowed(path string) bool { return printFramePath.MatchString(path) }

func securityHeaders(c *gin.Context) {
	h := c.Writer.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	frameSelf := printFrameAllowed(c.Request.URL.Path)
	if frameSelf {
		h.Set("X-Frame-Options", "SAMEORIGIN")
	} else {
		h.Set("X-Frame-Options", "DENY")
	}
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	if h.Get("Content-Security-Policy") == "" {
		if frameSelf {
			h.Set("Content-Security-Policy", cspFrameSelf)
		} else {
			h.Set("Content-Security-Policy", csp)
		}
	}
	if strings.HasPrefix(core.AppURL(), "https://") {
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
	if strings.HasPrefix(c.Request.URL.Path, "/api/v1/") {
		h.Set("X-API-Version", "1")
	}
	// Jawaban API berisi data toko: jangan disimpan browser atau proxy. Rute publik yang boleh di-cache
	// (wilayah, kontak) menimpa header ini sendiri.
	if strings.HasPrefix(c.Request.URL.Path, "/api/") {
		h.Set("Cache-Control", "no-store")
	}
	c.Next()
}

var (
	distOnce sync.Once
	distFS   fs.FS
	indexRaw []byte
)

func loadDist() {
	distOnce.Do(func() {
		sub, err := fs.Sub(web.Dist, "dist")
		if err != nil {
			return
		}
		distFS = sub
		indexRaw, _ = fs.ReadFile(sub, "index.html")
	})
}

// spa: berkas statis (assets/…) atau index.html untuk semua alamat halaman.
func (s *Server) spa(c *gin.Context) {
	p := c.Request.URL.Path
	if strings.HasPrefix(p, "/api/") {
		apiError(c, 404, "not_found", "Alamat tidak ditemukan.")
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		c.String(405, "Metode tidak diizinkan")
		return
	}
	loadDist()
	if distFS == nil || indexRaw == nil {
		c.String(503, "Tampilan web belum dibuild (npm run build di folder web).")
		return
	}
	clean := path.Clean("/" + p)
	if clean != "/" && clean != "/index.html" {
		name := strings.TrimPrefix(clean, "/")
		if b, err := fs.ReadFile(distFS, name); err == nil {
			typ := mime.TypeByExtension(path.Ext(name))
			if typ == "" {
				typ = "application/octet-stream"
			}
			if strings.HasPrefix(name, "assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				c.Header("Cache-Control", "public, max-age=3600")
			}
			c.Data(200, typ, b)
			return
		}
		// Berkas aset yang tidak ada: 404 (jangan kirim index.html sebagai JS/CSS).
		if strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
			c.String(404, "Tidak ditemukan")
			return
		}
	}
	// Alamat lama "Antrean saja" diarahkan di server (sama dengan redirect() di Next).
	if clean == "/solusi/antrean" {
		to := "/"
		if u, ok := antreanProductURL().(string); ok {
			to = u
		}
		c.Redirect(http.StatusTemporaryRedirect, to)
		return
	}
	head, body := s.seoFor(c, clean)
	out := bytes.Replace(indexRaw, []byte("<title>Kasir</title>"), []byte(head), 1)
	out = bytes.Replace(out, []byte("<!--ssr-->"), []byte(body), 1)
	c.Header("Cache-Control", "no-cache")
	c.Data(200, "text/html; charset=utf-8", out)
}

// seoFor: judul dan isi untuk mesin pencari. Halaman aplikasi (di balik login) cukup judul brand dan noindex.
func (s *Server) seoFor(c *gin.Context, p string) (head, body string) {
	brand := s.store.Brand().Name
	if h, b, ok := s.publicSEO(c, p, brand); ok {
		return h, b
	}
	b := s.store.Brand()
	// Halaman masuk/daftar boleh diindeks (sama dengan Next); halaman lain (di balik login, antrean) noindex.
	if t, ok := authTitles[p]; ok {
		return seoMeta{title: t + " | " + brand}.head(publicBaseURL(c), brand, b.LogoURL), ""
	}
	return seoMeta{title: brand, noindex: true}.head(publicBaseURL(c), brand, b.LogoURL), ""
}

var authTitles = map[string]string{
	"/login": "Masuk", "/register": "Daftarkan toko", "/forgot-password": "Lupa password",
	"/reset-password": "Password baru", "/verify-email": "Verifikasi email",
}
