package server

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/shifts/{current,open,close} dan app/api/v1/stock/adjustments.

func (s *Server) apiShiftCurrent(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	s = s.reading(c)
	sh := s.store.CurrentShift(a.User)
	if sh == nil {
		c.JSON(200, gin.H{"shift": nil})
		return
	}
	out := gin.H{"shift": gin.H{"id": sh.ID, "openedAt": core.JSTime(sh.OpenedAt), "openingCash": sh.OpeningCash,
		"cashSales": sh.CashSales, "cashRefunds": sh.CashRefunds, "cashIn": sh.CashIn, "cashOut": sh.CashOut, "expectedCash": sh.ExpectedCash}}
	if rep, _ := s.store.ShiftReportFor(a.User, sh.ID); rep != nil {
		out["report"] = rep.JSON()
	}
	c.JSON(200, out)
}

// readBody: body JSON mentah. ok=false bila bukan JSON yang sah (sama dengan readJson → null).
func readBody(c *gin.Context) (json.RawMessage, bool) {
	var raw json.RawMessage
	if !readJSON(c, &raw) {
		return nil, false
	}
	return raw, true
}

// jsonInt: nilai JSON harus angka bulat (seperti z.number().int()).
func jsonInt(v json.RawMessage) (float64, bool) {
	var f float64
	if json.Unmarshal(v, &f) != nil || f != math.Trunc(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func (s *Server) apiShiftOpen(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	bad := func() { apiError(c, 400, "invalid_request", "openingCash harus rupiah bulat, minimal 0.") }
	opening := 0.0
	if raw, ok := readBody(c); ok && string(raw) != "null" {
		var m map[string]json.RawMessage
		if json.Unmarshal(raw, &m) != nil {
			bad()
			return
		}
		if v, has := m["openingCash"]; has {
			f, ok := jsonInt(v)
			if !ok || f < 0 {
				bad()
				return
			}
			opening = f
		}
	}
	id, err := s.store.OpenShift(a.User, opening)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(201, gin.H{"ok": true, "shiftId": id})
}

func (s *Server) apiShiftClose(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	bad := func() { apiError(c, 400, "invalid_request", "closingCash harus rupiah bulat, minimal 0.") }
	var m map[string]json.RawMessage
	if !readJSON(c, &m) || m == nil {
		bad()
		return
	}
	cv, has := m["closingCash"]
	closing, ok := jsonInt(cv)
	if !has || !ok || closing < 0 {
		bad()
		return
	}
	optStr := func(k string, max int) (*string, bool) {
		v, has := m[k]
		if !has {
			return nil, true
		}
		var s string
		if json.Unmarshal(v, &s) != nil || string(v) == "null" || (max > 0 && len([]rune(s)) > max) {
			return nil, false
		}
		return &s, true
	}
	note, ok1 := optStr("note", 200)
	shiftID, ok2 := optStr("shiftId", 0)
	if !ok1 || !ok2 {
		bad()
		return
	}
	expected, diff, err := s.store.CloseShift(a.User, shiftID, closing, note)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": true, "expectedCash": expected, "difference": diff})
}

// coerceNumber meniru Number(x) di JavaScript untuk z.coerce.number().
func coerceNumber(v json.RawMessage) float64 {
	t := strings.TrimSpace(string(v))
	switch {
	case t == "" || t == "null" || t == "false":
		return 0
	case t == "true":
		return 1
	case t[0] == '"':
		var s string
		if json.Unmarshal(v, &s) != nil {
			return math.NaN()
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return 0
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil && !strings.ContainsAny(s, "_xXpP") {
			return f
		}
		switch s {
		case "Infinity", "+Infinity":
			return math.Inf(1)
		case "-Infinity":
			return math.Inf(-1)
		}
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			if n, err := strconv.ParseUint(s[2:], 16, 64); err == nil {
				return float64(n)
			}
		}
		return math.NaN()
	case t[0] == '[':
		var arr []json.RawMessage
		if json.Unmarshal(v, &arr) == nil {
			if len(arr) == 0 {
				return 0
			}
			if len(arr) == 1 {
				return coerceNumber(arr[0])
			}
		}
		return math.NaN()
	}
	var f float64
	if json.Unmarshal(v, &f) == nil {
		return f
	}
	return math.NaN()
}

func (s *Server) apiStockAdjust(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	var m map[string]json.RawMessage
	if !readJSON(c, &m) || m == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	reject := func(msg string) { apiError(c, 422, "rejected", msg) }
	// Sama dengan stockAdjustSchema (zod) di versi Next: urutan field dan pesan galatnya.
	obj := map[string]any{}
	for k, v := range m {
		var x any
		_ = json.Unmarshal(v, &x)
		obj[k] = x
	}
	head, issue := core.Parse(core.SObj{
		{Key: "productId", S: core.SStr{Min: 1, MinMsg: "Produk wajib dipilih", NoTrim: true}},
		{Key: "type", S: core.SEnum{"RESTOCK", "ADJUST"}},
	}, obj)
	if issue != nil {
		reject(issue.Message)
		return
	}
	hm := head.(map[string]any)
	productID, typ := hm["productId"].(string), hm["type"].(string)
	qty := math.NaN()
	if v, has := m["qty"]; has {
		qty = coerceNumber(v)
	}
	switch {
	case math.IsNaN(qty):
		reject("Invalid input: expected number, received NaN")
		return
	case math.IsInf(qty, 0):
		reject("Invalid input: expected number, received number")
		return
	case qty < -1_000_000:
		reject("Too small: expected number to be >=-1000000")
		return
	case qty > 1_000_000:
		reject("Too big: expected number to be <=1000000")
		return
	}
	tail, issue := core.Parse(core.SObj{{Key: "note", S: core.Text(200), Optional: true}}, obj)
	if issue != nil {
		reject(issue.Message)
		return
	}
	note, _ := tail.(map[string]any)["note"].(string)
	opts := core.StockAdjustmentOptions{}
	if raw, ok := m["unitId"]; ok && json.Unmarshal(raw, &opts.UnitID) != nil {
		reject("Satuan tidak valid")
		return
	}
	if raw, ok := m["offlineAt"]; ok || strings.HasSuffix(c.FullPath(), "/offline") {
		var at time.Time
		if a.TokenKind != "DEVICE" || json.Unmarshal(raw, &at) != nil || at.IsZero() {
			reject("Stok offline hanya bisa dikirim dari aplikasi kasir dengan waktu yang valid")
			return
		}
		opts.OfflineAt = &at
		opts.ClientRef = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	}
	msg, err := s.store.AdjustStock(a.User, productID, typ, qty, note, opts)
	if err != nil {
		reject(err.Error())
		return
	}
	c.JSON(201, gin.H{"message": msg})
}

func (s *Server) apiDashboard(c *gin.Context) {
	a := s.authenticate(c, core.PermDashboardView)
	if a == nil {
		return
	}
	s = s.reading(c)
	now := core.Now()
	var d core.Dashboard
	var highlights []core.Highlight
	core.Par(func() { d = s.store.DashboardSummary(a.User.TenantID, now) },
		func() { highlights = s.store.TypeHighlights(a.User.TenantID, a.User.BusinessType, now) })
	d.Highlights = highlights
	c.JSON(200, d)
}

func (s *Server) apiReportSales(c *gin.Context) {
	a := s.authenticate(c, core.PermDashboardView)
	if a == nil {
		return
	}
	s = s.reading(c)
	now := core.Now()
	ent := s.store.EntitlementForTenant(a.User.TenantID, now)
	r := core.ResolveRange(c.Query("preset"), c.Query("from"), c.Query("to"), ent.ReportDays, now)
	group := core.ResolveGroup(c.Query("group"), &r)
	c.JSON(200, s.store.SalesReport(a.User.TenantID, r, group, c.Query("cashier"), c.Query("method")))
}

// absolutizeMedia: semua teks "/media/..." di data menjadi alamat lengkap (untuk Image.network di aplikasi).
func absolutizeMedia(v any, base string) any {
	b := strings.TrimRight(base, "/")
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var x any
	if json.Unmarshal(raw, &x) != nil {
		return v
	}
	var walk func(any) any
	walk = func(v any) any {
		switch t := v.(type) {
		case string:
			if strings.HasPrefix(t, "/media/") {
				return b + t
			}
		case []any:
			for i := range t {
				t[i] = walk(t[i])
			}
		case map[string]any:
			for k := range t {
				t[k] = walk(t[k])
			}
		}
		return v
	}
	return walk(x)
}

func (s *Server) apiDataScreen(c *gin.Context) {
	name := c.Param("screen")
	if !core.IsScreen(name) {
		apiError(c, 404, "not_found", "Layar tidak dikenal.")
		return
	}
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	s = s.reading(c)
	data, err := s.store.Screen(a.User, name, c.Request.URL.Query())
	if err != nil {
		switch err.(type) {
		case core.ScreenForbidden:
			apiError(c, 403, "forbidden", err.Error())
		case core.ScreenNotFound:
			apiError(c, 404, "not_found", err.Error())
		default:
			apiError(c, 500, "internal", "Data gagal dimuat.")
		}
		return
	}
	if name == "notifications" && isAppRequest(c) {
		appSafeNotifications(data)
	}
	if name == "guide" && isPlayStoreApp(c) {
		s.playSafeGuide(data)
	}
	c.JSON(200, absolutizeMedia(data, publicBaseURL(c)))
}

// playSafeGuide: panduan untuk aplikasi versi Play Store tanpa petunjuk membeli paket di luar Google Play.
func (s *Server) playSafeGuide(data any) {
	m, ok := data.(map[string]any)
	if !ok {
		return
	}
	items, _ := m["articles"].([]map[string]any)
	for _, a := range items {
		slug, _ := a["slug"].(string)
		summary, _ := a["summary"].(string)
		body, _ := a["body"].(string)
		a["summary"], a["body"] = s.store.PlaySafeArticle(slug, summary, body)
	}
}

// appSafeNotifications: daftar notifikasi untuk aplikasi HP tanpa ajakan memperpanjang/membeli paket (mis. pengingat
// "Langganan berakhir 3 hari lagi" tanpa "Perpanjang di menu Langganan"). Web tetap menampilkan teks lengkap.
func appSafeNotifications(data any) {
	m, ok := data.(map[string]any)
	if !ok {
		return
	}
	items, _ := m["items"].([]map[string]any)
	for _, it := range items {
		if msg, ok := it["message"].(string); ok {
			it["message"] = core.AppSafeMessage(msg)
		}
	}
}
