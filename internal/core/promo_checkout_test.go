package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"posgo/internal/db"
)

func TestPromoCheckoutSQLite(t *testing.T) {
	testPromoCheckout(t, filepath.Join(t.TempDir(), "pos.db"))
}

func TestPromoCheckoutPostgres(t *testing.T) {
	dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set ARVEPOS_TEST_POSTGRES_URL to a disposable empty database")
	}
	testPromoCheckout(t, dsn)
}

// Promo, pembulatan tunai, stok minus, dan PIN supervisor di transaksi server.
func testPromoCheckout(t *testing.T, database string) {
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
	pw, _ := HashPassword("rahasia123")
	exec(`INSERT INTO tenants (id, name, slug, business_type) VALUES ('qt', 'Toko Promo', 'qt', 'RETAIL')`)
	exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES ('qo', 'qt', 'Bu Owner', 'owner@promo.test', ?, 'OWNER'),
		('qc', 'qt', 'Kasir Andi', 'kasir@promo.test', ?, 'CASHIER')`, pw, pw)
	owner := &CurrentUser{ID: "qo", TenantID: "qt", Role: "OWNER", Name: "Bu Owner"}
	cashier := &CurrentUser{ID: "qc", TenantID: "qt", Role: "CASHIER", Name: "Kasir Andi"}
	ids := map[string]string{}
	for _, p := range [][3]string{{"MYK", "Minyak 1L", "32000"}, {"KPI", "Kopi", "5000"}, {"GLA", "Gula 1kg", "16000"}, {"BRS", "Beras 5kg", "60000"}} {
		stock := "10"
		if p[0] == "KPI" {
			stock = "2"
		}
		if _, err := actSaveProduct(ActionCtx{Store: s, User: owner}, Form{"sku": p[0], "name": p[1], "unit": "pcs", "price": p[2], "memberPrice": p[2], "wholesalePrice": p[2],
			"stock": stock, "cost": "1000", "active": "on"}); err != nil {
			t.Fatal(err)
		}
		var id string
		if err := d.QueryRow(`SELECT id FROM products WHERE tenant_id = 'qt' AND sku = ?`, p[0]).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[p[0]] = id
	}
	save := func(f Form) string {
		t.Helper()
		id, err := s.SavePromo(owner, f)
		if err != nil {
			t.Fatalf("simpan promo %v: %v", f, err)
		}
		return id
	}
	// Validasi formulir promo.
	for _, bad := range []Form{
		{"name": "X", "kind": "PRICE", "productId": ids["MYK"], "promoPrice": "1"},
		{"name": "Tanpa produk", "kind": "PRICE", "promoPrice": "1"},
		{"name": "Jam terbalik", "kind": "PRICE", "productId": ids["MYK"], "promoPrice": "1", "timeFrom": "16:00", "timeTo": "14:00"},
		{"name": "Persen 150", "kind": "MIN_SPEND", "minSpend": "1000", "discountType": "PERCENT", "discountValue": "150"},
		{"name": "Tebus tanpa syarat", "kind": "TEBUS", "productId": ids["GLA"], "promoPrice": "9900"},
	} {
		if _, err := s.SavePromo(owner, bad); err == nil {
			t.Fatalf("promo %v harus ditolak", bad)
		}
	}
	if _, err := s.SavePromo(cashier, Form{"name": "Kasir", "kind": "PRICE", "productId": ids["MYK"], "promoPrice": "1"}); err == nil {
		t.Fatal("kasir tidak boleh membuat promo")
	}
	save(Form{"name": "Minyak murah", "kind": "PRICE", "productId": ids["MYK"], "promoPrice": "29900"})
	save(Form{"name": "Kopi 2+1", "kind": "BXGY", "productId": ids["KPI"], "buyQty": "2", "getQty": "1"})
	tebus := save(Form{"name": "Tebus gula", "kind": "TEBUS", "productId": ids["GLA"], "promoPrice": "9900", "minSpend": "50000", "limitPerSale": "1"})
	save(Form{"name": "Potong 10rb", "kind": "MIN_SPEND", "minSpend": "100000", "discountType": "AMOUNT", "discountValue": "10000"})
	if n := len(s.Promos("qt")); n != 4 {
		t.Fatalf("promo tersimpan %d, mau 4", n)
	}

	paid := float64(500000)
	co := func(u *CurrentUser, in CheckoutInput) (*CheckoutResult, error) {
		if in.Paid == nil {
			in.Paid = &paid
		}
		if in.PaymentMethod == "" {
			in.PaymentMethod = "CASH"
		}
		return s.Checkout(u, in, nil)
	}
	// 1. Harga promo + tebus murah + minimal belanja.
	res, err := co(owner, CheckoutInput{Items: []CheckoutItem{{ProductID: ids["MYK"], Qty: 2}, {ProductID: ids["BRS"], Qty: 1}, {ProductID: ids["GLA"], Qty: 1, PromoID: tebus}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 119700 {
		t.Fatalf("total promo = %d, mau 119700 (59800 + 60000 + tebus 9900 - 10000)", res.Total)
	}
	var subtotal, discount, promoDisc int64
	_ = d.QueryRow(`SELECT subtotal, discount, promo_discount FROM sales WHERE id = ?`, res.SaleID).Scan(&subtotal, &discount, &promoDisc)
	if subtotal != 129700 || discount != 10000 || promoDisc != 10000 {
		t.Fatalf("subtotal/diskon/promo = %d/%d/%d", subtotal, discount, promoDisc)
	}
	var nPromo int
	_ = d.QueryRow(`SELECT count(*) FROM sale_promos WHERE sale_id = ?`, res.SaleID).Scan(&nPromo)
	if nPromo != 3 {
		t.Fatalf("baris promo = %d, mau 3 (harga, tebus, minimal belanja)", nPromo)
	}
	rc, err := s.ReceiptFor(owner, res.SaleID)
	if err != nil || rc == nil || rc.Saved != 4200+6100+10000 || len(rc.Promos) != 1 || rc.Discount != 0 {
		t.Fatalf("struk promo: %+v %v", rc, err)
	}
	if !strings.Contains(ReceiptText(*rc, 58), "Anda hemat") {
		t.Fatal("struk tidak menampilkan Anda hemat")
	}
	// Retur semua barang: uang kembali tidak melebihi total nota.
	items := map[string]float64{}
	rows, _ := d.Query(`SELECT id, qty FROM sale_items WHERE sale_id = ?`, res.SaleID)
	for rows.Next() {
		var id string
		var q float64
		_ = rows.Scan(&id, &q)
		items[id] = q
	}
	rows.Close()
	if _, amount, err := s.ReturnSale(owner, res.SaleID, items, "uji"); err != nil || amount != 119700 {
		t.Fatalf("retur penuh = %d (%v), mau 119700", amount, err)
	}
	// 2. Tebus tanpa memenuhi syarat ditolak.
	if _, err := co(owner, CheckoutInput{Items: []CheckoutItem{{ProductID: ids["BRS"], Qty: 0.5}, {ProductID: ids["GLA"], Qty: 1, PromoID: tebus}}}); err == nil {
		t.Fatal("tebus murah tanpa syarat harus ditolak")
	}
	// 3. Pembulatan tunai ke bawah Rp500 (bukan untuk QRIS).
	if _, err := s.SavePosSettings("qt", Form{"cashRounding": "500"}); err != nil {
		t.Fatal(err)
	}
	res, err = co(owner, CheckoutInput{Items: []CheckoutItem{{ProductID: ids["MYK"], Qty: 1}, {ProductID: ids["BRS"], Qty: 1}}})
	var rounding int64
	_ = d.QueryRow(`SELECT rounding FROM sales WHERE id = ?`, res.SaleID).Scan(&rounding)
	if err != nil || res.Total != 89500 || rounding != 400 {
		t.Fatalf("pembulatan: total %d, bulat %d, %v", res.Total, rounding, err)
	}
	ref := "QR1"
	res, err = co(owner, CheckoutInput{PaymentMethod: "QRIS", PaymentRef: &ref, Items: []CheckoutItem{{ProductID: ids["MYK"], Qty: 1}, {ProductID: ids["BRS"], Qty: 1}}})
	if err != nil || res.Total != 89900 {
		t.Fatalf("QRIS tidak dibulatkan: %+v %v", res, err)
	}
	// 4. Stok minus.
	if _, err := co(owner, CheckoutInput{Items: []CheckoutItem{{ProductID: ids["KPI"], Qty: 3}}}); err == nil {
		t.Fatal("stok kurang harus ditolak bila stok minus tidak diizinkan")
	}
	if _, err := s.SavePosSettings("qt", Form{"allowNegativeStock": "1", "cashRounding": "0"}); err != nil {
		t.Fatal(err)
	}
	res, err = co(owner, CheckoutInput{Items: []CheckoutItem{{ProductID: ids["KPI"], Qty: 3}}})
	if err != nil || res.Total != 10000 {
		t.Fatalf("stok minus + beli 2 gratis 1: %+v %v", res, err)
	}
	var stock float64
	_ = d.QueryRow(`SELECT stock FROM products WHERE id = ?`, ids["KPI"]).Scan(&stock)
	if stock != -1 {
		t.Fatalf("stok kopi = %v, mau -1", stock)
	}
	// 5. Diskon kasir di atas batas perlu PIN supervisor.
	big := float64(20000)
	in := CheckoutInput{Discount: big, Items: []CheckoutItem{{ProductID: ids["BRS"], Qty: 1}}}
	if _, err := co(cashier, in); err == nil || !strings.Contains(err.Error(), "PIN supervisor") {
		t.Fatalf("diskon besar tanpa PIN: %v", err)
	}
	if err := s.SetMyPin(owner, "salah", "482915"); err == nil {
		t.Fatal("atur PIN harus dengan password benar")
	}
	if err := s.SetMyPin(owner, "rahasia123", "1234"); err == nil {
		t.Fatal("PIN 1234 terlalu mudah")
	}
	if err := s.SetMyPin(owner, "rahasia123", "4829"); err == nil {
		t.Fatal("PIN baru harus 6 angka")
	}
	if err := s.SetMyPin(owner, "rahasia123", "482915"); err != nil {
		t.Fatal(err)
	}
	if sv := s.Supervisors("qt", true); len(sv) != 1 || sv[0].ID != "qo" || !CheckPin(sv[0].PinHash, "482915") {
		t.Fatalf("supervisor: %+v", sv)
	}
	in.Approval = &Approval{By: "qo", Pin: "000111"}
	if _, err := co(cashier, in); err == nil {
		t.Fatal("PIN salah harus ditolak")
	}
	in.Approval.Pin = "482915"
	res, err = co(cashier, in)
	if err != nil || res.Total != 40000 {
		t.Fatalf("diskon disetujui: %+v %v", res, err)
	}
	var approvedBy string
	_ = d.QueryRow(`SELECT approved_by FROM sales WHERE id = ?`, res.SaleID).Scan(&approvedBy)
	if approvedBy != "qo" {
		t.Fatalf("approved_by = %q", approvedBy)
	}
	// 5b. Aplikasi HP: PIN diperiksa di HP, dikirim {by, offline:true}. Hanya diterima untuk transaksi offline.
	apk := in
	apk.Approval = &Approval{By: "qo", Offline: true}
	if _, err := co(cashier, apk); err == nil {
		t.Fatal("persetujuan offline tanpa PIN untuk transaksi online harus ditolak")
	}
	apk.Offline = &OfflineInfo{CreatedAt: Now().Add(-time.Minute).UTC().Format(time.RFC3339), Total: 40000}
	if res, err := co(cashier, apk); err != nil || res.Total != 40000 {
		t.Fatalf("persetujuan offline dari HP: %+v %v", res, err)
	}
	if n := s.OfflineApprovals("qt", Now().Add(-time.Hour)); n != 1 {
		t.Fatalf("persetujuan offline untuk ditinjau = %d, mau 1 (persetujuan online tidak dihitung)", n)
	}
	// 6. Batal oleh kasir dengan PIN supervisor.
	if _, _, err := s.WithSupervisor(cashier, nil, "membatalkan"); err == nil {
		t.Fatal("kasir tanpa PIN tidak boleh membatalkan")
	}
	u, sup, err := s.WithSupervisor(cashier, &Approval{By: "qo", Pin: "482915"}, "membatalkan")
	if err != nil || sup != "Bu Owner" {
		t.Fatalf("persetujuan batal: %v %q", err, sup)
	}
	if err := s.VoidSale(u, res.SaleID); err != nil {
		t.Fatal(err)
	}
	// 7. PIN dikunci sesudah 5 kali salah.
	for i := 0; i < PinMaxFailed; i++ {
		_ = s.VerifyUserPin("qo", "999999")
	}
	if err := s.VerifyUserPin("qo", "482915"); err == nil || !strings.Contains(err.Error(), "dikunci") {
		t.Fatalf("PIN harus terkunci: %v", err)
	}
	// 8. Promo dihapus tidak lagi berlaku.
	for _, p := range s.Promos("qt") {
		if err := s.DeletePromo(owner, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.Promos("qt")) != 0 {
		t.Fatal("promo terhapus masih tampil")
	}
	// 9. Poin pelanggan mengikuti pengaturan toko.
	if _, err := s.SavePosSettings("qt", Form{"pointEarnEvery": "500"}); err == nil {
		t.Fatal("belanja per poin di bawah Rp1.000 harus ditolak")
	}
	if _, err := s.SavePosSettings("qt", Form{"cashRounding": "0", "pointEarnEvery": "5.000", "pointValue": "200", "pointMinRedeem": "10"}); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO customers (id, tenant_id, name, customer_type, points) VALUES ('pc', 'qt', 'Pak Poin', 'GENERAL', 30)`)
	cust := "pc"
	points := func() (n int64) {
		t.Helper()
		if err := d.QueryRow(`SELECT points FROM customers WHERE id = 'pc'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	beras := []CheckoutItem{{ProductID: ids["BRS"], Qty: 1}}
	if _, err := co(owner, CheckoutInput{CustomerID: &cust, Items: beras}); err != nil || points() != 30+12 {
		t.Fatalf("dapat poin Rp5.000/poin: %v poin=%d", err, points())
	}
	if _, err := co(owner, CheckoutInput{CustomerID: &cust, Items: beras, PointsRedeemed: 5}); err == nil || !strings.Contains(err.Error(), "Minimal tukar 10") {
		t.Fatalf("tukar di bawah minimal harus ditolak: %v", err)
	}
	res, err = co(owner, CheckoutInput{CustomerID: &cust, Items: beras, PointsRedeemed: 10})
	if err != nil || res.Total != 60000-10*200 || points() != 42-10+11 {
		t.Fatalf("tukar 10 poin @Rp200: %+v %v poin=%d", res, err, points())
	}
	if _, err := s.SavePosSettings("qt", Form{"pointsEnabled": "0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := co(owner, CheckoutInput{CustomerID: &cust, Items: beras, PointsRedeemed: 10}); err == nil {
		t.Fatal("tukar poin saat poin dimatikan harus ditolak")
	}
	if _, err := co(owner, CheckoutInput{CustomerID: &cust, Items: beras}); err != nil || points() != 43 {
		t.Fatalf("poin dimatikan tidak boleh bertambah: %v poin=%d", err, points())
	}
	if ps := s.PosSettingsOf("qt"); !ps.PointsOff || ps.PointValue != 200 || ps.PointEarnEvery != 5000 || ps.PointMinRedeem != 10 {
		t.Fatalf("pengaturan poin: %+v", ps)
	}
	// 10. Batas diskon kasir diatur Owner (bawaan 10%).
	if s.PosSettingsOf("qt").CashierMax() != 10 {
		t.Fatal("batas diskon kasir bawaan harus 10%")
	}
	if _, err := s.SavePosSettings("qt", Form{"cashierMaxDiscount": "101"}); err == nil {
		t.Fatal("batas diskon di atas 100% harus ditolak")
	}
	if _, err := co(cashier, CheckoutInput{Items: beras, Discount: 30000}); err == nil {
		t.Fatal("diskon 50% kasir tanpa persetujuan harus ditolak")
	}
	if _, err := s.SavePosSettings("qt", Form{"cashierMaxDiscount": "100"}); err != nil {
		t.Fatal(err)
	}
	if res, err := co(cashier, CheckoutInput{Items: beras, Discount: 30000}); err != nil || res.Total != 30000 {
		t.Fatalf("batas 100%%: kasir bebas diskon: %+v %v", res, err)
	}
	// 11. Retur sebagian mengikuti porsi nota: poin tukar dikembalikan, poin hasil belanja ditarik.
	if _, err := s.SavePosSettings("qt", Form{"pointsEnabled": "1"}); err != nil {
		t.Fatal(err)
	}
	before := points()
	res, err = co(owner, CheckoutInput{CustomerID: &cust, Items: []CheckoutItem{{ProductID: ids["BRS"], Qty: 2}}, PointsRedeemed: 10})
	if err != nil || res.Total != 118000 || points() != before-10+23 {
		t.Fatalf("belanja 2 beras tukar 10 poin: %+v %v poin=%d", res, err, points())
	}
	rs, _ := d.Query(`SELECT id FROM sale_items WHERE sale_id = ?`, res.SaleID)
	var ids2 []string
	for rs.Next() {
		var id string
		_ = rs.Scan(&id)
		ids2 = append(ids2, id)
	}
	rs.Close()
	first := map[string]float64{ids2[0]: 1}
	if _, amount, err := s.ReturnSale(owner, res.SaleID, first, "sebagian"); err != nil || amount != 60000 {
		t.Fatalf("retur 1 dari 2: %d %v", amount, err)
	}
	if points() != before-10+23-7 {
		t.Fatalf("retur sebagian: poin harus 56-7, dapat %d", points())
	}
	if _, amount, err := s.ReturnSale(owner, res.SaleID, map[string]float64{ids2[0]: 1}, "sisa"); err != nil || amount != 58000 {
		t.Fatalf("retur sisa dibatasi total nota: %d %v", amount, err)
	}
	if points() != before {
		t.Fatalf("retur penuh harus mengembalikan poin ke %d, dapat %d", before, points())
	}
	var kinds int
	_ = d.QueryRow(`SELECT count(*) FROM point_transactions WHERE sale_id = ? AND type = 'RETURN'`, res.SaleID).Scan(&kinds)
	if kinds != 2 {
		t.Fatalf("dua catatan RETURN, dapat %d", kinds)
	}
}
