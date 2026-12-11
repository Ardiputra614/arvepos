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
	// Manifest build Vite (.vite/manifest.json) hanya untuk server, bukan untuk dibuka dari luar.
	if strings.HasPrefix(clean, "/.vite/") {
		c.String(404, "Tidak ditemukan")
		return
	}
	if clean != "/" && clean != "/index.html" {
		name := strings.TrimPrefix(clean, "/")
		if b, err := fs.ReadFile(distFS, name); err == nil {
			typ := mime.TypeByExtension(path.Ext(name))
			if typ == "" {
				typ = "application/octet-stream"
			}
			key := ""
			if strings.HasPrefix(name, "assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
				key = name // nama berkas memuat hash isi: hasil kompresi boleh disimpan
			} else {
				c.Header("Cache-Control", "public, max-age=3600")
			}
			writeCompressed(c, 200, typ, b, key)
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
	head, body, status := s.seoFor(c, clean)
	out := bytes.Replace(indexRaw, []byte("<title>Kasir</title>"), []byte(head), 1)
	out = bytes.Replace(out, []byte("<!--seo-->"), []byte(routePreload(clean)), 1)
	out = bytes.Replace(out, []byte("<!--ssr-->"), []byte(body), 1)
	c.Header("Cache-Control", "no-cache")
	writeCompressed(c, status, "text/html; charset=utf-8", out, "")
}

// seoFor: judul dan isi untuk mesin pencari. Halaman aplikasi (di balik login) cukup judul brand dan noindex.
// Alamat yang tidak dikenal aplikasi web (halaman "tidak ditemukan") dijawab 404, bukan 200, supaya Google tidak
// menganggapnya halaman kosong (soft 404).
func (s *Server) seoFor(c *gin.Context, p string) (head, body string, status int) {
	brand := s.store.Brand().Name
	if h, b, st := s.publicSEO(c, p, brand); st != 0 {
		return h, b, st
	}
	b := s.store.Brand()
	base := publicBaseURL(c)
	// Halaman masuk/daftar boleh diindeks (sama dengan Next); halaman lain (di balik login, antrean) noindex.
	if t, ok := authTitles[p]; ok {
		m := seoMeta{title: t + " | " + brand}
		switch p {
		case "/login":
			m.canonical, m.description = p, "Masuk ke "+brand+" untuk membuka kasir, stok, dan laporan usahamu."
		case "/register":
			m.canonical, m.og = p, true
			m.description = "Daftarkan usahamu di " + brand + ", pilih jenis usaha, dan coba semua fitur aplikasi kasir " + itoa(s.store.TrialDays()) + " hari."
		default:
			m.noindex = true
		}
		return m.head(base, brand, b.LogoURL), "", 200
	}
	status = 200
	if !knownRoute(p) {
		status = 404
	}
	return seoMeta{title: brand, noindex: true}.head(base, brand, b.LogoURL), "", status
}

var authTitles = map[string]string{
	"/login": "Masuk", "/register": "Daftarkan toko", "/forgot-password": "Lupa password",
	"/reset-password": "Password baru", "/verify-email": "Verifikasi email",
}
