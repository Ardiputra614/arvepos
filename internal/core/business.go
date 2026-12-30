package core

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"regexp"
	"strings"

	"posgo/internal/content"
)

// Padanan lib/business-types.ts, lib/menu.ts, lib/queue-shared.ts (bagian pengaturan), lib/brand.ts,
// lib/receipt-logo.ts (bacaan), lib/topup-settings.ts (flag), lib/ai-chat.ts (flag).

var BusinessTypes = []string{"UMUM", "RETAIL", "GROSIR", "APOTEK", "CAFE", "BENGKEL", "LAUNDRY", "SALON", "ANTREAN"}
var OrderStatusTypes = []string{"LAUNDRY", "BENGKEL"}
var OrderStatuses = []string{"DITERIMA", "DIPROSES", "SELESAI", "DIAMBIL"}
var OrderStatusLabel = map[string]string{"DITERIMA": "Diterima", "DIPROSES": "Diproses", "SELESAI": "Selesai", "DIAMBIL": "Sudah diambil"}

type BusinessProfile struct {
	Label, Description string
	HiddenMenu         []string
	DefaultProductType string
}

var BusinessTypeInfo = map[string]BusinessProfile{
	"UMUM":    {"Lainnya / Umum (semua fitur)", "Semua menu tampil. Pilih ini bila jenis usahamu tidak ada di daftar.", []string{"/rx"}, "PRODUCT"},
	"APOTEK":  {"Apotek / toko obat", "Obat dengan nomor batch dan tanggal kedaluwarsa (yang paling dulu kedaluwarsa keluar dulu), golongan obat, dan buku resep. Menu bahan baku disembunyikan.", []string{"/pengiriman", "/materials"}, "PRODUCT"},
	"RETAIL":  {"Retail / toko kelontong", "Jual barang per satuan. Menu bahan baku dan produksi disembunyikan.", []string{"/materials", "/rx"}, "PRODUCT"},
	"GROSIR":  {"Grosir / distributor", "Barang dalam jumlah besar dengan harga member dan grosir. Menu bahan baku disembunyikan.", []string{"/materials", "/rx"}, "PRODUCT"},
	"CAFE":    {"Kafe / restoran", "Menu dibuat dari resep dan bahan baku, jadi menu Bahan & Produksi tetap tampil.", []string{"/pengiriman", "/rx"}, "PRODUCT"},
	"LAUNDRY": {"Laundry", "Layanan cuci dan setrika, dihitung per kilo atau per potong. Produk baru otomatis berjenis Layanan. Menu bahan baku disembunyikan.", []string{"/pengiriman", "/materials", "/expiry", "/rx"}, "SERVICE"},
	"BENGKEL": {"Bengkel / jasa servis", "Jasa servis dan suku cadang. Produk baru otomatis berjenis Layanan. Menu bahan baku disembunyikan.", []string{"/pengiriman", "/materials", "/expiry", "/rx"}, "SERVICE"},
	"SALON":   {"Barbershop / salon", "Layanan potong rambut, perawatan, dan produk. Antrean walk-in dengan pilihan kapster aktif otomatis. Menu bahan baku disembunyikan.", []string{"/pengiriman", "/materials", "/expiry", "/rx"}, "SERVICE"},
	"ANTREAN": {"Layanan antrean saja (lama)", "Tanpa kasir dan stok. Nomor antrean per layanan (A, B, C), loket, layar TV bersuara, kios ambil nomor, QR, dan laporan waktu tunggu.",
		[]string{"/pengiriman", "/pos", "/sales", "/receivables", "/reports", "/products", "/categories", "/stock", "/materials", "/operations", "/customers", "/purchases", "/expiry", "/rx"}, "SERVICE"},
}

func IsBusinessType(v string) bool { _, ok := BusinessTypeInfo[v]; return ok }

func ProfileOf(t string) BusinessProfile {
	if p, ok := BusinessTypeInfo[t]; ok {
		return p
	}
	return BusinessTypeInfo["UMUM"]
}

func IsQueueOnly(t string) bool { return t == "ANTREAN" }

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func IsMenuVisible(t, href string) bool { return !contains(ProfileOf(t).HiddenMenu, href) }

// ---------- Menu (web dan aplikasi) ----------

type MenuItem struct {
	Key   string `json:"key"`
	Href  string `json:"href"`
	Label string `json:"label"`
}

