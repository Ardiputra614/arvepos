package server

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/topup/{catalog,orders,orders/[id]} dan app/api/topup/vip-callback.

func (s *Server) apiTopupCatalog(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	s = s.reading(c)
	if !s.store.TopupOn() {
		apiError(c, 403, "forbidden", "Menu Topup sedang tidak aktif.")
		return
	}
	showCost := core.Can(a.User.Role, core.PermDashboardView)
	services, err := s.store.CatalogFor(a.User)
	if err != nil {
		apiError(c, 503, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"showCost": showCost, "balance": s.store.DepositBalanceOf(a.User.TenantID), "services": core.CatalogView(services, showCost),
		"generatedAt": core.JSTime(time.Now())})
}

func (s *Server) apiTopupHistory(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	s = s.reading(c)
	days := int(core.JSNumberString(c.Query("days")))
	if days == 0 {
		days = 1
	}
	c.JSON(200, s.store.TopupHistory(a.User, days, c.Query("status")))
}

func (s *Server) apiTopupCreate(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	var m map[string]json.RawMessage
	if !readJSON(c, &m) || m == nil {
		apiError(c, 400, "invalid_request", "Body JSON tidak valid.")
		return
	}
	var ref string
	if json.Unmarshal(m["clientRef"], &ref) != nil {
		apiError(c, 400, "invalid_request", "clientRef (uuid) wajib dikirim.")
		return
	}
	in := core.TopupInput{SKU: rawText(m["sku"]), CustomerNo: rawText(m["customerNo"]), ClientRef: ref, PaymentMethod: rawText(m["paymentMethod"])}
	if v, ok := m["paid"]; ok && string(v) != "null" {
		n := core.JSNumberString(rawText(v))
		in.Paid = &n
	}
	order, err := s.store.CreateTopupOrder(a.User, in)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(201, gin.H{"order": order})
}

// rawText: String(nilai) di JavaScript untuk nilai JSON (undefined/null → "").
func rawText(v json.RawMessage) string {
	t := strings.TrimSpace(string(v))
	if t == "" || t == "null" {
		return ""
	}
	if t[0] == '"' {
		var s string
		_ = json.Unmarshal(v, &s)
		return s
	}
	return t
}

func (s *Server) apiTopupOrder(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	o := s.store.RefreshTopupOrder(a.User, c.Param("id"))
	if o == nil {
		apiError(c, 404, "not_found", "Transaksi tidak ditemukan.")
		return
	}
	c.JSON(200, gin.H{"order": o})
}

// vipCallback: hanya dari IP VIP (VIP_RESELLER_CALLBACK_IPS) dengan X-Client-Signature = md5(API ID + API KEY).
func (s *Server) vipCallback(c *gin.Context) {
	cfg := core.Vip()
	if cfg == nil {
		c.JSON(503, gin.H{"ok": false})
		return
	}
	allowedRaw := os.Getenv("VIP_RESELLER_CALLBACK_IPS")
	if allowedRaw == "" {
		allowedRaw = "178.248.73.218"
	}
	allowed := splitComma(allowedRaw)
	ip := clientIP(c)
	okIP := false
	for _, x := range allowed {
		okIP = okIP || x == "*" || x == ip
	}
	if !okIP {
		slog.Warn("[vip] callback dari IP tidak dikenal", "ip", ip)
		c.JSON(403, gin.H{"ok": false})
		return
	}
	if ok, _ := s.limit.Hit("vip:callback:"+ip, 300, time.Minute); !ok {
		c.JSON(429, gin.H{"ok": false})
		return
	}
	if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-Client-Signature")), []byte(cfg.Sign)) != 1 {
		slog.Warn("[vip] callback tanda tangan tidak cocok")
		c.JSON(403, gin.H{"ok": false})
		return
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 20_001))
	if err != nil {
		c.JSON(400, gin.H{"ok": false})
		return
	}
	if len(raw) > 20_000 {
		c.JSON(413, gin.H{"ok": false})
		return
	}
	var body struct {
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(raw, &body) != nil || body.Data == nil || body.Data["trxid"] == nil || body.Data["trxid"] == "" {
		c.JSON(400, gin.H{"ok": false})
		return
	}
	r := s.store.HandleVipCallback(core.TrxFromCallback(body.Data))
	c.JSON(200, gin.H{"ok": true, "result": r})
}

var _ = strconv.Itoa
