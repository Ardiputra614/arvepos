package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Halaman Super Admin.
func countMap(st *core.Store, q string) map[string]int64 {
	out := map[string]int64{}
	for _, r := range st.Rows([]string{"id:s", "n:n"}, q) {
		if id, ok := r["id"].(string); ok {
			out[id] = int64(toF(r["n"]))
		}
	}
	return out
}

func readBackupStatus() any {
	dir := os.Getenv("BACKUP_DIR")
	if dir == "" {
		dir = "./backups"
	}
	b, err := os.ReadFile(filepath.Join(dir, "status.json"))
	if err != nil {
		return nil
	}
	var v map[string]any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	return v
}

func init() {
	page("admin", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPlatformManage); err != nil {
			return nil, err
		}
		st := p.s.store
		plans, _ := st.ListPlans(false)
		planList := []gin.H{}
		for _, pl := range plans {
			planList = append(planList, gin.H{"code": pl.Code, "name": pl.Name, "active": pl.Active, "isFree": pl.IsFree})
		}
		rows, err := p.s.db.Query(`SELECT id FROM tenants WHERE slug <> ? ORDER BY created_at DESC`, core.PlatformSlug)
		if err != nil {
			return nil, err
		}
		var ids []string
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		// Owner per toko untuk pencarian (nama/email owner) di Kelola toko.
		owners := map[string]string{}
		for _, r := range st.Rows([]string{"tenantId:s", "name:s", "email:s"}, `SELECT tenant_id, name, email FROM users WHERE role = 'OWNER' AND tenant_id IS NOT NULL ORDER BY created_at`) {
			id, _ := r["tenantId"].(string)
			name, _ := r["name"].(string)
			email, _ := r["email"].(string)
			if _, ok := owners[id]; !ok {
				owners[id] = strings.TrimSpace(name + " · " + email)
			}
		}
		tenants := []gin.H{}
		for _, id := range ids {
			t, _ := st.Tenant(id)
			if t == nil {
				continue
			}
			row := gin.H{"id": t.ID, "name": t.Name, "slug": t.Slug, "businessType": t.BusinessType, "status": t.Status, "plan": t.Plan, "planCode": t.PlanCode,
				"planExpiresAt": jsTime(t.PlanExpiresAt), "branchQuota": t.BranchQuota, "parentTenantId": t.ParentTenantID, "createdAt": core.JSTime(t.CreatedAt), "access": nil,
				"phone": t.Phone, "owner": owners[t.ID]}
			if t.ParentTenantID == nil {
				row["access"] = accessJSON(core.AccessOf(t, p.Now))
			}
			tenants = append(tenants, row)
		}
		var revenue int64
		p.s.db.QueryRow(`SELECT coalesce(sum(amount), 0) FROM payments WHERE status = 'PAID'`).Scan(&revenue)
		return gin.H{
			"plans": planList, "tenants": tenants, "brand": st.Brand(), "imageUploadEnabled": core.ImageUploadEnabled(), "revenue": revenue, "now": core.JSTime(p.Now),
			"users":    countMap(st, `SELECT tenant_id, count(*) FROM users GROUP BY tenant_id`),
			"products": countMap(st, `SELECT tenant_id, count(*) FROM products WHERE deleted_at IS NULL GROUP BY tenant_id`),
			"sales":    countMap(st, `SELECT tenant_id, count(*) FROM sales WHERE status = 'PAID' GROUP BY tenant_id`),
			"recentPayments": st.Rows([]string{"id:s", "plan:s", "months:n", "branches:n", "amount:n", "status:s", "createdAt:t", "paidAt:t", "trxId:s", "tenantName:s"},
				`SELECT p.id, p.plan, p.months, p.branches, p.amount, p.status, p.created_at, p.paid_at, p.trx_id, t.name FROM payments p JOIN tenants t ON p.tenant_id = t.id
				ORDER BY p.created_at DESC LIMIT 20`),
			"deletions": st.Rows([]string{"id:s", "tenantName:s", "ownerEmail:s", "branchCount:n", "reason:s", "createdAt:t"},
				`SELECT id, tenant_name, owner_email, branch_count, reason, created_at FROM tenant_deletions ORDER BY created_at DESC LIMIT 20`),
			"backup": readBackupStatus(),
		}, nil
	})
}

