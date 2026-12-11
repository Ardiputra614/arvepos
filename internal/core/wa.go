package core

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Padanan lib/wa.ts, lib/wa-quota.ts, lib/wa-notify.ts: WhatsApp lewat wa-gateway. Tidak pernah menghalangi proses lain.

type WaSettings struct {
	Trial        bool `json:"trial"`
	OrderDone    bool `json:"orderDone"`
	Receipt      bool `json:"receipt"`
	DailySummary bool `json:"dailySummary"`
	Queue        bool `json:"queue"`
}

var DefaultWaSettings = WaSettings{Trial: true, OrderDone: true}

var LeftBehindTypes = []string{"LAUNDRY", "BENGKEL"}

func WaConfigured() (base, token string, ok bool) {
	base = strings.TrimRight(strings.TrimSpace(os.Getenv("WA_GATEWAY_URL")), "/")
	token = strings.TrimSpace(os.Getenv("WA_GATEWAY_TOKEN"))
	return base, token, base != "" && token != ""
}

func (s *Store) WaSettings() WaSettings {
	out := DefaultWaSettings
	if raw := s.Setting("wa_settings"); raw != "" {
		var w WaSettings = DefaultWaSettings
		if json.Unmarshal([]byte(raw), &w) == nil {
			out = w
		}
	}
	return out
}

func (s *Store) SetWaSettings(w WaSettings) error {
	return s.SetSetting("wa_settings", JSONStringify(w))
}

// NormalizePhoneStr: 0812… / +62 812… → 62812…; "" bila bukan nomor HP.
func NormalizePhoneStr(raw string) string {
	p := NormalizePhone(&raw)
	if p == nil {
		return ""
	}
	return *p
}

var waClient = &http.Client{Timeout: 5 * time.Second}

func waCall(method, path string, body any) (*http.Response, error) {
	base, token, ok := WaConfigured()
	if !ok {
		return nil, nil
	}
	var rd *bytes.Reader
	if body != nil {
		rd = bytes.NewReader([]byte(JSONStringify(body)))
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("authorization", "Bearer "+token)
	req.Header.Set("content-type", "application/json")
	res, err := waClient.Do(req)
	if err != nil {
		slog.Error("[wa] gateway tidak terjangkau", "err", err)
		return nil, err
	}
	return res, nil
}

// WaSend: masukkan pesan ke antrean gateway. ref mencegah pesan yang sama terkirim dua kali.
func WaSend(to, text, ref string) bool {
	phone := NormalizePhoneStr(to)
	if phone == "" {
		return false
	}
	body := map[string]any{"to": phone, "text": text}
	if ref != "" {
		body["ref"] = ref
	}
	res, err := waCall("POST", "/send", body)
	if err != nil || res == nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		slog.Error("[wa] kirim ditolak", "status", res.StatusCode)
		return false
	}
	return true
}

// WaStatus / WaConnect / WaLogout: layar WhatsApp Super Admin.
func WaStatus() map[string]any {
	res, err := waCall("GET", "/status", nil)
	if err != nil || res == nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return nil
	}
	var out map[string]any
	if json.NewDecoder(res.Body).Decode(&out) != nil {
		return nil
	}
	return out
}

func WaPost(path string) bool {
	res, err := waCall("POST", path, nil)
	if err != nil || res == nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode < 300
}

// EncodeURIComponent: seperti encodeURIComponent di JavaScript.
func EncodeURIComponent(s string) string {
	e := url.QueryEscape(s)
	e = strings.ReplaceAll(e, "+", "%20")
	for _, r := range []string{"!", "'", "(", ")", "*"} {
		e = strings.ReplaceAll(e, url.QueryEscape(r), r)
	}
	return strings.ReplaceAll(e, "%7E", "~")
}

// WaLink: tautan wa.me untuk dikirim manual dari HP kasir.
func WaLink(to, text string) string {
	return "https://wa.me/" + NormalizePhoneStr(to) + "?text=" + EncodeURIComponent(text)
}

var WaDailyPerCompany = map[string]int{"trial": 30, "free": 30, "paid": 500}

// WaSendFor: kirim atas nama usaha bila kuota harian usaha itu masih ada (dijalankan di latar).
func (s *Store) WaSendFor(tenantID, to, text, ref string) bool {
	company, _ := s.CompanyOf(tenantID)
	if company == nil {
		return false
	}
	if company.Slug != PlatformSlug {
		limit := WaDailyPerCompany[AccessOf(company, Now()).State]
		if !s.allow("wa:company:"+company.ID, limit, 24*time.Hour) {
			slog.Warn("[wa] kuota harian usaha habis, pesan tidak dikirim", "company", company.ID, "limit", limit)
			return false
		}
	}
	return WaSend(to, text, ref)
}

func (s *Store) waSendAsync(tenantID, to, text, ref string) {
	go s.WaSendFor(tenantID, to, text, ref)
}

