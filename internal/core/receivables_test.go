package core

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"posgo/internal/db"
)

func TestTerbilang(t *testing.T) {
	for n, want := range map[int64]string{
		0: "nol rupiah", 11: "sebelas rupiah", 15: "lima belas rupiah", 100: "seratus rupiah", 1000: "seribu rupiah",
		63000: "enam puluh tiga ribu rupiah", 1500000: "satu juta lima ratus ribu rupiah", 2011000: "dua juta sebelas ribu rupiah",
		1000000000: "satu miliar rupiah",
	} {
		if got := Terbilang(n) + " rupiah"; got != want {
			t.Errorf("Terbilang(%d) = %q, mau %q", n, got, want)
		}
	}
}

func TestNotaPagesFitForm(t *testing.T) {
	r := &ReceiptData{ShopName: "TB Maju", Number: "INV-1", Cashier: "Ani", Total: 30 * 1000, Subtotal: 30 * 1000, Credit: 20000, Due: 20000, Paid: 10000, DueDate: "11 Des 2026",
		Customer: &NotaCustomer{Name: "CV Bangun", Address: strings.Repeat("Jalan panjang sekali ", 8)}}
	for i := 1; i <= 30; i++ {
		r.Items = append(r.Items, ReceiptLine{Name: fmt.Sprintf("Semen Tiga Roda 50 kg nomor %d dengan nama yang sangat panjang sekali melebihi kolom", i), Qty: 1, Unit: "sak", Price: 1000, Subtotal: 1000})
	}
	for _, kind := range []string{"nota", "surat-jalan"} {
		pages := BuildNota(r, kind)
		if len(pages) != 3 {
			t.Fatalf("%s: %d halaman, mau 3 (12 barang per lembar)", kind, len(pages))
		}
		for pi, p := range pages {
			if len(p) > 33 {
				t.Fatalf("%s hal %d: %d baris, maksimal 33 (5,5 inci x 6 baris/inci)", kind, pi+1, len(p))
			}
			for _, line := range p {
				if n := len([]rune(line)); n > 80 {
					t.Fatalf("%s hal %d: baris %d kolom > 80: %q", kind, pi+1, n, line)
				}
			}
		}
		last := strings.Join(pages[2], "\n")
		if kind == "nota" && (!strings.Contains(last, "Sisa piutang") || !strings.Contains(last, "Terbilang: tiga puluh ribu rupiah") || strings.Contains(strings.Join(pages[0], "\n"), "TOTAL")) {
			t.Fatalf("total dan sisa piutang hanya di lembar terakhir:\n%s", last)
		}
		if kind == "surat-jalan" && strings.Contains(strings.Join(pages[0], "\n")+last, "1.000") {
			t.Fatalf("surat jalan tidak boleh memuat harga:\n%s", last)
		}
	}
	b := BuildNotaBytes(r, "nota")
	if !bytes.HasPrefix(b, []byte{0x1b, '@'}) || bytes.Count(b, []byte{0x0c}) != 3 {
		t.Fatalf("ESC/P: awalan ESC @ dan satu form feed per lembar, dapat %d", bytes.Count(b, []byte{0x0c}))
	}
}

func TestReceivablesSQLite(t *testing.T) { testReceivables(t, filepath.Join(t.TempDir(), "pos.db")) }

func TestReceivablesPostgres(t *testing.T) {
	dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set ARVEPOS_TEST_POSTGRES_URL to a disposable empty database")
	}
	testReceivables(t, dsn)
}

