package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"posgo/internal/db"
)

func TestPurchasesSQLite(t *testing.T) { testPurchases(t, filepath.Join(t.TempDir(), "pos.db")) }

func TestPurchasesPostgres(t *testing.T) {
	dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set ARVEPOS_TEST_POSTGRES_URL to a disposable empty database")
	}
	testPurchases(t, dsn)
}

func testPurchases(t *testing.T, database string) {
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
	exec(`INSERT INTO tenants (id, name, slug, business_type) VALUES ('pt', 'Apotek Sehat', 'pt', 'APOTEK'), ('po', 'Lain', 'po2', 'UMUM')`)
	exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES ('pu', 'pt', 'Owner', 'owner@beli.test', '', 'OWNER'), ('px', 'po', 'Lain', 'lain@beli.test', '', 'OWNER')`)
	exec(`INSERT INTO suppliers (id, tenant_id, name) VALUES ('ps', 'pt', 'PBF Kimia')`)
	actor := &CurrentUser{ID: "pu", TenantID: "pt", Role: "OWNER"}
	other := &CurrentUser{ID: "px", TenantID: "po", Role: "OWNER"}
	if _, err := actSaveProduct(ActionCtx{Store: s, User: actor}, Form{"sku": "AMX", "name": "Amoxicillin 500", "unit": "strip", "price": "12000", "memberPrice": "12000", "wholesalePrice": "12000", "stock": "10", "cost": "8000", "active": "on", "drugClass": "KERAS"}); err != nil {
		t.Fatal(err)
	}
	var pid, class string
	var stock float64
	var cost int64
	read := func() {
		t.Helper()
		if err := d.QueryRow(`SELECT id, coalesce(drug_class, ''), stock, cost FROM products WHERE tenant_id = 'pt' AND sku = 'AMX'`).Scan(&pid, &class, &stock, &cost); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if class != "KERAS" {
		t.Fatalf("golongan obat tidak tersimpan: %q", class)
	}
	day := func(n int) string { return Now().AddDate(0, 0, n).In(WIB).Format("2006-01-02") }
	// Validasi
	if _, _, err := s.CreatePurchase(actor, PurchaseInput{Items: []PurchaseItemInput{{ProductID: pid, Qty: 5, UnitCost: 9000}}, Paid: 0}); err == nil {
		t.Fatal("hutang tanpa pemasok harus ditolak")
	}
	if _, _, err := s.CreatePurchase(other, PurchaseInput{Items: []PurchaseItemInput{{ProductID: pid, Qty: 5, UnitCost: 9000}}, Paid: 45000}); err == nil {
		t.Fatal("toko lain tidak boleh membeli barang toko ini")
	}
	if _, _, err := s.CreatePurchase(actor, PurchaseInput{SupplierID: "ps", Items: []PurchaseItemInput{{ProductID: pid, Qty: 5, UnitCost: 9000}}, Paid: 50000}); err == nil {
		t.Fatal("bayar melebihi total harus ditolak")
	}
	// Dua batch: B-LAMA kedaluwarsa 20 hari lagi (10), B-BARU 200 hari lagi (20). Bayar 100rb dari 300rb.
	id, number, err := s.CreatePurchase(actor, PurchaseInput{SupplierID: "ps", InvoiceNo: "F-001", Paid: 100000, Items: []PurchaseItemInput{
		{ProductID: pid, Qty: 20, UnitCost: 10000, BatchNo: "B-BARU", ExpiresAt: day(200)},
		{ProductID: pid, Qty: 10, UnitCost: 10000, BatchNo: "B-LAMA", ExpiresAt: day(20)},
	}})
	if err != nil || !strings.HasPrefix(number, "PB-") {
		t.Fatalf("pembelian: %v %q", err, number)
	}
	read()
	// modal rata-rata: (10*8000 + 20*10000)/30 = 9333, lalu (30*9333 + 10*10000)/40 = 9500 (dibulatkan)
	if stock != 40 || cost < 9499 || cost > 9501 {
		t.Fatalf("stok %v (mau 40), modal %d (mau ±9500)", stock, cost)
	}
	list, sum, err := s.Purchases("pt", "due", "", 50)
	if err != nil || len(list) != 1 || sum.Total != 200000 || list[0].Due != 200000 || list[0].SupplierName != "PBF Kimia" {
		t.Fatalf("hutang: %v %+v %+v", err, list, sum)
	}
	if l, _, _ := s.Purchases("po", "", "", 50); len(l) != 0 {
		t.Fatal("pembelian bocor ke toko lain")
	}
	if _, err := s.PayPayable(other, id, 1000, "CASH", "", false); err == nil {
		t.Fatal("toko lain tidak boleh membayar hutang toko ini")
	}
	if _, err := s.PayPayable(actor, id, 200001, "TRANSFER", "", false); err == nil {
		t.Fatal("bayar melebihi sisa hutang harus ditolak")
	}
	if _, err := s.PayPayable(actor, id, 1000, "CASH", "", true); err == nil {
		t.Fatal("ambil dari laci tanpa shift terbuka harus ditolak")
	}
	if left, err := s.PayPayable(actor, id, 50000, "TRANSFER", "BCA", false); err != nil || left != 150000 {
		t.Fatalf("cicil hutang: %v sisa %d", err, left)
	}
	if err := s.VoidPurchase(actor, id); err == nil {
		t.Fatal("pembelian yang sudah dibayar tidak boleh dibatalkan")
	}
	// FEFO: jual 12 -> 10 dari B-LAMA, 2 dari B-BARU.
	sell := func(qty float64) (*CheckoutResult, error) {
		paid := qty * 12000
		return s.Checkout(actor, CheckoutInput{Items: []CheckoutItem{{ProductID: pid, Qty: qty}}, PaymentMethod: "CASH", Paid: &paid, RxDoctor: strPtr("dr. Sari"), RxPatient: strPtr("Budi")}, nil)
	}
	batchQty := func(no string) float64 {
		t.Helper()
		var q float64
		if err := d.QueryRow(`SELECT qty FROM product_batches WHERE tenant_id = 'pt' AND batch_no = ?`, no).Scan(&q); err != nil {
			t.Fatal(err)
		}
		return q
	}
	res, err := sell(12)
	if err != nil {
		t.Fatal(err)
	}
	if batchQty("B-LAMA") != 0 || batchQty("B-BARU") != 18 {
		t.Fatalf("FEFO: B-LAMA %v (mau 0), B-BARU %v (mau 18)", batchQty("B-LAMA"), batchQty("B-BARU"))
	}
	rx := s.PrescriptionSales("pt", "budi", 10)
	if len(rx) != 1 || rx[0]["rxDoctor"] != "dr. Sari" {
		t.Fatalf("buku resep: %+v", rx)
	}
	if len(s.PrescriptionSales("po", "", 10)) != 0 {
		t.Fatal("buku resep bocor ke toko lain")
	}
	// Retur 3: kembali ke batch yang terakhir diambil dulu (B-BARU 2, lalu B-LAMA 1).
	var itemID string
	if err := d.QueryRow(`SELECT id FROM sale_items WHERE sale_id = ?`, res.SaleID).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ReturnSale(actor, res.SaleID, map[string]float64{itemID: 3}, "salah obat"); err != nil {
		t.Fatal(err)
	}
	if batchQty("B-LAMA") != 1 || batchQty("B-BARU") != 20 {
		t.Fatalf("retur: B-LAMA %v (mau 1), B-BARU %v (mau 20)", batchQty("B-LAMA"), batchQty("B-BARU"))
	}
	// Batal nota lain: alokasinya (1 dari B-LAMA, 1 dari B-BARU) kembali semua.
	res2, err := sell(2)
	if err != nil {
		t.Fatal(err)
	}
	if batchQty("B-LAMA") != 0 || batchQty("B-BARU") != 19 {
		t.Fatalf("jual 2: B-LAMA %v, B-BARU %v (mau 0, 19)", batchQty("B-LAMA"), batchQty("B-BARU"))
	}
	if err := s.VoidSale(actor, res2.SaleID); err != nil {
		t.Fatal(err)
	}
	read()
	if batchQty("B-LAMA") != 1 || batchQty("B-BARU") != 20 || stock != 31 {
		t.Fatalf("batal: B-LAMA %v, B-BARU %v, stok %v (mau 1, 20, 31)", batchQty("B-LAMA"), batchQty("B-BARU"), stock)
	}
	// Batch kedaluwarsa tidak boleh terjual: buat B-LAMA kedaluwarsa kemarin.
	exec(`UPDATE product_batches SET expires_at = ? WHERE tenant_id = 'pt' AND batch_no = 'B-LAMA'`, Now().Add(-48*time.Hour).Unix())
	// stok 31 = 10 di luar batch + 20 B-BARU + 1 kedaluwarsa. Jual 30 boleh, jual 1 lagi harus ditolak.
	if _, err := sell(30); err != nil {
		t.Fatalf("jual 30 dari stok sehat harus boleh: %v", err)
	}
	if _, err := sell(1); err == nil || !strings.Contains(err.Error(), "kedaluwarsa") {
		t.Fatalf("menjual sisa yang kedaluwarsa harus ditolak, dapat %v", err)
	}
	if batchQty("B-LAMA") != 1 {
		t.Fatalf("batch kedaluwarsa tidak boleh berkurang: %v", batchQty("B-LAMA"))
	}
	bs, bsum, err := s.Batches("pt", "expired", "")
	if err != nil || len(bs) != 1 || bsum.Expired != 1 || bs[0].BatchNo != "B-LAMA" {
		t.Fatalf("daftar kedaluwarsa: %v %+v %+v", err, bs, bsum)
	}
	if err := s.DisposeBatch(other, bs[0].ID, ""); err == nil {
		t.Fatal("toko lain tidak boleh mengeluarkan batch toko ini")
	}
	if err := s.DisposeBatch(actor, bs[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	read()
	if stock != 0 || batchQty("B-LAMA") != 0 {
		t.Fatalf("setelah dikeluarkan: stok %v batch %v (mau 0, 0)", stock, batchQty("B-LAMA"))
	}
	// Batch untuk stok awal tidak boleh melebihi stok.
	if err := s.AddBatch(actor, pid, "B-X", day(100), 5); err == nil {
		t.Fatal("batch melebihi stok harus ditolak")
	}
	// Batal pembelian yang belum dibayar: stok dan batch kembali.
	id2, _, err := s.CreatePurchase(actor, PurchaseInput{SupplierID: "ps", Paid: 0, Items: []PurchaseItemInput{{ProductID: pid, Qty: 7, UnitCost: 10000, BatchNo: "B-SALAH", ExpiresAt: day(300)}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VoidPurchase(actor, id2); err != nil {
		t.Fatal(err)
	}
	read()
	if stock != 0 || batchQty("B-SALAH") != 0 {
		t.Fatalf("batal pembelian: stok %v batch %v", stock, batchQty("B-SALAH"))
	}
	if _, sum, _ := s.Purchases("pt", "", "", 50); sum.Total != 150000 {
		t.Fatalf("total hutang setelah batal: %d (mau 150000)", sum.Total)
	}
	// Kiriman dari HP offline: kunci yang sama tidak membuat pembelian, pembayaran, atau pengeluaran batch kedua.
	at := Now().Add(-3 * time.Hour)
	var firstID string
	for i := 0; i < 2; i++ {
		pidX, _, err := s.CreatePurchase(actor, PurchaseInput{SupplierID: "ps", Paid: 0, ClientRef: "hp-beli-1", OfflineAt: &at,
			Items: []PurchaseItemInput{{ProductID: pid, Qty: 6, UnitCost: 10000, BatchNo: "B-OFF", ExpiresAt: day(90)}}})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstID = pidX
		} else if pidX != firstID {
			t.Fatal("kiriman ulang membuat pembelian kedua")
		}
	}
	read()
	if stock != 6 {
		t.Fatalf("stok setelah pembelian offline dikirim dua kali: %v (mau 6)", stock)
	}
	for i := 0; i < 2; i++ {
		if left, err := s.PayPayableRef(actor, firstID, 20000, "TRANSFER", "", false, "hp-bayar-1", &at); err != nil || left != 40000 {
			t.Fatalf("bayar hutang offline ke-%d: %v sisa %d (mau 40000)", i+1, err, left)
		}
	}
	var bid string
	if err := d.QueryRow(`SELECT id FROM product_batches WHERE tenant_id = 'pt' AND batch_no = 'B-OFF'`).Scan(&bid); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.DisposeBatchReplay(actor, bid, "Rusak", true); err != nil {
			t.Fatalf("keluarkan batch dari antrean HP ke-%d: %v", i+1, err)
		}
	}
	read()
	if stock != 0 {
		t.Fatalf("stok setelah batch dikeluarkan dua kali: %v (mau 0)", stock)
	}
	if err := s.DisposeBatch(actor, bid, ""); err == nil {
		t.Fatal("dari web, batch kosong tetap ditolak")
	}
	old := Now().AddDate(0, 0, -400)
	if _, _, err := s.CreatePurchase(actor, PurchaseInput{SupplierID: "ps", ClientRef: "hp-beli-2", OfflineAt: &old, Items: []PurchaseItemInput{{ProductID: pid, Qty: 1, UnitCost: 1}}, Paid: 1}); err == nil {
		t.Fatal("pembelian offline yang terlalu lama harus ditolak")
	}
	if !IsBusinessType("APOTEK") || IsMenuVisible("RETAIL", "/rx") || !IsMenuVisible("APOTEK", "/rx") || IsMenuVisible("SALON", "/expiry") {
		t.Fatal("menu apotek/kedaluwarsa tidak sesuai jenis usaha")
	}
}

func strPtr(s string) *string { return &s }
