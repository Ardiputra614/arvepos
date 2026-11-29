package server

import (
	"database/sql"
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
		"canPay": canPay, "configured": core.Ipaymu() != nil, "plans": plans, "currentCode": current, "months": core.MonthOptions, "maxBranches": core.MaxStoresPerOwner,
		"trialDays": core.TrialDays}
}

func init() {
	page("shell", func(p *pageCtx) (any, error) {
		s, u, now := p.s, p.U, p.Now
		super := u.Role == "SUPERADMIN"
		out := gin.H{"user": userJSON(u), "brand": s.store.Brand(), "queueEnabled": !super && s.queueEnabled(u.TenantID), "topupEnabled": !super && s.store.TopupOn(),
			"ai": nil, "stores": []core.StoreRef{}, "branch": nil, "access": nil, "pendingPay": nil, "pendingWithdrawals": nil, "salesToday": 0,
			"free": planMini(s.store.FreePlan()), "canPay": core.Can(u.Role, core.PermSettingsManage), "now": core.JSTime(now),
			"ipaymuSandbox": core.IpaymuSandbox() && (super || core.Can(u.Role, core.PermSettingsManage))}
		if s.store.AIEnabled() && !u.Locked && core.AIAllowedFor(u) {
			out["ai"] = gin.H{"name": s.store.AISettings().AssistantName}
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
		for _, st := range s.store.StoresFor(u.ID) {
			if st.Status == "active" {
				stores = append(stores, st)
			}
		}
		out["stores"] = stores
		out["branch"] = s.store.BranchStatusOf(u.TenantID, now)
		company, _ := s.store.CompanyOf(u.TenantID)
		if company != nil {
			a := core.AccessOf(company, now)
			out["access"] = accessJSON(a)
			if core.Can(u.Role, core.PermSettingsManage) && company.ID == u.TenantID {
				var id, plan string
				var months int
				var amount, created int64
				var url sql.NullString
				// Hanya tagihan yang belum lewat batas bayar iPaymu (tautan masih bisa dibuka).
				err := s.db.QueryRow(`SELECT id, plan, months, amount, payment_url, created_at FROM payments WHERE tenant_id = ? AND status = 'PENDING' AND created_at > ? ORDER BY created_at DESC LIMIT 1`,
					company.ID, now.Add(-core.PaymentExpire).Unix()).Scan(&id, &plan, &months, &amount, &url, &created)
				if err == nil && url.Valid && url.String != "" {
					name := plan
					if pl, _ := s.store.PlanByCode(plan); pl != nil {
						name = pl.Name
					}
					out["pendingPay"] = gin.H{"id": id, "plan": plan, "planName": name, "months": months, "amount": amount, "paymentUrl": url.String,
						"expiresAt": core.JSTime(core.PaymentExpiresAt(time.Unix(created, 0)))}
				}
			}
			if a.State == "free" {
				var n int
				s.db.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id = ? AND created_at >= ?`, u.TenantID, core.StartOfWibDay(core.DayKey(now)).Unix()).Scan(&n)
				out["salesToday"] = n
			}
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
		d := s.store.DashboardSummary(u.TenantID, now)
		d.Highlights = s.store.TypeHighlights(u.TenantID, u.BusinessType, now)
		var unread int
		s.db.QueryRow(`SELECT count(*) FROM (SELECT 1 FROM notifications WHERE tenant_id = ? AND read_at IS NULL LIMIT 5)`, u.TenantID).Scan(&unread)
		return gin.H{"queueOnly": false, "summary": d, "unread": unread, "hour": now.In(core.WIB).Hour()}, nil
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
		return gin.H{"brand": p.s.store.Brand(), "registrationOpen": core.RegistrationOpen(), "emailFlows": core.EmailFlowsEnabled(), "appsAvailable": core.AppsAvailable()}, nil
	})
}
