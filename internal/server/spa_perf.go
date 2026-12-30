package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// Kecepatan halaman web: kompresi gzip untuk HTML, JS, CSS, SVG, dan JSON statis, serta modulepreload kode halaman
// publik supaya browser mengunduhnya bersamaan dengan kode utama, bukan sesudahnya.

var compressedAssets sync.Map // nama berkas (dengan hash) -> []byte gzip

func compressible(typ string) bool {
	t := strings.ToLower(typ)
	return strings.HasPrefix(t, "text/") || strings.Contains(t, "javascript") || strings.Contains(t, "json") ||
		strings.Contains(t, "xml") || strings.HasPrefix(t, "image/svg")
}

func acceptsGzip(c *gin.Context) bool {
	for _, part := range strings.Split(c.GetHeader("Accept-Encoding"), ",") {
		f := strings.Fields(strings.ReplaceAll(strings.TrimSpace(part), ";", " "))
		if len(f) == 0 || (f[0] != "gzip" && f[0] != "*") {
			continue
		}
		return !(len(f) > 1 && strings.ReplaceAll(f[1], " ", "") == "q=0")
	}
	return false
}

func gzipBytes(b []byte) []byte {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return buf.Bytes()
}

// writeCompressed: kirim b, dikompres gzip bila browser mendukung dan isinya cukup besar. key tidak kosong:
// hasil kompresi disimpan di memori (berkas assets/ yang namanya berisi hash, jadi isinya tidak pernah berubah).
func writeCompressed(c *gin.Context, status int, typ string, b []byte, key string) {
	if !compressible(typ) || len(b) < 1024 {
		c.Data(status, typ, b)
		return
	}
	c.Header("Vary", "Accept-Encoding")
	if !acceptsGzip(c) {
		c.Data(status, typ, b)
		return
	}
	var z []byte
	if key != "" {
		if v, ok := compressedAssets.Load(key); ok {
			z = v.([]byte)
		} else {
			z = gzipBytes(b)
			compressedAssets.Store(key, z)
		}
	} else {
		z = gzipBytes(b)
	}
	c.Header("Content-Encoding", "gzip")
	c.Data(status, typ, z)
}

// Halaman publik -> berkas sumbernya di web/src (kunci manifest Vite). Harus sama dengan routes.tsx.
var publicRouteSources = []struct {
	match func(p string) bool
	files []string
}{
	{func(p string) bool { return p == "/" }, []string{"src/pages/public/home.tsx"}},
	{func(p string) bool { return p == "/harga" }, []string{"src/pages/public/harga.tsx"}},
	{func(p string) bool { return p == "/unduh" }, []string{"src/pages/public/unduh.tsx"}},
	{func(p string) bool { return p == "/privasi" }, []string{"src/pages/public/privasi.tsx"}},
	{func(p string) bool { return p == "/syarat" }, []string{"src/pages/public/syarat.tsx"}},
	{func(p string) bool { return p == "/refund" }, []string{"src/pages/public/refund.tsx"}},
	{func(p string) bool { return p == "/faq" }, []string{"src/pages/public/faq.tsx"}},
	{func(p string) bool { return p == "/panduan" }, []string{"src/pages/public/guide-layout.tsx", "src/pages/public/panduan.tsx"}},
	{func(p string) bool { return strings.HasPrefix(p, "/panduan/") && strings.Count(p, "/") == 2 }, []string{"src/pages/public/guide-layout.tsx", "src/pages/public/panduan-artikel.tsx"}},
	{func(p string) bool { return p == "/kontak" }, []string{"src/pages/public/guide-layout.tsx", "src/pages/public/kontak.tsx"}},
	{func(p string) bool { return p == "/hapus-akun" }, []string{"src/pages/public/guide-layout.tsx", "src/pages/public/hapus-akun.tsx"}},
	{func(p string) bool { return p == "/penguji" }, []string{"src/pages/public/guide-layout.tsx", "src/pages/public/penguji.tsx"}},
}

