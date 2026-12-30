package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"posgo/internal/db"
)

func TestPosNotesSQLite(t *testing.T) { testPosNotes(t, filepath.Join(t.TempDir(), "pos.db")) }

func TestPosNotesPostgres(t *testing.T) {
	dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set ARVEPOS_TEST_POSTGRES_URL to a disposable empty database")
	}
	testPosNotes(t, dsn)
}

// Catatan kasir: dompet QRIS, bank opsional, asal pesanan, meja, status awal, dan rinciannya di laporan.
func testPosNotes(t *testing.T, database string) {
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
	for _, b := range []string{"CAFE", "BENGKEL", "SALON"} {
		id := "pn" + strings.ToLower(b)
		exec(`INSERT INTO tenants (id, name, slug, business_type) VALUES (?, ?, ?, ?)`, id, "Toko "+b, id, b)
		exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES (?, ?, 'Pemilik', ?, ?, 'OWNER')`, id+"o", id, id+"@uji.test", pw)
		exec(`INSERT INTO products (id, tenant_id, sku, name, price, cost, stock, min_stock, unit, product_type) VALUES (?, ?, 'A', 'Barang A', 10000, 4000, 100, 0, 'pcs', 'PRODUCT'),
			(?, ?, 'B', 'Barang B', 5000, 1000, 100, 0, 'pcs', 'PRODUCT')`, id+"a", id, id+"b", id)
	}
	user := func(b string) *CurrentUser {
		id := "pn" + strings.ToLower(b)
		return &CurrentUser{ID: id + "o", TenantID: id, Role: "OWNER", Name: "Pemilik", BusinessType: b}
	}
	str := func(v string) *string { return &v }
	num := func(v float64) *float64 { return &v }
	sell := func(u *CurrentUser, product string, in CheckoutInput) (*CheckoutResult, error) {
		in.Items = []CheckoutItem{{ProductID: u.TenantID + product, Qty: 1}}
		if in.Paid == nil {
			in.Paid = num(10000)
		}
		return s.Checkout(u, in, nil)
	}
	must := func(r *CheckoutResult, err error) *CheckoutResult {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	cafe := user("CAFE")
	gopay := must(sell(cafe, "a", CheckoutInput{PaymentMethod: "QRIS", PaymentBank: str("GoPay"), PaymentRef: str("abaikan"), DineOption: str("DINE_IN"),
		TableNo: str(" 5 "), OrderName: str("Rani"), Note: str("tanpa es")}))
	must(sell(cafe, "a", CheckoutInput{PaymentMethod: "QRIS", PaymentBank: str("gopay"), OrderSource: str("GOFOOD"), DineOption: str("TAKE_AWAY")}))
	must(sell(cafe, "a", CheckoutInput{PaymentMethod: "QRIS"}))
	// Kartu dan transfer tanpa bank dan referensi diterima.
	must(sell(cafe, "a", CheckoutInput{PaymentMethod: "CARD"}))
	must(sell(cafe, "a", CheckoutInput{PaymentMethod: "TRANSFER", PaymentBank: str("BCA"), PaymentRef: str("Budi")}))
	must(sell(cafe, "b", CheckoutInput{PaymentMethod: "CASH"}))
	for name, in := range map[string]CheckoutInput{
		"asal": {PaymentMethod: "CASH", OrderSource: str("TOKOPEDIA")}, "status": {PaymentMethod: "CASH", OrderStatus: str("HILANG")},
		"selesai": {PaymentMethod: "CASH", ReadyAt: str("besok")}, "catatan": {PaymentMethod: "CASH", Note: str(strings.Repeat("x", 201))},
		"nomor kartu": {PaymentMethod: "CARD", PaymentRef: str("4111 1111 1111 1111")},
	} {
		if _, err := sell(cafe, "a", in); err == nil {
			t.Errorf("%s: seharusnya ditolak", name)
		}
	}

	var bank, table, name, note string
	var ref *string
	if err := d.QueryRow(`SELECT payment_bank, payment_ref, table_no, order_name, note FROM sales WHERE id = ?`, gopay.SaleID).Scan(&bank, &ref, &table, &name, &note); err != nil {
		t.Fatal(err)
	}
	if bank != "GoPay" || ref != nil || table != "5" || name != "Rani" || note != "tanpa es" {
		t.Fatalf("catatan salah: %q %v %q %q %q", bank, ref, table, name, note)
	}
	var tkName, tkNote string
	if err := d.QueryRow(`SELECT customer_name, note FROM queue_tickets WHERE sale_id = ?`, gopay.SaleID).Scan(&tkName, &tkNote); err != nil {
		t.Fatal(err)
	}
	if tkName != "Rani" || tkNote != "Makan di sini · Meja 5 · tanpa es" {
		t.Fatalf("tiket: %q %q", tkName, tkNote)
	}
	rc, err := s.ReceiptFor(cafe, gopay.SaleID)
	if err != nil || rc == nil {
		t.Fatal(err)
	}
	lines := map[string]string{}
	for _, l := range rc.ExtraLines {
		lines[l.Label] = l.Value
	}
	if lines["Lewat"] != "GoPay" || lines["Meja"] != "5" || lines["Atas nama"] != "Rani" || lines["Catatan"] != "tanpa es" {
		t.Fatalf("struk: %v", lines)
	}

	rep := s.SalesReport(cafe.TenantID, ResolveRange("today", "", "", 0, Now()), "day", "", "")
	methods := map[string]MethodCount{}
	var sum int64
	for _, m := range rep.ByMethod {
		methods[m.Method] = m
		sum += m.Total
	}
	if sum != rep.Summary.Total {
		t.Fatalf("jumlah metode %d, omzet %d", sum, rep.Summary.Total)
	}
	if q := methods["QRIS"]; q.Count != 3 || q.Total != 30000 || len(q.Channels) != 2 || !strings.EqualFold(q.Channels[0].Name, "GoPay") || q.Channels[0].Total != 20000 || q.Channels[1].Name != "" {
		t.Fatalf("QRIS: %+v", q)
	}
	if methods["CARD"].Channels != nil || len(methods["TRANSFER"].Channels) != 1 || methods["CASH"].Channels != nil {
		t.Fatalf("rincian: %+v", methods)
	}
	if len(rep.BySource) != 2 || rep.BySource[0].Name != "Di toko" || rep.BySource[1].Name != "GoFood" || rep.BySource[1].Total != 10000 {
		t.Fatalf("asal: %+v", rep.BySource)
	}
	if ids := s.OftenSold(cafe.TenantID, Now()); len(ids) != 2 || ids[0] != cafe.TenantID+"a" {
		t.Fatalf("terlaris: %v", ids)
	}

	// Bengkel: tanpa status = DITERIMA (aplikasi lama); status dari kasir berlaku juga di tiket antreannya.
	bengkel := user("BENGKEL")
	status := func(id string) (sale, ticket string) {
		if err := d.QueryRow(`SELECT s.order_status, t.status FROM sales s JOIN queue_tickets t ON t.sale_id = s.id WHERE s.id = ?`, id).Scan(&sale, &ticket); err != nil {
			t.Fatal(err)
		}
		return
	}
	old := must(sell(bengkel, "a", CheckoutInput{PaymentMethod: "CASH", VehiclePlate: str("dk 1 ab"), ServiceWorker: str("Wayan")}))
	if a, b := status(old.SaleID); a != "DITERIMA" || b != "MENUNGGU" {
		t.Fatalf("status lama: %s %s", a, b)
	}
	work := must(sell(bengkel, "a", CheckoutInput{PaymentMethod: "CASH", OrderStatus: str("DIPROSES")}))
	if a, b := status(work.SaleID); a != "DIPROSES" || b != "DIPROSES" {
		t.Fatalf("status baru: %s %s", a, b)
	}
	if done := must(sell(bengkel, "a", CheckoutInput{PaymentMethod: "CASH", OrderStatus: str("DIAMBIL")})); done.CreatedTicketID != "" {
		t.Fatal("pesanan yang sudah diambil tidak perlu kabar nomor antrean")
	}

	salon := user("SALON")
	cut := must(sell(salon, "a", CheckoutInput{PaymentMethod: "CASH", ServiceWorker: str("Andi"), ReadyAt: str("2027-01-01T17:00")}))
	rc, _ = s.ReceiptFor(salon, cut.SaleID)
	found := false
	for _, l := range rc.ExtraLines {
		found = found || (l.Label == "Kapster" && l.Value == "Andi")
	}
	var ready int64
	_ = d.QueryRow(`SELECT ready_at FROM sales WHERE id = ?`, cut.SaleID).Scan(&ready)
	if !found || ready != time.Date(2027, 1, 1, 17, 0, 0, 0, WIB).Unix() {
		t.Fatalf("salon: %+v %d", rc.ExtraLines, ready)
	}

	// Pengaturan: asal pesanan disaring, bawaan kosong.
	if n := len(s.PosSettingsOf(cafe.TenantID).OrderSources); n != 0 {
		t.Fatalf("bawaan %d", n)
	}
	if _, err := s.SavePosSettings(cafe.TenantID, Form{"orderSources": "GRABFOOD,APA,GOFOOD"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.PosSettingsOf(cafe.TenantID).OrderSources, ","); got != "GOFOOD,GRABFOOD" {
		t.Fatal(got)
	}

	// Diskon di atas batas dengan PIN supervisor: pemeriksaan PIN di dalam transaksi tidak boleh menahan kasir.
	exec(`UPDATE users SET pin_hash = ? WHERE id = ?`, HashPin("482915"), cafe.ID)
	exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES ('pnkasir', ?, 'Kasir', 'pnkasir@uji.test', ?, 'CASHIER')`, cafe.TenantID, pw)
	if _, err := s.SavePosSettings(cafe.TenantID, Form{"pinDiscount": "on"}); err != nil {
		t.Fatal(err)
	}
	kasir := &CurrentUser{ID: "pnkasir", TenantID: cafe.TenantID, Role: "CASHIER", Name: "Kasir", BusinessType: "CAFE"}
	start := time.Now()
	must(sell(kasir, "a", CheckoutInput{PaymentMethod: "CASH", Discount: 5000, Approval: &Approval{By: cafe.ID, Pin: "482915"}}))
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("diskon dengan PIN menunggu %s", d)
	}
}
