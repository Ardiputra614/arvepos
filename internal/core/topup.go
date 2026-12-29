package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Padanan lib/topup-settings.ts, lib/topup-catalog.ts, lib/services/topup.ts.
//
// Alur uang: Owner mengisi saldo deposit lewat iPaymu; pembeli membayar TUNAI ke kasir; saldo toko induk
// dipotong sebesar harga modal toko; gagal = saldo kembali otomatis dan penjualan dibatalkan;
// penarikan saldo diajukan Owner dan ditransfer manual oleh Super Admin.

const DepositPrefix = "DEP-"

// ---------- Pengaturan ----------

type ServiceInput struct {
	Format            string  `json:"format"`
	Field1            string  `json:"field1"`
	Field1Placeholder string  `json:"field1_placeholder"`
	Field2            *string `json:"field2"`
	Field2Placeholder *string `json:"field2_placeholder"`
}

type SkuOverride struct {
	Enabled *bool  `json:"enabled,omitempty"`
	Cost    *int64 `json:"cost,omitempty"`
}

type PlatformTopup struct {
	Enabled              bool                    `json:"enabled"`
	MarginFlat           int64                   `json:"marginFlat"`
	MarginByService      map[string]int64        `json:"marginByService"`
	DisabledServices     []string                `json:"disabledServices"`
	SkuOverrides         map[string]SkuOverride  `json:"skuOverrides"`
	MinDeposit           int64                   `json:"minDeposit"`
	MaxDeposit           int64                   `json:"maxDeposit"`
	MaxBalance           int64                   `json:"maxBalance"`
	WithdrawMin          int64                   `json:"withdrawMin"`
	WithdrawFee          int64                   `json:"withdrawFee"`
	WithdrawFeePercent   float64                 `json:"withdrawFeePercent"`
	WithdrawCooldownDays int                     `json:"withdrawCooldownDays"`
	DefaultMarkup        int64                   `json:"defaultMarkup"`
	VipMinBalance        int64                   `json:"vipMinBalance"`
	VipBlockAllBelowMin  bool                    `json:"vipBlockAllBelowMin"`
	ServiceInputs        map[string]ServiceInput `json:"serviceInputs"`
}

func DefaultPlatformTopup() PlatformTopup {
	return PlatformTopup{MarginFlat: 500, MarginByService: map[string]int64{}, DisabledServices: []string{}, SkuOverrides: map[string]SkuOverride{},
		MinDeposit: 50_000, MaxDeposit: 5_000_000, MaxBalance: 10_000_000, WithdrawMin: 50_000, WithdrawCooldownDays: 3, DefaultMarkup: 2_000,
		VipMinBalance: 300_000, VipBlockAllBelowMin: true, ServiceInputs: map[string]ServiceInput{}}
}

func moneyOK(v int64) bool { return v >= 0 && v <= 100_000_000 }

// Valid: batas yang sama dengan platformTopupSchema.
func (p PlatformTopup) Valid() bool {
	for _, v := range []int64{p.MarginFlat, p.MinDeposit, p.MaxDeposit, p.MaxBalance, p.WithdrawMin, p.WithdrawFee, p.DefaultMarkup, p.VipMinBalance} {
		if !moneyOK(v) {
			return false
		}
	}
	for _, v := range p.MarginByService {
		if !moneyOK(v) {
			return false
		}
	}
	for _, o := range p.SkuOverrides {
		if o.Cost != nil && !moneyOK(*o.Cost) {
			return false
		}
	}
	for _, in := range p.ServiceInputs {
		if (in.Format != "one" && in.Format != "two") || JSLen(in.Field1) > 40 || JSLen(in.Field1Placeholder) > 60 {
			return false
		}
	}
	return p.WithdrawFeePercent >= 0 && p.WithdrawFeePercent <= 50 && p.WithdrawCooldownDays >= 0 && p.WithdrawCooldownDays <= 90
}

func (s *Store) PlatformTopup() PlatformTopup {
	p := DefaultPlatformTopup()
	raw := s.Setting("topup")
	if raw == "" {
		return p
	}
	if json.Unmarshal([]byte(raw), &p) != nil || !p.Valid() {
		return DefaultPlatformTopup()
	}
	if p.MarginByService == nil {
		p.MarginByService = map[string]int64{}
	}
	if p.DisabledServices == nil {
		p.DisabledServices = []string{}
	}
	if p.SkuOverrides == nil {
		p.SkuOverrides = map[string]SkuOverride{}
	}
	if p.ServiceInputs == nil {
		p.ServiceInputs = map[string]ServiceInput{}
	}
	return p
}

func (s *Store) SetPlatformTopup(p PlatformTopup) error {
	if !p.Valid() {
		return BusinessError("Pengaturan topup tidak valid.")
	}
	err := s.SetSetting("topup", JSONStringify(p))
	invalidateCatalog()
	return err
}

func (s *Store) TopupOn() bool { return s.PlatformTopup().Enabled && Vip() != nil }

type TenantTopup struct {
	Markup          *int64           `json:"markup,omitempty"`
	MarkupByService map[string]int64 `json:"markupByService"`
}

func ParseTenantTopup(raw *string) TenantTopup {
	t := TenantTopup{MarkupByService: map[string]int64{}}
	if raw == nil || *raw == "" {
		return t
	}
	var p TenantTopup
	if json.Unmarshal([]byte(*raw), &p) != nil || (p.Markup != nil && (*p.Markup < 0 || *p.Markup > 1_000_000)) {
		return t
	}
	for _, v := range p.MarkupByService {
		if v < 0 || v > 1_000_000 {
			return t
		}
	}
	if p.MarkupByService == nil {
		p.MarkupByService = map[string]int64{}
	}
	return p
}

func WithdrawalFee(amount int64, p PlatformTopup) int64 {
	return p.WithdrawFee + int64(JSRound(float64(amount)*p.WithdrawFeePercent/100))
}

// ---------- Katalog dari tabel topup_products ----------

type InputFormat struct {
	Format            string  `json:"format"`
	Field1            string  `json:"field1"`
	Field1Placeholder string  `json:"field1_placeholder"`
	Field2            *string `json:"field2"`
	Field2Placeholder *string `json:"field2_placeholder"`
	Example           *string `json:"example"`
}

type CatalogProduct struct {
	SKU, Name, Category, Brand, Type string
	Price                            int64
	Available                        bool
	Reason, CutOff                   *string
}

type CatalogService struct {
	Slug, Name, Category, Kind string
	Active                     bool
	Input                      InputFormat
	Products                   []CatalogProduct
}

const ProviderDownMinutes = 15

var productDownRe = regexp.MustCompile(`(?i)gangguan|tidak tersedia|tidak aktif|nonaktif|non aktif|maintenance|maintenis|perbaikan|kosong|stok habis|stock habis|out of stock|close|tutup|cut ?off|empty`)

func IsProductDownMessage(m string) bool { return productDownRe.MatchString(m) }

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func topupSlug(v string) string {
	t := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(v), "-"), "-")
	if len(t) > 80 {
		t = t[:80]
	}
	return t
}

var (
	wordStart = regexp.MustCompile(`\b([a-z])`)
	acronyms  = regexp.MustCompile(`\b(Pln|Xl|Ovo|Bri|Bni|Bca|Ml|Pubg|Ff|Im3|Axis|Tri)\b`)
)

func titleCase(s string) string {
	t := wordStart.ReplaceAllStringFunc(strings.ToLower(s), strings.ToUpper)
	return acronyms.ReplaceAllStringFunc(t, strings.ToUpper)
}

