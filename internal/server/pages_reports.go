package server

import (
	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

func init() {
	// Laporan penjualan (padanan app/(app)/reports/page.tsx).
	page("reports", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermDashboardView); err != nil {
			return nil, err
		}
		u, st := p.U, p.s.store
		plan := st.EntitlementForTenant(u.TenantID, p.Now)
		rng := core.ResolveRange(p.Q("preset"), p.Q("from"), p.Q("to"), plan.ReportDays, p.Now)
		group := core.ResolveGroup(p.Q("group"), &rng)
		method := p.Q("method")
		if !salesMethods[method] {
			method = ""
		}
		var users []map[string]any
		var r core.SalesReport
		loadUsers := func() {
			users = st.Rows([]string{"id:s", "name:s"}, `SELECT id, name FROM users WHERE tenant_id = ? ORDER BY name ASC`, u.TenantID)
		}
		cashier := ""
		if p.Q("cashier") == "" {
			core.Par(loadUsers, func() { r = st.SalesReport(u.TenantID, rng, group, "", method) })
		} else {
			// Kasir yang diminta harus pengguna toko ini, jadi daftarnya dibaca dulu.
			loadUsers()
			for _, x := range users {
				if x["id"] == p.Q("cashier") {
					cashier = p.Q("cashier")
				}
			}
			r = st.SalesReport(u.TenantID, rng, group, cashier, method)
		}
		return gin.H{"range": gin.H{"preset": rng.Preset, "from": rng.From, "to": rng.To, "label": rng.Label, "limited": rng.Limited}, "groupBy": group, "method": nilIfEmpty(method),
			"cashierId": nilIfEmpty(cashier), "users": users, "r": r, "plan": gin.H{"name": plan.Name, "reportDays": plan.ReportDays}}, nil
	})
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