var menuDefs = []struct {
	MenuItem
	perm string
}{
	{MenuItem{"admin", "/admin", "Kelola toko"}, PermPlatformManage},
	{MenuItem{"plans", "/admin/paket", "Paket & harga"}, PermPlatformManage},
	{MenuItem{"landing", "/admin/landing", "Halaman utama"}, PermPlatformManage},
	{MenuItem{"guide-editor", "/admin/guide", "Editor panduan"}, PermPlatformManage},
	{MenuItem{"whatsapp", "/admin/whatsapp", "WhatsApp"}, PermPlatformManage},
	{MenuItem{"topup-admin", "/admin/topup", "Topup & saldo"}, PermPlatformManage},
	{MenuItem{"ai-admin", "/admin/ai", "Chat AI"}, PermPlatformManage},
	{MenuItem{"social-upload", "/admin/sosmed", "Upload media sosial"}, PermPlatformManage},
	{MenuItem{"dashboard", "/dashboard", "Dashboard"}, PermDashboardView},
	{MenuItem{"notifications", "/notifications", "Notifikasi"}, PermDashboardView},
	{MenuItem{"pos", "/pos", "Kasir"}, PermPosUse},
	{MenuItem{"sales", "/sales", "Penjualan"}, PermSalesView},
	{MenuItem{"receivables", "/receivables", "Piutang"}, PermSalesView},
	{MenuItem{"reports", "/reports", "Laporan"}, PermDashboardView},
	{MenuItem{"products", "/products", "Produk"}, PermProductsView},
	{MenuItem{"categories", "/categories", "Kategori"}, PermProductsManage},
	{MenuItem{"promos", "/promos", "Promo"}, PermSalesVoid}, // Owner, Admin, Manager
	{MenuItem{"stock", "/stock", "Stok"}, PermStockManage},
	{MenuItem{"purchases", "/purchases", "Pembelian & hutang"}, PermStockManage},
	{MenuItem{"expiry", "/expiry", "Kedaluwarsa"}, PermStockManage},
	{MenuItem{"rx", "/rx", "Buku resep"}, PermSalesView},
	{MenuItem{"materials", "/materials", "Bahan & Produksi"}, PermStockManage},
	{MenuItem{"operations", "/operations", "Operasional"}, PermDashboardView},
	{MenuItem{"customers", "/customers", "Pelanggan"}, PermCustomersManage},
	{MenuItem{"users", "/users", "Pengguna"}, PermUsersManage},
	{MenuItem{"audit", "/audit", "Riwayat perubahan"}, PermUsersManage},
	{MenuItem{"settings", "/settings", "Pengaturan"}, PermSettingsManage},
}

type MenuOpts struct {
	Queue, Topup, AI bool
	Features         *Features
}

func indexOf(items []MenuItem, key string) int {
	for i, m := range items {
		if m.Key == key {
			return i
		}
	}
	return -1
}

func insertAt(items []MenuItem, at int, m MenuItem) []MenuItem {
	if at < 0 || at > len(items) {
		at = len(items)
	}
	items = append(items, MenuItem{})
	copy(items[at+1:], items[at:])
	items[at] = m
	return items
}

// MenuFor: menu sesuai peran, jenis usaha, dan fitur (sama urutannya dengan lib/menu.ts).
func MenuFor(role, businessType string, o MenuOpts) []MenuItem {
	f := DefaultFeatures(businessType)
	if o.Features != nil {
		f = *o.Features
	}
	terms := TermsFor(businessType)
	var items []MenuItem
	for _, m := range menuDefs {
		if !Can(role, m.perm) && !(m.perm == PermStockManage && role == "CASHIER" && f.CashierStock) {
			continue
		}
		if m.Key == "materials" {
			if !f.Materials {
				continue
			}
		} else if !IsMenuVisible(businessType, m.Href) {
			continue
		}
		it := m.MenuItem
		if it.Key == "products" {
			it.Label = terms.Products
		}
		items = append(items, it)
	}
	queueOnly := IsQueueOnly(businessType)
	if (o.Queue || queueOnly) && Can(role, PermPosUse) {
		at := indexOf(items, "pos") + 1
		if at == 0 {
			at = indexOf(items, "dashboard") + 1
		}
		items = insertAt(items, at, MenuItem{"queue", "/queue", "Antrean"})
		if queueOnly {
			items = insertAt(items, at+1, MenuItem{"kiosk", "/kios-antrean", "Kios ambil nomor"})
		}
	}
	if (o.Queue || queueOnly) && Can(role, PermDashboardView) {
		entry := MenuItem{"queue-report", "/queue/report", "Laporan antrean"}
		if at := indexOf(items, "reports"); at >= 0 {
			items = insertAt(items, at+1, entry)
		} else if q := indexOf(items, "queue"); q >= 0 {
			step := 1
			if queueOnly {
				step = 2
			}
			items = insertAt(items, q+step, entry)
		} else {
			items = append(items, entry)
		}
	}
	if o.Topup && Can(role, PermPosUse) && !queueOnly {
		at := indexOf(items, "pos")
		if at >= 0 {
			items = insertAt(items, at+1, MenuItem{"topup", "/topup", "Topup & Tagihan"})
		} else {
			items = append(items, MenuItem{"topup", "/topup", "Topup & Tagihan"})
		}
	}
	if Can(role, PermPosUse) && !Can(role, PermDashboardView) && !queueOnly {
		items = append(items, MenuItem{"shift", "/operations", "Shift kasir"})
	}
	if role == "OWNER" {
		items = append(items, MenuItem{"stores", "/stores", "Usaha saya"})
	}
	items = append(items, MenuItem{"notes", "/notes", "Catatan"}, MenuItem{"guide", "/panduan", "Panduan"})
	if o.AI {
		items = append(items, MenuItem{"ai", "/panduan", "Asisten AI"})
	}
	return items
}

