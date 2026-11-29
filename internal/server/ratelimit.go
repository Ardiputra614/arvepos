package server

import (
	"math"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Padanan lib/rate-limit.ts: pembatas percobaan di memori (jendela waktu geser), untuk satu instance server.

type limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newLimiter() *limiter { return &limiter{hits: map[string][]time.Time{}} }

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
	r := l.recent(key, window, now)
	if len(r) >= max {
		l.hits[key] = r
		return false, int(math.Ceil((window - now.Sub(r[0])).Seconds()))
	}
	l.hits[key] = append(r, now)
	if len(l.hits) > 5000 {
		for k, v := range l.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) >= window {
				delete(l.hits, k)
			}
		}
	}
	return true, 0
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
	l.mu.Unlock()
}

func waitMessage(retryAfterSec int) string {
	return "Terlalu banyak percobaan. Coba lagi dalam " + itoa(int(math.Ceil(float64(retryAfterSec)/60))) + " menit."
}

// clientIP: reverse proxy menambahkan IP klien di AKHIR X-Forwarded-For; entri di depan bisa dikarang klien.
func clientIP(c *gin.Context) string {
	var parts []string
	for _, p := range strings.Split(c.GetHeader("X-Forwarded-For"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	if ip := strings.TrimSpace(c.GetHeader("X-Real-IP")); ip != "" {
		return ip
	}
	return "unknown"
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
