package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"posgo/internal/db"
)

// Pola alamat di server harus sama dengan web/src/routes.tsx, kalau tidak halaman baru dijawab 404.
func TestSpaRoutesMatchRouter(t *testing.T) {
	b, err := os.ReadFile("../../web/src/routes.tsx")
	if err != nil {
		t.Skip(err)
	}
	var want []string
	for _, m := range regexp.MustCompile(`path: "([^"]+)"`).FindAllStringSubmatch(string(b), -1) {
		if m[1] != "*" {
			want = append(want, m[1])
		}
	}
	have := map[string]bool{}
	for _, r := range spaRoutes {
		have[r] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("rute %s ada di routes.tsx tapi tidak ada di spaRoutes (spa_perf.go)", w)
		}
		delete(have, w)
	}
	delete(have, "/index.html")
	var extra []string
	for r := range have {
		extra = append(extra, r)
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Errorf("spaRoutes berisi rute yang tidak ada di routes.tsx: %v", extra)
	}
}

func TestKnownRoute(t *testing.T) {
	for p, want := range map[string]bool{
		"/": true, "/harga": true, "/Harga": true, "/panduan/memulai": true, "/sales/abc": true, "/antrean/k1/tv": true,
		"/tidak-ada": false, "/panduan/a/b": false, "/sales/": false, "/hargaa": false,
	} {
		if got := knownRoute(p); got != want {
			t.Errorf("knownRoute(%q) = %v, mau %v", p, got, want)
		}
	}
}

func TestAcceptsGzip(t *testing.T) {
	for h, want := range map[string]bool{"gzip, deflate, br": true, "br": false, "": false, "gzip;q=0": false, "*": true, "deflate, gzip;q=0.5": true} {
		c := ctxFrom("127.0.0.1:1", "")
		c.Request.Header.Set("Accept-Encoding", h)
		if got := acceptsGzip(c); got != want {
			t.Errorf("acceptsGzip(%q) = %v, mau %v", h, got, want)
		}
	}
}

func testServer(t *testing.T) http.Handler {
	t.Helper()
	loadDist()
	if distFS == nil || indexRaw == nil {
		t.Skip("web/dist belum dibuild")
	}
	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	t.Setenv("APP_URL", "https://contoh.test")
	return New(d, "").Handler()
}

func get(t *testing.T, h http.Handler, path string, gz bool) (*httptest.ResponseRecorder, string) {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	if gz {
		req.Header.Set("Accept-Encoding", "gzip")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.Bytes()
	if rec.Header().Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		body, _ = io.ReadAll(zr)
	}
	return rec, string(body)
}

var ldRe = regexp.MustCompile(`<script type="application/ld\+json">(.*?)</script>`)

func TestPublicPagesSEO(t *testing.T) {
	h := testServer(t)

	rec, home := get(t, h, "/", true)
	if rec.Code != 200 || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("beranda: status %d, encoding %q", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	for _, want := range []string{
		`<link rel="canonical" href="https://contoh.test" />`,
		`<meta property="og:image" content="https://contoh.test/landing/og.jpg" />`,
		`<meta name="twitter:card" content="summary_large_image" />`,
		`<meta property="og:locale" content="id_ID" />`,
		`<h2>`, `rel="modulepreload"`,
	} {
		if !strings.Contains(home, want) {
			t.Errorf("beranda tidak berisi %s", want)
		}
	}
	types := map[string]bool{}
	for _, m := range ldRe.FindAllStringSubmatch(home, -1) {
		var v map[string]any
		if err := json.Unmarshal([]byte(m[1]), &v); err != nil {
			t.Fatalf("JSON-LD rusak: %v\n%s", err, m[1])
		}
		types[v["@type"].(string)] = true
	}
	for _, w := range []string{"Organization", "WebSite", "SoftwareApplication", "FAQPage"} {
		if !types[w] {
			t.Errorf("beranda tanpa JSON-LD %s (ada %v)", w, types)
		}
	}
	if strings.Contains(home, "{brand}") || strings.Contains(home, "{trialDays}") {
		t.Error("beranda masih berisi placeholder {brand}/{trialDays}")
	}

	_, art := get(t, h, "/panduan/memulai", false)
	if strings.Count(art, "ARVEPoS") > 0 && strings.Contains(art, "| ARVEPoS</title>") {
		t.Errorf("judul panduan menyebut brand dua kali")
	}
	if !strings.Contains(art, "BreadcrumbList") || !strings.Contains(art, `content="article"`) {
		t.Error("artikel panduan tanpa BreadcrumbList atau og:type article")
	}

	for path, code := range map[string]int{"/panduan/tidak-ada": 404, "/halaman-asal": 404, "/harga": 200, "/login": 200, "/dashboard": 200, "/healthz": 200} {
		if rec, _ := get(t, h, path, false); rec.Code != code {
			t.Errorf("%s: status %d, mau %d", path, rec.Code, code)
		}
	}
	if rec, _ := get(t, h, "/.vite/manifest.json", false); rec.Code != 404 {
		t.Errorf("manifest Vite bisa dibuka dari luar (status %d)", rec.Code)
	}
	_, robots := get(t, h, "/robots.txt", false)
	if strings.Contains(robots, "Host:") || !strings.Contains(robots, "Sitemap: https://contoh.test/sitemap.xml") {
		t.Errorf("robots.txt: %s", robots)
	}
}
