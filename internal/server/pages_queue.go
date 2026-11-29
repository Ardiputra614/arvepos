package server

import (
	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Halaman antrean: papan, cetak tiket, poster QR, laporan, pengaturan, kios, dan halaman publik pelanggan/TV.
func init() {
	page("queue", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPosUse); err != nil {
			return nil, err
		}
		b, err := p.s.store.BoardFor(p.U.TenantID, p.Now)
		if err != nil {
			return nil, err
		}
		var key any
		if st, ok := b["settings"].(core.QueueSettings); ok && st.Enabled {
			key = p.s.store.EnsureQueueKey(p.U.TenantID)
		}
		return gin.H{"board": b, "key": key}, nil
	})
	page("queue-print", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPosUse); err != nil {
			return nil, err
		}
		t := p.s.store.TicketByID(p.U.TenantID, p.Q("id"))
		if t == nil {
			return nil, pageRedirect("/404")
		}
		tenant, _ := p.s.store.Tenant(p.U.TenantID)
		return gin.H{"ticket": core.TicketJSON(t), "tenant": gin.H{"name": tenant.Name, "businessType": tenant.BusinessType}, "base": publicBaseURL(p.c)}, nil
	})
	page("queue-poster", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSettingsManage); err != nil {
			return nil, err
		}
		tenant, _ := p.s.store.Tenant(p.U.TenantID)
		return gin.H{"name": tenant.Name, "key": p.s.store.EnsureQueueKey(p.U.TenantID), "base": publicBaseURL(p.c)}, nil
	})
	page("queue-report", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermDashboardView); err != nil {
			return nil, err
		}
		rng := core.QueueRangeOf(p.Q("range"), p.Q("from"), p.Q("to"), p.Now)
		return gin.H{"range": rng, "r": p.s.store.QueueReport(p.U.TenantID, rng)}, nil
	})
	page("queue-settings", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSettingsManage); err != nil {
			return nil, err
		}
		tenant, _ := p.s.store.Tenant(p.U.TenantID)
		return gin.H{"settings": p.s.store.QueueSettingsOf(tenant), "key": p.s.store.EnsureQueueKey(p.U.TenantID), "base": publicBaseURL(p.c), "businessType": tenant.BusinessType}, nil
	})
	page("kiosk", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPosUse); err != nil {
			return nil, err
		}
		tenant, _ := p.s.store.Tenant(p.U.TenantID)
		if !p.s.store.QueueSettingsOf(tenant).Enabled {
			return gin.H{"enabled": false}, nil
		}
		return gin.H{"enabled": true, "key": p.s.store.EnsureQueueKey(p.U.TenantID), "board": p.s.store.PublicBoard(tenant, p.Now)}, nil
	})
	publicPage("antrean", func(p *pageCtx) (any, error) {
		t := p.s.store.TenantByQueueKey(p.Q("key"))
		if t == nil {
			return nil, pageRedirect("/404")
		}
		return gin.H{"name": t.Name, "businessType": t.BusinessType, "board": p.s.store.PublicBoard(t, p.Now), "base": publicBaseURL(p.c)}, nil
	})
	publicPage("antrean-tiket", func(p *pageCtx) (any, error) {
		t := p.s.store.PublicTicket(p.Q("token"), p.Now)
		if t == nil {
			return nil, pageRedirect("/404")
		}
		return gin.H{"ticket": t}, nil
	})
}
