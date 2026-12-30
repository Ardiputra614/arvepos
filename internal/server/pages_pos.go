package server

import (
	"database/sql"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Data layar kasir (padanan app/(app)/pos/page.tsx).
func init() {
	page("pos", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermPosUse); err != nil {
			return nil, err
		}
		u, s := p.U, p.s
		if core.IsQueueOnly(u.BusinessType) {
			return nil, pageRedirect("/queue")
		}
		var queueTicket any
		if id := p.Q("antrean"); id != "" {
			if t := s.store.TicketByID(u.TenantID, id); t != nil && t.SaleID == nil && t.Status != "BATAL" {
				cust := t.CustomerID
				if cust == nil && t.Phone != nil {
					rows, err := s.db.Query(`SELECT id, phone FROM customers WHERE tenant_id = ?`, u.TenantID)
					if err == nil {
						for rows.Next() {
							var cid string
							var phone sql.NullString
							if rows.Scan(&cid, &phone) == nil && phone.Valid {
								ph := phone.String
								if n := core.NormalizePhone(&ph); n != nil && *n == *t.Phone {
									c := cid
									cust = &c
									break
								}
							}
						}
						rows.Close()
					}
				}
				queueTicket = gin.H{"id": t.ID, "label": core.TicketLabel(t.Prefix, t.Number), "customerName": t.CustomerName, "vehiclePlate": t.VehiclePlate, "staff": t.Staff, "customerId": cust}
			}
		}
		type prod struct {
			m      gin.H
			id     string
			parent *string
		}
		var list []prod
		ids := map[string]bool{}
		var units map[string][]core.ProductUnit
		var allGroups map[string][]string
		var all []core.OptionGroup
		var customers, rx []map[string]any
		var promos []core.Promo
		var supervisors []core.Supervisor
		var topIDs []string
		var extra core.PosExtra
		var errProducts, errUnits error
		// Bagian-bagian ini tidak saling bergantung, jadi dibaca bersamaan (lihat core.Par).
		core.Par(func() {
			rows, err := s.db.Query(`SELECT p.id, p.name, p.sku, p.barcode, p.price, p.member_price, p.wholesale_price, p.stock, p.unit, p.product_type, p.decimal_stock,
			p.image_url, c.name, p.parent_id, p.variant_label, p.variant_options, p.has_variants FROM products p LEFT JOIN categories c ON p.category_id = c.id
			WHERE p.tenant_id = ? AND p.active = 1 ORDER BY p.name ASC`, u.TenantID)
			if err != nil {
				errProducts = err
				return
			}
			defer rows.Close()
			for rows.Next() {
				var id, name, sku, unit, ptype string
				var barcode, image, cat, parent, vlabel, vopts sql.NullString
				var price, member, wholesale, stock float64
				var decimal, hasVar bool
				if rows.Scan(&id, &name, &sku, &barcode, &price, &member, &wholesale, &stock, &unit, &ptype, &decimal, &image, &cat, &parent, &vlabel, &vopts, &hasVar) != nil {
					continue
				}
				attrs := []core.VariantAttr{}
				if hasVar {
					var raw *string
					if vopts.Valid {
						raw = &vopts.String
					}
					attrs = core.ParseVariantOptions(raw)
				}
				ids[id] = true
				var par *string
				if parent.Valid {
					v := parent.String
					par = &v
				}
				list = append(list, prod{id: id, parent: par, m: gin.H{"id": id, "name": name, "sku": sku, "barcode": nullStr(barcode), "price": price, "memberPrice": member,
					"wholesalePrice": wholesale, "stock": stock, "unit": unit, "productType": ptype, "decimalStock": decimal, "imageUrl": nullStr(image), "category": nullStr(cat),
					"parentId": par, "variantLabel": nullStr(vlabel), "hasVariants": hasVar, "variantAttrs": attrs}})
			}
		}, func() { units, errUnits = core.ListTenantProductUnits(s.db, u.TenantID) },
			func() { allGroups, _ = core.TenantProductGroupIDs(s.db, u.TenantID) },
			func() { all, _ = core.ListOptionGroups(s.db, u.TenantID) },
			func() {
				customers = s.store.Rows([]string{"id:s", "name:s", "customerType:s", "points:n", "phone:s", "address:s"}, `SELECT id, name, customer_type, points, phone, address FROM customers WHERE tenant_id = ? ORDER BY name ASC`, u.TenantID)
			},
			// Produk yang hanya boleh diserahkan dengan resep (apotek): kasir diminta mengisi data resep.
			func() {
				rx = s.store.Rows([]string{"id:s"}, `SELECT id FROM products WHERE tenant_id = ? AND active = 1 AND drug_class IN ('KERAS', 'PSIKOTROPIKA', 'NARKOTIKA')`, u.TenantID)
			},
			// Promo otomatis dan daftar supervisor (tanpa hash PIN).
			func() { promos = s.store.Promos(u.TenantID) },
			func() { supervisors = s.store.Supervisors(u.TenantID, false) },
			// Tab Terlaris dan isian khusus jenis usaha.
			func() { topIDs = s.store.OftenSold(u.TenantID, p.Now) },
			func() { extra = s.store.PosExtras(u, p.Now) })
		if errProducts != nil {
			return nil, errProducts
		}
		if errUnits != nil {
			return nil, errUnits
		}
		products := []gin.H{}
		groups := map[string][]string{}
		for _, x := range list {
			if x.parent != nil && !ids[*x.parent] {
				continue
			}
			products = append(products, x.m)
			if x.parent == nil {
				x.m["units"] = units[x.id]
				if g := allGroups[x.id]; g != nil {
					groups[x.id] = g
				}
			} else {
				x.m["units"] = []core.ProductUnit(nil)
			}
		}
		opt := []gin.H{}
		for _, g := range all {
			if !g.Active {
				continue
			}
			items := []gin.H{}
			for _, it := range g.Items {
				if it.Active {
					items = append(items, gin.H{"id": it.ID, "name": it.Name, "price": it.Price, "active": it.Active})
				}
			}
			if len(items) > 0 {
				opt = append(opt, gin.H{"id": g.ID, "name": g.Name, "minSelect": g.MinSelect, "maxSelect": g.MaxSelect, "active": g.Active, "items": items})
			}
		}
		if !s.store.EntitlementForTenant(u.TenantID, p.Now).FPriceTiers {
			for _, c := range customers {
				c["customerType"] = "GENERAL"
			}
		}
		rxIDs := []string{}
		for _, r := range rx {
			if id, ok := r["id"].(string); ok {
				rxIDs = append(rxIDs, id)
			}
		}
		return gin.H{"products": products, "optionGroups": opt, "productGroups": groups, "customers": customers, "queueTicket": queueTicket, "rxProductIds": rxIDs,
			// Pengaturan kasir: pembulatan, stok minus, PIN supervisor.
			"promos": promos, "pos": u.Pos, "supervisors": supervisors,
			"cashierMaxDiscount": u.Pos.CashierMax(),
			"topIds":             topIDs, "expiry": extra.Expiry, "staff": extra.Staff, "tickets": extra.Tickets, "drivers": extra.Drivers}, nil
	})
}

func nullStr(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}