func isAvailable(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case nil:
		return true
	}
	s := strings.ToLower(strings.TrimSpace(anyString(v)))
	if s == "" {
		return true
	}
	switch s {
	case "1", "available", "active", "true", "yes", "tersedia":
		return true
	}
	return false
}

func priceOf(p VipProduct) int64 {
	raw := p["price"]
	if m, ok := raw.(map[string]any); ok {
		raw = m["basic"]
	}
	if raw == nil {
		return 0
	}
	n := JSRound(anyNumber(raw))
	if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return 0
	}
	return int64(n)
}

var cutRe = regexp.MustCompile(`^(\d{1,2}):(\d{2})\s*-\s*(\d{1,2}):(\d{2})$`)

func ParseCutOff(v any) *string {
	if v == nil {
		return nil
	}
	m := cutRe.FindStringSubmatch(strings.TrimSpace(anyString(v)))
	if m == nil {
		return nil
	}
	p := func(s string) string {
		if len(s) < 2 {
			return "0" + s
		}
		return s
	}
	a, b := p(m[1])+":"+m[2], p(m[3])+":"+m[4]
	if a == b {
		return nil
	}
	r := a + "-" + b
	return &r
}

func InCutOff(cut *string, now time.Time) bool {
	if cut == nil || *cut == "" {
		return false
	}
	a, b, _ := strings.Cut(*cut, "-")
	w := now.In(WIB)
	cur := w.Hour()*60 + w.Minute()
	toMin := func(t string) int {
		if len(t) < 5 {
			return 0
		}
		return atoiSafe(t[0:2])*60 + atoiSafe(t[3:5])
	}
	s, e := toMin(a), toMin(b)
	if s < e {
		return cur >= s && cur < e
	}
	return cur >= s || cur < e
}