// ---------- Pengaturan antrean ----------

var queueDefaultOn = []string{"BENGKEL", "LAUNDRY", "CAFE", "SALON", "ANTREAN"}
var queueFromSales = []string{"BENGKEL", "LAUNDRY", "CAFE"}
var usesReadyTypes = []string{"BENGKEL", "LAUNDRY", "CAFE"}
var PayFirst = []string{"LAUNDRY", "CAFE"}
var QueueStatuses = []string{"MENUNGGU", "DIPANGGIL", "DIPROSES", "SIAP", "SELESAI", "LEWAT", "BATAL"}

func UsesReady(t string) bool { return contains(usesReadyTypes, t) }

var baseQueueLabel = map[string]string{"MENUNGGU": "Menunggu", "DIPANGGIL": "Dipanggil", "DIPROSES": "Dilayani", "SIAP": "Siap", "SELESAI": "Selesai", "LEWAT": "Dilewati", "BATAL": "Batal"}
var typeQueueLabel = map[string]map[string]string{
	"CAFE":    {"MENUNGGU": "Antre", "DIPROSES": "Disiapkan", "SIAP": "Siap diambil", "SELESAI": "Diambil"},
	"LAUNDRY": {"MENUNGGU": "Diterima", "DIPROSES": "Dicuci", "SIAP": "Siap diambil", "SELESAI": "Diambil"},
	"BENGKEL": {"MENUNGGU": "Antre", "DIPROSES": "Dikerjakan", "SIAP": "Siap diambil", "SELESAI": "Diambil"},
	"SALON":   {"DIPROSES": "Dilayani"},
}

func StatusLabel(t, st string) string {
	if l, ok := typeQueueLabel[t][st]; ok {
		return l
	}
	if l, ok := baseQueueLabel[st]; ok {
		return l
	}
	return st
}

type QueueWords struct {
	Counter string `json:"counter"`
	Staff   string `json:"staff"`
}

func QueueWordsFor(t string) QueueWords {
	switch t {
	case "SALON":
		return QueueWords{"Kursi", "Kapster"}
	case "BENGKEL":
		return QueueWords{"Bay", "Mekanik"}
	case "CAFE":
		return QueueWords{"Meja ambil", "Barista"}
	}
	return QueueWords{"Loket", "Petugas"}
}

type QueueService struct {
	Name     string   `json:"name"`
	Prefix   string   `json:"prefix"`
	Counters []string `json:"counters"`
}

type QueueSettings struct {
	Enabled          bool           `json:"enabled"`
	Online           bool           `json:"online"`
	Prefix           string         `json:"prefix"`
	Counters         []string       `json:"counters"`
	Staff            []string       `json:"staff"`
	NotifyAhead      int            `json:"notifyAhead"`
	FromSales        bool           `json:"fromSales"`
	OnlineDailyLimit int            `json:"onlineDailyLimit"`
	Services         []QueueService `json:"services"`
}

func DefaultQueueSettings(t string) QueueSettings {
	s := QueueSettings{
		Enabled: contains(queueDefaultOn, t), Online: t == "SALON" || t == "ANTREAN", Prefix: "A",
		Counters: []string{QueueWordsFor(t).Counter + " 1"}, Staff: []string{}, NotifyAhead: 3,
		FromSales: contains(queueFromSales, t), OnlineDailyLimit: 200, Services: []QueueService{},
	}
	if t == "ANTREAN" {
		s.Services = []QueueService{{Name: "Umum", Prefix: "A", Counters: []string{"Loket 1"}}}
	}
	return s
}

