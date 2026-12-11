package server

import (
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

func init() {
	// Promo toko/cabang: daftar, formulir, dan pemakaian bulan ini. Owner, Admin, Manager.
	page("promos", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSalesVoid); err != nil {
			return nil, err
		}
		u, s := p.U, p.s
		// Produk induk bervarian juga bisa dipilih: promonya berlaku untuk semua varian.
		rows, err := s.db.Query(`SELECT id, name, sku, price, unit, has_variants FROM products WHERE tenant_id = ? AND active = 1 ORDER BY name LIMIT 5000`, u.TenantID)
		if err != nil {
			return nil, err
		}
		products := []gin.H{}
		for rows.Next() {
			var id, name, sku, unit string
			var price int64
			var hasVariants bool
			if rows.Scan(&id, &name, &sku, &price, &unit, &hasVariants) == nil {
				if hasVariants {
					name += " (semua varian)"
				}
				products = append(products, gin.H{"id": id, "name": name, "sku": sku, "price": price, "unit": unit, "cost": 0, "stock": 0, "decimalStock": false})
			}
		}
		rows.Close()
		now := core.Now().In(core.WIB)
		from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, core.WIB)
		return gin.H{"promos": s.store.Promos(u.TenantID), "products": products, "usage": s.store.PromoUsageBetween(u.TenantID, from, from.AddDate(0, 1, 0)),
			"monthLabel": core.MonthLabel(from)}, nil
	})
}
