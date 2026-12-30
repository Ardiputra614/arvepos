package core

import (
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"posgo/internal/content"
)

// Padanan lib/plans.ts, lib/subscription.ts, lib/company.ts, lib/config.ts.

const (
	PlatformSlug       = "platform"
	TrialDays          = 14 // bawaan; Super Admin bisa mengubah lewat Admin › Paket (Store.TrialDays)
	MinTrialDays       = 1
	MaxTrialDays       = 60
	InactiveDays       = 180
	InactiveNoticeDays = 15
	OfflineLeaseDays   = 7
	OfflineGraceDays   = 2
	day                = 24 * time.Hour
)

var reservedSlugs = map[string]bool{PlatformSlug: true, "admin": true, "api": true, "app": true, "superadmin": true, "root": true, "system": true, "support": true, "billing": true}

func IsReservedSlug(slug string) bool { return reservedSlugs[slug] }

// Waktu di database: detik unix (kolom integer mode "timestamp" drizzle).
func toTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0)
	return &t
}

// Unix: waktu → detik unix untuk disimpan.
func Unix(t time.Time) int64 { return t.Unix() }

type Tenant struct {
	ID, Name, Slug          string
	Address, Phone          *string
	TaxRate                 float64
	ServiceRate             float64 // biaya layanan (service charge) %, 0 = mati
	ServiceLabel            *string
	ProvinceCode            *string
	RegencyCode             *string
	DistrictCode            *string
	Plan, BusinessType      string
	ParentTenantID          *string
	BranchQuota             int
	ReceiptFooter           *string
	ReceiptLogo             *string
	PlanExpiresAt           *time.Time
	Status                  string
	TrialEndsAt             *time.Time
	TrialNoticeLevel        int
	QueueSettings, QueueKey *string
	FeatureSettings         *string
	PlanCode                string
	RenewNoticeLevel        int
	RenewNoticeFor          *time.Time
	LastLoginAt             *time.Time
	DepositBalance          int64
	TopupSettings           *string
	CreatedAt               time.Time
	PosSettings             *string
	// logoPending: toko punya logo struk, tapi isinya (bisa puluhan KB) belum dibaca. Lihat Store.LogoOf.
	logoPending bool
}

const tenantCols = `id, name, slug, address, phone, tax_rate, plan, business_type, parent_tenant_id, branch_quota,
	receipt_footer, receipt_logo, plan_expires_at, status, trial_ends_at, trial_notice_level, queue_settings, queue_key,
	feature_settings, plan_code, renew_notice_level, renew_notice_for, last_login_at, deposit_balance, topup_settings, created_at,
	service_rate, service_label, province_code, regency_code, district_code, pos_settings`

type scanner interface{ Scan(dest ...any) error }

func scanTenant(r scanner) (*Tenant, error) {
	t, err := scanTenants(r, 1)
	if err != nil {
		return nil, err
	}
	return t[0], nil
}

// scanTenants: baca satu baris berisi kolom lead lalu n kali tenantCols.
func scanTenants(r scanner, n int, lead ...any) ([]*Tenant, error) {
	type row struct {
		t                               Tenant
		exp, trial, renewFor, lastLogin sql.NullInt64
		created                         int64
	}
	list := make([]row, n)
	dest := lead
	for i := range list {
		x := &list[i]
		t := &x.t
		dest = append(dest, &t.ID, &t.Name, &t.Slug, &t.Address, &t.Phone, &t.TaxRate, &t.Plan, &t.BusinessType, &t.ParentTenantID,
			&t.BranchQuota, &t.ReceiptFooter, &t.ReceiptLogo, &x.exp, &t.Status, &x.trial, &t.TrialNoticeLevel, &t.QueueSettings,
			&t.QueueKey, &t.FeatureSettings, &t.PlanCode, &t.RenewNoticeLevel, &x.renewFor, &x.lastLogin, &t.DepositBalance,
			&t.TopupSettings, &x.created, &t.ServiceRate, &t.ServiceLabel, &t.ProvinceCode, &t.RegencyCode, &t.DistrictCode, &t.PosSettings)
	}
	if err := r.Scan(dest...); err != nil {
		return nil, err
	}
	out := make([]*Tenant, n)
	for i := range list {
		x := &list[i]
		x.t.PlanExpiresAt, x.t.TrialEndsAt, x.t.RenewNoticeFor, x.t.LastLoginAt = toTime(x.exp), toTime(x.trial), toTime(x.renewFor), toTime(x.lastLogin)
		x.t.CreatedAt = time.Unix(x.created, 0)
		out[i] = &x.t
	}
	return out, nil
}