// ParseQueueSettings: pengaturan tersimpan digabung dengan nilai awal jenis usaha (kunci yang ada saja).
func ParseQueueSettings(raw *string, t string) QueueSettings {
	base := DefaultQueueSettings(t)
	if raw == nil || *raw == "" {
		return base
	}
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(*raw), &m) != nil {
		return base
	}
	out := base
	ok := true
	try := func(key string, dst any) {
		if v, has := m[key]; has && json.Unmarshal(v, dst) != nil {
			ok = false
		}
	}
	try("enabled", &out.Enabled)
	try("online", &out.Online)
	try("prefix", &out.Prefix)
	try("counters", &out.Counters)
	try("staff", &out.Staff)
	try("notifyAhead", &out.NotifyAhead)
	try("fromSales", &out.FromSales)
	try("onlineDailyLimit", &out.OnlineDailyLimit)
	try("services", &out.Services)
	if !ok {
		return base // sama dengan versi Next.js: data rusak = nilai awal
	}
	if out.Counters == nil {
		out.Counters = []string{}
	}
	if out.Staff == nil {
		out.Staff = []string{}
	}
	if out.Services == nil {
		out.Services = []QueueService{}
	}
	return out
}

func CountersOf(s QueueSettings) []string {
	if len(s.Services) == 0 {
		return s.Counters
	}
	seen := map[string]bool{}
	out := []string{}
	for _, v := range s.Services {
		for _, c := range v.Counters {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// QueueSettingsOf: antrean dianggap mati bila paket tidak termasuk antrean.
func (s *Store) QueueSettingsOf(t *Tenant) QueueSettings {
	q := ParseQueueSettings(t.QueueSettings, t.BusinessType)
	if q.Enabled && t.BusinessType != "ANTREAN" && !s.EntitlementForTenant(t.ID, Now()).FQueue {
		q.Enabled = false
	}
	return q
}

// ---------- Pengaturan platform ----------

func (s *Store) Setting(key string) string {
	if m, ok := s.allSettings(); ok {
		return m[key]
	}
	var v string
	_ = s.DB.QueryRow(`SELECT value FROM platform_settings WHERE key = ?`, key).Scan(&v)
	return v
}

func (s *Store) SetSetting(key, value string) error {
	now := Now().Unix()
	_, err := s.DB.Exec(`INSERT INTO platform_settings (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, key, value, now)
	s.forgetGlobals()
	return err
}

const DefaultBrandName = "ARVEPoS"

type Brand struct {
	Name    string  `json:"name"`
	LogoURL *string `json:"logoUrl"`
}

func (s *Store) Brand() Brand {
	b := Brand{Name: s.Setting("brand_name")}
	if b.Name == "" {
		b.Name = DefaultBrandName
	}
	if l := s.Setting("brand_logo_url"); l != "" {
		b.LogoURL = &l
	}
	return b
}

// VipConfigured: akun VIP-Reseller diatur di .env (padanan vipConfig() !== null).
func VipConfigured() bool {
	id, key := strings.TrimSpace(os.Getenv("VIP_RESELLER_API_ID")), strings.TrimSpace(os.Getenv("VIP_RESELLER_API_KEY"))
	if id == "" || key == "" {
		return false
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("VIP_RESELLER_BASE_URL")), "/")
	if base == "" {
		base = "https://vip-reseller.co.id/api"
	}
	return strings.HasPrefix(base, "https://") || regexp.MustCompile(`^http://(127\.0\.0\.1|localhost)(:\d+)?(/|$)`).MatchString(base)
}

func VipSign() string {
	if s := strings.TrimSpace(os.Getenv("VIP_RESELLER_SIGN")); s != "" {
		return s
	}
	sum := md5.Sum([]byte(strings.TrimSpace(os.Getenv("VIP_RESELLER_API_ID")) + strings.TrimSpace(os.Getenv("VIP_RESELLER_API_KEY"))))
	return hex.EncodeToString(sum[:])
}

// TopupEnabled: menu Topup tampil bila dinyalakan Super Admin dan akun VIP-Reseller diatur.
func (s *Store) TopupEnabled() bool {
	var v struct {
		Enabled bool `json:"enabled"`
	}
	_ = json.Unmarshal([]byte(s.Setting("topup")), &v)
	return v.Enabled && VipConfigured()
}

type AISettings struct {
	Enabled       bool   `json:"enabled"`
	FreeTopics    bool   `json:"freeTopics"`
	DailyFree     int    `json:"dailyFree"`
	DailyPaid     int    `json:"dailyPaid"`
	DailyPublic   int    `json:"dailyPublic"`
	AssistantName string `json:"assistantName"`
	ExtraInfo     string `json:"extraInfo"`
}

func (s *Store) AISettings() AISettings {
	a := AISettings{Enabled: true, DailyFree: 30, DailyPaid: 150, DailyPublic: 30, AssistantName: "Asisten"}
	_ = json.Unmarshal([]byte(s.Setting("ai_chat")), &a)
	if strings.TrimSpace(a.AssistantName) == "" {
		a.AssistantName = "Asisten"
	}
	return a
}

func AIConfigured() bool {
	return strings.TrimSpace(os.Getenv("AI_BASE_URL")) != "" && strings.TrimSpace(os.Getenv("AI_MODEL")) != ""
}

func (s *Store) AIEnabled() bool { return s.AISettings().Enabled && AIConfigured() }

// ---------- Logo struk ----------

type ReceiptLogo struct {
	W      int    `json:"w"`
	H      int    `json:"h"`
	Raster string `json:"raster"`
	PNG    string `json:"png"`
}

var (
	b64Std = regexp.MustCompile(`^[A-Za-z0-9+/]+=*$`)
	pngURL = regexp.MustCompile(`^data:image/png;base64,[A-Za-z0-9+/]+=*$`)
)

func ParseReceiptLogo(raw string) *ReceiptLogo {
	var l ReceiptLogo
	if json.Unmarshal([]byte(raw), &l) != nil {
		return nil
	}
	if l.W < 8 || l.W > 384 || l.W%8 != 0 || l.H < 8 || l.H > 200 || !b64Std.MatchString(l.Raster) {
		return nil
	}
	if b, err := base64.StdEncoding.DecodeString(l.Raster); err != nil || len(b) != (l.W/8)*l.H {
		return nil
	}
	if len(l.PNG) > 120_000 || !pngURL.MatchString(l.PNG) {
		return nil
	}
	return &l
}

// ReceiptLogoFor: logo yang dicetak untuk toko ini sekarang (nil bila tidak ada atau paket Gratis).
func (s *Store) ReceiptLogoFor(t *Tenant) *ReceiptLogo {
	if t == nil || s.EntitlementForTenant(t.ID, Now()).IsFree {
		return nil
	}
	raw := s.LogoOf(t)
	if raw == nil || *raw == "" {
		return nil
	}
	return ParseReceiptLogo(*raw)
}

// ---------- Daftar usaha yang bisa dibuka akun ----------

type StoreRef struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	BusinessType string `json:"businessType"`
	Status       string `json:"status"`
	Role         string `json:"role"`
	Home         bool   `json:"home"`
}

func (s *Store) StoresFor(userID string) []StoreRef {
	// Toko asal di baris pertama (home = 1), lalu keanggotaan; satu query.
	rows, err := s.DB.Query(`SELECT 1 AS home, t.id, t.name, t.business_type, t.status, u.role FROM users u JOIN tenants t ON t.id = u.tenant_id WHERE u.id = ?
		UNION ALL
		SELECT 0, t.id, t.name, t.business_type, t.status, m.role FROM memberships m JOIN tenants t ON m.tenant_id = t.id
		JOIN users u ON u.id = m.user_id AND u.tenant_id <> t.id WHERE m.user_id = ? AND m.active = 1`, userID, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []StoreRef
	for rows.Next() {
		var r StoreRef
		if rows.Scan(&r.Home, &r.ID, &r.Name, &r.BusinessType, &r.Status, &r.Role) != nil {
			continue
		}
		if r.Home {
			list = append([]StoreRef{r}, list...)
		} else {
			list = append(list, r)
		}
	}
	return list
}

// GuideFor: panduan tersimpan (platform_settings "guide") atau bawaan.
func (s *Store) Guide() content.Guide {
	raw := s.Setting("guide")
	if raw == "" {
		return content.DefaultGuide
	}
	v, is, ok := ParseJSON(GuideSchema, []byte(raw))
	if !ok || is != nil {
		return content.DefaultGuide
	}
	var g content.Guide
	b, _ := json.Marshal(v)
	if json.Unmarshal(b, &g) != nil {
		return content.DefaultGuide
	}
	if _, has := v.(map[string]any)["seenDefaults"]; !has {
		g.SeenDefaults = nil
	}
	return content.WithNewDefaults(g)
}
