package server

import (
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// tripayNotify: callback Tripay. Tanda tangan diperiksa atas body mentah, lalu status tetap ditanyakan ulang ke
// Tripay; isi callback hanya dipakai untuk tahu tagihan mana yang dicek. Tripay mengharapkan {"success": true}.
func (s *Server) tripayNotify(c *gin.Context) {
	fail := func(status int) { c.JSON(status, gin.H{"success": false}) }
	cfg := core.Tripay()
	if cfg == nil {
		fail(503)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if err != nil {
		fail(400)
		return
	}
	if !core.ValidTripayCallback(cfg, raw, c.GetHeader("X-Callback-Signature")) {
		fail(403)
		return
	}
	done := func() { c.JSON(200, gin.H{"success": true}) }
	if ev := c.GetHeader("X-Callback-Event"); ev != "" && ev != "payment_status" {
		done()
		return
	}
	var cb struct {
		Reference   string `json:"reference"`
		MerchantRef string `json:"merchant_ref"`
	}
	if json.Unmarshal(raw, &cb) != nil {
		fail(400)
		return
	}
	ref, trx := strings.TrimSpace(cb.MerchantRef), strings.TrimSpace(cb.Reference)
	if ref == "" || trx == "" || len(ref) > 100 || len(trx) > 100 {
		done() // callback uji dari dashboard atau transaksi di luar ARVEPoS
		return
	}
	if b := s.store.Bill(ref); b == nil || b.Gateway != core.GatewayTripay {
		done()
		return
	}
	if ok, _ := s.limit.Hit("tripay:notify:"+ref, 30, time.Minute); !ok {
		fail(429)
		return
	}
	if s.settleTripay(ref, trx) == "ERROR" {
		fail(502)
		return
	}
	done()
}

// settleTripay: tanyakan status ke Tripay dan lunasi bila sudah dibayar.
func (s *Server) settleTripay(ref, trx string) string {
	var result string
	if strings.HasPrefix(ref, core.DepositPrefix) {
		result = s.store.SettleDepositTopup(ref, trx)
	} else {
		result = s.store.SettlePayment(ref, trx)
	}
	if result == "PAID" {
		if p := s.store.PaymentTenant(ref); p != "" {
			s.publish(p, "payment")
		}
	}
	return result
}
