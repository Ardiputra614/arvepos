package core

import (
	"database/sql"
	"encoding/base64"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Aksi web yang belum ada di /api/v1/actions: Super Admin (toko, brand, tagihan, paket, notifikasi), fitur,
// logo struk, token perangkat, pengaturan antrean, dan catatan. Padanan app/actions/{admin,plans,settings,queue,...}.ts.

func (s *Store) execAudit(tenantID string, userID any, action string, entityID any, detail string) {
	_, _ = s.DB.Exec(`INSERT INTO audit_logs (id, tenant_id, user_id, action, entity_id, detail, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		NewUUID(), tenantID, userID, action, entityID, detail, Now().Unix())
}

// parseExpiry: "YYYY-MM-DD" = akhir hari WIB; kosong = tanpa batas; ok=false bila tidak valid.
func parseExpiry(raw string) (*time.Time, bool) {
	if raw == "" {
		return nil, true
	}
	if !ymdRe.MatchString(raw) || !validYMD(raw) {
		return nil, false
	}
	t := wibStart(raw).Add(24*time.Hour - time.Second)
	return &t, true
}

// SetTenantPlan: Super Admin mengubah paket usaha. Isian tidak valid diabaikan (sama dengan Next.js).
func (s *Store) SetTenantPlan(f Form, has func(string) bool) {
	tenantID := f.Str("tenantId")
	rawCode := f.Str("planCode")
	if !has("planCode") {
		legacy := f.Str("plan")
		if legacy != "free" && legacy != "pro" {
			return
		}
		rawCode = ""
		if legacy == "pro" {
			rawCode = "pro"
		}
	}
	var tier *Plan
	if rawCode != "" {
		tier, _ = s.PlanByCode(rawCode)
		if tier == nil {
			return
		}
	}
	plan := "free"
	if tier != nil {
		plan = "pro"
	}
	var expires *time.Time
	if plan == "pro" {
		e, ok := parseExpiry(f.Str("expiresAt"))
		if !ok {
			return
		}
		expires = e
	}
	sets, args := []string{"plan = ?", "plan_expires_at = ?"}, []any{plan, unixPtr(expires)}
	if tier != nil {
		sets = append(sets, "plan_code = ?")
		args = append(args, tier.Code)
	}
	if q, ok := f.Get("branchQuota"); ok && q != "" {
		n := JSNumberString(q)
		if n != math.Trunc(n) || n < 1 || n > 100 {
			return
		}
		sets = append(sets, "branch_quota = ?")
		args = append(args, int(n))
	}
	_, _ = s.DB.Exec(`UPDATE tenants SET `+strings.Join(sets, ", ")+` WHERE id = ? AND slug <> ?`, append(args, tenantID, PlatformSlug)...)
}

func unixPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

func (s *Store) SetTenantBusinessType(actor *CurrentUser, tenantID, bt string) {
	if !IsBusinessType(bt) || bt == "ANTREAN" {
		return
	}
	var before string
	if s.DB.QueryRow(`SELECT business_type FROM tenants WHERE id = ? AND slug <> ?`, tenantID, PlatformSlug).Scan(&before) != nil || before == bt {
		return
	}
	_ = s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE tenants SET business_type = ? WHERE id = ?`, bt, tenantID); err != nil {
			return err
		}
		return s.audit(tx, tenantID, nil, "BUSINESS_TYPE_CHANGE", &tenantID, "Jenis usaha diubah dari "+before+" ke "+bt+" oleh pengelola platform ("+actor.Name+")", Now())
	})
}

func (s *Store) SetTenantTrial(tenantID, daysRaw string) {
	d := JSNumberString(daysRaw)
	if d != math.Trunc(d) || d < 1 || d > 60 {
		return
	}
	_, _ = s.DB.Exec(`UPDATE tenants SET trial_ends_at = ?, trial_notice_level = 0 WHERE id = ? AND slug <> ? AND parent_tenant_id IS NULL`,
		Now().Add(time.Duration(d)*24*time.Hour).Unix(), tenantID, PlatformSlug)
}