var (
	linkRe   = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://\S*`)
	wwwRe    = regexp.MustCompile(`(?i)\bwww\.\S*`)
	domainRe = regexp.MustCompile(`(?i)\S*[a-z0-9-]\.[a-z]{2,}(/\S*)?`)
	markRe   = regexp.MustCompile("[*_~`]")
	spaceRe  = regexp.MustCompile(`\s+`)
)

// StripLinks: buang tautan dan nama domain (angka seperti 1.000 tidak terpengaruh).
func StripLinks(t string) string {
	return domainRe.ReplaceAllString(wwwRe.ReplaceAllString(linkRe.ReplaceAllString(t, ""), ""), "")
}

// PlainName: nama ketikan pengguna sebelum masuk pesan WA (tanpa tautan dan format).
func PlainName(raw string, max int) string {
	t := strings.TrimSpace(spaceRe.ReplaceAllString(markRe.ReplaceAllString(StripLinks(raw), ""), " "))
	if u := []rune(t); len(u) > max {
		t = string(u[:max])
	}
	return strings.TrimSpace(t)
}

func ps(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// NotifyOrderDone: pelanggan Laundry/Bengkel diberi tahu saat pesanan selesai.
func (s *Store) NotifyOrderDone(tenantID, saleID string) {
	if _, _, ok := WaConfigured(); !ok || !s.WaSettings().OrderDone {
		return
	}
	var number, shop, typ string
	var plate, customer, phone, shopPhone *string
	err := s.DB.QueryRow(`SELECT s.number, s.vehicle_plate, c.name, c.phone, t.name, t.phone, t.business_type FROM sales s JOIN tenants t ON s.tenant_id = t.id
		LEFT JOIN customers c ON s.customer_id = c.id WHERE s.id = ? AND s.tenant_id = ?`, saleID, tenantID).Scan(&number, &plate, &customer, &phone, &shop, &shopPhone, &typ)
	if err != nil || phone == nil || *phone == "" {
		return
	}
	what := "Cucian kamu sudah selesai"
	if typ == "BENGKEL" {
		what = "Kendaraan sudah selesai diservis"
		if plate != nil && *plate != "" {
			what = "Kendaraan " + *plate + " sudah selesai diservis"
		}
	}
	name := PlainName(ps(customer), 40)
	if name == "" {
		name = "Kak"
	}
	text := "Halo " + name + ", " + what + " dan siap diambil.\n\nNota: " + number + "\n" + PlainName(shop, 60)
	if shopPhone != nil && *shopPhone != "" {
		text += "\nTelp: " + *shopPhone
	}
	s.waSendAsync(tenantID, *phone, text+"\n\nTerima kasih.", "selesai:"+saleID)
}

// SendReceiptWa: kirim struk ke WhatsApp; bila gateway tidak aktif, kembalikan tautan wa.me.
func (s *Store) SendReceiptWa(u *CurrentUser, saleID, phoneRaw string) (sent bool, msg, link string, err error) {
	if !Can(u.Role, PermSalesView) {
		return false, "", "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	d, _ := s.ReceiptFor(u, saleID)
	if d == nil {
		return false, "", "", BusinessError("Penjualan tidak ditemukan.")
	}
	phone := NormalizePhoneStr(phoneRaw)
	if phone == "" && strings.TrimSpace(phoneRaw) == "" {
		var cp *string
		s.DB.QueryRow(`SELECT c.phone FROM sales s JOIN customers c ON c.id = s.customer_id WHERE s.id = ? AND s.tenant_id = ?`, saleID, u.TenantID).Scan(&cp)
		phone = NormalizePhoneStr(ps(cp))
	}
	if phone == "" {
		return false, "", "", BusinessError("Isi nomor WhatsApp pelanggan.")
	}
	text := "Struk belanja di " + d.ShopName + "\n\n```\n" + ReceiptText(*d, 58) + "\n```"
	link = WaLink(phone, text)
	if _, _, ok := WaConfigured(); !ok || !s.WaSettings().Receipt {
		return false, "", link, nil
	}
	if s.WaSendFor(u.TenantID, phone, text, "struk:"+saleID+":"+itoa(int(time.Now().Unix()/60))) {
		return true, "Struk masuk antrean WhatsApp.", "", nil
	}
	return false, "", link, nil
}

// NotifyOwnerWa: pesan langganan (trial dan jatuh tempo) ke nomor usaha, dengan tautan pendek ke halaman paket.
// Isi pesan dibersihkan dari tautan (nama usaha ketikan pengguna); hanya tautan resmi APP_URL/langganan yang ditambahkan.
func (s *Store) NotifyOwnerWa(companyID string, phone *string, title, message, ref string) {
	if _, _, ok := WaConfigured(); !ok || !s.WaSettings().Trial || phone == nil || *phone == "" {
		return
	}
	if c, _ := s.CompanyOf(companyID); c == nil {
		return
	}
	text := "*" + title + "*\n\n" + StripLinks(message)
	if link := SubscriptionLink(); link != "" {
		text += "\n\nPilih paket dan bayar: " + link
	}
	s.waSendAsync(companyID, *phone, text, ref)
}
