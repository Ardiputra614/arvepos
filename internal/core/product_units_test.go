package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"posgo/internal/db"
)

func TestProductUnitsShareStockAndPreserveHistory(t *testing.T) {
	testProductUnits(t, filepath.Join(t.TempDir(), "pos.db"))
}

func TestPostgresProductUnitsShareStockAndPreserveHistory(t *testing.T) {
	dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set ARVEPOS_TEST_POSTGRES_URL to a disposable empty database")
	}
	testProductUnits(t, dsn)
}

func testProductUnits(t *testing.T, database string) {
	t.Helper()
	d, err := db.Open(database)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Store{DB: d}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, name, slug) VALUES ('t', 'Toko', 'test'), ('other', 'Toko 2', 'other')`)
	exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES ('u', 't', 'Owner', 'owner@unit.test', '', 'OWNER')`)
	exec(`INSERT INTO customers (id, tenant_id, name, customer_type) VALUES ('w', 't', 'Grosir', 'WHOLESALE')`)
	actor := &CurrentUser{ID: "u", TenantID: "t", Role: "OWNER"}
	save := func(f Form) {
		t.Helper()
		if _, err := actSaveProduct(ActionCtx{Store: s, User: actor}, f); err != nil {
			t.Fatal(err)
		}
	}
	f := Form{
		"sku": "BASE", "name": "Susu", "unit": "pcs", "price": "3000", "memberPrice": "2900",
		"wholesalePrice": "2700", "stock": "100", "cost": "1500", "active": "on",
		"units": `[{"name":"Pack","factor":10,"barcode":"PACK","wholesalePrice":25000},
			{"name":"Dus","factor":40,"barcode":"DUS","price":110000,"wholesalePrice":100000}]`,
	}
	save(f)
	var pid string
	if err := d.QueryRow(`SELECT id FROM products WHERE tenant_id = 't' AND sku = 'BASE'`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	active := func() []ProductUnit {
		t.Helper()
		units, err := ListProductUnits(d, "t", []string{pid})
		if err != nil {
			t.Fatal(err)
		}
		return units[pid]
	}
	units := active()
	if len(units) != 2 || units[0].effectivePrice != 30000 || units[0].effectiveMember != 29000 || units[1].effectiveWholesale != 100000 {
		t.Fatalf("harga satuan: %+v", units)
	}
	pack, box := units[0], units[1]
	if _, err := actSaveProduct(ActionCtx{Store: s, User: actor}, Form{"sku": "OTHER", "name": "Lain", "barcode": "DUS", "price": "1"}); err == nil {
		t.Fatal("barcode kemasan tidak boleh dipakai produk dasar")
	}

	stock := func(want float64) {
		t.Helper()
		var got float64
		if err := d.QueryRow(`SELECT stock FROM products WHERE id = ?`, pid).Scan(&got); err != nil || got != want {
			t.Fatalf("stok = %v, ingin %v, err = %v", got, want, err)
		}
	}
	paid := float64(300000)
	wholesale := "w"
	in := CheckoutInput{PaymentMethod: "CASH", Paid: &paid, CustomerID: &wholesale, Items: []CheckoutItem{
		{ProductID: pid, Qty: 3},
		{ProductID: pid, Qty: 1, UnitID: pack.ID},
		{ProductID: pid, Qty: 2, UnitID: box.ID},
	}}
	res, err := s.Checkout(actor, in, nil)
	if err != nil || res.Total != 233100 {
		t.Fatalf("penjualan: %+v, %v", res, err)
	}
	stock(7)
	var cogs, profit int64
	if err := d.QueryRow(`SELECT cogs, gross_profit FROM sales WHERE id = ?`, res.SaleID).Scan(&cogs, &profit); err != nil || cogs != 139500 || profit != 93600 {
		t.Fatalf("cogs=%d profit=%d err=%v", cogs, profit, err)
	}
	receipt, err := s.ReceiptFor(actor, res.SaleID)
	if err != nil || receipt == nil || len(receipt.Items) != 3 || receipt.Items[2].Unit != "Dus" ||
		!strings.Contains(ReceiptText(*receipt, 80), "2 Dus x") {
		t.Fatalf("struk: %+v, %v", receipt, err)
	}
	in.Items = []CheckoutItem{{ProductID: pid, Qty: 1, UnitID: pack.ID}}
	if _, err := s.Checkout(actor, in, nil); err == nil {
		t.Fatal("stok 7 tidak boleh menjual satu pack isi 10")
	}

	at := Now().UTC()
	f["id"], f["price"] = pid, "3600"
	f["units"] = JSONStringify([]ProductUnit{{ID: pack.ID, Name: "Pack", Factor: 12, Barcode: "PACK"}, box})
	save(f)
	if current := active()[0]; current.ID == pack.ID || current.Factor != 12 || current.effectivePrice != 43200 {
		t.Fatalf("revisi Pack: %+v", current)
	}

	adj := StockAdjustmentOptions{UnitID: pack.ID, ClientRef: "restock-1", OfflineAt: &at}
	for range 2 {
		if _, err := s.AdjustStock(actor, pid, "RESTOCK", 2, "Supplier", adj); err != nil {
			t.Fatal(err)
		}
	}
	stock(27)

	in.CustomerID = nil
	in.Offline = &OfflineInfo{CreatedAt: at.Format(time.RFC3339Nano), Total: 30000}
	offlineSale, err := s.Checkout(actor, in, nil)
	if err != nil || offlineSale.Total != 30000 {
		t.Fatalf("checkout offline dengan satuan sebelum revisi: %+v %v", offlineSale, err)
	}
	stock(17)
	if err := s.VoidSale(actor, offlineSale.SaleID); err != nil {
		t.Fatal(err)
	}
	stock(27)

	var itemID string
	if err := d.QueryRow(`SELECT id FROM sale_items WHERE sale_id = ? AND unit_name = 'Dus'`, res.SaleID).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	_, refund, err := s.ReturnSale(actor, res.SaleID, map[string]float64{itemID: 1}, "")
	if err != nil || refund != 100000 {
		t.Fatalf("retur: %d, %v", refund, err)
	}
	stock(67)
	var returnedCOGS int64
	if err := d.QueryRow(`SELECT cogs FROM sale_return_items WHERE sale_item_id = ?`, itemID).Scan(&returnedCOGS); err != nil || returnedCOGS != 60000 {
		t.Fatalf("modal retur: %d, %v", returnedCOGS, err)
	}
	top := s.topProducts("sales.tenant_id = ? AND sales.status = 'PAID'", []any{"t"}, 5)
	if len(top) != 1 || top[0].Qty != 53 {
		t.Fatalf("kuantitas laporan dalam pcs: %+v", top)
	}
	report := s.SalesReport("t", ResolveRange("today", "", "", 0, Now()), "day", "", "")
	if report.Summary.NetRevenue != 133100 || len(report.Periods) != 1 ||
		len(report.ByCashier) != 1 || report.ByCashier[0].Name != "Owner" {
		t.Fatalf("laporan penjualan: %+v", report)
	}

}
