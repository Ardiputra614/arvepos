package server

import (
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/billing, billing/checkout, billing/payments/[id], auth/devices, sales/[id]/send-receipt,
// dan app/api/ipaymu/notify (callback Tripay: tripay_api.go).

func (s *Server) limitFn() func(string, int, time.Duration) (bool, int) {
	return func(k string, n int, w time.Duration) (bool, int) { return s.limit.Hit(k, n, w) }
}

func (s *Server) apiBilling(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	s = s.reading(c)
	t, _ := s.store.Tenant(a.User.TenantID)
	out := s.store.BillingOverview(a.User)
	out["subscription"] = s.store.SubscriptionInfoFor(a.User, t, core.Now())
	// Aplikasi versi Play Store: tampilkan paket + "Pembelian paket melalui: <situs>" hanya bila Super Admin menyalakannya.
	out["playInfo"] = gin.H{"show": s.store.PlayPurchaseInfo() && core.PurchaseSite() != "", "site": core.PurchaseSite()}
	// Aplikasi versi Play Store yang baru: beli paket lewat Google Play Billing (bila server sudah diatur).
	out["playBilling"] = s.store.PlayBillingView(a.User)
	c.JSON(200, out)
}

// apiBillingPlay: aplikasi versi Play Store mengirim purchaseToken sesudah membeli; server memeriksanya ke Google.
func (s *Server) apiBillingPlay(c *gin.Context) {
	a := s.authenticate(c, core.PermSettingsManage)
	if a == nil {
		return
	}
	var m struct {
		PurchaseToken string `json:"purchaseToken"`
	}
	if !readJSON(c, &m) || strings.TrimSpace(m.PurchaseToken) == "" {
		apiError(c, 400, "invalid_request", "Isi purchaseToken.")
		return
	}
	res, err := s.store.VerifyPlayPurchase(a.User, m.PurchaseToken, s.limitFn())
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	if res.Status == "PAID" {
		s.publish(a.User.TenantID, "payment")
	}
	c.JSON(200, gin.H{"status": res.Status, "plan": res.Plan})
}

func (s *Server) apiBillingCheckout(c *gin.Context) {
	// Aplikasi versi Google Play tidak boleh membuat tagihan pembayaran untuk paket: tolak tanpa menyebut situs lain.
	// APK unduhan web (header X-App-Build yang sama, tanpa X-App-Store: play) tetap bisa membayar. Checkout web
	// (aksi web billing) dan callback gateway tidak terpengaruh.
	if isPlayStoreApp(c) {
		apiError(c, 403, "not_available_in_app", core.AppCheckoutMessage)
		return
	}
	a := s.authenticate(c, core.PermSettingsManage)
	if a == nil {
		return
	}
	bad := func() { apiError(c, 400, "invalid_request", "Isi plan, months, dan branches (opsional).") }
	var m map[string]json.RawMessage
	if !readJSON(c, &m) || m == nil {
		bad()
		return
	}
	var plan string
	if json.Unmarshal(m["plan"], &plan) != nil {
		bad()
		return
	}
	plan = strings.TrimSpace(plan)
	if plan == "" || core.JSLen(plan) > 20 {
		bad()
		return
	}
	months, ok := jsonInt(m["months"])
	if !ok {
		bad()
		return
	}
	in := core.CheckoutReq{Plan: plan, Months: int(months)}
	if v, has := m["branches"]; has {
		b, ok := jsonInt(v)
		if !ok {
			bad()
			return
		}
		n := int(b)
		in.Branches = &n
	}
	id, payURL, amount, err := s.store.CreateCheckout(a.User, in, s.limitFn())
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(201, gin.H{"paymentId": id, "paymentUrl": payURL, "amount": amount})
}

func (s *Server) apiPaymentStatus(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	p := s.store.PaymentStatus(a.User, c.Param("id"), s.limitFn())
	if p == nil {
		apiError(c, 404, "not_found", "Tagihan tidak ditemukan.")
		return
	}
	if p["status"] == "PAID" {
		s.publish(a.User.TenantID, "payment")
	}
	c.JSON(200, p)
}

// ipaymuNotify: isi callback tidak dipercaya; hanya trx_id dan reference_id yang dipakai, lalu status ditanyakan ke iPaymu.
func (s *Server) ipaymuNotify(c *gin.Context) {
	data := map[string]any{}
	body, rerr := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if rerr != nil {
		c.JSON(400, gin.H{"ok": false})
		return
	}
	if strings.Contains(c.GetHeader("Content-Type"), "application/json") {
		if json.Unmarshal(body, &data) != nil {
			c.JSON(400, gin.H{"ok": false})
			return
		}
	} else {
		vals, e := url.ParseQuery(string(body))
		if e != nil {
			c.JSON(400, gin.H{"ok": false})
			return
		}
		for k := range vals {
			data[k] = vals.Get(k)
		}
	}
	pick := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := data[k]; ok && v != nil {
				return strings.TrimSpace(anyText(v))
			}
		}
		return ""
	}
	ref, trx := pick("reference_id", "referenceId"), pick("trx_id", "transaction_id")
	if ref == "" || trx == "" || len(ref) > 100 || len(trx) > 100 {
		c.JSON(400, gin.H{"ok": false})
		return
	}
	if ok, _ := s.limit.Hit("ipaymu:notify:"+ref, 30, time.Minute); !ok {
		c.JSON(429, gin.H{"ok": false})
		return
	}
	// Tagihan Tripay hanya diselesaikan lewat callback bertanda tangan atau pengecekan berkala.
	if b := s.store.Bill(ref); b != nil && b.Gateway == core.GatewayTripay {
		c.JSON(200, gin.H{"ok": true})
		return
	}
	var result string
	if strings.HasPrefix(ref, core.DepositPrefix) {
		result = s.store.SettleDepositTopup(ref, trx)
	} else {
		result = s.store.SettlePayment(ref, trx)
	}
	if result == "ERROR" {
		c.JSON(502, gin.H{"ok": false})
		return
	}
	if result == "PAID" {
		if p := s.store.PaymentTenant(ref); p != "" {
			s.publish(p, "payment")
		}
	}
	c.JSON(200, gin.H{"ok": true})
}

func anyText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return core.JSNum(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *Server) apiDevices(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	c.JSON(200, gin.H{"items": s.store.ListDevices(a.User.ID, a.TokenID)})
}

func (s *Server) apiDeviceRevoke(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if !s.store.RevokeDevice(a.User.ID, c.Param("id")) {
		apiError(c, 404, "not_found", "Perangkat tidak ditemukan.")
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) apiSendReceipt(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesView)
	if a == nil {
		return
	}
	m, _ := bodyObject(c)
	phone := ""
	if v, ok := m["phone"]; ok {
		_ = json.Unmarshal(v, &phone)
	}
	sent, msg, link, err := s.store.SendReceiptWa(a.User, c.Param("id"), phone)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	if !sent {
		c.JSON(200, gin.H{"sent": false, "link": link})
		return
	}
	c.JSON(200, gin.H{"sent": true, "message": msg})
}
