package server

import (
	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Halaman pembelian & hutang pemasok, kedaluwarsa (batch), dan buku resep.

// stockProducts: barang yang punya stok (bukan layanan, bukan induk varian) untuk form pembelian dan batch.
func stockProducts(p *pageCtx) []map[string]any {
	return p.s.store.Rows([]string{"id:s", "name:s", "sku:s", "unit:s", "cost:n", "stock:n", "decimalStock:b"},
		`SELECT id, name, sku, unit, cost, stock, decimal_stock FROM products WHERE tenant_id = ? AND deleted_at IS NULL AND active = 1 AND product_type <> 'SERVICE' AND has_variants = 0
		ORDER BY name ASC LIMIT 5000`, p.U.TenantID)
}

func init() {
	page("purchases", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermStockManage); err != nil {
			return nil, err
		}
		status := p.Q("status")
		var items []core.PurchaseRow
		var sum core.PayableSummary
		var products, suppliers []map[string]any
		var err error
		core.Par(func() { items, sum, err = p.s.store.Purchases(p.U.TenantID, status, p.Q("q"), 300) },
			func() { products = stockProducts(p) },
			func() {
				suppliers = p.s.store.Rows([]string{"id:s", "name:s"}, `SELECT id, name FROM suppliers WHERE tenant_id = ? AND active = 1 ORDER BY name ASC`, p.U.TenantID)
			})
		if err != nil {
			return nil, err
		}
		return gin.H{"items": items, "summary": sum, "status": status, "products": products, "suppliers": suppliers}, nil
	})
	page("purchase", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermStockManage); err != nil {
			return nil, err
		}
		d, ok := p.s.store.PurchaseDetail(p.U.TenantID, p.Q("id"))
		if !ok {
			return nil, pageRedirect("/404")
		}
		return d, nil
	})
	page("expiry", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermStockManage); err != nil {
			return nil, err
		}
		filter := p.Q("filter")
		var items []core.BatchRow
		var sum core.BatchSummary
		var products []map[string]any
		var err error
		core.Par(func() { items, sum, err = p.s.store.Batches(p.U.TenantID, filter, p.Q("q")) }, func() { products = stockProducts(p) })
		if err != nil {
			return nil, err
		}
		return gin.H{"items": items, "summary": sum, "filter": filter, "products": products}, nil
	})
	page("rx", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSalesView); err != nil {
			return nil, err
		}
		return gin.H{"items": p.s.store.PrescriptionSales(p.U.TenantID, p.Q("q"), 300)}, nil
	})
}
