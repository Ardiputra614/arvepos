package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"posgo/internal/db"
)

func TestDeliveriesSQLite(t *testing.T) { testDeliveries(t, filepath.Join(t.TempDir(), "pos.db")) }

func TestDeliveriesPostgres(t *testing.T) {
	dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set ARVEPOS_TEST_POSTGRES_URL to a disposable empty database")
	}
	testDeliveries(t, dsn)
}

func testDeliveries(t *testing.T, database string) {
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
	for _, id := range []string{"tb", "lain"} {
		exec(`INSERT INTO tenants (id, name, slug, business_type, tax_rate) VALUES (?, ?, ?, 'GROSIR', 10)`, id, "Toko "+id, id)
		for _, r := range []string{"OWNER", "CASHIER", "WAREHOUSE"} {
			exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES (?, ?, ?, ?, 'x', ?)`, id+r, id, r, id+strings.ToLower(r)+"@uji.test", r)
		}
	}
	exec(`INSERT INTO products (id, tenant_id, sku, name, price, cost, stock, min_stock, unit, product_type) VALUES ('semen', 'tb', 'S', 'Semen', 10000, 4000, 100, 0, 'sak', 'PRODUCT'),
		('besi', 'tb', 'B', 'Besi', 5000, 1000, 100, 0, 'batang', 'PRODUCT'), ('potong', 'tb', 'P', 'Jasa potong', 2000, 0, 0, 0, 'jasa', 'SERVICE')`)
	exec(`INSERT INTO customers (id, tenant_id, name, phone, address, customer_type, points) VALUES ('budi', 'tb', 'Pak Budi', '0812', 'Jl. Rumah', 'GENERAL', 0)`)
	user := func(tenant, role string) *CurrentUser {
		return &CurrentUser{ID: tenant + role, TenantID: tenant, Role: role, Name: role, BusinessType: "GROSIR"}
	}
	owner, kasir, gudang, asing := user("tb", "OWNER"), user("tb", "CASHIER"), user("tb", "WAREHOUSE"), user("lain", "OWNER")
	str := func(v string) *string { return &v }
	num := func(v float64) *float64 { return &v }
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	bad := func(err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("error %v, mau %q", err, want)
		}
	}
	now := Now()
	today, tomorrow, yesterday := DayKey(now), DayKey(now.AddDate(0, 0, 1)), DayKey(now.AddDate(0, 0, -1))
	seller := kasir
	sell := func(semen, besi float64, in CheckoutInput) string {
		t.Helper()
		in.Items = []CheckoutItem{{ProductID: "semen", Qty: semen}, {ProductID: "besi", Qty: besi}, {ProductID: "potong", Qty: 1}}
		in.PaymentMethod = "TRANSFER"
		if in.Paid == nil {
			in.Paid = num(0)
		}
		r, err := s.Checkout(seller, in, nil)
		ok(err)
		return r.SaleID
	}
	one := func(sale string) []Delivery { return s.SaleDeliveries(owner, sale, now) }
	qty := func(x Delivery) map[string]float64 {
		m := map[string]float64{}
		for _, it := range x.Items {
			m[it.Name] = it.Qty
		}
		return m
	}
	item := func(x Delivery, name string) string {
		for _, it := range x.Items {
			if it.Name == name {
				return it.SaleItemID
			}
		}
		return ""
	}

	// Ongkir: (10×10.000 + 4×5.000 + 2.000) + pajak 10% + ongkir 25.000. Pajak dan poin tidak dihitung dari ongkir.
	sale := sell(10, 4, CheckoutInput{CustomerID: str("budi"), DeliveryAddress: str("Jl. Proyek 1"), DeliveryDate: &today, DeliveryDriver: str("Joko"), DeliveryFee: 25000})
	var total, fee, tax, points int64
	ok(d.QueryRow(`SELECT total, delivery_fee, tax, points_earned FROM sales WHERE id = ?`, sale).Scan(&total, &fee, &tax, &points))
	if total != 134200+25000 || fee != 25000 || tax != 12200 || points != 13 {
		t.Fatalf("total %d ongkir %d pajak %d poin %d", total, fee, tax, points)
	}
	list := one(sale)
	if len(list) != 1 || list[0].Status != DeliveryPending || len(list[0].Items) != 2 || deref(list[0].Phone) != "0812" || qty(list[0])["Semen"] != 10 {
		t.Fatalf("kiriman awal %+v", list)
	}
	// Tanpa isian pengiriman (aplikasi lama): tidak ada kiriman dan ongkir 0. Aplikasi lama yang mengirim alamat saja: tercatat tanpa tanggal.
	if plain := sell(1, 1, CheckoutInput{}); len(one(plain)) != 0 {
		t.Fatal("nota biasa tidak boleh punya kiriman")
	}
	old := sell(1, 1, CheckoutInput{DeliveryAddress: str("Jl. Lama")})
	if l := one(old); len(l) != 1 || l[0].Date != nil {
		t.Fatalf("alamat saja %+v", l)
	}
	for _, in := range []CheckoutInput{{DeliveryFee: -1}, {DeliveryFee: 1.5}, {DeliveryDate: str("31/12/2026")}, {DeliveryDriver: str(strings.Repeat("x", 61))}} {
		in.Items, in.PaymentMethod, in.Paid = []CheckoutItem{{ProductID: "semen", Qty: 1}}, "QRIS", num(0)
		if _, err := s.Checkout(kasir, in, nil); err == nil {
			t.Fatalf("harus ditolak: %+v", in)
		}
	}

	// Kirim sebagian: jumlah semua kiriman tetap sama dengan nota.
	first := list[0]
	semen, besi := item(first, "Semen"), item(first, "Besi")
	bad(s.SplitDelivery(gudang, first.ID, map[string]float64{semen: 11}, ""), "antara 0 dan 10")
	bad(s.SplitDelivery(gudang, first.ID, map[string]float64{semen: 1.5}, ""), "satuan utuh")
	bad(s.SplitDelivery(gudang, first.ID, map[string]float64{}, ""), "Isi jumlah")
	bad(s.SplitDelivery(gudang, first.ID, map[string]float64{semen: 10, besi: 4}, ""), "tidak ada sisa")
	bad(s.SplitDelivery(asing, first.ID, map[string]float64{semen: 1}, ""), "tidak ditemukan")
	ok(s.SplitDelivery(gudang, first.ID, map[string]float64{semen: 6}, tomorrow))
	list = one(sale)
	if len(list) != 2 || len(list[0].Items) != 1 || qty(list[0])["Semen"] != 6 || qty(list[1])["Semen"] != 4 || qty(list[1])["Besi"] != 4 || deref(list[1].Date) != tomorrow || list[1].Driver != nil {
		t.Fatalf("setelah dibagi %+v", list)
	}

	// Daftar: hari ini (termasuk tanpa tanggal), terlambat, nanti.
	view := func(u *CurrentUser, filter, q string) []Delivery {
		t.Helper()
		l, _, _, err := s.Deliveries(u, filter, q, "", now)
		ok(err)
		return l
	}
	if l := view(gudang, "", ""); len(l) != 2 {
		t.Fatalf("hari ini %+v", l)
	}
	if l := view(owner, "later", ""); len(l) != 1 || l[0].ID != list[1].ID {
		t.Fatalf("nanti %+v", l)
	}
	if l := view(owner, "", "proyek 1"); len(l) != 1 {
		t.Fatalf("cari %+v", l)
	}
	if l := view(asing, "", ""); len(l) != 0 {
		t.Fatal("kiriman toko lain terlihat")
	}
	ok(s.UpdateDelivery(owner, list[1].ID, DeliveryInput{Date: yesterday, Driver: "Made", Recipient: "Pak Tukang", Address: "Jl. Baru"}))
	l, cnt, drivers, err := s.Deliveries(owner, "", "", "Made", now)
	ok(err)
	if len(l) != 1 || !l[0].Late || cnt.Today != 3 || cnt.Later != 0 || strings.Join(drivers, ",") != "Joko,Made" {
		t.Fatalf("terlambat %+v %+v %v", l, cnt, drivers)
	}

	// Status dan mundur satu langkah.
	set := func(id, to string) error { _, err := s.SetDeliveryStatus(kasir, id, to); return err }
	ok(set(first.ID, DeliveryOnWay))
	ok(set(first.ID, DeliveryOnWay)) // dua kali tekan
	bad(s.SplitDelivery(owner, first.ID, map[string]float64{semen: 1}, ""), "belum berangkat")
	ok(set(first.ID, DeliveryDone))
	bad(set(first.ID, DeliveryPending), "sudah berubah")
	bad(s.UpdateDelivery(owner, first.ID, DeliveryInput{}), "sudah sampai")
	bad(set(first.ID, "NGAWUR"), "sudah berubah")
	if _, err := s.SetDeliveryStatus(asing, first.ID, DeliveryOnWay); err == nil {
		t.Fatal("toko lain bisa mengubah")
	}
	if l := view(owner, "done", ""); len(l) != 1 || l[0].DeliveredAt == nil {
		t.Fatalf("sampai %+v", l)
	}

	// Surat jalan satu kiriman: hanya barangnya, tanpa harga, bisa dicetak gudang.
	note, err := s.DeliveryNoteFor(gudang, sale, list[1].ID)
	ok(err)
	text := NotaText(note, "surat-jalan")
	for _, want := range []string{"SURAT JALAN", "Kiriman 2 dari 2", "(Made)", "Jl. Baru", "Pak Tukang", "4 batang", "4 sak"} {
		if !strings.Contains(text, want) {
			t.Errorf("surat jalan tanpa %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "10.000") || strings.Contains(text, "159.200") || note.Total != 0 {
		t.Error("surat jalan memuat harga")
	}
	if n, _ := s.DeliveryNoteFor(asing, sale, list[1].ID); n != nil {
		t.Error("surat jalan toko lain terbaca")
	}
	rc, err := s.ReceiptFor(owner, sale)
	ok(err)
	if out := NotaText(rc, "nota"); !strings.Contains(out, "Ongkir") || !strings.Contains(out, "159.200") {
		t.Errorf("nota:\n%s", out)
	}
	if !strings.Contains(string(BuildReceipt(*rc, 80)), "Ongkir") {
		t.Error("struk tanpa ongkir")
	}

	// Retur: besi belum ada yang berangkat, jadi kiriman kedua berkurang. Ongkir tidak ikut dikembalikan.
	_, amount, err := s.ReturnSale(owner, sale, map[string]float64{besi: 3}, "")
	ok(err)
	if q := qty(one(sale)[1]); amount != 15000 || q["Besi"] != 1 || q["Semen"] != 4 {
		t.Fatalf("retur %d %v", amount, q)
	}
	seller = owner
	full := sell(1, 1, CheckoutInput{Discount: 7000, DeliveryAddress: str("x"), DeliveryFee: 50000}) // (17.000 - 7.000) + pajak 1.000 = 11.000 tanpa ongkir
	fd := one(full)[0]
	_, amount, err = s.ReturnSale(owner, full, map[string]float64{item(fd, "Semen"): 1, item(fd, "Besi"): 1}, "")
	ok(err)
	if amount != 11000 || one(full)[0].Status != DeliveryCancelled {
		t.Fatalf("retur penuh %d %+v", amount, one(full))
	}

	// Batal nota: kirimannya ikut batal.
	ok(s.VoidSale(owner, old))
	if one(old)[0].Status != DeliveryCancelled {
		t.Fatal("kiriman nota batal masih aktif")
	}
	bad(set(one(old)[0].ID, DeliveryOnWay), "dibatalkan")

	// Menyusul: nota tanpa kiriman bisa dibuatkan belakangan, sekali saja.
	late := sell(2, 1, CheckoutInput{})
	bad(s.StartDelivery(kasir, late, DeliveryInput{}), "alamat")
	ok(s.StartDelivery(kasir, late, DeliveryInput{Address: "Jl. Susulan"}))
	bad(s.StartDelivery(kasir, late, DeliveryInput{Address: "Jl. Susulan"}), "sudah punya")
	if qty(one(late)[0])["Semen"] != 2 {
		t.Fatal("kiriman susulan salah")
	}

	rep := s.SalesReport("tb", ResolveRange("today", "", "", 0, now), "day", "", "")
	if rep.DeliveryFee != 75000 {
		t.Errorf("ongkir di laporan %d", rep.DeliveryFee)
	}
}