// Store: akses database untuk aturan bisnis bersama.
type Store struct {
	DB *sql.DB
	// Limit: batas laju bersama (diisi server). Nil = tanpa batas (pengujian).
	Limit func(key string, max int, window time.Duration) (ok bool, retryAfter int)
	// Publish: kabar realtime ke layar yang sedang terbuka (diisi server). Nil = tidak ada.
	Publish func(tenantID, topic string)
	// global: salinan pengaturan platform dan paket di memori (lihat speed.go). Nil = selalu baca database.
	global *globalCache
	// tops: produk yang paling sering dijual tiap toko (lihat pos_top.go). Nil = selalu baca database.
	tops *topCache
	// tenants: baris toko yang sudah dibaca pada permintaan ini saja (lihat WithTenants).
	tenants map[string]*Tenant
}

func (s *Store) allow(key string, max int, window time.Duration) bool {
	if s.Limit == nil {
		return true
	}
	ok, _ := s.Limit(key, max, window)
	return ok
}

func (s *Store) publish(tenantID, topic string) {
	if s.Publish != nil {
		s.Publish(tenantID, topic)
	}
}

func (s *Store) Tenant(id string) (*Tenant, error) {
	if t, ok := s.tenants[id]; ok {
		c := *t
		return &c, nil
	}
	t, err := scanTenant(s.DB.QueryRow(`SELECT `+tenantCols+` FROM tenants WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

// CompanyOf: toko induk (perusahaan) dari sebuah toko/cabang.
func (s *Store) CompanyOf(tenantID string) (*Tenant, error) {
	t, err := s.Tenant(tenantID)
	if err != nil || t == nil || t.ParentTenantID == nil {
		return t, err
	}
	c, err := s.Tenant(*t.ParentTenantID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return t, nil
	}
	return c, nil
}

// ---------- Status langganan ----------

type Access struct {
	State         string // trial | paid | free
	TrialEndsAt   *time.Time
	TrialDaysLeft *int
	EndsAt        *time.Time
	FreeSince     *time.Time
	EverPaid      bool
}

func TrialEndFor(c *Tenant) time.Time {
	if c.TrialEndsAt != nil {
		return *c.TrialEndsAt
	}
	return c.CreatedAt.Add(TrialDays * day)
}

func AccessOf(c *Tenant, now time.Time) Access {
	if c.Slug == PlatformSlug {
		return Access{State: "paid", EverPaid: true}
	}
	everPaid := c.Plan == "pro"
	if everPaid && (c.PlanExpiresAt == nil || c.PlanExpiresAt.After(now)) {
		return Access{State: "paid", EndsAt: c.PlanExpiresAt, EverPaid: true}
	}
	if everPaid {
		return Access{State: "free", FreeSince: c.PlanExpiresAt, EverPaid: true}
	}
	end := TrialEndFor(c)
	if end.After(now) {
		left := int(math.Ceil(float64(end.Sub(now)) / float64(day)))
		return Access{State: "trial", TrialEndsAt: &end, EndsAt: &end, TrialDaysLeft: &left}
	}
	return Access{State: "free", TrialEndsAt: &end, FreeSince: &end}
}

// CompanyPlan: status lama "pro" selama trial/berlangganan, "free" setelah turun ke Gratis.
func CompanyPlan(c *Tenant, now time.Time) string {
	if AccessOf(c, now).State == "free" {
		return "free"
	}
	return "pro"
}

// ---------- Paket ----------

type Plan struct {
	Code, Name, Tagline                        string
	PriceMonthly, YearlyDiscount               int64
	MaxUsers, MaxProducts, MaxBranches         int
	FPriceTiers, FVariants, FOptions           bool
	FMaterials, FQueue, FApi, FGroupReport     bool
	MaxSalesPerDay, ReportDays                 int
	ReceiptBranding, IsFree, Highlight, Active bool
	Sort                                       int
	UpdatedAt                                  time.Time
}

const planCols = `code, name, tagline, price_monthly, yearly_discount, max_users, max_products, max_branches, f_price_tiers,
	f_variants, f_options, f_materials, f_queue, f_api, f_group_report, max_sales_per_day, report_days, receipt_branding,
	is_free, highlight, active, sort, updated_at`

func scanPlan(r scanner) (*Plan, error) {
	var p Plan
	var upd int64
	if err := r.Scan(&p.Code, &p.Name, &p.Tagline, &p.PriceMonthly, &p.YearlyDiscount, &p.MaxUsers, &p.MaxProducts, &p.MaxBranches,
		&p.FPriceTiers, &p.FVariants, &p.FOptions, &p.FMaterials, &p.FQueue, &p.FApi, &p.FGroupReport, &p.MaxSalesPerDay,
		&p.ReportDays, &p.ReceiptBranding, &p.IsFree, &p.Highlight, &p.Active, &p.Sort, &upd); err != nil {
		return nil, err
	}
	p.UpdatedAt = time.Unix(upd, 0)
	return &p, nil
}

// Unlimited: cadangan bila tabel paket kosong, supaya layanan tidak berhenti.
var Unlimited = Plan{Code: "pro", Name: "Pro", MaxUsers: -1, MaxProducts: -1, MaxBranches: -1, FPriceTiers: true, FVariants: true,
	FOptions: true, FMaterials: true, FQueue: true, FApi: true, FGroupReport: true, MaxSalesPerDay: -1, ReportDays: -1, Active: true}

func (s *Store) ListPlans(activeOnly bool) ([]Plan, error) {
	all, err := s.allPlans()
	if err != nil {
		return nil, err
	}
	var out []Plan
	for _, p := range all {
		if p.Active || !activeOnly {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *Store) PlanByCode(code string) (*Plan, error) {
	if code == "" {
		return nil, nil
	}
	all, err := s.allPlans()
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		if p.Code == code {
			return &p, nil
		}
	}
	return nil, nil
}

// TopPlan: paket berbayar tertinggi (sort terbesar, lalu harga termahal). Cadangan: Unlimited.
func (s *Store) TopPlan() Plan {
	all, _ := s.allPlans()
	for i := len(all) - 1; i >= 0; i-- {
		if !all[i].IsFree {
			return all[i]
		}
	}
	return Unlimited
}

// FreePlan: paket Gratis (tujuan otomatis setelah trial/langganan berakhir). Cadangan: paket termurah.
func (s *Store) FreePlan() Plan {
	all, _ := s.allPlans()
	for _, p := range all {
		if p.IsFree {
			return p
		}
	}
	if len(all) > 0 {
		return all[0]
	}
	return Unlimited
}

// EntitlementOf: paket yang berlaku untuk perusahaan saat ini (trial = paket tertinggi).
func (s *Store) EntitlementOf(c *Tenant, now time.Time) Plan {
	if c.Slug == PlatformSlug {
		return s.TopPlan()
	}
	switch AccessOf(c, now).State {
	case "trial":
		return s.TopPlan()
	case "free":
		return s.FreePlan()
	}
	if p, err := s.PlanByCode(c.PlanCode); err == nil && p != nil {
		return *p
	}
	return s.TopPlan()
}

func (s *Store) EntitlementForTenant(tenantID string, now time.Time) Plan {
	c, err := s.CompanyOf(tenantID)
	if err != nil || c == nil {
		return Unlimited
	}
	return s.EntitlementOf(c, now)
}

// Within: batas -1 = tanpa batas.
func Within(limit, n int) bool { return limit < 0 || n <= limit }

// AmountFor: harga per usaha × bulan × jumlah usaha, dipotong diskon tahunan bila 12 bulan.
func AmountFor(p Plan, months, branches int) int64 {
	total := p.PriceMonthly * int64(months) * int64(branches)
	if months == 12 && p.YearlyDiscount > 0 {
		return int64(math.Round(float64(total) * float64(100-p.YearlyDiscount) / 100))
	}
	return total
}

// ---------- Cabang ----------

func (s *Store) ActiveBranches(companyID string) ([]Tenant, error) {
	rows, err := s.DB.Query(`SELECT `+tenantCols+` FROM tenants WHERE parent_tenant_id = ? AND status = 'active' ORDER BY created_at ASC, id ASC`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tenant
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (s *Store) UsedQuota(companyID string) int {
	b, _ := s.ActiveBranches(companyID)
	return 1 + len(b)
}

// EffectiveQuota: hanya pelanggan yang bisa menambah cabang, dibatasi maks. cabang paketnya.
func (s *Store) EffectiveQuota(c *Tenant, now time.Time) int {
	if AccessOf(c, now).State != "paid" {
		return 1
	}
	max := s.EntitlementOf(c, now).MaxBranches
	quota := c.BranchQuota
	if quota < 1 {
		quota = 1
	}
	if max < 0 {
		return quota
	}
	if max < 1 {
		max = 1
	}
	if quota < max {
		return quota
	}
	return max
}

type BranchStatus struct {
	IsBranch    bool   `json:"isBranch"`
	Allowed     bool   `json:"allowed"`
	Reason      string `json:"reason,omitempty"`
	CompanyName string `json:"companyName"`
}

// BranchStatusOf: apakah toko ini boleh bertransaksi menurut langganan perusahaannya.
func (s *Store) BranchStatusOf(tenantID string, now time.Time) BranchStatus {
	t, _ := s.Tenant(tenantID)
	if t == nil {
		return BranchStatus{Allowed: true}
	}
	if t.ParentTenantID == nil {
		return BranchStatus{Allowed: true, CompanyName: t.Name}
	}
	c, _ := s.CompanyOf(tenantID)
	a := AccessOf(c, now)
	if a.State != "paid" {
		reason := "Paket Gratis hanya untuk 1 usaha. Data cabang ini tetap aman; berlangganan lagi lewat menu Langganan di " + c.Name + " untuk membukanya."
		if a.State == "trial" {
			reason = "Cabang tambahan butuh langganan. Selama trial hanya 1 usaha. Berlangganan lewat menu Langganan di " + c.Name + "."
		}
		return BranchStatus{IsBranch: true, CompanyName: c.Name, Reason: reason}
	}
	quota := s.EffectiveQuota(c, now)
	branches, _ := s.ActiveBranches(c.ID)
	rank := 0
	for i, b := range branches {
		if b.ID == t.ID {
			rank = i + 1
		}
	}
	if rank == 0 || rank+1 > quota {
		return BranchStatus{IsBranch: true, CompanyName: c.Name, Reason: "Kuota cabang " + c.Name + " penuh (" + itoa(quota) + " cabang). Tambah kuota lewat menu Langganan di " + c.Name + "."}
	}
	return BranchStatus{IsBranch: true, Allowed: true, CompanyName: c.Name}
}

// TouchLogin: catat login ke toko (web atau aplikasi).
func (s *Store) TouchLogin(tenantID string, now time.Time) {
	c, _ := s.CompanyOf(tenantID)
	id := tenantID
	if c != nil {
		id = c.ID
	}
	_, _ = s.DB.Exec(`UPDATE tenants SET last_login_at = ? WHERE id = ?`, now.Unix(), id)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// DefaultServiceLabel: nama baris biaya layanan di struk bila toko tidak mengisi sendiri.
const DefaultServiceLabel = "Biaya layanan"

// ServiceName: nama biaya layanan toko ini (mis. "Service 5%" atau "Gratuity").
func (t *Tenant) ServiceName() string {
	if t != nil && t.ServiceLabel != nil && strings.TrimSpace(*t.ServiceLabel) != "" {
		return strings.TrimSpace(*t.ServiceLabel)
	}
	return DefaultServiceLabel
}

// ServiceAndTax: biaya layanan dihitung dari harga setelah diskon, lalu pajak dari (harga + biaya layanan),
// seperti umumnya restoran (PB1 dikenakan atas makanan dan service). Sama dengan aplikasi HP dan web kasir.
func ServiceAndTax(taxable, serviceRate, taxRate float64) (service, tax float64) {
	if serviceRate > 0 {
		service = JSRound(taxable * serviceRate / 100)
	}
	tax = JSRound((taxable + service) * taxRate / 100)
	return service, tax
}

// LocationComplete: alamat jalan, nomor HP, dan wilayah (provinsi, kab/kota, kecamatan) sudah terisi.
func (t *Tenant) LocationComplete() bool {
	nz := func(p *string) bool { return p != nil && strings.TrimSpace(*p) != "" }
	return t != nil && nz(t.Address) && nz(t.Phone) && nz(t.ProvinceCode) && nz(t.RegencyCode) && nz(t.DistrictCode)
}

// RegionText: "Kec. …, Kota …, Provinsi" atau "" bila belum diisi.
func (t *Tenant) RegionText() string {
	if t == nil || t.DistrictCode == nil || t.RegencyCode == nil || t.ProvinceCode == nil {
		return ""
	}
	return RegionText(*t.DistrictCode, *t.RegencyCode, *t.ProvinceCode)
}

// TrialDays: lama trial untuk usaha yang baru mendaftar (pengaturan Super Admin, bawaan 14 hari).
// Usaha yang sudah terdaftar tetap memakai tanggal akhir trial yang tercatat saat mendaftar.
func (s *Store) TrialDays() int {
	if n, err := strconv.Atoi(strings.TrimSpace(s.Setting("trial_days"))); err == nil && n >= MinTrialDays && n <= MaxTrialDays {
		return n
	}
	return TrialDays
}

func (s *Store) SetTrialDays(raw string) error {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < MinTrialDays || n > MaxTrialDays {
		return BusinessError("Lama trial harus " + itoa(MinTrialDays) + "–" + itoa(MaxTrialDays) + " hari")
	}
	return s.SetSetting("trial_days", itoa(n))
}

// Info pembelian paket di aplikasi versi Play Store (pengaturan Super Admin, bawaan mati).
// Bila nyala, layar Langganan aplikasi Play menampilkan daftar paket dan harga serta tulisan "Pembelian paket
// melalui: <situs>" (tanpa tombol atau tautan), dan notifikasi langganan ikut menyebut situs itu.
// Bisa dimatikan kapan saja dari server tanpa memperbarui aplikasi (misalnya bila diminta Google).
func (s *Store) PlayPurchaseInfo() bool { return s.Setting("play_purchase_info") == "1" }

func (s *Store) SetPlayPurchaseInfo(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return s.SetSetting("play_purchase_info", v)
}

// PurchaseSite: nama situs untuk ditulis di aplikasi, mis. "arvepos.com" (dari APP_URL, tanpa https:// dan www.).
func PurchaseSite() string {
	u := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_URL")), "/")
	for _, p := range []string{"https://", "http://", "www."} {
		u = strings.TrimPrefix(u, p)
	}
	return u
}

// TrialPlaceholder: teks halaman utama dan panduan bawaan memakai "{trialDays}" supaya ikut pengaturan lama trial.
const TrialPlaceholder = "{trialDays}"

func (s *Store) FillTrial(text string) string {
	return strings.ReplaceAll(text, TrialPlaceholder, itoa(s.TrialDays()))
}

// LandingPublic: isi halaman utama untuk pengunjung ({trialDays} sudah diganti angka). Editor admin memakai Landing().
func (s *Store) LandingPublic() map[string]any {
	land := s.Landing()
	b, err := json.Marshal(land)
	if err != nil || !strings.Contains(string(b), TrialPlaceholder) {
		return land
	}
	var out map[string]any
	if json.Unmarshal([]byte(strings.ReplaceAll(string(b), TrialPlaceholder, itoa(s.TrialDays()))), &out) != nil {
		return land
	}
	out["order"] = NormalizeOrder(out["order"])
	return out
}

// GuidePublic: panduan untuk pembaca ({trialDays} sudah diganti angka). Editor admin memakai Guide().
func (s *Store) GuidePublic() content.Guide {
	g := s.Guide()
	arts := make([]content.GuideArticle, len(g.Articles))
	for i, a := range g.Articles {
		a.Title, a.Summary, a.Body = s.FillTrial(a.Title), s.FillTrial(a.Summary), s.FillTrial(a.Body)
		arts[i] = a
	}
	g.Articles = arts
	return g
}

// SetBranchActive: Owner menonaktifkan atau mengaktifkan kembali cabang (bukan usaha induk). Data cabang tetap tersimpan
// dan cabang yang nonaktif tidak dihitung dalam kuota dipakai.
func (s *Store) SetBranchActive(actor *CurrentUser, branchID string, active bool) error {
	if actor.Role != "OWNER" {
		return BusinessError("Hanya Owner yang bisa mengatur cabang.")
	}
	company, _ := s.CompanyOf(actor.TenantID)
	if company == nil {
		return BusinessError("Usaha tidak ditemukan.")
	}
	if branchID == company.ID {
		return BusinessError("Usaha induk tidak bisa dinonaktifkan. Yang bisa dinonaktifkan hanya cabangnya.")
	}
	if !active && branchID == actor.TenantID {
		return BusinessError("Pindah ke usaha lain dulu sebelum menonaktifkan usaha ini.")
	}
	if active && s.UsedQuota(company.ID) >= s.EffectiveQuota(company, Now()) {
		return BusinessError("Kuota cabang penuh. Naikkan kuota di Langganan dulu.")
	}
	status := "suspended"
	if active {
		status = "active"
	}
	res, err := s.DB.Exec(`UPDATE tenants SET status = ? WHERE id = ? AND parent_tenant_id = ?`, status, branchID, company.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return BusinessError("Cabang tidak ditemukan.")
	}
	return nil
}
