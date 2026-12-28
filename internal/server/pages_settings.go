package server

import (
	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

func init() {
	// Pengaturan toko (padanan app/(app)/settings/page.tsx).
	page("settings", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSettingsManage); err != nil {
			return nil, err
		}
		u, st := p.U, p.s.store
		t, _ := st.Tenant(u.TenantID)
		if t == nil {
			return gin.H{"tenant": nil}, nil
		}
		var tokens []map[string]any
		var rawLogo *string
		var hasSample, hasPin bool
		var supervisors int
		core.Par(func() { rawLogo = st.LogoOf(t) }, func() { hasSample = st.HasSampleData(u.TenantID) }, func() { hasPin = st.HasPin(u.ID) },
			func() { supervisors = len(st.Supervisors(u.TenantID, false)) }, func() {
				tokens = st.Rows([]string{"id:s", "name:s", "deviceName:s", "createdAt:t", "lastUsedAt:t", "expiresAt:t"},
					`SELECT id, name, device_name, created_at, last_used_at, expires_at FROM api_tokens WHERE tenant_id = ? AND user_id = ? AND kind = 'DEVICE' AND revoked_at IS NULL AND expires_at > ?
			ORDER BY created_at DESC`, u.TenantID, u.ID, p.Now.Unix())
			})
		ent := st.EntitlementForTenant(t.ID, p.Now)
		var logo any
		if rawLogo != nil {
			if l := core.ParseReceiptLogo(*rawLogo); l != nil {
				logo = l.PNG
			}
		}
		return gin.H{
			"tenant": gin.H{"id": t.ID, "name": t.Name, "address": t.Address, "phone": t.Phone, "taxRate": t.TaxRate, "serviceRate": t.ServiceRate, "serviceLabel": t.ServiceLabel, "businessType": t.BusinessType,
				"provinceCode": t.ProvinceCode, "regencyCode": t.RegencyCode, "districtCode": t.DistrictCode, "receiptFooter": t.ReceiptFooter,
				"parentTenantId": t.ParentTenantID},
			"logoPng": logo, "logoAllowed": !ent.IsFree, "hasSampleData": hasSample, "appsAvailable": core.AppsAvailable(),
			"features": core.ParseFeatures(t.FeatureSettings, t.BusinessType), "defaults": core.DefaultFeatures(t.BusinessType),
			"planFlags": gin.H{"fPriceTiers": ent.FPriceTiers, "fVariants": ent.FVariants, "fOptions": ent.FOptions, "fMaterials": ent.FMaterials},
			"pos":       core.ParsePosSettings(t.PosSettings), "hasPin": hasPin, "supervisorCount": supervisors,
			"apiTokens": tokens,
		}, nil
	})
}

func init() {
	// Usaha & cabang (padanan app/(app)/stores/page.tsx), khusus Owner.
	page("stores", func(p *pageCtx) (any, error) {
		u, st := p.U, p.s.store
		if u.Role != "OWNER" {
			return nil, pageRedirect(core.HomeFor(u.Role))
		}
		company, _ := st.CompanyOf(u.TenantID)
		quota, used, groupReport := 1, 1, true
		var rows []map[string]any
		var totals map[string]int64
		core.Par(func() {
			rows, totals = st.GroupSummary(u.ID)
			check := make([]func(), len(rows))
			for i, r := range rows {
				check[i] = func() { r["allowed"] = st.BranchStatusOf(r["id"].(string), p.Now).Allowed }
			}
			core.Par(check...)
		}, func() {
			if company != nil {
				used = st.UsedQuota(company.ID)
			}
		})
		var groupPlan, companyInfo any
		if company != nil {
			quota = st.EffectiveQuota(company, p.Now)
			groupReport = st.EntitlementOf(company, p.Now).FGroupReport
			companyInfo = gin.H{"name": company.Name, "businessType": company.BusinessType}
		}
		if !groupReport {
			plans, _ := st.ListPlans(true)
			for _, pl := range plans {
				if pl.FGroupReport {
					groupPlan = pl.Name
					break
				}
			}
		}
		return gin.H{"rows": rows, "totals": totals, "company": companyInfo, "quota": quota, "used": used, "groupReport": groupReport, "groupPlan": groupPlan,
			"maxStores": core.MaxStoresPerOwner}, nil
	})
}
