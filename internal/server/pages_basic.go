package server

import (
	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Data halaman sederhana: notifikasi, kategori, bahan, operasional, pelanggan, pengguna, riwayat, stok, akun, catatan.

func init() {
	page("notifications", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermDashboardView); err != nil {
			return nil, err
		}
		return gin.H{"rows": p.s.store.Rows([]string{"id:s", "title:s", "message:s", "readAt:t"},
			`SELECT id, title, message, read_at FROM notifications WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 50`, p.U.TenantID)}, nil
	})
	page("categories", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermProductsManage); err != nil {
			return nil, err
		}
		return gin.H{"rows": p.s.store.Rows([]string{"id:s", "name:s", "description:s", "products:n"},
			`SELECT c.id, c.name, m.description, (SELECT count(*) FROM products p WHERE p.category_id = c.id AND p.parent_id IS NULL AND p.deleted_at IS NULL)
			FROM categories c LEFT JOIN categories_meta m ON m.category_id = c.id WHERE c.tenant_id = ? ORDER BY c.name ASC`, p.U.TenantID)}, nil
	})
	page("materials", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermStockManage); err != nil {
			return nil, err
		}
		st, t := p.s.store, p.U.TenantID
		return parMap(map[string]func() any{
			"suppliers": func() any {
				return st.Rows([]string{"id:s", "name:s"}, `SELECT id, name FROM suppliers WHERE tenant_id = ? ORDER BY name ASC`, t)
			},
			"materials": func() any {
				return st.Rows([]string{"id:s", "sku:s", "name:s", "stock:n"}, `SELECT id, sku, name, stock FROM materials WHERE tenant_id = ? ORDER BY name ASC`, t)
			},
			"products": func() any {
				return st.Rows([]string{"id:s", "sku:s", "name:s"}, `SELECT id, sku, name FROM products WHERE tenant_id = ? AND active = 1 AND has_variants = 0 ORDER BY name ASC`, t)
			},
			"recipes": func() any {
				return st.Rows([]string{"id:s", "product:s", "material:s", "qty:n"}, `SELECT r.id, p.name, m.name, r.qty_per_unit FROM recipes r JOIN products p ON r.product_id = p.id
				JOIN materials m ON r.material_id = m.id WHERE r.tenant_id = ?`, t)
			},
			"annual": func() any {
				return st.Rows([]string{"year:s", "cost:n", "qty:n"}, `SELECT strftime('%Y', datetime(purchased_at, 'unixepoch', '+7 hours')), coalesce(sum(total_cost), 0), coalesce(sum(qty), 0)
				FROM material_purchases WHERE tenant_id = ? GROUP BY strftime('%Y', datetime(purchased_at, 'unixepoch', '+7 hours')) ORDER BY 1 DESC`, t)
			},
			"year": func() any { return p.Now.Year() },
		}), nil
	})
	page("operations", func(p *pageCtx) (any, error) {
		u, st := p.U, p.s.store
		all := core.Can(u.Role, core.PermDashboardView)
		canShift := core.Can(u.Role, core.PermPosUse)
		canSupplier := all && core.Can(u.Role, core.PermProductsManage)
		canExpense := all && core.Can(u.Role, core.PermSettingsManage)
		if !all && !canShift {
			return nil, pageRedirect(core.HomeFor(u.Role))
		}
		where, args := `s.tenant_id = ?`, []any{u.TenantID}
		if !all {
			where += ` AND s.user_id = ?`
			args = append(args, u.ID)
		}
		load := map[string]func() any{"shifts": func() any {
			return st.Rows([]string{"id:s", "userId:s", "openedAt:t", "closedAt:t", "openingCash:n", "closingCash:n", "difference:n", "userName:s"},
				`SELECT s.id, s.user_id, s.opened_at, s.closed_at, s.opening_cash, s.closing_cash, s.difference, us.name FROM cashier_shifts s
				JOIN users us ON us.id = s.user_id WHERE `+where+` ORDER BY s.opened_at DESC LIMIT 20`, args...)
		}}
		// Rincian shift yang sedang dibuka akun ini (laci kasir, kas masuk/keluar, per metode bayar).
		if canShift {
			load["current"] = func() any {
				if rep, _ := st.ShiftReportFor(u, ""); rep != nil {
					return rep.JSON()
				}
				return nil
			}
		}
		if canSupplier {
			load["suppliers"] = func() any {
				return st.Rows([]string{"id:s", "name:s", "phone:s"}, `SELECT id, name, phone FROM suppliers WHERE tenant_id = ? ORDER BY name`, u.TenantID)
			}
		}
		if canExpense {
			load["expenses"] = func() any {
				return st.Rows([]string{"id:s", "category:s", "note:s", "amount:n"}, `SELECT id, category, note, amount FROM expenses WHERE tenant_id = ? ORDER BY expense_at DESC LIMIT 20`, u.TenantID)
			}
		}
		out := gin.H{"all": all, "canShift": canShift, "canSupplier": canSupplier, "canExpense": canExpense, "suppliers": []any{}, "expenses": []any{}, "current": nil}
		for k, v := range parMap(load) {
			out[k] = v
		}
		return out, nil
	})
	page("customers", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermCustomersManage); err != nil {
			return nil, err
		}
		return gin.H{"rows": p.s.store.Rows([]string{"id:s", "name:s", "customerType:s", "points:n", "phone:s", "email:s", "visits:n", "spent:n", "address:s", "due:n"},
			`SELECT c.id, c.name, c.customer_type, c.points, c.phone, c.email, count(case when s.status = 'PAID' then 1 end),
			coalesce(sum(case when s.status = 'PAID' then s.total end), 0), c.address, coalesce(sum(case when s.status = 'PAID' then s.due_amount end), 0) FROM customers c LEFT JOIN sales s ON s.customer_id = c.id
			WHERE c.tenant_id = ? GROUP BY c.id ORDER BY c.name ASC`, p.U.TenantID)}, nil
	})
	page("users", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermUsersManage); err != nil {
			return nil, err
		}
		return gin.H{"roles": core.AssignableRoles(p.U.Role), "rows": p.s.store.Rows([]string{"id:s", "name:s", "email:s", "role:s", "active:b"},
			`SELECT id, name, email, role, active FROM users WHERE tenant_id = ? ORDER BY name ASC`, p.U.TenantID)}, nil
	})
	page("audit", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermUsersManage); err != nil {
			return nil, err
		}
		return gin.H{"rows": p.s.store.Rows([]string{"id:s", "action:s", "detail:s", "createdAt:t", "userName:s"},
			`SELECT a.id, a.action, a.detail, a.created_at, us.name FROM audit_logs a LEFT JOIN users us ON a.user_id = us.id
			WHERE a.tenant_id = ? ORDER BY a.created_at DESC LIMIT 300`, p.U.TenantID)}, nil
	})
	page("stock", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermStockManage); err != nil {
			return nil, err
		}
		st, t := p.s.store, p.U.TenantID
		var products, low, history []map[string]any
		var units map[string][]core.ProductUnit
		var err error
		core.Par(func() {
			products = st.Rows([]string{"id:s", "name:s", "sku:s", "stock:n", "barcode:s", "unit:s", "decimalStock:b"}, `SELECT id, name, sku, stock, barcode, unit, decimal_stock
			FROM products WHERE tenant_id = ? AND active = 1 AND has_variants = 0 AND product_type = 'PRODUCT' ORDER BY name ASC`, t)
		}, func() { units, err = core.ListTenantProductUnits(p.s.db, t) }, func() {
			low = st.Rows([]string{"id:s", "name:s", "stock:n", "minStock:n"}, `SELECT id, name, stock, min_stock FROM products WHERE tenant_id = ? AND active = 1 AND has_variants = 0
				AND product_type = 'PRODUCT' AND stock <= min_stock ORDER BY stock ASC`, t)
		}, func() {
			history = st.Rows([]string{"id:s", "type:s", "qty:n", "note:s", "createdAt:t", "product:s", "user:s"},
				`SELECT m.id, m.type, m.qty, m.note, m.created_at, p.name, us.name FROM stock_movements m JOIN products p ON m.product_id = p.id
				JOIN users us ON m.user_id = us.id WHERE m.tenant_id = ? ORDER BY m.created_at DESC, m.rowid DESC LIMIT 30`, t)
		})
		if err != nil {
			return nil, err
		}
		for _, x := range products {
			x["units"] = units[x["id"].(string)]
		}
		return gin.H{"products": products, "low": low, "history": history}, nil
	})
	page("notes", func(p *pageCtx) (any, error) {
		only := p.Q("f")
		if only != "mine" && only != "team" {
			only = ""
		}
		return gin.H{"notes": p.s.store.ListNotes(p.U, p.Q("q"), only, 200, 0)}, nil
	})
	page("note", func(p *pageCtx) (any, error) {
		id := p.Q("id")
		if id == "new" {
			return gin.H{"note": nil, "now": core.JSTime(p.Now)}, nil
		}
		n := p.s.store.GetNote(p.U, id)
		if n == nil {
			return nil, pageRedirect("/404")
		}
		return gin.H{"note": n, "now": core.JSTime(p.Now)}, nil
	})
}
