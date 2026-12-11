package server

import (
	"math"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Padanan lib/rate-limit.ts: pembatas percobaan di memori (jendela waktu geser), untuk satu instance server.

type limiter struct {
	mu      sync.Mutex
	hits    map[string][]time.Time
	windows map[string]time.Duration // jendela terpanjang yang pernah dipakai tiap kunci (untuk pembersihan)
	swept   time.Time
}

func newLimiter() *limiter {
	return &limiter{hits: map[string][]time.Time{}, windows: map[string]time.Duration{}}
}

func (l *limiter) recent(key string, window time.Duration, now time.Time) []time.Time {
	var out []time.Time
	for _, t := range l.hits[key] {
		if now.Sub(t) < window {
			out = append(out, t)
		}
	}
	return out
}

// Hit mencatat satu percobaan. ok=false bila sudah melewati batas (retryAfter dalam detik).
func (l *limiter) Hit(key string, max int, window time.Duration) (ok bool, retryAfter int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweep(now)
	r := l.recent(key, window, now)
	if window > l.windows[key] {
		l.windows[key] = window
	}
	if len(r) >= max {
		l.hits[key] = r
		return false, int(math.Ceil((window - now.Sub(r[0])).Seconds()))
	}
	l.hits[key] = append(r, now)
	return true, 0
}

// sweep membuang kunci yang sudah kedaluwarsa menurut jendelanya SENDIRI, paling sering 30 detik sekali.
// (Sebelumnya pembersihan memakai jendela pemanggil: permintaan berjendela 1 menit ikut menghapus hitungan
// coba-login 15 menit begitu peta melewati 5000 kunci, dan pembersihan berjalan di setiap permintaan.)
func (l *limiter) sweep(now time.Time) {
	if len(l.hits) < 5000 || now.Sub(l.swept) < 30*time.Second {
		return
	}
	l.swept = now
	for k, v := range l.hits {
		if len(v) == 0 || now.Sub(v[len(v)-1]) >= l.windows[k] {
			delete(l.hits, k)
			delete(l.windows, k)
		}
	}
}

// Limited: apakah kunci sudah melewati batas, tanpa mencatat percobaan baru.
func (l *limiter) Limited(key string, max int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(key, window, time.Now())) >= max
}

func (l *limiter) Reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	delete(l.windows, key)
	l.mu.Unlock()
}

func waitMessage(retryAfterSec int) string {
	return "Terlalu banyak percobaan. Coba lagi dalam " + itoa(int(math.Ceil(float64(retryAfterSec)/60))) + " menit."
}

// clientIP: alamat pengunjung untuk pembatas percobaan dan daftar IP callback.
//
// Header X-Forwarded-For / X-Real-IP hanya dipercaya bila permintaan datang dari reverse proxy tepercaya:
// alamat loopback atau jaringan privat (nginx/Caddy di server yang sama atau jaringan internal), atau alamat di
// TRUSTED_PROXIES (dipisah koma, boleh CIDR, mis. rentang Cloudflare). Bila port server terbuka langsung ke internet,
// header itu diabaikan dan alamat sambungan yang dipakai, jadi pengirim tidak bisa memalsukan IP untuk
// melewati batas coba login, daftar, antrean publik, AI, atau daftar IP callback.
func clientIP(c *gin.Context) string {
	peer := peerIP(c)
	if !trustedProxy(peer) {
		if peer == "" {
			return "unknown"
		}
		return peer
	}
	var parts []string
	for _, p := range strings.Split(c.GetHeader("X-Forwarded-For"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	// Dari kanan: lewati proxy tepercaya berantai (mis. Cloudflare → nginx), ambil alamat pertama yang bukan proxy.
	for i := len(parts) - 1; i >= 0; i-- {
		if i == 0 || !trustedProxy(parts[i]) {
			return parts[i]
		}
	}
	if ip := strings.TrimSpace(c.GetHeader("X-Real-IP")); ip != "" {
		return ip
	}
	if peer == "" {
		return "unknown"
	}
	return peer
}

func peerIP(c *gin.Context) string {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		return strings.TrimSpace(c.Request.RemoteAddr)
	}
	return host
}

var (
	proxyOnce sync.Once
	proxyNets []*net.IPNet
)

// trustedProxy: loopback, jaringan privat, atau TRUSTED_PROXIES.
func trustedProxy(addr string) bool {
	ip := net.ParseIP(strings.TrimSpace(addr))
	if ip == nil {
		return addr == "" // tes memakai httptest tanpa RemoteAddr
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	proxyOnce.Do(func() {
		for _, raw := range strings.Split(os.Getenv("TRUSTED_PROXIES"), ",") {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			if !strings.Contains(raw, "/") {
				if strings.Contains(raw, ":") {
					raw += "/128"
				} else {
					raw += "/32"
				}
			}
			if _, n, err := net.ParseCIDR(raw); err == nil {
				proxyNets = append(proxyNets, n)
			}
		}
	})
	for _, n := range proxyNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// forwardedHeader: nilai header X-Forwarded-* hanya bila dikirim proxy tepercaya.
func forwardedHeader(c *gin.Context, name string) string {
	if !trustedProxy(peerIP(c)) {
		return ""
	}
	return c.GetHeader(name)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	if neg {
		s = "-" + s
	}
	return s
}