func testReceivables(t *testing.T, database string) {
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
	exec(`INSERT INTO tenants (id, name, slug) VALUES ('rt', 'TB Maju', 'rt'), ('ro', 'Lain', 'ro')`)
	exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES ('ru', 'rt', 'Owner', 'owner@piutang.test', '', 'OWNER'), ('rx', 'ro', 'Lain', 'lain@piutang.test', '', 'OWNER')`)
	exec(`INSERT INTO customers (id, tenant_id, name, customer_type, address) VALUES ('rc', 'rt', 'CV Bangun', 'GENERAL', 'Jl. Semeru 1')`)
	actor := &CurrentUser{ID: "ru", TenantID: "rt", Role: "OWNER"}
	other := &CurrentUser{ID: "rx", TenantID: "ro", Role: "OWNER"}
	if _, err := actSaveProduct(ActionCtx{Store: s, User: actor}, Form{"sku": "SMN", "name": "Semen", "unit": "sak", "price": "50000", "memberPrice": "50000", "wholesalePrice": "50000", "stock": "100", "cost": "40000", "active": "on"}); err != nil {
		t.Fatal(err)
	}
	var pid string
	if err := d.QueryRow(`SELECT id FROM products WHERE tenant_id = 'rt' AND sku = 'SMN'`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	cust, addr := "rc", "Proyek Blok C"
	amt := func(n float64) *float64 { return &n }
	sale := func(in CheckoutInput) (*CheckoutResult, error) {
		in.Items = []CheckoutItem{{ProductID: pid, Qty: 2}}
		in.PaymentMethod = "CASH"
		return s.Checkout(actor, in, nil)
	}
	if _, err := sale(CheckoutInput{Credit: true, Paid: amt(0)}); err == nil {
		t.Fatal("tempo tanpa pelanggan harus ditolak")
	}
	if _, err := sale(CheckoutInput{Credit: true, CustomerID: &cust, Paid: amt(100000)}); err == nil {
		t.Fatal("uang muka = total harus ditolak")
	}
	res, err := sale(CheckoutInput{Credit: true, CustomerID: &cust, Paid: amt(30000), DeliveryAddress: &addr})
	if err != nil {
		t.Fatal(err)
	}
	list, sum, err := s.Receivables(actor, "", "", "", 50)
	if err != nil || len(list) != 1 || sum.Total != 70000 || list[0].Due != 70000 || list[0].Credit != 70000 {
		t.Fatalf("daftar piutang: %v %+v %+v", err, list, sum)
	}
	if l, _, _ := s.Receivables(other, "", "", "", 50); len(l) != 0 {
		t.Fatal("piutang bocor ke toko lain")
	}
	if _, err := s.PayReceivable(other, res.SaleID, 1000, "CASH", ""); err == nil {
		t.Fatal("toko lain tidak boleh membayar piutang toko ini")
	}
	if _, err := s.PayReceivable(actor, res.SaleID, 70001, "CASH", ""); err == nil {
		t.Fatal("bayar melebihi sisa harus ditolak")
	}
	if _, err := s.PayReceivable(actor, res.SaleID, 0, "CASH", ""); err == nil {
		t.Fatal("bayar 0 harus ditolak")
	}
	if left, err := s.PayReceivable(actor, res.SaleID, 20000, "TRANSFER", "BCA"); err != nil || left != 50000 {
		t.Fatalf("cicil: %v sisa %d", err, left)
	}
	if err := s.VoidSale(actor, res.SaleID); err == nil {
		t.Fatal("nota yang sudah dicicil tidak boleh dibatalkan")
	}
	rd, err := s.ReceiptFor(actor, res.SaleID)
	if err != nil || rd.Due != 50000 || rd.Credit != 70000 || rd.Customer == nil || rd.Customer.Address != "Jl. Semeru 1" || rd.DeliveryAddress != addr {
		t.Fatalf("data nota: %v %+v", err, rd)
	}
	if txt := NotaText(rd, "nota"); !strings.Contains(txt, "Sisa piutang") || !strings.Contains(txt, "2 sak") || !strings.Contains(txt, addr) {
		t.Fatalf("nota:\n%s", txt)
	}
	// Pembayaran dari HP offline: kiriman ulang dengan kunci yang sama tidak tercatat dua kali.
	at := Now().Add(-2 * time.Hour)
	for i := 0; i < 2; i++ {
		if left, err := s.PayReceivableRef(actor, res.SaleID, 10000, "CASH", "tagih di proyek", "hp-ref-1", &at); err != nil || left != 40000 {
			t.Fatalf("bayar offline ke-%d: %v sisa %d (mau 40000)", i+1, err, left)
		}
	}
	old := Now().AddDate(0, 0, -400)
	if _, err := s.PayReceivableRef(actor, res.SaleID, 1000, "CASH", "", "hp-ref-2", &old); err == nil {
		t.Fatal("pembayaran offline yang terlalu lama harus ditolak")
	}
	if left, err := s.PayReceivable(actor, res.SaleID, 40000, "CASH", ""); err != nil || left != 0 {
		t.Fatalf("lunas: %v sisa %d", err, left)
	}
	if l, _, _ := s.Receivables(actor, "", "", "", 50); len(l) != 0 {
		t.Fatal("nota lunas masih di daftar belum lunas")
	}
	if l, _, _ := s.Receivables(actor, "paid", "", "", 50); len(l) != 1 {
		t.Fatal("nota lunas tidak muncul di daftar lunas")
	}
	// Batal nota tempo tanpa cicilan: piutang hilang, stok kembali.
	res2, err := sale(CheckoutInput{Credit: true, CustomerID: &cust, Paid: amt(0)})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VoidSale(actor, res2.SaleID); err != nil {
		t.Fatal(err)
	}
	var due int64
	var stock float64
	d.QueryRow(`SELECT due_amount FROM sales WHERE id = ?`, res2.SaleID).Scan(&due)
	d.QueryRow(`SELECT stock FROM products WHERE id = ?`, pid).Scan(&stock)
	if due != 0 || stock != 98 {
		t.Fatalf("setelah batal: sisa %d stok %v (mau 0 dan 98)", due, stock)
	}
}
