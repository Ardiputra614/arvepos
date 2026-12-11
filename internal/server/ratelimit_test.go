package server

import (
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func ctxFrom(remote, xff string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	c.Request.RemoteAddr = remote
	if xff != "" {
		c.Request.Header.Set("X-Forwarded-For", xff)
		c.Request.Header.Set("X-Forwarded-Host", "jahat.example")
	}
	return c
}

// X-Forwarded-For hanya dipercaya dari proxy tepercaya; sambungan langsung dari internet memakai alamat sambungan.
func TestClientIPTrustsOnlyProxies(t *testing.T) {
	cases := []struct{ remote, xff, want string }{
		{"203.0.113.9:5555", "1.2.3.4", "203.0.113.9"},    // langsung dari internet: header palsu diabaikan
		{"127.0.0.1:5555", "1.2.3.4", "1.2.3.4"},          // lewat nginx di server yang sama
		{"127.0.0.1:5555", "9.9.9.9, 1.2.3.4", "1.2.3.4"}, // klien menyisipkan 9.9.9.9, nginx menambah alamat asli
		{"10.0.0.2:5555", "1.2.3.4, 10.0.0.7", "1.2.3.4"}, // proxy berantai di jaringan privat
		{"127.0.0.1:5555", "", "127.0.0.1"},
	}
	for _, c := range cases {
		if got := clientIP(ctxFrom(c.remote, c.xff)); got != c.want {
			t.Errorf("clientIP(%s, %q) = %s, mau %s", c.remote, c.xff, got, c.want)
		}
	}
	if h := forwardedHeader(ctxFrom("203.0.113.9:1", "x"), "X-Forwarded-Host"); h != "" {
		t.Errorf("X-Forwarded-Host dari internet dipercaya: %q", h)
	}
	if h := forwardedHeader(ctxFrom("127.0.0.1:1", "x"), "X-Forwarded-Host"); h != "jahat.example" {
		t.Errorf("X-Forwarded-Host dari proxy lokal hilang: %q", h)
	}
}

// Hitungan berjendela panjang (coba login 15 menit) tidak ikut terhapus oleh permintaan berjendela pendek.
func TestLimiterSweepKeepsLongWindows(t *testing.T) {
	l := newLimiter()
	for i := 0; i < 8; i++ {
		l.Hit("login:pair", 8, 15*time.Minute)
	}
	for i := 0; i < 6000; i++ {
		l.Hit("isi:"+strconv.Itoa(i), 100, time.Nanosecond)
	}
	if len(l.hits) >= 5000 { // pembersihan berjalan saat melewati 5000 kunci
		t.Fatalf("kunci kedaluwarsa tidak dibersihkan: %d", len(l.hits))
	}
	if ok, _ := l.Hit("login:pair", 8, 15*time.Minute); ok {
		t.Fatal("hitungan coba login terhapus oleh pembersihan")
	}
}