func (s *Store) SetTenantStatus(tenantID, status string) {
	if status != "active" && status != "suspended" {
		return
	}
	_, _ = s.DB.Exec(`UPDATE tenants SET status = ? WHERE id = ? AND slug <> ?`, status, tenantID, PlatformSlug)
}

func (s *Store) SaveBrand(name, logo string) (string, error) {
	name, logo = strings.TrimSpace(name), strings.TrimSpace(logo)
	if n := JSLen(name); n < 2 || n > 40 {
		return "", BusinessError("Nama brand 2 sampai 40 karakter.")
	}
	cur := s.Brand()
	if logo != "" && (cur.LogoURL == nil || logo != *cur.LogoURL) && !IsAllowedImageURL(logo, "") {
		return "", BusinessError("Logo harus diunggah lewat aplikasi.")
	}
	err := s.tx(func(tx *sql.Tx) error {
		now := Now().Unix()
		for _, kv := range [][2]string{{"brand_name", name}, {"brand_logo_url", logo}} {
			if _, err := tx.Exec(`INSERT INTO platform_settings (key, value, updated_at) VALUES (?, ?, ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, kv[0], kv[1], now); err != nil {
				return err
			}
		}
		return nil
	})
	s.forgetGlobals()
	if err != nil {
		return "", err
	}
	return "Brand disimpan", nil
}

// DiagnosePayment: Super Admin menanyakan status tagihan ke gateway-nya (sekaligus dilunasi bila memang lunas).
func (s *Store) DiagnosePayment(paymentID string) (result, message string) {
	var status, gateway string
	if s.DB.QueryRow(`SELECT status, gateway FROM payments WHERE id = ?`, paymentID).Scan(&status, &gateway) != nil {
		return "IGNORED", "Tagihan tidak ditemukan."
	}
	name := GatewayLabel(gateway)
	if (gateway == GatewayTripay && Tripay() == nil) || (gateway != GatewayTripay && Ipaymu() == nil) {
		return "ERROR", name + " belum dikonfigurasi di .env."
	}
	if status == "PAID" {
		return "PAID", "Sudah lunas."
	}
	s.ReconcilePayments(paymentID, Now())
	var trx sql.NullString
	var amount int64
	s.DB.QueryRow(`SELECT status, trx_id, amount FROM payments WHERE id = ?`, paymentID).Scan(&status, &trx, &amount)
	if status == "PAID" {
		return "PAID", "Lunas: ditemukan di " + name + " dan paket sudah aktif."
	}
	if !trx.Valid || trx.String == "" {
		if gateway == GatewayTripay {
			return "NO_TRX", "Pembeli belum memilih metode bayar di halaman Tripay, jadi belum ada transaksi."
		}
		return "NO_TRX", "iPaymu belum mengirim transaksi untuk tagihan ini (belum dibayar, atau dibayar di akun/lingkungan iPaymu lain: cek IPAYMU_ENV sandbox/production)."
	}
	tx, err := checkTransaction(gateway, trx.String)
	if err != nil {
		return "ERROR", name + " tidak bisa dihubungi: " + err.Error()
	}
	amt, ref := "-", "(kosong)"
	if tx.Amount != nil {
		amt = JSNum(*tx.Amount)
	}
	if tx.ReferenceID != nil {
		ref = *tx.ReferenceID
	}
	why := ""
	switch {
	case tx.Status != "PAID":
		why = name + " belum menyatakan lunas."
	case tx.ReferenceID == nil:
		why = name + " tidak mengirim ReferenceId, jadi tidak bisa dipastikan milik tagihan ini."
	case *tx.ReferenceID != paymentID:
		why = "ReferenceId milik tagihan lain."
	case tx.Amount == nil || *tx.Amount < float64(amount):
		why = "Nominal dibayar kurang dari tagihan (" + i64s(amount) + ")."
	}
	res := tx.Status
	if tx.Status == "PAID" {
		res = "IGNORED"
	}
	return res, name + " trx " + trx.String + ": status " + tx.Status + ", nominal " + amt + ", ReferenceId " + ref + ". " + why + " Bila uang sudah masuk ke rekening " + name + ", tandai lunas manual."
}

func (s *Store) MarkPaymentPaid(admin *CurrentUser, paymentID, noteRaw string) (string, error) {
	note := cutN(strings.TrimSpace(noteRaw), 200)
	if note == "" {
		return "", BusinessError("Tulis catatan bukti pembayaran (mis. no. transaksi gateway / mutasi rekening).")
	}
	var tenantID, status string
	if s.DB.QueryRow(`SELECT tenant_id, status FROM payments WHERE id = ?`, paymentID).Scan(&tenantID, &status) != nil {
		return "", BusinessError("Tagihan tidak ditemukan.")
	}
	if status == "PAID" {
		return "Sudah lunas.", nil
	}
	if !s.ApplyPaidPayment(paymentID, nil) {
		return "", BusinessError("Tagihan gagal dilunasi.")
	}
	s.execAudit(tenantID, admin.ID, "PAYMENT_MANUAL", paymentID, "Dilunasi manual oleh Super Admin: "+note)
	return "Ditandai lunas, paket toko sudah aktif/diperpanjang.", nil
}

// SendNotification: Super Admin mengirim pemberitahuan ke satu usaha. Isian tidak valid = error (zod .parse).
func (s *Store) SendNotification(admin *CurrentUser, tenantID string, title, message *string) error {
	t, m := "", ""
	if title != nil {
		t = strings.TrimSpace(*title)
	}
	if message != nil {
		m = strings.TrimSpace(*message)
	}
	if title == nil || JSLen(t) < 1 || JSLen(t) > 100 || message == nil || JSLen(m) < 1 || JSLen(m) > 1000 {
		return BusinessError("Judul dan pesan wajib diisi (judul maks. 100, pesan maks. 1000 karakter).")
	}
	var id string
	if s.DB.QueryRow(`SELECT id FROM tenants WHERE id = ?`, tenantID).Scan(&id) != nil {
		return nil
	}
	var sender any
	var sid string
	if s.DB.QueryRow(`SELECT id FROM users WHERE id = ? AND tenant_id = ?`, admin.ID, admin.TenantID).Scan(&sid) == nil {
		sender = sid
	}
	_, err := s.DB.Exec(`INSERT INTO notifications (id, tenant_id, title, message, sender_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`, NewUUID(), tenantID, t, m, sender, Now().Unix())
	if err == nil {
		s.PushTenant(tenantID, PushMsg{Topic: TopicInfo, Title: t, Body: m, Screen: "notifications"})
	}
	return err
}

// ---------- Paket (Super Admin) ----------

func zodInt(raw string, has bool, min, max int, minMsg, maxMsg string) (int, string) {
	if !has {
		return 0, "Invalid input: expected number, received NaN"
	}
	n := JSNumberString(raw)
	if math.IsNaN(n) {
		return 0, "Invalid input: expected number, received NaN"
	}
	if math.IsInf(n, 0) || n != math.Trunc(n) {
		return 0, "Invalid input: expected int, received number"
	}
	if n < float64(min) {
		if minMsg != "" {
			return 0, minMsg
		}
		return 0, "Too small: expected number to be >=" + itoa(min)
	}
	if n > float64(max) {
		if maxMsg != "" {
			return 0, maxMsg
		}
		return 0, "Too big: expected number to be <=" + itoa(max)
	}
	return int(n), ""
}

// SavePlan: padanan savePlan (app/actions/plans.ts).
func (s *Store) SavePlan(actor *CurrentUser, f Form) (string, error) {
	get := func(k string) (string, bool) { v, ok := f.Get(k); return v, ok }
	fail := func(m string) (string, error) { return "", BusinessError(m) }
	code, hasCode := get("code")
	if !hasCode {
		return fail("Invalid input: expected string, received undefined")
	}
	if JSLen(code) < 1 {
		return fail("Too small: expected string to have >=1 characters")
	}
	if JSLen(code) > 20 {
		return fail("Too big: expected string to have <=20 characters")
	}
	nameRaw, hasName := get("name")
	if !hasName {
		return fail("Invalid input: expected string, received undefined")
	}
	name := strings.TrimSpace(nameRaw)
	if JSLen(name) < 2 {
		return fail("Nama paket minimal 2 karakter")
	}
	if JSLen(name) > 30 {
		return fail("Too big: expected string to have <=30 characters")
	}
	tagline := strings.TrimSpace(f.Str("tagline"))
	if JSLen(tagline) > 80 {
		return fail("Too big: expected string to have <=80 characters")
	}
	intv := func(k string, min, max int, minMsg, maxMsg string) (int, string) {
		// z.coerce.number(): undefined → NaN, "" → 0.
		v, has := get(k)
		return zodInt(v, has, min, max, minMsg, maxMsg)
	}
	price, e := intv("priceMonthly", 0, 100_000_000, "", "")
	if e != "" {
		return fail(e)
	}
	disc, e := intv("yearlyDiscount", 0, 90, "", "Diskon maksimal 90%")
	if e != "" {
		return fail(e)
	}
	lim := func(k string) (int, string) {
		return intv(k, -1, 1_000_000, "Batas minimal -1 (tanpa batas)", "")
	}
	maxUsers, e := lim("maxUsers")
	if e != "" {
		return fail(e)
	}
	maxProducts, e := lim("maxProducts")
	if e != "" {
		return fail(e)
	}
	maxBranches, e := lim("maxBranches")
	if e != "" {
		return fail(e)
	}
	optLim := func(k string) (*int, string) {
		v, has := get(k)
		if !has || v == "" {
			return nil, ""
		}
		n, e := zodInt(v, true, -1, 1_000_000, "Batas minimal -1 (tanpa batas)", "")
		return &n, e
	}
	salesDay, e := optLim("maxSalesPerDay")
	if e != "" {
		return fail(e)
	}
	reportDays, e := optLim("reportDays")
	if e != "" {
		return fail(e)
	}
	sort, e := intv("sort", 0, 99, "", "")
	if e != "" {
		return fail(e)
	}
	before, _ := s.PlanByCode(code)
	sd, rd := -1, -1
	if before != nil {
		sd, rd = before.MaxSalesPerDay, before.ReportDays
	}
	if salesDay != nil {
		sd = *salesDay
	}
	if reportDays != nil {
		rd = *reportDays
	}
	if maxUsers == 0 || maxProducts == 0 || maxBranches == 0 || sd == 0 || rd == 0 {
		return fail("Batas tidak boleh 0. Isi -1 untuk tanpa batas.")
	}
	if before == nil {
		return fail("Paket tidak ditemukan")
	}
	highlight, active := f.On("highlight"), f.On("active")
	if before.IsFree {
		price, disc, highlight = 0, 0, false
	} else if price < 1000 {
		return fail("Harga minimal Rp 1.000")
	}
	if !active && !before.IsFree {
		var others int
		s.DB.QueryRow(`SELECT count(*) FROM plans WHERE code <> ? AND active = 1 AND is_free = 0`, code).Scan(&others)
		if others == 0 {
			return fail("Minimal satu paket berbayar harus tetap dijual.")
		}
	}
	b := func(k string) bool { return f.On(k) }
	err := s.tx(func(tx *sql.Tx) error {
		now := Now()
		if _, err := tx.Exec(`UPDATE plans SET name = ?, tagline = ?, price_monthly = ?, yearly_discount = ?, max_users = ?, max_products = ?, max_branches = ?,
			receipt_branding = ?, sort = ?, f_price_tiers = ?, f_variants = ?, f_options = ?, f_materials = ?, f_queue = ?, f_group_report = ?, highlight = ?, active = ?,
			max_sales_per_day = ?, report_days = ?, updated_at = ? WHERE code = ?`,
			name, tagline, price, disc, maxUsers, maxProducts, maxBranches, b("receiptBranding"), sort, b("fPriceTiers"), b("fVariants"), b("fOptions"),
			b("fMaterials"), b("fQueue"), b("fGroupReport"), highlight, active, sd, rd, now.Unix(), code); err != nil {
			return err
		}
		if highlight {
			if _, err := tx.Exec(`UPDATE plans SET highlight = 0 WHERE highlight = 1`); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE plans SET highlight = 1 WHERE code = ?`, code); err != nil {
				return err
			}
		}
		state := "tidak dijual"
		if active {
			state = "dijual"
		}
		uid := actor.ID
		return s.audit(tx, actor.TenantID, &uid, "PLAN_UPDATE", &code, "Paket "+name+": harga "+i64s(before.PriceMonthly)+" → "+itoa(price)+", diskon tahunan "+itoa(disc)+"%, "+state, now)
	})
	s.forgetGlobals()
	if err != nil {
		return "", asBusiness(err, "Paket gagal disimpan.", "simpan paket gagal")
	}
	return "Paket " + name + " disimpan", nil
}

// ---------- Pengaturan toko ----------

func featureOf(f Features, k string) bool {
	switch k {
	case "barcode":
		return f.Barcode
	case "priceTiers":
		return f.PriceTiers
	case "variants":
		return f.Variants
	case "options":
		return f.Options
	case "materials":
		return f.Materials
	case "cashierStock":
		return f.CashierStock
	}
	return false
}

func (s *Store) SaveFeatures(u *CurrentUser, f Form) (string, error) {
	t, _ := s.Tenant(u.TenantID)
	if t == nil {
		return "", BusinessError("Toko tidak ditemukan")
	}
	base := DefaultFeatures(t.BusinessType)
	var b strings.Builder
	parts := []string{}
	for _, k := range FeatureKeys {
		on := f.On(k)
		if on != featureOf(base, k) {
			if b.Len() > 0 {
				b.WriteByte(',')
			}
			b.WriteString(JSONStringify(k) + ":" + strconv.FormatBool(on))
		}
		state := "mati"
		if on {
			state = "aktif"
		}
		parts = append(parts, FeatureInfo[k][0]+" "+state)
	}
	var val any
	if b.Len() > 0 {
		val = "{" + b.String() + "}"
	}
	if _, err := s.DB.Exec(`UPDATE tenants SET feature_settings = ? WHERE id = ?`, val, u.TenantID); err != nil {
		return "", err
	}
	s.execAudit(u.TenantID, u.ID, "FEATURES", nil, "Fitur: "+strings.Join(parts, ", "))
	return "Fitur disimpan", nil
}

func (s *Store) ClearSampleData(u *CurrentUser) (string, error) {
	n, err := s.RemoveSampleData(u.TenantID)
	if err != nil {
		return "", err
	}
	s.execAudit(u.TenantID, u.ID, "SAMPLE_DATA", nil, "Data contoh dihapus: "+itoa(n)+" produk")
	return itoa(n) + " data contoh dihapus.", nil
}

var b64Re = regexp.MustCompile(`^[A-Za-z0-9+/]+=*$`)

func (s *Store) SaveReceiptLogo(u *CurrentUser, f Form) (string, error) {
	if f.Str("remove") == "1" {
		_, err := s.DB.Exec(`UPDATE tenants SET receipt_logo = NULL WHERE id = ?`, u.TenantID)
		return "Logo struk dihapus.", err
	}
	if s.EntitlementForTenant(u.TenantID, Now()).IsFree {
		return "", BusinessError("Logo struk tersedia untuk paket berbayar. Naikkan paket di menu Langganan.")
	}
	logo := ParseReceiptLogo(f.Str("logo"))
	if logo == nil {
		return "", BusinessError("Gambar logo tidak valid. Pilih ulang gambarnya.")
	}
	if _, err := s.DB.Exec(`UPDATE tenants SET receipt_logo = ? WHERE id = ?`, JSONStringify(logo), u.TenantID); err != nil {
		return "", err
	}
	return "Logo struk disimpan. Logo dicetak di bagian atas setiap struk.", nil
}

var _ = base64.StdEncoding

// RevokeAPIToken: pengguna mengeluarkan perangkat miliknya sendiri dari web.
func (s *Store) RevokeAPIToken(u *CurrentUser, tokenID string) {
	_, _ = s.DB.Exec(`UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND tenant_id = ? AND user_id = ?`, Now().Unix(), tokenID, u.TenantID, u.ID)
}

// TogglePin: sematkan/lepas sematan catatan dari daftar.
func (s *Store) TogglePin(u *CurrentUser, id string, pinned bool) {
	_, _ = s.SaveNote(u, id, NoteInput{Pinned: &pinned})
}

// ---------- Pengaturan antrean ----------

var queueList = SArr{SStr{Min: 1, Max: 30}, 30}

var QueueSettingsSchema = SObj{
	f("enabled", SBool{}),
	f("online", SBool{}),
	f("prefix", SStr{Max: 3, Regex: regexp.MustCompile(`^[A-Za-z]*$`), RegexMsg: "Awalan nomor hanya huruf, maks. 3"}),
	f("counters", queueList),
	f("staff", queueList),
	f("notifyAhead", SInt{Min: 0, Max: 20}),
	f("fromSales", SBool{}),
	f("onlineDailyLimit", SInt{Min: 1, Max: 5000}),
	f("services", SArr{SObj{
		f("name", SStr{Min: 1, MinMsg: "Nama layanan wajib diisi", Max: 40}),
		f("prefix", SStr{Min: 1, MinMsg: "Setiap layanan perlu huruf awalan", Max: 3, Regex: regexp.MustCompile(`^[A-Za-z]+$`), RegexMsg: "Awalan nomor hanya huruf, maks. 3"}),
		f("counters", queueList),
	}, 12}),
}

// SInt: z.number().int().min().max() (tanpa coerce).
type SInt struct{ Min, Max int }

func (n SInt) parse(v any, path []any) (any, *Issue) {
	x, ok := v.(float64)
	if !ok || math.IsNaN(x) {
		got := typeName(v)
		if ok {
			got = "NaN"
		}
		return nil, &Issue{"invalid_type", "Invalid input: expected number, received " + got, path}
	}
	if x != math.Trunc(x) || math.IsInf(x, 0) {
		return nil, &Issue{"invalid_type", "Invalid input: expected int, received number", path}
	}
	if x < float64(n.Min) {
		return nil, &Issue{"too_small", "Too small: expected number to be >=" + itoa(n.Min), path}
	}
	if x > float64(n.Max) {
		return nil, &Issue{"too_big", "Too big: expected number to be <=" + itoa(n.Max), path}
	}
	return x, nil
}

// QueueList: daftar dari isian teks (koma atau baris baru), tanpa duplikat, maks. 30.
func QueueList(v string) []any {
	out := []any{}
	seen := map[string]bool{}
	for _, p := range regexp.MustCompile(`[,\n]`).Split(v, -1) {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) > 30 {
		out = out[:30]
	}
	return out
}

// SaveQueueSettings: input berupa nilai yang sudah dibentuk seperti di app/actions/queue.ts.
func (s *Store) SaveQueueSettings(u *CurrentUser, input map[string]any) (string, error) {
	if !Can(u.Role, PermSettingsManage) {
		return "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	v, is := QueueSettingsSchema.parse(input, nil)
	if is != nil {
		return "", BusinessError(is.Message)
	}
	d := v.(map[string]any)
	if d["enabled"] == true {
		t, _ := s.Tenant(u.TenantID)
		if t != nil && t.BusinessType != "ANTREAN" && !s.EntitlementForTenant(u.TenantID, Now()).FQueue {
			return "", BusinessError("Antrean tidak termasuk paket " + u.PlanName + ". Naikkan paket di menu Langganan.")
		}
	}
	word := QueueWordsFor(u.BusinessType).Counter
	services := []map[string]any{}
	for _, x := range listOf(d["services"]) {
		m := mapOf(x)
		p := strings.ToUpper(strOf(m["prefix"]))
		counters := listOf(m["counters"])
		if len(counters) == 0 {
			counters = []any{word + " " + p}
		}
		services = append(services, map[string]any{"name": m["name"], "prefix": p, "counters": counters})
	}
	for i, sv := range services {
		for j := 0; j < i; j++ {
			if services[j]["prefix"] == sv["prefix"] {
				return "", BusinessError("Awalan " + strOf(sv["prefix"]) + " dipakai lebih dari satu layanan")
			}
		}
	}
	for i, sv := range services {
		for j := 0; j < i; j++ {
			if strings.EqualFold(strOf(services[j]["name"]), strOf(sv["name"])) && strings.ToLower(strOf(services[j]["name"])) == strings.ToLower(strOf(sv["name"])) {
				return "", BusinessError("Nama layanan \"" + strOf(sv["name"]) + "\" dobel")
			}
		}
	}
	counters := listOf(d["counters"])
	if len(counters) == 0 {
		counters = []any{word + " 1"}
	}
	svc := make([]any, len(services))
	for i, x := range services {
		svc[i] = x
	}
	out := map[string]any{"enabled": d["enabled"], "online": d["online"], "prefix": strings.ToUpper(strOf(d["prefix"])), "counters": counters, "staff": listOf(d["staff"]),
		"notifyAhead": d["notifyAhead"], "fromSales": d["fromSales"], "onlineDailyLimit": d["onlineDailyLimit"], "services": svc}
	js := OrderedJSON(SObj{f("enabled", SBool{}), f("online", SBool{}), f("prefix", Text(0)), f("counters", queueList), f("staff", queueList), f("notifyAhead", SInt{}),
		f("fromSales", SBool{}), f("onlineDailyLimit", SInt{}), f("services", SArr{SObj{f("name", Text(0)), f("prefix", Text(0)), f("counters", queueList)}, 0})}, out)
	if _, err := s.DB.Exec(`UPDATE tenants SET queue_settings = ? WHERE id = ?`, js, u.TenantID); err != nil {
		return "", err
	}
	if out["enabled"] == true {
		s.EnsureQueueKey(u.TenantID)
	}
	on := func(b any, yes, no string) string {
		if b == true {
			return yes
		}
		return no
	}
	s.execAudit(u.TenantID, u.ID, "QUEUE_SETTINGS", nil, "Pengaturan antrean: "+on(out["enabled"], "aktif", "nonaktif")+", ambil sendiri "+on(out["online"], "aktif", "nonaktif"))
	return "Pengaturan antrean disimpan", nil
}

func (s *Store) EnsureQueueKey(tenantID string) string {
	if t := s.tenants[tenantID]; t != nil && t.QueueKey != nil && *t.QueueKey != "" {
		return *t.QueueKey
	}
	var k sql.NullString
	s.DB.QueryRow(`SELECT queue_key FROM tenants WHERE id = ?`, tenantID).Scan(&k)
	if k.Valid && k.String != "" {
		return k.String
	}
	key := randToken()
	_, _ = s.DB.Exec(`UPDATE tenants SET queue_key = ? WHERE id = ? AND queue_key IS NULL`, key, tenantID)
	s.DB.QueryRow(`SELECT queue_key FROM tenants WHERE id = ?`, tenantID).Scan(&k)
	if k.Valid {
		return k.String
	}
	return key
}

func (s *Store) ResetQueueKey(u *CurrentUser) (string, error) {
	if !Can(u.Role, PermSettingsManage) {
		return "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	_, err := s.DB.Exec(`UPDATE tenants SET queue_key = ? WHERE id = ?`, randToken(), u.TenantID)
	return "Tautan antrean diganti. Cetak ulang QR dan buka ulang layar TV.", err
}
