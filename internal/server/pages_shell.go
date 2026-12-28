package server

import (
	"database/sql"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Kerangka aplikasi (padanan app/(app)/layout.tsx) dan panel langganan.

func planMini(p core.Plan) gin.H {
	return gin.H{"code": p.Code, "name": p.Name, "isFree": p.IsFree, "maxSalesPerDay": p.MaxSalesPerDay, "maxUsers": p.MaxUsers, "maxProducts": p.MaxProducts,
		"maxBranches": p.MaxBranches, "reportDays": p.ReportDays, "priceMonthly": p.PriceMonthly, "yearlyDiscount": p.YearlyDiscount}
}

func (s *Server) queueEnabled(tenantID string) bool {
	t, _ := s.store.Tenant(tenantID)
	return t != nil && s.store.QueueSettingsOf(t).Enabled
}

// subscriptionData: isi components/subscription-panel.tsx.
func (s *Server) subscriptionData(tenantID string, canPay bool, now time.Time) gin.H {
	t, _ := s.store.Tenant(tenantID)
	if t == nil {
		return nil
	}
	company, _ := s.store.CompanyOf(t.ID)
	if company == nil {
		company = t
	}
	a := core.AccessOf(company, now)
	ent := s.store.EntitlementOf(company, now)
	all, _ := s.store.ListPlans(true)
	plans := []gin.H{}
	bought, _ := s.store.PlanByCode(company.PlanCode)
	found := false
	for _, p := range all {
		if !p.IsFree {
			plans = append(plans, s.store.PlanView(p))
			found = found || (bought != nil && p.Code == bought.Code)
		}
	}
	if bought != nil && !bought.IsFree && !found {
		plans = append(plans, s.store.PlanView(*bought))
	}
	current := ""
	if a.State == "paid" {
		current = company.PlanCode
	}
	return gin.H{"access": accessJSON(a), "ent": planMini(ent), "free": planMini(s.store.FreePlan()), "planExpiresAt": jsTime(company.PlanExpiresAt),
		"used": s.store.UsedQuota(company.ID), "quota": s.store.EffectiveQuota(company, now), "isBranch": t.ParentTenantID != nil, "companyName": company.Name,
		"canPay": canPay, "configured": core.PaymentConfigured(), "plans": plans, "currentCode": current, "months": core.MonthOptions, "maxBranches": core.MaxStoresPerOwner,
		"trialDays": s.store.TrialDays()}
}

func init() {
	page("shell", func(p *pageCtx) (any, error) {
		s, u, now := p.s, p.U, p.Now
		super := u.Role == "SUPERADMIN"
		out := gin.H{"user": userJSON(u), "brand": s.store.Brand(), "queueEnabled": !super && s.queueEnabled(u.TenantID), "topupEnabled": !super && s.store.TopupOn(),
			"ai": nil, "stores": []core.StoreRef{}, "branch": nil, "access": nil, "pendingPay": nil, "pendingWithdrawals": nil, "salesToday": 0,
			"free": planMini(s.store.FreePlan()), "canPay": core.Can(u.Role, core.PermSettingsManage), "now": core.JSTime(now),
			"paymentTestEnv": ""}
		if super || core.Can(u.Role, core.PermSettingsManage) {
			out["paymentTestEnv"] = core.PaymentTestEnv()
		}
		if s.store.AIEnabled() && !u.Locked && core.AIAllowedFor(u) {
			out["ai"] = gin.H{"name": s.store.AISettings().AssistantName}
		}
		// Toko lama (sebelum alamat wajib): Owner/Admin diingatkan melengkapi alamat dan nomor HP toko.
		out["locationIncomplete"] = false
		if !super && core.Can(u.Role, core.PermSettingsManage) {
			if t, _ := s.store.Tenant(u.TenantID); t != nil && !t.LocationComplete() {
				out["locationIncomplete"] = true
			}
		}
		if super {
			var count, late int
			rows, err := s.db.Query(`SELECT created_at FROM deposit_withdrawals WHERE status = 'REQUESTED'`)
			if err == nil {
				for rows.Next() {
					var c int64
					if rows.Scan(&c) == nil {
						count++
						if !core.WithdrawalDueAt(time.Unix(c, 0)).After(now) {
							late++
						}
					}
				}
				rows.Close()
			}
			if count > 0 {
				out["pendingWithdrawals"] = gin.H{"count": count, "late": late}
			}
			return out, nil
		}
		stores := []core.StoreRef{}
		var branch core.BranchStatus
		var pendingPay gin.H
		var salesToday int
		company, _ := s.store.CompanyOf(u.TenantID)
		load := []func(){func() {
			for _, st := range s.store.StoresFor(u.ID) {
				if st.Status == "active" {
					stores = append(stores, st)
				}
			}
		}, func() { branch = s.store.BranchStatusOf(u.TenantID, now) }}
		if company != nil {
			a := core.AccessOf(company, now)
			out["access"] = accessJSON(a)
			if core.Can(u.Role, core.PermSettingsManage) && company.ID == u.TenantID {
				load = append(load, func() {
					var id, plan string
					var months int
					var amount, created int64
					var url sql.NullString
					// Hanya tagihan yang belum lewat batas bayar (tautan masih bisa dibuka).
					err := s.db.QueryRow(`SELECT id, plan, months, amount, payment_url, created_at FROM payments WHERE tenant_id = ? AND status = 'PENDING' AND created_at > ? ORDER BY created_at DESC LIMIT 1`,
						company.ID, now.Add(-core.PaymentExpire).Unix()).Scan(&id, &plan, &months, &amount, &url, &created)
					if err == nil && url.Valid && url.String != "" {
						name := plan
						if pl, _ := s.store.PlanByCode(plan); pl != nil {
							name = pl.Name
						}
						pendingPay = gin.H{"id": id, "plan": plan, "planName": name, "months": months, "amount": amount, "paymentUrl": url.String,
							"expiresAt": core.JSTime(core.PaymentExpiresAt(time.Unix(created, 0)))}
					}
				})
			}
			if a.State == "free" {
				load = append(load, func() {
					s.db.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id = ? AND created_at >= ?`, u.TenantID, core.StartOfWibDay(core.DayKey(now)).Unix()).Scan(&salesToday)
				})
			}
		}
		core.Par(load...)
		out["stores"], out["branch"], out["salesToday"] = stores, branch, salesToday
		if pendingPay != nil {
			out["pendingPay"] = pendingPay
		}
		if u.Locked {
			out["subscription"] = s.subscriptionData(u.TenantID, core.Can(u.Role, core.PermSettingsManage), now)
		}
		return out, nil
	})

	page("dashboard", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermDashboardView); err != nil {
			return nil, err
		}
		s, u, now := p.s, p.U, p.Now
		if core.IsQueueOnly(u.BusinessType) {
			return s.queueDashboardData(u, now)
		}
		var d core.Dashboard
		var highlights []core.Highlight
		var attention []gin.H
		var beta any
		var unread int
		core.Par(func() { d = s.store.DashboardSummary(u.TenantID, now) },
			func() { highlights = s.store.TypeHighlights(u.TenantID, u.BusinessType, now) },
			func() { attention = s.dashboardAttention(u) },
			func() {
				s.db.QueryRow(`SELECT count(*) FROM (SELECT 1 FROM notifications WHERE tenant_id = ? AND read_at IS NULL LIMIT 5)`, u.TenantID).Scan(&unread)
				beta = s.betaFor(u)
			})
		d.Highlights = highlights
		return gin.H{"queueOnly": false, "summary": d, "unread": unread, "hour": now.In(core.WIB).Hour(), "attention": attention, "beta": beta}, nil
	})
}

func (s *Server) queueDashboardData(u *core.CurrentUser, now time.Time) (any, error) {
	b, err := s.store.BoardFor(u.TenantID, now)
	if err != nil {
		return nil, err
	}
	var key any
	if st, ok := b["settings"].(core.QueueSettings); ok && st.Enabled {
		key = s.store.EnsureQueueKey(u.TenantID)
	}
	return gin.H{"queueOnly": true, "board": b, "today": s.store.QueueReport(u.TenantID, core.QueueRangeOf("1", "", "", now)),
		"week": s.store.QueueReport(u.TenantID, core.QueueRangeOf("7", "", "", now)), "key": key, "hour": now.In(core.WIB).Hour()}, nil
}

func init() {
	// Halaman masuk/daftar/lupa password: pengguna yang sudah masuk diarahkan ke halaman awalnya.
	publicPage("auth", func(p *pageCtx) (any, error) {
		if p.U != nil {
			return nil, pageRedirect(core.HomeFor(p.U.Role))
		}
		return gin.H{"brand": p.s.store.Brand(), "registrationOpen": core.RegistrationOpen(), "emailFlows": core.EmailFlowsEnabled(), "appsAvailable": core.AppsAvailable(),
			"betaOpen": p.s.store.BetaConfig().Enabled}, nil
	})
}

// dashboardAttention: hal yang perlu ditindak (piutang dan hutang lewat tempo, barang kedaluwarsa). Hanya yang ada isinya
// dan boleh dilihat peran ini.
func (s *Server) dashboardAttention(u *core.CurrentUser) []gin.H {
	out := []gin.H{}
	add := func(key, label, value, hint, tone, href string) {
		out = append(out, gin.H{"key": key, "label": label, "value": value, "hint": hint, "tone": tone, "href": href})
	}
	plural := func(n int, unit string) string { return strconv.Itoa(n) + " " + unit }
	// Angkanya dibaca bersamaan dulu, lalu disusun dengan urutan tetap di bawah.
	stock := core.UserCan(u, core.PermStockManage)
	var recv core.ReceivableSummary
	var pay core.PayableSummary
	var batch core.BatchSummary
	var offline, neg int
	var errRecv, errPay, errBatch error
	load := []func(){}
	if core.UserCan(u, core.PermSalesView) && core.IsMenuVisible(u.BusinessType, "/receivables") {
		load = append(load, func() { _, recv, errRecv = s.store.Receivables(u, "", "", "", 1) })
	}
	if stock && core.IsMenuVisible(u.BusinessType, "/purchases") {
		load = append(load, func() { _, pay, errPay = s.store.Purchases(u.TenantID, "due", "", 1) })
	}
	if core.UserCan(u, core.PermUsersManage) {
		load = append(load, func() { offline = s.store.OfflineApprovals(u.TenantID, core.Now().AddDate(0, 0, -7)) })
	}
	if stock {
		// Stok minus (penjualan offline atau toko yang mengizinkan stok minus): ingatkan input barang masuk/opname.
		load = append(load, func() {
			_ = s.db.QueryRow(`SELECT count(*) FROM products WHERE tenant_id = ? AND active = 1 AND deleted_at IS NULL AND product_type != 'SERVICE' AND stock < 0`, u.TenantID).Scan(&neg)
		})
	}
	if stock && core.IsMenuVisible(u.BusinessType, "/expiry") {
		load = append(load, func() { _, batch, errBatch = s.store.Batches(u.TenantID, "expired", "") })
	}
	core.Par(load...)
	if sum := recv; errRecv == nil && sum.Total > 0 {
		if sum.Overdue > 0 {
			add("recv-overdue", "Piutang lewat jatuh tempo", core.FormatRupiah(float64(sum.Overdue)), plural(sum.OverdueCount, "nota perlu ditagih"), "coral", "/receivables?status=overdue")
		}
		add("recv", "Piutang belum lunas", core.FormatRupiah(float64(sum.Total)), plural(sum.Count, "nota tempo"), "white", "/receivables")
	}
	if sum := pay; errPay == nil && sum.Total > 0 {
		if sum.Overdue > 0 {
			add("pay-overdue", "Hutang pemasok lewat tempo", core.FormatRupiah(float64(sum.Overdue)), plural(sum.OverdueCount, "pembelian harus dibayar"), "coral", "/purchases?status=overdue")
		}
		add("pay", "Hutang pemasok", core.FormatRupiah(float64(sum.Total)), plural(sum.Count, "pembelian belum lunas"), "white", "/purchases?status=due")
	}
	if n := offline; n > 0 {
		add("offline-approval", "Persetujuan offline", plural(n, "transaksi"), "7 hari terakhir, PIN tidak diperiksa server, tinjau di Riwayat perubahan", "yellow", "/audit")
	}
	if neg > 0 {
		add("stock-negative", "Stok minus", plural(neg, "produk"), "input barang masuk atau stok opname supaya stok kembali benar", "coral", "/stock")
	}
	if sum := batch; errBatch == nil {
		if sum.Expired > 0 {
			add("expired", "Sudah kedaluwarsa", plural(sum.Expired, "batch"), "nilai modal "+core.FormatRupiah(float64(sum.ExpiredValue))+", keluarkan dari stok", "coral", "/expiry?filter=expired")
		}
		if sum.Soon > 0 {
			add("soon", "Kedaluwarsa dalam 90 hari", plural(sum.Soon, "batch"), "nilai modal "+core.FormatRupiah(float64(sum.SoonValue)), "yellow", "/expiry?filter=90")
		}
	}
	return out
}

// betaFor: kartu "Ikut uji coba aplikasi Android" di dashboard. Hanya untuk pemilik/admin toko, dan hanya selama
// Super Admin membuka programnya.
func (s *Server) betaFor(u *core.CurrentUser) any {
	if u.Role != "OWNER" && u.Role != "ADMIN" {
		return nil
	}
	if st := s.store.BetaStatus(u.TenantID); st != nil {
		return st
	}
	return nil
}
