package server

import (
	"strings"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

func init() {
	// Daftar produk (padanan app/(app)/products/page.tsx). Pengelompokan varian dihitung di browser seperti versi Next.js.
	page("products", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermProductsView); err != nil {
			return nil, err
		}
		u, st := p.U, p.s.store
		q := strings.TrimSpace(p.Q("q"))
		where, args := "p.tenant_id = ? AND p.deleted_at IS NULL", []any{u.TenantID}
		if q != "" {
			where += " AND (lower(p.name) LIKE lower(?) OR lower(p.sku) LIKE lower(?) OR lower(p.barcode) LIKE lower(?))"
			like := "%" + q + "%"
			args = append(args, like, like, like)
		}
		spec := []string{"id:s", "sku:s", "barcode:s", "name:s", "price:n", "memberPrice:n", "wholesalePrice:n", "stock:n", "minStock:n", "active:b", "imageUrl:s", "category:s",
			"parentId:s", "variantLabel:s", "hasVariants:b", "variantOptions:s", "productType:s"}
		rows := st.Rows(spec, `SELECT p.id, p.sku, p.barcode, p.name, p.price, p.member_price, p.wholesale_price, p.stock, p.min_stock, p.active, p.image_url, c.name,
			p.parent_id, p.variant_label, p.has_variants, p.variant_options, p.product_type FROM products p LEFT JOIN categories c ON p.category_id = c.id
			WHERE `+where+` ORDER BY p.created_at DESC, p.rowid DESC`, args...)
		extra := []map[string]any{}
		if q != "" {
			ids, hasKids := map[string]bool{}, map[string]bool{}
			for _, r := range rows {
				ids[r["id"].(string)] = true
			}
			for _, r := range rows {
				if pid, ok := r["parentId"].(string); ok && ids[pid] {
					hasKids[pid] = true
				}
			}
			parents := []any{}
			for _, r := range rows {
				pid, _ := r["parentId"].(string)
				top := pid == "" || !ids[pid]
				if top && r["hasVariants"] == true && !hasKids[r["id"].(string)] {
					parents = append(parents, r["id"])
				}
			}
			if len(parents) > 0 {
				extra = st.Rows([]string{"id:s", "sku:s", "name:s", "price:n", "memberPrice:n", "wholesalePrice:n", "stock:n", "minStock:n", "active:b", "parentId:s", "variantLabel:s"},
					`SELECT id, sku, name, price, member_price, wholesale_price, stock, min_stock, active, parent_id, variant_label FROM products
					WHERE tenant_id = ? AND deleted_at IS NULL AND parent_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(parents)), ",")+`) ORDER BY name ASC`, append([]any{u.TenantID}, parents...)...)
			}
		}
		var one int
		hasGroups := p.s.db.QueryRow(`SELECT 1 FROM option_groups WHERE tenant_id = ? LIMIT 1`, u.TenantID).Scan(&one) == nil
		return gin.H{"rows": rows, "extra": extra, "hasOptionGroups": hasGroups}, nil
	})
}

func (s *Server) optionGroupsOf(tenantID string) []core.OptionGroup {
	g, _ := core.ListOptionGroups(s.db, tenantID)
	if g == nil {
		g = []core.OptionGroup{}
	}
	return g
}

func init() {
	page("product-form", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermProductsManage); err != nil {
			return nil, err
		}
		u, st := p.U, p.s.store
		cats := st.Rows([]string{"id:s", "name:s"}, `SELECT id, name FROM categories WHERE tenant_id = ?`, u.TenantID)
		out := gin.H{"categories": cats, "groups": p.s.optionGroupsOf(u.TenantID), "imageUploadEnabled": core.ImageUploadEnabled(), "product": nil}
		id := p.Q("id")
		if id == "" {
			return out, nil
		}
		prod := st.Rows([]string{"id:s", "sku:s", "name:s", "categoryId:s", "barcode:s", "description:s", "productType:s", "unit:s", "memberPrice:n", "wholesalePrice:n",
			"decimalStock:b", "price:n", "cost:n", "minStock:n", "active:b", "imageUrl:s", "parentId:s", "hasVariants:b", "variantOptions:s"},
			`SELECT id, sku, name, category_id, barcode, description, product_type, unit, member_price, wholesale_price, decimal_stock, price, cost, min_stock, active,
			image_url, parent_id, has_variants, variant_options FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, id, u.TenantID)
		if len(prod) == 0 {
			return nil, pageRedirect("/404")
		}
		pr := prod[0]
		units, err := core.ListProductUnits(p.s.db, u.TenantID, []string{id})
		if err != nil {
			return nil, err
		}
		pr["units"] = units[id]
		if dc := st.Rows([]string{"drugClass:s"}, `SELECT drug_class FROM products WHERE id = ? AND tenant_id = ?`, id, u.TenantID); len(dc) > 0 {
			pr["drugClass"] = dc[0]["drugClass"]
		}
		if par, ok := pr["parentId"].(string); ok && par != "" {
			return nil, pageRedirect("/products/" + par)
		}
		variants := []map[string]any{}
		if pr["hasVariants"] == true {
			variants = st.Rows([]string{"id:s", "variantLabel:s", "sku:s", "barcode:s", "price:n", "memberPrice:n", "wholesalePrice:n", "cost:n", "stock:n", "active:b"},
				`SELECT id, variant_label, sku, barcode, price, member_price, wholesale_price, cost, stock, active FROM products WHERE tenant_id = ? AND parent_id = ? ORDER BY created_at ASC`, u.TenantID, id)
		}
		groups, _ := core.ProductGroupIDs(p.s.db, u.TenantID, []string{id})
		sel := groups[id]
		if sel == nil {
			sel = []string{}
		}
		out["product"], out["variants"], out["selectedGroups"] = pr, variants, sel
		return out, nil
	})
	page("options", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermProductsManage); err != nil {
			return nil, err
		}
		usage := map[string]int64{}
		for _, r := range p.s.store.Rows([]string{"id:s", "n:n"}, `SELECT pog.group_id, count(*) FROM product_option_groups pog JOIN option_groups g ON g.id = pog.group_id
			WHERE g.tenant_id = ? GROUP BY pog.group_id`, p.U.TenantID) {
			usage[r["id"].(string)] = int64(toF(r["n"]))
		}
		return gin.H{"groups": p.s.optionGroupsOf(p.U.TenantID), "usage": usage}, nil
	})
}
