package core

import (
	"math"
	"time"
)

// Padanan lib/api-profile.ts: profil lengkap untuk aplikasi HP (login dan GET /api/v1/me).

// Now: jam sekarang (bisa diganti di tes).
var Now = time.Now

// WIB: zona waktu toko (UTC+7, tanpa musim panas).
var WIB = time.FixedZone("WIB", 7*3600)

// DayKey: tanggal WIB "2026-10-29".
func DayKey(t time.Time) string { return t.In(WIB).Format("2006-01-02") }

// StartOfWibDay: awal hari WIB untuk tanggal "2026-10-29".
func StartOfWibDay(key string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", key, WIB)
	if err != nil {
		return time.Time{}
	}
	return t
}

// JSTime: waktu dengan format JSON sama dengan Date JavaScript (UTC, milidetik, akhiran Z).
type JSTime time.Time

func (t JSTime) MarshalJSON() ([]byte, error) {
	return []byte(`"` + time.Time(t).UTC().Format("2006-01-02T15:04:05.000Z") + `"`), nil
}

func jsTime(t *time.Time) *JSTime {
	if t == nil {
		return nil
	}
	j := JSTime(*t)
	return &j
}

const (
	CashierMaxDiscountPercent = 10
	OfflineMaxAgeDays         = OfflineLeaseDays + OfflineGraceDays + 1
	SeatLockedMessage         = "Akun ini di luar batas pengguna paket usaha. Minta Owner menaikkan paket di menu Langganan."
)

type PlanRules struct {
	Code            string  `json:"code"`
	Name            string  `json:"name"`
	IsFree          bool    `json:"isFree"`
	SalesPerDay     int     `json:"salesPerDay"`
	ReportDays      int     `json:"reportDays"`
	PriceTiers      bool    `json:"priceTiers"`
	Options         bool    `json:"options"`
	Variants        bool    `json:"variants"`
	ReceiptBranding *string `json:"receiptBranding"`
}

func (s *Store) planRules(p Plan) PlanRules {
	r := PlanRules{Code: p.Code, Name: p.Name, IsFree: p.IsFree, SalesPerDay: p.MaxSalesPerDay, ReportDays: p.ReportDays,
		PriceTiers: p.FPriceTiers, Options: p.FOptions, Variants: p.FVariants}
	if p.ReceiptBranding {
		b := "Dibuat dengan " + s.Brand().Name
		r.ReceiptBranding = &b
	}
	return r
}

type SubscriptionInfo struct {
	State         string    `json:"state"`
	TrialEndsAt   *JSTime   `json:"trialEndsAt"`
	TrialDaysLeft *int      `json:"trialDaysLeft"`
	DeleteAt      *JSTime   `json:"deleteAt"`
	EverPaid      bool      `json:"everPaid"`
	EndsAt        *JSTime   `json:"endsAt"`
	DaysLeft      *int      `json:"daysLeft"`
	Locked        bool      `json:"locked"`
	LockedReason  *string   `json:"lockedReason"`
	CanPay        bool      `json:"canPay"`
	Plan          PlanRules `json:"plan"`
	Fallback      PlanRules `json:"fallback"`
	SalesToday    int       `json:"salesToday"`
	ServerTime    JSTime    `json:"serverTime"`
	LeaseUntil    JSTime    `json:"leaseUntil"`
	GraceDays     int       `json:"graceDays"`
}

