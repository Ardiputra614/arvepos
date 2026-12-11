package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Realtime (SSE): layar yang terbuka (papan antrean, layar TV, pesanan aktif, top-up, pembayaran) diberi
// sinyal "ada perubahan" beserta topiknya. Isinya tanpa data; layar mengambil data terbaru lewat API biasa,
// jadi tidak ada data yang bocor lewat saluran ini dan izin tetap diperiksa di API.

const maxSubsPerTenant = 300

// maxSubsPerIP: satu alamat (satu toko di balik satu wifi) paling banyak 40 layar terhubung sekaligus.
// Tanpa batas ini satu pengunjung bisa membuka 300 sambungan ke papan antrean publik dan menghabiskan jatah
// satu toko, sehingga layar TV dan kasir toko itu tidak lagi menerima pembaruan.
const maxSubsPerIP = 40

type hub struct {
	mu   sync.Mutex
	subs map[string]map[chan string]struct{}
	ips  map[string]int
}

func newHub() *hub { return &hub{subs: map[string]map[chan string]struct{}{}, ips: map[string]int{}} }

// acquireIP: satu sambungan baru dari alamat ini; false bila sudah mencapai batas.
func (h *hub) acquireIP(ip string) (release func(), ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ips[ip] >= maxSubsPerIP {
		return nil, false
	}
	h.ips[ip]++
	return func() {
		h.mu.Lock()
		if h.ips[ip]--; h.ips[ip] <= 0 {
			delete(h.ips, ip)
		}
		h.mu.Unlock()
	}, true
}

func (h *hub) subscribe(tenantID string) (<-chan string, func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs[tenantID]) >= maxSubsPerTenant {
		return nil, nil, false
	}
	ch := make(chan string, 8)
	if h.subs[tenantID] == nil {
		h.subs[tenantID] = map[chan string]struct{}{}
	}
	h.subs[tenantID][ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[tenantID], ch)
		if len(h.subs[tenantID]) == 0 {
			delete(h.subs, tenantID)
		}
		h.mu.Unlock()
	}, true
}

// publish tidak pernah menunggu: bila antrean sinyal penuh, sinyal dibuang (layar tetap mengambil data terbaru).
func (h *hub) publish(tenantID, topic string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[tenantID] {
		select {
		case ch <- topic:
		default:
		}
	}
}

func (s *Server) publish(tenantID, topic string) { s.hub.publish(tenantID, topic) }

// stream: kirim sinyal SSE sampai klien pergi (diputus tiap 30 menit; peramban menyambung ulang sendiri).
func (s *Server) stream(c *gin.Context, tenantID string, topics map[string]bool) {
	release, okIP := s.hub.acquireIP(clientIP(c))
	if !okIP {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"code": "rate_limited", "message": "Terlalu banyak layar terhubung dari jaringan ini."}})
		return
	}
	defer release()
	ch, done, ok := s.hub.subscribe(tenantID)
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "busy", "message": "Terlalu banyak layar terhubung."}})
		return
	}
	defer done()
	w := c.Writer
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	h.Set("Content-Encoding", "identity") // jangan dikompres proxy (kompresi menahan sinyal kecil)
	w.WriteHeader(200)
	// Komentar 2 KB di awal: beberapa reverse proxy/CDN menahan respons sampai buffer pertamanya penuh.
	fmt.Fprint(w, ":"+strings.Repeat(" ", 2048)+"\n\nretry: 3000\nevent: ready\ndata: {}\n\n")
	w.Flush()
	// Ping sebagai event (bukan komentar) supaya layar tahu koneksi realtime masih hidup; bila ping tidak datang,
	// layar memuat ulang data lebih sering sampai realtime pulih.
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Minute)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return
		case topic := <-ch:
			if topics != nil && !topics[topic] {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: update\ndata: {\"topic\":%q}\n\n", topic); err != nil {
				return
			}
			w.Flush()
		case <-ping.C:
			if _, err := fmt.Fprint(w, "event: ping\ndata: {}\n\n"); err != nil {
				return
			}
			w.Flush()
		}
	}
}

// apiEvents: GET /api/v1/events?topics=queue,sales untuk aplikasi dan web yang sudah masuk.
func (s *Server) apiEvents(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	var topics map[string]bool
	if raw := c.Query("topics"); raw != "" {
		topics = map[string]bool{}
		for _, t := range splitComma(raw) {
			topics[t] = true
		}
	}
	s.stream(c, a.User.TenantID, topics)
}

func splitComma(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
