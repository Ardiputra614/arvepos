package server

import (
	"math"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Halaman topup kasir, saldo topup, dan struk topup.
func init() {
	page("topup", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPosUse); err != nil {
			return nil, err
		}
		u, st := p.U, p.s.store
		if !st.TopupOn() {
			return gin.H{"enabled": false}, nil
		}
		var catalogError any
		services, err := st.CatalogFor(u)
		if err != nil {
			catalogError, services = err.Error(), nil
		}
		days := core.JSNumberString(p.Q("hari"))
		if math.IsNaN(days) || days == 0 {
			days = 1
		}
		days = math.Min(math.Max(days, 1), 90)
		h := st.TopupHistory(u, int(days), "")
		showCost, _ := h["showCost"].(bool)
		company, _ := st.CompanyOf(u.TenantID)
		view := core.CatalogView(services, showCost)
		if view == nil {
			view = []core.TopupService{}
		}
		return gin.H{"enabled": true, "services": view, "catalogError": catalogError, "balance": st.DepositBalanceOf(u.TenantID), "showCost": showCost,
			"canManage": core.Can(u.Role, core.PermSettingsManage) && company != nil && company.ID == u.TenantID, "history": h["orders"], "summary": h["summary"]}, nil
	})
	page("topup-saldo", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSettingsManage); err != nil {
			return nil, err
		}
		u, st := p.U, p.s.store
		if !st.TopupOn() {
			return gin.H{"enabled": false}, nil
		}
		d, err := st.DepositOverview(u)
		if err != nil {
			return nil, err
		}
		services, err := st.CatalogFor(u)
		if err != nil || services == nil {
			services = []core.TopupService{}
		}
		return gin.H{"enabled": true, "d": d, "services": services, "slaDays": core.WithdrawSLADays}, nil
	})
	page("topup-order", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPosUse); err != nil {
			return nil, err
		}
		o := p.s.store.GetTopupOrder(p.U, p.Q("id"))
		if o == nil {
			return nil, pageRedirect("/404")
		}
		t, _ := p.s.store.Tenant(p.U.TenantID)
		return gin.H{"order": o, "shop": gin.H{"name": t.Name, "address": t.Address, "phone": t.Phone}}, nil
	})
}