// SubscriptionInfoFor: status langganan dan "izin offline" untuk aplikasi HP.
func (s *Store) SubscriptionInfoFor(u *CurrentUser, t *Tenant, now time.Time) SubscriptionInfo {
	info := SubscriptionInfo{State: "paid", Locked: u.Locked, ServerTime: JSTime(now),
		LeaseUntil: JSTime(now.Add(OfflineLeaseDays * day)), GraceDays: OfflineGraceDays}
	var company *Tenant
	if t != nil {
		company, _ = s.CompanyOf(t.ID)
		if company == nil {
			company = t
		}
	}
	plan := s.FreePlan()
	if company != nil {
		a := AccessOf(company, now)
		info.State, info.EverPaid, info.TrialDaysLeft = a.State, a.EverPaid, a.TrialDaysLeft
		info.TrialEndsAt, info.EndsAt = jsTime(a.TrialEndsAt), jsTime(a.EndsAt)
		if a.EndsAt != nil {
			d := int(math.Ceil(float64(a.EndsAt.Sub(now)) / float64(day)))
			info.DaysLeft = &d
		}
		plan = s.EntitlementOf(company, now)
		info.CanPay = Can(u.Role, PermSettingsManage) && company.ID == u.TenantID
		_ = s.DB.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id = ? AND created_at >= ?`, t.ID, StartOfWibDay(DayKey(now)).Unix()).Scan(&info.SalesToday)
	}
	if u.Locked {
		m := SeatLockedMessageApp // data ini hanya untuk aplikasi HP: tanpa ajakan naik paket
		info.LockedReason = &m
	}
	info.Plan, info.Fallback = s.planRules(plan), s.planRules(s.FreePlan())
	return info
}

// APIProfile: profil untuk aplikasi (padanan apiProfile).
func (s *Store) APIProfile(u *CurrentUser) map[string]any {
	now := Now()
	t, _ := s.Tenant(u.TenantID)
	typ := u.BusinessType
	if !IsBusinessType(typ) {
		typ = "UMUM"
	}
	prof := ProfileOf(typ)
	branch := s.BranchStatusOf(u.TenantID, now)
	f := DefaultFeatures(u.BusinessType)
	if u.Features != nil {
		f = *u.Features
	}
	topup := u.Role != "SUPERADMIN" && s.TopupEnabled()
	ai := s.AIEnabled()
	var qs *QueueSettings
	if t != nil {
		q := s.QueueSettingsOf(t)
		qs = &q
	}
	// Rincian yang tidak saling bergantung dibaca bersamaan (lihat Par).
	var logo *ReceiptLogo
	var list []StoreRef
	var hasPin bool
	var supervisors []Supervisor
	var pinUsers int
	var sub SubscriptionInfo
	Par(func() { logo = s.ReceiptLogoFor(t) }, func() { list = s.StoresFor(u.ID) }, func() { hasPin = s.HasPin(u.ID) },
		func() { supervisors = s.Supervisors(u.TenantID, false) }, func() { pinUsers = s.pinUserCount(u) },
		func() { sub = s.SubscriptionInfoFor(u, t, now) })
	menus := MenuFor(u.Role, typ, MenuOpts{Queue: qs != nil && qs.Enabled, Features: &f, Topup: topup, AI: ai})

	perms := []string{}
	for _, p := range tenantPermissions {
		if UserCan(u, p) {
			perms = append(perms, p)
		}
	}
	tenant := map[string]any{"id": u.TenantID, "name": u.TenantName, "address": nil, "phone": nil, "taxRate": u.TaxRate, "serviceRate": u.ServiceRate, "serviceLabel": u.ServiceLabel,
		"receiptFooter": nil, "businessType": typ, "businessTypeLabel": prof.Label, "receiptLogo": logo, "pos": u.Pos}
	if t != nil {
		tenant["address"], tenant["phone"], tenant["receiptFooter"] = t.Address, t.Phone, t.ReceiptFooter
		tenant["locationComplete"], tenant["regionText"] = t.LocationComplete(), t.RegionText()
	}
	var reason any
	if branch.Reason != "" {
		reason = branch.Reason
	}
	menuOut := make([]map[string]string, 0, len(menus))
	for _, m := range menus {
		menuOut = append(menuOut, map[string]string{"key": m.Key, "label": m.Label})
	}
	queue := map[string]any{"enabled": false, "online": false, "usesReady": UsesReady(typ), "payFirst": contains(PayFirst, typ),
		"counters": []string{}, "staff": []string{}, "services": []QueueService{}, "words": QueueWordsFor(typ), "labels": queueLabels(typ)}
	if qs != nil {
		queue["enabled"], queue["online"], queue["counters"], queue["staff"], queue["services"] = qs.Enabled, qs.Online, CountersOf(*qs), qs.Staff, qs.Services
	}
	var aiName any
	if ai {
		aiName = s.AISettings().AssistantName
	}
	orderStatuses := []map[string]string{}
	if contains(OrderStatusTypes, typ) {
		for _, st := range OrderStatuses {
			orderStatuses = append(orderStatuses, map[string]string{"value": st, "label": OrderStatusLabel[st]})
		}
	}
	var cashierMax any
	if u.Role == "CASHIER" {
		cashierMax = s.PosSettingsOf(u.TenantID).CashierMax()
	}
	materials := false
	for _, m := range menus {
		if m.Key == "materials" {
			materials = true
		}
	}
	stores := []map[string]any{}
	for _, st := range list {
		if st.Status == "active" {
			stores = append(stores, map[string]any{"id": st.ID, "name": st.Name, "businessType": st.BusinessType, "role": st.Role, "current": st.ID == u.TenantID})
		}
	}
	ownedStores := []map[string]any{}
	if u.Role == "OWNER" {
		company, _ := s.CompanyOf(u.TenantID)
		for _, st := range list {
			ownedStores = append(ownedStores, map[string]any{"id": st.ID, "name": st.Name, "status": st.Status, "isBranch": company != nil && st.ID != company.ID, "current": st.ID == u.TenantID})
		}
	}
	return map[string]any{
		"ownedStores": ownedStores,
		"user":        map[string]any{"id": u.ID, "name": u.Name, "email": u.Email, "role": u.Role, "roleLabel": roleLabel(u.Role), "hasPin": hasPin},
		// Tanpa hash PIN. Hanya DeviceProfile yang menambahkannya, dan hanya untuk kasir.
		"supervisors": supervisors,
		// Jumlah pengguna ber-PIN: menu "Ganti kasir" di aplikasi hanya tampil bila ada pengguna lain untuk dipilih.
		"pinUserCount": pinUsers,
		"permissions":  perms,
		"tenant":       tenant,
		"plan":         u.Plan,
		"subscription": sub,
		"branch":       map[string]any{"isBranch": branch.IsBranch, "active": branch.Allowed, "reason": reason, "companyName": branch.CompanyName},
		"menus":        menuOut,
		"features": map[string]any{
			"toggles": f, "terms": TermsFor(typ), "queue": queue,
			"topup":     map[string]any{"enabled": topup && Can(u.Role, PermPosUse)},
			"ai":        map[string]any{"enabled": ai, "name": aiName},
			"queueOnly": IsQueueOnly(typ), "orderStatus": contains(OrderStatusTypes, typ), "orderStatuses": orderStatuses,
			"productUnits": true, "vehicleInfo": typ == "BENGKEL", "materials": materials, "defaultProductType": prof.DefaultProductType,
			"cashierMaxDiscountPercent": cashierMax, "offlineMaxAgeDays": OfflineMaxAgeDays,
		},
		"brand":  s.Brand(),
		"stores": stores,
	}
}

// DeviceProfile: APIProfile untuk aplikasi yang login (token DEVICE). Kasir di toko yang memakai PIN supervisor
// menerima hash PIN persetujuan supaya bisa diperiksa saat offline. PIN itu tidak bisa dipakai masuk (lihat PinUsers).
// Peran lain, web, dan token integrasi tidak menerima hash apa pun.
func (s *Store) DeviceProfile(u *CurrentUser) map[string]any {
	p := s.APIProfile(u)
	if u.Role == "CASHIER" && (u.Pos.PinVoid || u.Pos.PinDiscount || u.Pos.PinRemoveItem) {
		p["supervisors"] = s.Supervisors(u.TenantID, true)
	}
	return p
}

// pinUserCount: pengguna yang bisa dipilih di "Ganti kasir". Aplikasi mengurangi satu bila pemakai sekarang punya PIN,
// jadi supervisor ber-PIN (tidak ada di daftar) dihitung untuk dirinya sendiri.
func (s *Store) pinUserCount(u *CurrentUser) int {
	users := s.PinUsers(u.TenantID)
	for _, p := range users {
		if p.ID == u.ID {
			return len(users)
		}
	}
	if s.HasPin(u.ID) {
		return len(users) + 1
	}
	return len(users)
}

func roleLabel(role string) string {
	if l, ok := RoleLabel[role]; ok {
		return l
	}
	return role
}

func queueLabels(t string) map[string]string {
	out := map[string]string{}
	for _, st := range QueueStatuses {
		out[st] = StatusLabel(t, st)
	}
	return out
}