type viteChunk struct {
	File    string   `json:"file"`
	Imports []string `json:"imports"`
	IsEntry bool     `json:"isEntry"`
}

var (
	viteOnce     sync.Once
	viteManifest map[string]viteChunk
)

func loadViteManifest() map[string]viteChunk {
	viteOnce.Do(func() {
		loadDist()
		if distFS == nil {
			return
		}
		b, err := fs.ReadFile(distFS, ".vite/manifest.json")
		if err != nil {
			return
		}
		_ = json.Unmarshal(b, &viteManifest)
	})
	return viteManifest
}

// routePreload: <link rel="modulepreload"> untuk kode halaman publik p beserta impornya (kecuali kode utama,
// yang sudah dimuat index.html). Kosong untuk halaman lain atau bila manifest tidak ada.
func routePreload(p string) string {
	man := loadViteManifest()
	if man == nil {
		return ""
	}
	var srcs []string
	for _, r := range publicRouteSources {
		if r.match(p) {
			srcs = r.files
			break
		}
	}
	seen := map[string]bool{}
	var b strings.Builder
	var walk func(key string)
	walk = func(key string) {
		if seen[key] {
			return
		}
		seen[key] = true
		ch, ok := man[key]
		if !ok || ch.IsEntry || !strings.HasSuffix(ch.File, ".js") {
			return
		}
		b.WriteString(`<link rel="modulepreload" crossorigin href="/` + esc(ch.File) + `" />`)
		for _, imp := range ch.Imports {
			walk(imp)
		}
	}
	for _, s := range srcs {
		walk(s)
	}
	return b.String()
}

// spaRoutes: pola alamat aplikasi web (web/src/routes.tsx, dicek oleh TestSpaRoutesMatchRouter). Alamat lain
// menampilkan halaman "tidak ditemukan" di browser dan dijawab 404 oleh server.
var spaRoutes = []string{
	"/", "/harga", "/panduan", "/kontak", "/hapus-akun", "/penguji", "/panduan/:slug", "/privasi", "/syarat", "/refund", "/faq", "/unduh",
	"/solusi/antrean", "/login", "/register", "/forgot-password", "/reset-password", "/verify-email",
	"/dashboard", "/categories", "/materials", "/notifications", "/operations", "/customers", "/users", "/audit",
	"/stock", "/akun", "/notes", "/notes/:id", "/pos", "/sales", "/sales/:id", "/receivables", "/pengiriman", "/purchases", "/promos",
	"/purchases/:id", "/expiry", "/rx", "/queue", "/queue/report", "/queue/poster", "/queue/:id/print", "/queue/settings",
	"/admin", "/admin/ai", "/admin/guide", "/admin/kontak", "/admin/penguji", "/admin/landing", "/admin/paket",
	"/admin/sosmed", "/admin/whatsapp", "/admin/topup", "/admin/topup/produk", "/sosmed/upload", "/topup",
	"/topup/saldo", "/topup/:id", "/reports", "/settings", "/langganan", "/stores", "/products", "/products/options",
	"/products/new", "/products/:id", "/kios-antrean", "/antrean/tiket/:token", "/antrean/:key", "/antrean/:key/tv",
	"/index.html",
}

var spaRouteRe = func() *regexp.Regexp {
	parts := make([]string, 0, len(spaRoutes))
	for _, r := range spaRoutes {
		segs := strings.Split(r, "/")
		for i, s := range segs {
			if strings.HasPrefix(s, ":") {
				segs[i] = "[^/]+"
			} else {
				segs[i] = regexp.QuoteMeta(s)
			}
		}
		parts = append(parts, strings.Join(segs, "/"))
	}
	// React Router mencocokkan alamat tanpa membedakan huruf besar dan kecil.
	return regexp.MustCompile(`(?i)^(?:` + strings.Join(parts, "|") + `)$`)
}()

func knownRoute(p string) bool { return spaRouteRe.MatchString(p) }