func atoiSafe(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func serviceOf(kind string, p VipProduct) (slug, name, category, brand string) {
	if kind == "game" {
		game := strings.TrimSpace(anyStr(p["game"]))
		if game == "" {
			f := strings.Fields(strings.TrimSpace(anyStr(p["name"])))
			if len(f) > 2 {
				f = f[:2]
			}
			game = strings.Join(f, " ")
		}
		if game == "" {
			game = "Game"
		}
		return "game-" + topupSlug(game), game, "Voucher Game", game
	}
	cat := strings.TrimSpace(anyStr(p["category"]))
	if cat == "" {
		cat = "Lainnya"
	}
	category = titleCase(cat)
	br := strings.TrimSpace(anyStr(p["brand"]))
	if br == "" {
		br = category
	}
	brand = titleCase(br)
	name = category + " " + brand
	if strings.EqualFold(category, brand) {
		name = category
	}
	return topupSlug(name), name, category, brand
}

var (
	mlRe     = regexp.MustCompile(`(?i)mobile ?legends?`)
	plnRe    = regexp.MustCompile(`(?i)pln|listrik|token`)
	walletRe = regexp.MustCompile(`(?i)e-?money|saldo|wallet|dana|ovo|gopay|shopee|linkaja`)
)

func strp(s string) *string { return &s }

func defaultInput(kind, name, category string) InputFormat {
	one := func(f1, ph string) InputFormat { return InputFormat{Format: "one", Field1: f1, Field1Placeholder: ph} }
	if kind == "game" {
		if mlRe.MatchString(name) {
			return InputFormat{"two", "User ID", "12345678", strp("Zone ID"), strp("1234"), strp("User ID 12345678, Zone 1234")}
		}
		return one("User ID", "ID akun game")
	}
	both := category + " " + name
	if plnRe.MatchString(both) {
		return one("Nomor meter / ID pelanggan", "12345678901")
	}
	if walletRe.MatchString(both) {
		return one("Nomor HP / akun", "08xxxxxxxxxx")
	}
	return one("Nomor HP", "08xxxxxxxxxx")
}

type SyncResult struct {
	Prepaid *int     `json:"prepaid"`
	Game    *int     `json:"game"`
	Removed int64    `json:"removed"`
	Errors  []string `json:"errors"`
}

var syncMu sync.Mutex

var tagRe = regexp.MustCompile(`<[^>]*>`)
var joki = regexp.MustCompile(`(?i)\bjoki\b`)

// SyncTopupProducts: salin katalog VIP-Reseller ke topup_products (tiap 10 menit dan tombol "Sinkron sekarang").
func (s *Store) SyncTopupProducts() (SyncResult, error) {
	syncMu.Lock()
	defer syncMu.Unlock()
	out := SyncResult{Errors: []string{}}
	if Vip() == nil {
		return out, &VipError{"Topup belum dihubungkan ke VIP-Reseller (VIP_RESELLER_* di .env).", "not_configured"}
	}
	now := time.Now().Unix()
	for _, kind := range []string{"prepaid", "game"} {
		label := "Prabayar"
		if kind == "game" {
			label = "Game"
		}
		items, err := VipServices(kind)
		if err != nil {
			out.Errors = append(out.Errors, label+": "+err.Error())
			continue
		}
		bySku := map[string]VipProduct{}
		var order []string
		for _, p := range items {
			sku := strings.TrimSpace(anyStr(p["code"]))
			if sku == "" || len(sku) > 100 || priceOf(p) <= 0 {
				continue
			}
			if kind == "game" && joki.MatchString(anyStr(p["name"])) {
				continue
			}
			cur, has := bySku[sku]
			if !has {
				order = append(order, sku)
			}
			if !has || (isAvailable(p["status"]) && !isAvailable(cur["status"])) || (isAvailable(p["status"]) == isAvailable(cur["status"]) && priceOf(p) < priceOf(cur)) {
				bySku[sku] = p
			}
		}
		if len(bySku) == 0 {
			out.Errors = append(out.Errors, label+": katalog kosong")
			continue
		}
		// Baris disiapkan dulu dan dikirim per 200 produk: transaksi ini memegang kunci global, jadi satu INSERT per
		// produk ke database yang jauh membuat semua kasir ikut menunggu tiap kali katalog disinkron.
		var vals []any
		for _, sku := range order {
			p := bySku[sku]
			slug, sname, cat, brand := serviceOf(kind, p)
			name := strings.TrimSpace(anyStr(p["name"]))
			if name == "" {
				name = sku
			}
			if r := []rune(name); len(r) > 200 {
				name = strings.TrimSpace(string(r[:200]))
			}
			note := strings.TrimSpace(spaceRe.ReplaceAllString(tagRe.ReplaceAllString(anyStr(p["note"]), " "), " "))
			if r := []rune(note); len(r) > 500 {
				note = string(r[:500])
			}
			vals = append(vals, sku, kind, name, brand, cat, slug, sname, priceOf(p), isAvailable(p["status"]), nilIfEmpty(note), ParseCutOff(p["maintenace"]), now)
		}
		const cols, batch = 12, 200
		err = s.tx(func(tx *sql.Tx) error {
			for i := 0; i < len(vals); i += cols * batch {
				part := vals[i:min(i+cols*batch, len(vals))]
				if _, e := tx.Exec(`INSERT INTO topup_products (sku, kind, name, brand, category, service_slug, service_name, base_price, available, note, cut_off, synced_at, removed)
					VALUES `+strings.TrimSuffix(strings.Repeat("(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0), ", len(part)/cols), ", ")+` ON CONFLICT (sku) DO UPDATE SET kind = excluded.kind, name = excluded.name, brand = excluded.brand,
					category = excluded.category, service_slug = excluded.service_slug, service_name = excluded.service_name, base_price = excluded.base_price,
					available = excluded.available, note = excluded.note, cut_off = excluded.cut_off, removed = 0, synced_at = excluded.synced_at`, part...); e != nil {
					return e
				}
			}
			args := []any{kind}
			for _, k := range order {
				args = append(args, k)
			}
			r, e := tx.Exec(`UPDATE topup_products SET removed = 1 WHERE kind = ? AND removed = 0 AND sku NOT IN (`+placeholders(len(order))+`)`, args...)
			if e != nil {
				return e
			}
			n, _ := r.RowsAffected()
			out.Removed += n
			return nil
		})
		if err != nil {
			out.Errors = append(out.Errors, label+": "+err.Error())
			continue
		}
		n := len(bySku)
		if kind == "game" {
			out.Game = &n
		} else {
			out.Prepaid = &n
		}
	}
	invalidateCatalog()
	if out.Prepaid == nil && out.Game == nil {
		msg := strings.Join(out.Errors, "; ")
		if msg == "" {
			msg = "Sinkron gagal"
		}
		return out, &VipError{msg, "unknown"}
	}
	return out, nil
}

func (s *Store) LastCatalogSync() *time.Time {
	var at sql.NullInt64
	s.DB.QueryRow(`SELECT max(synced_at) FROM topup_products`).Scan(&at)
	return toTime(at)
}

func (s *Store) MarkProductDown(sku, reason string, now time.Time) {
	if r := []rune(reason); len(r) > 200 {
		reason = string(r[:200])
	}
	if reason == "" {
		reason = "Gangguan di provider"
	}
	_, _ = s.DB.Exec(`UPDATE topup_products SET down_until = ?, down_reason = ? WHERE sku = ?`, now.Add(ProviderDownMinutes*time.Minute).Unix(), reason, sku)
	invalidateCatalog()
}

func (s *Store) ClearProductDown(skus []string) {
	if len(skus) == 0 {
		return
	}
	_, _ = s.DB.Exec(`UPDATE topup_products SET down_until = NULL, down_reason = NULL WHERE sku IN (`+placeholders(len(skus))+`)`, toAny(skus)...)
	invalidateCatalog()
}

// ---------- Saldo VIP-Reseller ----------

type VipBalanceState struct {
	Balance    *int64  `json:"balance"`
	CheckedAt  *string `json:"checkedAt"`
	Error      *string `json:"error"`
	Low        bool    `json:"low"`
	NotifiedAt *string `json:"notifiedAt"`
}

const balanceFresh = 2 * time.Hour

func (s *Store) VipBalanceState() VipBalanceState {
	var st VipBalanceState
	if raw := s.Setting("topup_vip_balance"); raw != "" {
		if json.Unmarshal([]byte(raw), &st) != nil {
			return VipBalanceState{}
		}
	}
	return st
}

func (s *Store) saveVipBalance(st VipBalanceState) {
	_ = s.SetSetting("topup_vip_balance", JSONStringify(st))
	invalidateCatalog()
}

type balanceGuard struct {
	Balance  int64 `json:"balance"`
	BlockAll bool  `json:"blockAll"`
}

func (s *Store) balanceGuard(p PlatformTopup, now time.Time) *balanceGuard {
	st := s.VipBalanceState()
	if st.Balance == nil || st.CheckedAt == nil {
		return nil
	}
	at, err := time.Parse(time.RFC3339Nano, *st.CheckedAt)
	if err != nil || now.Sub(at) > balanceFresh {
		return nil
	}
	return &balanceGuard{*st.Balance, p.VipBlockAllBelowMin && *st.Balance < p.VipMinBalance}
}

var (
	catalogMu    sync.Mutex
	catalogCache *struct {
		at   time.Time
		key  string
		data []CatalogService
	}
)

func invalidateCatalog() {
	catalogMu.Lock()
	catalogCache = nil
	catalogMu.Unlock()
}

// FetchCatalog: katalog per layanan dengan ketersediaan (stok provider, cut-off, gangguan, saldo VIP). Cache 10 detik.
func (s *Store) FetchCatalog(inputs map[string]ServiceInput, guard *balanceGuard) ([]CatalogService, error) {
	if Vip() == nil {
		return nil, &VipError{"Topup belum dihubungkan ke VIP-Reseller (VIP_RESELLER_* di .env).", "not_configured"}
	}
	now := time.Now()
	key := JSONStringify([]any{inputs, guard})
	catalogMu.Lock()
	if catalogCache != nil && catalogCache.key == key && now.Sub(catalogCache.at) < 10*time.Second {
		d := catalogCache.data
		catalogMu.Unlock()
		return d, nil
	}
	catalogMu.Unlock()
	rows, err := s.DB.Query(`SELECT sku, kind, name, brand, category, service_slug, service_name, base_price, available, cut_off, down_until, down_reason
		FROM topup_products WHERE removed = 0 ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bySvc := map[string]*CatalogService{}
	var order []string
	for rows.Next() {
		var sku, kind, name, brand, cat, slug, sname string
		var price int64
		var avail bool
		var cut, downReason *string
		var downUntil sql.NullInt64
		if rows.Scan(&sku, &kind, &name, &brand, &cat, &slug, &sname, &price, &avail, &cut, &downUntil, &downReason) != nil {
			continue
		}
		svc := bySvc[slug]
		if svc == nil {
			k := "prepaid"
			if kind == "game" {
				k = "game"
			}
			in := defaultInput(k, sname, cat)
			if o, ok := inputs[slug]; ok {
				in.Format, in.Field1, in.Field1Placeholder = o.Format, o.Field1, o.Field1Placeholder
				in.Field2, in.Field2Placeholder = o.Field2, o.Field2Placeholder
				if o.Format == "one" {
					in.Field2, in.Field2Placeholder = nil, nil
				}
			}
			if in.Format == "two" && (in.Field2 == nil || *in.Field2 == "") {
				in.Field2 = strp("Zone / Server")
			}
			svc = &CatalogService{Slug: slug, Name: sname, Category: cat, Active: true, Kind: k, Input: in}
			bySvc[slug] = svc
			order = append(order, slug)
		}
		var reason *string
		switch {
		case !avail:
			reason = strp("Stok habis di provider")
		case downUntil.Valid && downUntil.Int64 > now.Unix():
			r := "Gangguan di provider"
			if downReason != nil && *downReason != "" {
				r = *downReason
			}
			reason = &r
		case InCutOff(cut, now):
			reason = strp("Cut-off " + *cut + " WIB")
		case guard != nil && (guard.BlockAll || price > guard.Balance):
			reason = strp("Sementara tidak tersedia")
		}
		svc.Products = append(svc.Products, CatalogProduct{sku, name, cat, brand, svc.Kind, price, reason == nil, reason, cut})
	}
	out := make([]CatalogService, 0, len(order))
	for _, k := range order {
		svc := *bySvc[k]
		sort.SliceStable(svc.Products, func(i, j int) bool { return svc.Products[i].Price < svc.Products[j].Price })
		out = append(out, svc)
	}
	catalogMu.Lock()
	catalogCache = &struct {
		at   time.Time
		key  string
		data []CatalogService
	}{now, key, out}
	catalogMu.Unlock()
	return out, nil
}

// ---------- Harga per usaha ----------

type TopupItem struct {
	SKU         string  `json:"sku"`
	Name        string  `json:"name"`
	ServiceSlug string  `json:"serviceSlug"`
	ServiceName string  `json:"serviceName"`
	BaseCost    int64   `json:"baseCost"`
	Cost        int64   `json:"cost"`
	Price       int64   `json:"price"`
	Profit      int64   `json:"profit"`
	Available   bool    `json:"available"`
	Reason      *string `json:"reason"`
	CutOff      *string `json:"cutOff"`
}

type TopupService struct {
	Slug     string      `json:"slug"`
	Name     string      `json:"name"`
	Category string      `json:"category"`
	Logo     *string     `json:"logo"`
	Kind     string      `json:"kind"`
	Input    InputFormat `json:"input"`
	Items    []TopupItem `json:"items"`
}

func PlatformCost(sku string, price int64, slug string, p PlatformTopup) int64 {
	if o, ok := p.SkuOverrides[sku]; ok && o.Cost != nil && *o.Cost != 0 {
		return max(*o.Cost, price)
	}
	if m, ok := p.MarginByService[slug]; ok {
		return price + m
	}
	return price + p.MarginFlat
}

func isSold(sku string, svc CatalogService, p PlatformTopup) bool {
	if !svc.Active || contains(p.DisabledServices, svc.Slug) {
		return false
	}
	o, ok := p.SkuOverrides[sku]
	return !(ok && o.Enabled != nil && !*o.Enabled)
}

func TenantMarkup(slug string, t TenantTopup, p PlatformTopup) int64 {
	if v, ok := t.MarkupByService[slug]; ok {
		return v
	}
	if t.Markup != nil {
		return *t.Markup
	}
	return p.DefaultMarkup
}

var collator = collate.New(language.Und)

func PriceCatalog(catalog []CatalogService, p PlatformTopup, t TenantTopup) []TopupService {
	out := []TopupService{}
	for _, svc := range catalog {
		markup := TenantMarkup(svc.Slug, t, p)
		items := []TopupItem{}
		for _, pr := range svc.Products {
			if !isSold(pr.SKU, svc, p) || pr.Price <= 0 {
				continue
			}
			cost := PlatformCost(pr.SKU, pr.Price, svc.Slug, p)
			items = append(items, TopupItem{pr.SKU, pr.Name, svc.Slug, svc.Name, pr.Price, cost, cost + markup, markup, pr.Available, pr.Reason, pr.CutOff})
		}
		if len(items) == 0 {
			continue
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].Price < items[j].Price })
		cat := strings.TrimSpace(svc.Category)
		if cat == "" {
			cat = "Lainnya"
		}
		out = append(out, TopupService{svc.Slug, svc.Name, cat, nil, svc.Kind, svc.Input, items})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if c := collator.CompareString(out[i].Category, out[j].Category); c != 0 {
			return c < 0
		}
		return collator.CompareString(out[i].Name, out[j].Name) < 0
	})
	return out
}

// CatalogView: kasir tidak melihat harga modal dan untung.
func CatalogView(services []TopupService, showCost bool) []TopupService {
	if showCost {
		return services
	}
	out := make([]TopupService, len(services))
	for i, s := range services {
		items := make([]TopupItem, len(s.Items))
		for j, it := range s.Items {
			it.BaseCost, it.Cost, it.Profit = 0, 0, 0
			items[j] = it
		}
		s.Items = items
		out[i] = s
	}
	return out
}

func (s *Store) companyFor(tenantID string) (*Tenant, error) {
	c, _ := s.CompanyOf(tenantID)
	if c == nil {
		return nil, BusinessError("Usaha tidak ditemukan.")
	}
	return c, nil
}

func (s *Store) CatalogFor(u *CurrentUser) ([]TopupService, error) {
	company, err := s.companyFor(u.TenantID)
	if err != nil {
		return nil, err
	}
	p := s.PlatformTopup()
	cat, err := s.FetchCatalog(p.ServiceInputs, s.balanceGuard(p, time.Now()))
	if err != nil {
		return nil, err
	}
	return PriceCatalog(cat, p, ParseTenantTopup(company.TopupSettings)), nil
}

func (s *Store) DepositBalanceOf(tenantID string) int64 {
	c, _ := s.CompanyOf(tenantID)
	if c == nil {
		return 0
	}
	return c.DepositBalance
}

// ---------- Buku saldo ----------

type ledgerEntry struct {
	Kind        string
	RefID, Note *string
	UserID      *string
}

// moveDeposit: ubah saldo toko induk dan catat di buku saldo. Negatif = keluar; ditolak bila saldo kurang.
func moveDeposit(tx *sql.Tx, companyID string, amount int64, e ledgerEntry) (int64, error) {
	if amount == 0 {
		return 0, BusinessError("Nominal tidak valid.")
	}
	q := `UPDATE tenants SET deposit_balance = deposit_balance + ? WHERE id = ?`
	args := []any{amount, companyID}
	if amount < 0 {
		q += ` AND deposit_balance >= ?`
		args = append(args, -amount)
	}
	var bal int64
	if err := tx.QueryRow(q+` RETURNING deposit_balance`, args...).Scan(&bal); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, BusinessError("Saldo topup tidak cukup. Isi saldo dulu di menu Topup › Saldo.")
		}
		return 0, err
	}
	_, err := tx.Exec(`INSERT INTO deposit_ledger (id, tenant_id, kind, amount, balance_after, ref_id, note, user_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		NewUUID(), companyID, e.Kind, amount, bal, e.RefID, e.Note, e.UserID, Now().Unix())
	return bal, err
}

// ---------- Notifikasi ----------

func (s *Store) NotifyTenant(tenantID, title, message string) {
	_, _ = s.DB.Exec(`INSERT INTO notifications (id, tenant_id, title, message, created_at) VALUES (?, ?, ?, ?, ?)`, NewUUID(), tenantID, title, message, Now().Unix())
	// Semua pemberitahuan usaha lewat fungsi ini menyangkut saldo/topup. Hasil transaksi topup juga perlu diketahui kasir.
	perm, screen := PermSettingsManage, "topup-saldo"
	if strings.HasPrefix(title, "Topup ") {
		perm, screen = PermPosUse, "topup"
	}
	s.PushTenant(tenantID, PushMsg{Topic: TopicPayment, Title: title, Body: message, Perm: perm, Screen: screen})
}

// NotifySuperAdmins: di aplikasi (usaha platform) dan email.
func (s *Store) NotifySuperAdmins(title, message string) {
	var pid string
	if s.DB.QueryRow(`SELECT id FROM tenants WHERE slug = ?`, PlatformSlug).Scan(&pid) == nil {
		s.NotifyTenant(pid, title, message)
	}
	s.PushSuperAdmins(PushMsg{Topic: TopicAdmin, Title: title, Body: message, Screen: "/admin/topup"})
	rows, err := s.DB.Query(`SELECT email FROM users WHERE role = 'SUPERADMIN' AND active = 1`)
	if err != nil {
		return
	}
	var emails []string
	for rows.Next() {
		var e string
		if rows.Scan(&e) == nil {
			emails = append(emails, e)
		}
	}
	rows.Close()
	for _, e := range emails {
		go SendMail(e, title, message)
	}
}

// ---------- Transaksi topup ----------

type topupOrder struct {
	ID, TenantID, CompanyID, CashierID string
	SaleID                             *string
	Ref, SKU, Kind                     string
	ProductName, ServiceName           string
	CustomerNo                         string
	Cost, Price, Profit, BaseCost      int64
	Status                             string
	SN, Message, ProviderOrderID       *string
	RefundedAt, CheckedAt              *time.Time
	CreatedAt, UpdatedAt               time.Time
	NeedsReview                        bool
}

const topupCols = `id, tenant_id, company_id, cashier_id, sale_id, ref, sku, kind, product_name, service_name, customer_no, cost, price, profit, base_cost,
	status, sn, message, provider_order_id, refunded_at, checked_at, created_at, updated_at, needs_review`

func scanTopup(sc scanner) (*topupOrder, error) {
	var o topupOrder
	var ref, chk sql.NullInt64
	var c, u int64
	if err := sc.Scan(&o.ID, &o.TenantID, &o.CompanyID, &o.CashierID, &o.SaleID, &o.Ref, &o.SKU, &o.Kind, &o.ProductName, &o.ServiceName, &o.CustomerNo,
		&o.Cost, &o.Price, &o.Profit, &o.BaseCost, &o.Status, &o.SN, &o.Message, &o.ProviderOrderID, &ref, &chk, &c, &u, &o.NeedsReview); err != nil {
		return nil, err
	}
	o.RefundedAt, o.CheckedAt, o.CreatedAt, o.UpdatedAt = toTime(ref), toTime(chk), time.Unix(c, 0), time.Unix(u, 0)
	return &o, nil
}

func (s *Store) topupByID(id string) *topupOrder {
	o, err := scanTopup(s.DB.QueryRow(`SELECT `+topupCols+` FROM topup_orders WHERE id = ?`, id))
	if err != nil {
		return nil
	}
	return o
}

func DisplayCustomerNo(no string) string {
	n, z := SplitCustomerNo(no)
	if z != "" {
		return n + " (" + z + ")"
	}
	return n
}

func TopupOrderView(o *topupOrder, showCost bool) map[string]any {
	var cost, profit any
	if showCost {
		cost, profit = o.Cost, o.Profit
	}
	return map[string]any{"id": o.ID, "ref": o.Ref, "productName": o.ProductName, "serviceName": o.ServiceName, "customerNo": DisplayCustomerNo(o.CustomerNo),
		"price": o.Price, "cost": cost, "profit": profit, "status": o.Status, "sn": o.SN, "message": o.Message, "needsReview": o.NeedsReview,
		"refunded": o.RefundedAt != nil, "saleId": o.SaleID, "createdAt": JSTime(o.CreatedAt)}
}

var (
	customerNoRe = regexp.MustCompile(`^[A-Za-z0-9._]{3,64}(\|[A-Za-z0-9._]{1,32})?$`)
	uuidRe       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
	dashSpace    = regexp.MustCompile(`[\s-]`)
)

type TopupInput struct {
	SKU, CustomerNo string
	Paid            *float64
	ClientRef       string
	// PaymentMethod: cara pembeli membayar ke toko: CASH (bawaan) | QRIS | TRANSFER | CARD. Selain tunai dianggap
	// lunas sebesar harga (tidak masuk uang tunai kas shift). Saldo deposit toko tetap dipotong sebesar modal.
	PaymentMethod string
}

// CreateTopupOrder: kasir menjual topup tunai; saldo deposit dipotong, penjualan tercatat, pesanan dikirim ke VIP.
func (s *Store) CreateTopupOrder(u *CurrentUser, in TopupInput) (map[string]any, error) {
	if !Can(u.Role, PermPosUse) {
		return nil, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if !s.TopupOn() {
		return nil, BusinessError("Menu Topup sedang tidak aktif.")
	}
	showCost := Can(u.Role, PermDashboardView)
	sku := strings.TrimSpace(in.SKU)
	if sku == "" || len(sku) > 100 {
		return nil, BusinessError("Produk tidak valid.")
	}
	customerNo := dashSpace.ReplaceAllString(strings.TrimSpace(in.CustomerNo), "")
	if !customerNoRe.MatchString(customerNo) {
		return nil, BusinessError("Nomor tujuan tidak valid")
	}
	if in.Paid != nil && (math.IsNaN(*in.Paid) || *in.Paid != math.Trunc(*in.Paid) || *in.Paid < 0 || *in.Paid > 100_000_000) {
		return nil, BusinessError("Uang diterima tidak valid.")
	}
	if in.ClientRef != "" && !uuidRe.MatchString(in.ClientRef) {
		return nil, BusinessError("clientRef harus uuid.")
	}
	if in.ClientRef != "" {
		if ex, err := scanTopup(s.DB.QueryRow(`SELECT `+topupCols+` FROM topup_orders WHERE ref = ?`, "APP-"+in.ClientRef)); err == nil {
			if ex.TenantID != u.TenantID {
				return nil, BusinessError("Kunci transaksi sudah dipakai.")
			}
			return TopupOrderView(ex, showCost), nil
		}
	}
	if !s.allow("topup:"+u.TenantID, 60, time.Minute) {
		return nil, BusinessError("Terlalu banyak transaksi dalam satu menit. Tunggu sebentar.")
	}
	if b := s.BranchStatusOf(u.TenantID, Now()); !b.Allowed {
		msg := "Cabang ini belum aktif."
		if b.Reason != "" {
			msg = b.Reason
		}
		return nil, BusinessError(msg)
	}
	catalog, err := s.CatalogFor(u)
	if err != nil {
		var ve *VipError
		var be BusinessError
		if errors.As(err, &ve) || errors.As(err, &be) {
			return nil, BusinessError(err.Error())
		}
		return nil, BusinessError("Katalog topup tidak bisa dimuat.")
	}
	var svc *TopupService
	var item *TopupItem
	for i := range catalog {
		for j := range catalog[i].Items {
			if catalog[i].Items[j].SKU == sku {
				svc, item = &catalog[i], &catalog[i].Items[j]
				break
			}
		}
		if item != nil {
			break
		}
	}
	if item == nil {
		return nil, BusinessError("Produk tidak tersedia.")
	}
	if !item.Available {
		r := "gangguan"
		if item.Reason != nil {
			r = *item.Reason
		}
		return nil, BusinessError(item.Name + " sedang tidak bisa dijual (" + r + "). Pilih produk lain.")
	}
	_, zone := SplitCustomerNo(customerNo)
	if svc.Input.Format == "two" && zone == "" {
		f := "Zone"
		if svc.Input.Field2 != nil {
			f = *svc.Input.Field2
		}
		return nil, BusinessError(f + " wajib diisi.")
	}
	if svc.Input.Format == "one" && zone != "" {
		return nil, BusinessError("Nomor tujuan tidak valid.")
	}
	method := strings.ToUpper(strings.TrimSpace(in.PaymentMethod))
	if method == "" {
		method = "CASH"
	}
	if method != "CASH" && method != "QRIS" && method != "TRANSFER" && method != "CARD" {
		return nil, BusinessError("Cara bayar tidak dikenal.")
	}
	paid := item.Price
	if in.Paid != nil && method == "CASH" {
		paid = int64(*in.Paid)
	}
	if paid < item.Price {
		return nil, BusinessError("Uang diterima kurang dari " + FormatRupiah(float64(item.Price)) + ".")
	}
	company, err := s.companyFor(u.TenantID)
	if err != nil {
		return nil, err
	}
	ref := "POS-" + NewUUID()
	if in.ClientRef != "" {
		ref = "APP-" + in.ClientRef
	}
	orderID := NewUUID()
	err = s.tx(func(tx *sql.Tx) error {
		now := Now()
		if _, e := tx.Exec(`INSERT INTO topup_orders (id, tenant_id, company_id, cashier_id, ref, sku, kind, product_name, service_name, customer_no, cost, price, profit, base_cost,
			status, message, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'PENDING', 'Memproses…', ?, ?)`,
			orderID, u.TenantID, company.ID, u.ID, ref, item.SKU, svc.Kind, item.Name, item.ServiceName, customerNo, item.Cost, item.Price, item.Price-item.Cost, item.BaseCost,
			now.Unix(), now.Unix()); e != nil {
			return e
		}
		note := item.Name + " ke " + DisplayCustomerNo(customerNo)
		uid := u.ID
		if _, e := moveDeposit(tx, company.ID, -item.Cost, ledgerEntry{Kind: "PURCHASE", RefID: &orderID, Note: &note, UserID: &uid}); e != nil {
			return e
		}
		prefix := "INV-" + strings.ReplaceAll(DayKey(now), "-", "") + "-"
		var count int
		tx.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id = ? AND number LIKE ?`, u.TenantID, prefix+"%").Scan(&count)
		saleID := NewUUID()
		if _, e := tx.Exec(`INSERT INTO sales (id, tenant_id, number, cashier_id, subtotal, total, paid, change, cogs, gross_profit, payment_method, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, saleID, u.TenantID, prefix+pad4(count+1), u.ID, item.Price, item.Price, paid, paid-item.Price,
			item.Cost, item.Price-item.Cost, method, now.Unix()); e != nil {
			return e
		}
		if _, e := tx.Exec(`INSERT INTO sale_items (id, sale_id, product_id, name, price, cost, cogs, qty, subtotal, custom_description, is_custom) VALUES (?, ?, NULL, ?, ?, ?, ?, 1, ?, ?, 1)`,
			NewUUID(), saleID, item.Name, item.Price, item.Cost, item.Cost, item.Price, "Topup ke "+DisplayCustomerNo(customerNo)); e != nil {
			return e
		}
		_, e := tx.Exec(`UPDATE topup_orders SET sale_id = ? WHERE id = ?`, saleID, orderID)
		return e
	})
	if err != nil {
		var be BusinessError
		if errors.As(err, &be) {
			return nil, be
		}
		if in.ClientRef != "" {
			if dup, e := scanTopup(s.DB.QueryRow(`SELECT `+topupCols+` FROM topup_orders WHERE ref = ? AND tenant_id = ?`, ref, u.TenantID)); e == nil {
				return TopupOrderView(dup, showCost), nil
			}
		}
		slog.Error("[topup] gagal menyimpan transaksi", "err", err)
		return nil, BusinessError("Transaksi gagal disimpan. Coba lagi.")
	}
	s.publish(u.TenantID, "sales")
	order := s.topupByID(orderID)
	// Kirim ke VIP di luar transaksi database.
	sent, err := VipOrder(svc.Kind, item.SKU, customerNo)
	if err == nil {
		if sent.Balance != nil && !math.IsNaN(*sent.Balance) && !math.IsInf(*sent.Balance, 0) {
			b := *sent.Balance
			go s.CheckVipBalance(&b, time.Now())
		}
		order = s.applyVipStatus(order, sent)
	} else {
		var ve *VipError
		if errors.As(err, &ve) && ve.Definite() {
			order = s.rejectOrder(order, ve.Msg)
		} else {
			slog.Error("[topup] hasil kirim ke VIP tidak diketahui", "err", err)
			_, _ = s.DB.Exec(`UPDATE topup_orders SET message = 'Menunggu konfirmasi provider', updated_at = ? WHERE id = ?`, Now().Unix(), order.ID)
			order = s.topupByID(order.ID)
		}
	}
	return TopupOrderView(order, showCost), nil
}

var (
	balanceMsgRe = regexp.MustCompile(`(?i)saldo|balance|deposit`)
	customerRe   = regexp.MustCompile(`(?i)pelanggan|tujuan`)
)

func (s *Store) rejectOrder(o *topupOrder, message string) *topupOrder {
	if IsProductDownMessage(message) {
		s.MarkProductDown(o.SKU, message, time.Now())
	}
	if balanceMsgRe.MatchString(message) && !customerRe.MatchString(message) {
		s.NotifySuperAdmins("Saldo VIP-Reseller habis?", "Transaksi topup ditolak VIP-Reseller: \""+message+"\". Cek saldo di Super Admin › Topup & saldo dan isi ulang di vip-reseller.co.id.")
		go s.CheckVipBalance(nil, time.Now())
	}
	if message == "" {
		message = "Pesanan ditolak provider"
	}
	if f := s.FailOrder(o.ID, message); f != nil {
		return f
	}
	return o
}

func cut200(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

// applyVipStatus: terapkan status dari VIP (jawaban order, cek status, callback). Gagal = saldo dikembalikan.
func (s *Store) applyVipStatus(o *topupOrder, t VipTrx) *topupOrder {
	now := Now()
	status := MapVipStatus(t.Status)
	if t.TrxID != "" && (o.ProviderOrderID == nil || *o.ProviderOrderID != t.TrxID) {
		_, _ = s.DB.Exec(`UPDATE topup_orders SET provider_order_id = ?, needs_review = 0 WHERE id = ?`, t.TrxID, o.ID)
		if x := s.topupByID(o.ID); x != nil {
			o = x
		}
	}
	if status == "FAILED" {
		reason := strings.TrimSpace(t.Note)
		if reason == "" {
			reason = "Transaksi gagal di provider"
		}
		if IsProductDownMessage(reason) {
			s.MarkProductDown(o.SKU, reason, time.Now())
		}
		if f := s.FailOrder(o.ID, reason); f != nil {
			return f
		}
		return o
	}
	if o.Status != "PENDING" {
		return o
	}
	sn := o.SN
	msg := "Berhasil"
	if status == "SUCCESS" {
		if x := ExtractSn(t); x != nil {
			sn = x
		}
	} else {
		msg = cut200(strings.TrimSpace(t.Note))
		if msg == "" {
			msg = "Sedang diproses"
		}
	}
	_, _ = s.DB.Exec(`UPDATE topup_orders SET status = ?, sn = ?, message = ?, needs_review = 0, checked_at = ?, updated_at = ? WHERE id = ? AND status = 'PENDING'`,
		status, sn, msg, now.Unix(), now.Unix(), o.ID)
	if status == "SUCCESS" {
		s.publish(o.TenantID, "topup")
	}
	if x := s.topupByID(o.ID); x != nil {
		return x
	}
	return o
}

// FailOrder: tandai gagal, kembalikan saldo, batalkan penjualannya (sekali saja).
func (s *Store) FailOrder(orderID, reason string) *topupOrder {
	var refunded *topupOrder
	var result *topupOrder
	err := s.tx(func(tx *sql.Tx) error {
		o, e := scanTopup(tx.QueryRow(`SELECT `+topupCols+` FROM topup_orders WHERE id = ?`, orderID))
		if e != nil {
			return nil
		}
		result = o
		if o.Status == "SUCCESS" || o.RefundedAt != nil {
			return nil
		}
		now := Now()
		note := "Gagal: " + o.ProductName + " ke " + DisplayCustomerNo(o.CustomerNo)
		if _, e := moveDeposit(tx, o.CompanyID, o.Cost, ledgerEntry{Kind: "REFUND", RefID: &o.ID, Note: &note}); e != nil {
			return e
		}
		if o.SaleID != nil {
			if _, e := tx.Exec(`UPDATE sales SET status = 'VOID' WHERE id = ? AND status = 'PAID'`, *o.SaleID); e != nil {
				return e
			}
			if e := s.audit(tx, o.TenantID, nil, "SALE_VOID", o.SaleID, "Topup "+o.ProductName+" ke "+DisplayCustomerNo(o.CustomerNo)+" gagal, penjualan dibatalkan otomatis: "+reason, now); e != nil {
				return e
			}
		}
		if _, e := tx.Exec(`UPDATE topup_orders SET status = 'FAILED', message = ?, needs_review = 0, refunded_at = ?, updated_at = ?, checked_at = ? WHERE id = ?`,
			cut200(reason), now.Unix(), now.Unix(), now.Unix(), o.ID); e != nil {
			return e
		}
		refunded, e = scanTopup(tx.QueryRow(`SELECT `+topupCols+` FROM topup_orders WHERE id = ?`, o.ID))
		result = refunded
		return e
	})
	if err != nil {
		slog.Error("[topup] gagal mengembalikan saldo", "err", err, "order", orderID)
		return nil
	}
	if refunded != nil {
		invalidateCatalog()
		o := refunded
		s.NotifyTenant(o.TenantID, "Topup gagal, kembalikan uang pembeli", o.ProductName+" ke "+DisplayCustomerNo(o.CustomerNo)+" gagal ("+reason+"). Saldo "+
			FormatRupiah(float64(o.Cost))+" sudah dikembalikan. Kembalikan "+FormatRupiah(float64(o.Price))+" ke pembeli.")
		s.publish(o.TenantID, "topup")
		s.publish(o.TenantID, "sales")
	}
	return result
}

const (
	unlinkedReview = 10 * time.Minute
	stuckReview    = 24 * time.Hour
)

func (s *Store) flagReview(o *topupOrder, message string) *topupOrder {
	if o.NeedsReview {
		return o
	}
	_, _ = s.DB.Exec(`UPDATE topup_orders SET needs_review = 1, message = ?, updated_at = ? WHERE id = ? AND status = 'PENDING'`, message, Now().Unix(), o.ID)
	if x := s.topupByID(o.ID); x != nil {
		o = x
	}
	s.NotifySuperAdmins("Transaksi topup perlu dicek", o.ProductName+" ke "+DisplayCustomerNo(o.CustomerNo)+" ("+FormatRupiah(float64(o.Price))+"): "+message+
		". Cek di riwayat VIP-Reseller lalu putuskan di Super Admin › Topup & saldo.")
	return o
}

func matchUnlinked(o *topupOrder, recent []VipTrx, taken map[string]bool) *VipTrx {
	no, zone := SplitCustomerNo(o.CustomerNo)
	for i, t := range recent {
		if t.TrxID != "" && !taken[t.TrxID] && t.Service == o.SKU && dashSpace.ReplaceAllString(t.Data, "") == no && (zone == "" || t.Zone == "" || t.Zone == zone) {
			return &recent[i]
		}
	}
	return nil
}

func (s *Store) linkedTrxIDs() map[string]bool {
	out := map[string]bool{}
	rows, err := s.DB.Query(`SELECT provider_order_id FROM topup_orders WHERE created_at >= ? AND provider_order_id IS NOT NULL`, time.Now().Add(-72*time.Hour).Unix())
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}

// SyncTopupOrder: cek ulang satu pesanan PENDING ke VIP.
func (s *Store) SyncTopupOrder(o *topupOrder, recent map[string][]VipTrx, taken map[string]bool) *topupOrder {
	if o.Status != "PENDING" {
		return o
	}
	_, _ = s.DB.Exec(`UPDATE topup_orders SET checked_at = ? WHERE id = ?`, Now().Unix(), o.ID)
	kind := "prepaid"
	if o.Kind == "game" {
		kind = "game"
	}
	age := time.Since(o.CreatedAt)
	if o.ProviderOrderID != nil && *o.ProviderOrderID != "" {
		list, err := VipStatus(kind, *o.ProviderOrderID, 0)
		if err != nil {
			if age > stuckReview {
				return s.flagReview(o, "Status tidak bisa dicek lebih dari 1 hari")
			}
			return o
		}
		if len(list) > 0 {
			return s.applyVipStatus(o, list[0])
		}
		if age > stuckReview {
			return s.flagReview(o, "Transaksi tidak ditemukan di VIP-Reseller")
		}
		return o
	}
	list, ok := recent[kind]
	if !ok {
		var err error
		list, err = VipStatus(kind, "", 100)
		if err != nil {
			if age > stuckReview {
				return s.flagReview(o, "Status tidak bisa dicek lebih dari 1 hari")
			}
			return o
		}
		if recent != nil {
			recent[kind] = list
		}
	}
	if taken == nil {
		taken = s.linkedTrxIDs()
	}
	if hit := matchUnlinked(o, list, taken); hit != nil {
		taken[hit.TrxID] = true
		return s.applyVipStatus(o, *hit)
	}
	if age > unlinkedReview {
		return s.flagReview(o, "Hasil kirim ke provider tidak diketahui (koneksi putus)")
	}
	return o
}

// SyncPendingTopups: dipanggil berkala; cek pesanan yang masih PENDING.
func (s *Store) SyncPendingTopups(limit int) int {
	rows, err := s.DB.Query(`SELECT `+topupCols+` FROM topup_orders WHERE status = 'PENDING' AND created_at >= ? ORDER BY created_at LIMIT ?`,
		time.Now().Add(-7*24*time.Hour).Unix(), limit*3)
	if err != nil {
		return 0
	}
	recentCut := time.Now().Add(-20 * time.Second)
	var pending []*topupOrder
	for rows.Next() {
		if o, err := scanTopup(rows); err == nil && (o.CheckedAt == nil || o.CheckedAt.Before(recentCut)) && len(pending) < limit {
			pending = append(pending, o)
		}
	}
	rows.Close()
	if len(pending) == 0 {
		return 0
	}
	lists, taken := map[string][]VipTrx{}, s.linkedTrxIDs()
	changed := 0
	for _, o := range pending {
		if s.SyncTopupOrder(o, lists, taken).Status != "PENDING" {
			changed++
		}
	}
	return changed
}

// HandleVipCallback: callback VIP (tanda tangan sudah dicek). Status ditanyakan ulang sebelum dipakai.
func (s *Store) HandleVipCallback(t VipTrx) string {
	if t.TrxID == "" {
		return "unknown"
	}
	o, err := scanTopup(s.DB.QueryRow(`SELECT `+topupCols+` FROM topup_orders WHERE provider_order_id = ?`, t.TrxID))
	if err != nil {
		return "unknown"
	}
	kind := "prepaid"
	if o.Kind == "game" {
		kind = "game"
	}
	use := t
	if list, err := VipStatus(kind, t.TrxID, 0); err == nil && len(list) > 0 && list[0].TrxID == t.TrxID {
		use = list[0]
	}
	_, _ = s.DB.Exec(`UPDATE topup_orders SET checked_at = ? WHERE id = ?`, Now().Unix(), o.ID)
	s.applyVipStatus(o, use)
	return "ok"
}

// TrxFromCallback: data callback VIP menjadi VipTrx.
func TrxFromCallback(m map[string]any) VipTrx { return trxFrom(m) }

// ResolveTopupOrder: Super Admin memutuskan pesanan yang hasilnya tidak diketahui.
func (s *Store) ResolveTopupOrder(admin *CurrentUser, id, decision, note string) (string, error) {
	if !Can(admin.Role, PermPlatformManage) {
		return "", BusinessError("Khusus Super Admin.")
	}
	reason := cut200(strings.TrimSpace(note))
	if reason == "" {
		return "", BusinessError("Tulis catatan (mis. hasil cek di riwayat VIP-Reseller).")
	}
	o := s.topupByID(id)
	if o == nil || o.Status != "PENDING" {
		return "", BusinessError("Transaksi sudah selesai atau tidak ditemukan.")
	}
	uid := admin.ID
	_ = s.tx(func(tx *sql.Tx) error {
		return s.audit(tx, o.TenantID, &uid, "TOPUP_RESOLVE", &o.ID, decision+": "+reason, Now())
	})
	if decision == "FAILED" {
		s.FailOrder(o.ID, "Dibatalkan Super Admin: "+reason)
		return "Ditandai gagal, saldo toko dikembalikan.", nil
	}
	sn := reason
	if o.SN != nil {
		sn = *o.SN
	}
	now := Now().Unix()
	_, _ = s.DB.Exec(`UPDATE topup_orders SET status = 'SUCCESS', message = 'Berhasil (dikonfirmasi Super Admin)', sn = ?, needs_review = 0, updated_at = ?, checked_at = ?
		WHERE id = ? AND status = 'PENDING'`, sn, now, now, o.ID)
	s.NotifyTenant(o.TenantID, "Topup berhasil", o.ProductName+" ke "+DisplayCustomerNo(o.CustomerNo)+" dikonfirmasi berhasil.")
	s.publish(o.TenantID, "topup")
	return "Ditandai berhasil.", nil
}

const lowBalanceRemind = 6 * time.Hour

// CheckVipBalance: cek saldo VIP (berkala, saat halaman Super Admin dibuka, dan dari sisa saldo di jawaban order).
func (s *Store) CheckVipBalance(known *float64, now time.Time) VipBalanceState {
	prev := s.VipBalanceState()
	var balance int64
	if known != nil {
		balance = int64(JSRound(*known))
	} else {
		b, err := VipBalance()
		if err != nil {
			st := prev
			m := err.Error()
			st.Error = &m
			s.saveVipBalance(st)
			return st
		}
		balance = b
	}
	p := s.PlatformTopup()
	low := balance < p.VipMinBalance
	notified := prev.NotifiedAt
	if low {
		remind := !prev.Low || notified == nil
		if !remind {
			if t, err := time.Parse(time.RFC3339Nano, *notified); err != nil || now.Sub(t) >= lowBalanceRemind {
				remind = true
			}
		}
		if remind {
			what := "Produk yang harganya di atas saldo otomatis tidak dijual."
			if p.VipBlockAllBelowMin {
				what = "Semua produk topup dimatikan sementara sampai saldo diisi."
			}
			s.NotifySuperAdmins("Saldo VIP-Reseller rendah", "Saldo VIP-Reseller tinggal "+FormatRupiah(float64(balance))+" (batas "+FormatRupiah(float64(p.VipMinBalance))+"). "+what+" Isi saldo di vip-reseller.co.id.")
			n := isoMillis(now)
			notified = &n
		}
	} else if prev.Low {
		s.NotifySuperAdmins("Saldo VIP-Reseller aman lagi", "Saldo VIP-Reseller sekarang "+FormatRupiah(float64(balance))+". Semua produk topup dijual lagi.")
		notified = nil
	}
	c := isoMillis(now)
	st := VipBalanceState{Balance: &balance, CheckedAt: &c, Low: low, NotifiedAt: notified}
	s.saveVipBalance(st)
	return st
}

func isoMillis(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// ProviderBalance: saldo VIP untuk Super Admin, beserta pesanan yang masih menunggu.
func (s *Store) ProviderBalance() map[string]any {
	var n int
	var cost int64
	s.DB.QueryRow(`SELECT count(*), coalesce(sum(base_cost), 0) FROM topup_orders WHERE status = 'PENDING'`).Scan(&n, &cost)
	st := s.CheckVipBalance(nil, time.Now())
	var bal any
	if st.Error == nil {
		bal = st.Balance
	}
	return map[string]any{"balance": bal, "error": st.Error, "pendingCount": n, "pendingCost": cost, "state": st}
}

func topupVisible(u *CurrentUser, o *topupOrder) bool {
	return Can(u.Role, PermDashboardView) || o.CashierID == u.ID
}

// RefreshTopupOrder: satu pesanan milik usaha ini; yang masih diproses dicek ulang (maks. 6× per menit).
func (s *Store) RefreshTopupOrder(u *CurrentUser, id string) map[string]any {
	o, err := scanTopup(s.DB.QueryRow(`SELECT `+topupCols+` FROM topup_orders WHERE id = ? AND tenant_id = ?`, id, u.TenantID))
	if err != nil || !topupVisible(u, o) {
		return nil
	}
	if o.Status == "PENDING" && s.allow("topup:check:"+o.ID, 6, time.Minute) {
		o = s.SyncTopupOrder(o, nil, nil)
	}
	return TopupOrderView(o, Can(u.Role, PermDashboardView))
}

// TopupHistory: riwayat topup; kasir hanya transaksinya sendiri tanpa modal/untung.
func (s *Store) TopupHistory(u *CurrentUser, days int, status string) map[string]any {
	days = min(max(days, 1), 90)
	showCost := Can(u.Role, PermDashboardView)
	q, args := `SELECT `+topupCols+` FROM topup_orders WHERE tenant_id = ? AND created_at >= ?`, []any{u.TenantID, time.Now().Add(-time.Duration(days) * 24 * time.Hour).Unix()}
	if !showCost {
		q += ` AND cashier_id = ?`
		args = append(args, u.ID)
	}
	if status == "PENDING" || status == "SUCCESS" || status == "FAILED" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	rows, err := s.DB.Query(q+` ORDER BY created_at DESC LIMIT 300`, args...)
	orders := []map[string]any{}
	var count, success, pending, failed int
	var revenue, cost, profit int64
	if err == nil {
		for rows.Next() {
			o, err := scanTopup(rows)
			if err != nil {
				continue
			}
			orders = append(orders, TopupOrderView(o, showCost))
			switch o.Status {
			case "SUCCESS":
				success++
			case "PENDING":
				pending++
			case "FAILED":
				failed++
			}
			if o.Status != "FAILED" {
				count++
				revenue += o.Price
				cost += o.Cost
				profit += o.Profit
			}
		}
		rows.Close()
	}
	summary := map[string]any{"count": count, "success": success, "pending": pending, "failed": failed, "revenue": revenue, "cost": nil, "profit": nil}
	if showCost {
		summary["cost"], summary["profit"] = cost, profit
	}
	return map[string]any{"showCost": showCost, "orders": orders, "summary": summary}
}

// GetTopupOrder: satu transaksi topup tanpa menanyakan status ke provider (struk).
func (s *Store) GetTopupOrder(u *CurrentUser, id string) map[string]any {
	o, err := scanTopup(s.DB.QueryRow(`SELECT `+topupCols+` FROM topup_orders WHERE id = ? AND tenant_id = ?`, id, u.TenantID))
	if err != nil || !topupVisible(u, o) {
		return nil
	}
	return TopupOrderView(o, Can(u.Role, PermDashboardView))
}

// BalanceGuardFor: batas saldo VIP untuk katalog (halaman Super Admin).
func (s *Store) BalanceGuardFor(p PlatformTopup, now time.Time) *balanceGuard {
	return s.balanceGuard(p, now)
}