func init() {
	admin := func(name string, fn pageFn) {
		page(name, func(p *pageCtx) (any, error) {
			if err := p.requirePerm(core.PermPlatformManage); err != nil {
				return nil, err
			}
			return fn(p)
		})
	}
	admin("admin-ai", func(p *pageCtx) (any, error) {
		var cfg any
		if c := core.AIConf(); c != nil {
			// Kunci API tidak pernah dikirim ke browser, hanya keterangan terisi atau tidak.
			cfg = gin.H{"baseUrl": c.BaseURL, "model": c.Model, "apiKey": c.APIKey != ""}
		}
		return gin.H{"cfg": cfg, "settings": p.s.store.AISettings(), "stats": p.s.store.AIStats(p.Now)}, nil
	})
	admin("admin-guide", func(p *pageCtx) (any, error) {
		g := p.s.store.Guide()
		g.SeenDefaults = nil
		return gin.H{"guide": g, "uploadEnabled": core.ImageUploadEnabled(), "brandName": p.s.store.Brand().Name}, nil
	})
	admin("admin-landing", func(p *pageCtx) (any, error) {
		plans, _ := p.s.store.ListPlans(true)
		return gin.H{"landing": jsonRaw(core.OrderedJSON(core.LandingSchema, p.s.store.Landing())), "uploadEnabled": core.ImageUploadEnabled(), "planCount": len(plans)}, nil
	})
	admin("admin-paket", func(p *pageCtx) (any, error) {
		plans, _ := p.s.store.ListPlans(false)
		usage := map[string]int64{}
		for _, r := range p.s.store.Rows([]string{"code:s", "n:n"}, `SELECT plan_code, count(*) FROM tenants WHERE plan = 'pro' AND parent_tenant_id IS NULL GROUP BY plan_code`) {
			if c, ok := r["code"].(string); ok {
				usage[c] = int64(toF(r["n"]))
			}
		}
		list := []any{}
		for _, pl := range plans {
			list = append(list, planFull(pl))
		}
		playProducts := []any{}
		for _, pl := range plans {
			if !pl.IsFree {
				playProducts = append(playProducts, gin.H{"code": pl.Code, "name": pl.Name,
					"productId": p.s.store.PlayProductID(pl.Code), "default": core.DefaultPlayProductID(pl.Code)})
			}
		}
		return gin.H{"playProducts": playProducts, "plans": list, "usage": usage, "trialDays": p.s.store.TrialDays(), "trialMin": core.MinTrialDays, "trialMax": core.MaxTrialDays,
			"playPurchaseInfo": p.s.store.PlayPurchaseInfo(), "purchaseSite": core.PurchaseSite(),
			"playBilling": p.s.store.PlayBillingOn(), "playBillingReady": core.PlayBillingConfigured()}, nil
	})
	admin("admin-sosmed", func(p *pageCtx) (any, error) {
		return gin.H{"status": core.SocialStatus()}, nil
	})
	admin("admin-whatsapp", func(p *pageCtx) (any, error) {
		var cfg, status any
		if base, _, ok := core.WaConfigured(); ok {
			cfg = gin.H{"url": base}
			if st := core.WaStatus(); st != nil {
				status = st
			}
		}
		return gin.H{"cfg": cfg, "status": status, "settings": p.s.store.WaSettings()}, nil
	})
}

func jsonRaw(s string) json.RawMessage { return json.RawMessage(s) }

// planFull: semua kolom paket untuk editor paket (padanan baris tabel plans).
func planFull(p core.Plan) gin.H {
	return gin.H{"code": p.Code, "name": p.Name, "tagline": p.Tagline, "priceMonthly": p.PriceMonthly, "yearlyDiscount": p.YearlyDiscount, "maxUsers": p.MaxUsers,
		"maxProducts": p.MaxProducts, "maxBranches": p.MaxBranches, "fPriceTiers": p.FPriceTiers, "fVariants": p.FVariants, "fOptions": p.FOptions, "fMaterials": p.FMaterials,
		"fQueue": p.FQueue, "fApi": p.FApi, "fGroupReport": p.FGroupReport, "maxSalesPerDay": p.MaxSalesPerDay, "reportDays": p.ReportDays, "receiptBranding": p.ReceiptBranding,
		"isFree": p.IsFree, "highlight": p.Highlight, "active": p.Active, "sort": p.Sort}
}

func init() {
	page("admin-penguji", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPlatformManage); err != nil {
			return nil, err
		}
		return gin.H{"config": p.s.store.BetaConfig(), "testers": p.s.store.BetaTesters()}, nil
	})
	page("admin-topup", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPlatformManage); err != nil {
			return nil, err
		}
		st := p.s.store
		configured := core.VipConfigured()
		var bal any
		if configured {
			bal = st.ProviderBalance()
		}
		return gin.H{"s": st.PlatformTopup(), "configured": configured, "checkedAt": core.JSTime(p.Now), "bal": bal, "o": st.PlatformTopupOverview()}, nil
	})
}

func init() {
	page("admin-topup-produk", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPlatformManage); err != nil {
			return nil, err
		}
		st := p.s.store
		s := st.PlatformTopup()
		out := gin.H{"s": s, "catalog": []any{}, "error": nil, "synced": nil}
		cat, err := st.FetchCatalog(s.ServiceInputs, st.BalanceGuardFor(s, p.Now))
		if err != nil {
			out["error"] = err.Error()
			return out, nil
		}
		list := []gin.H{}
		for _, c := range cat {
			prods := []gin.H{}
			for _, pr := range c.Products {
				prods = append(prods, gin.H{"sku": pr.SKU, "name": pr.Name, "category": pr.Category, "brand": pr.Brand, "type": pr.Type, "price": pr.Price,
					"available": pr.Available, "reason": pr.Reason, "cut_off": pr.CutOff})
			}
			list = append(list, gin.H{"slug": c.Slug, "name": c.Name, "category": nilIfEmpty(c.Category), "logo": nil, "active": c.Active, "kind": c.Kind, "input": c.Input, "products": prods})
		}
		out["catalog"], out["synced"] = list, jsTime(st.LastCatalogSync())
		return out, nil
	})
}
