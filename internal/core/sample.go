package core

import (
	"database/sql"
	"fmt"
)

// Padanan lib/sample-data.ts: data contoh per jenis usaha (SKU berawalan CTH-, bisa dihapus sekaligus).

const SamplePrefix = "CTH-"

type sampleVariant struct {
	attrs []VariantAttr
	price func(v []string) int64
	stock float64
}

type sampleProduct struct {
	name, cat     string
	price, cost   int64
	stock         float64
	typ, unit     string
	decimal       bool
	member, whole int64
	options       []string
	variants      *sampleVariant
}

type sampleGroup struct {
	name     string
	required bool
	max      int
	items    [][2]any
}

var sampleGroups = map[string]sampleGroup{
	"gula":  {"Tingkat gula", true, 1, [][2]any{{"Normal", 0}, {"Less sugar", 0}, {"Tanpa gula", 0}}},
	"es":    {"Es", true, 1, [][2]any{{"Normal ice", 0}, {"Less ice", 0}, {"Tanpa es", 0}}},
	"extra": {"Extra", false, 2, [][2]any{{"Extra shot", 5000}, {"Oat milk", 6000}, {"Whipped cream", 4000}}},
	"kilat": {"Layanan", false, 2, [][2]any{{"Kilat 1 hari", 10000}, {"Parfum premium", 2000}}},
	"salon": {"Tambahan", false, 2, [][2]any{{"Cuci rambut", 10000}, {"Hair tonic", 15000}, {"Pijat kepala", 15000}}},
}

type sampleSet struct {
	products []sampleProduct
	groups   []string
	staff    []string
	counters []string
	services []QueueService
}

var retailSet = sampleSet{products: []sampleProduct{
	{name: "Air Mineral 600ml", cat: "Minuman", price: 4000, cost: 2800, stock: 48},
	{name: "Teh Kotak 250ml", cat: "Minuman", price: 5000, cost: 3500, stock: 36},
	{name: "Mie Instan Goreng", cat: "Makanan", price: 3500, cost: 2700, stock: 60},
	{name: "Gula Pasir 1kg", cat: "Sembako", price: 17000, cost: 15000, stock: 20},
	{name: "Beras Premium 5kg", cat: "Sembako", price: 78000, cost: 70000, stock: 10},
	{name: "Sabun Mandi Batang", cat: "Kebutuhan rumah", price: 4500, cost: 3200, stock: 30},
	{name: "Kaos Polos", cat: "Pakaian", price: 65000, cost: 35000, variants: &sampleVariant{
		attrs: []VariantAttr{{"Ukuran", []string{"S", "M", "L", "XL"}}, {"Warna", []string{"Hitam", "Putih"}}},
		price: func(v []string) int64 {
			if v[0] == "XL" {
				return 70000
			}
			return 65000
		}, stock: 5}},
}}

var sampleSets = map[string]sampleSet{
	"RETAIL": retailSet,
	"UMUM":   retailSet,
	"GROSIR": {products: []sampleProduct{
		{name: "Beras Premium 25kg", cat: "Sembako", price: 340000, member: 330000, whole: 320000, cost: 300000, stock: 40, unit: "karung"},
		{name: "Minyak Goreng 2L", cat: "Sembako", price: 36000, member: 35000, whole: 34000, cost: 32000, stock: 120},
		{name: "Gula Pasir 1kg", cat: "Sembako", price: 17000, member: 16500, whole: 16000, cost: 15000, stock: 200},
		{name: "Telur Ayam 1kg", cat: "Sembako", price: 29000, member: 28500, whole: 28000, cost: 26500, stock: 50, unit: "kg", decimal: true},
		{name: "Mie Instan Goreng (dus isi 40)", cat: "Makanan", price: 125000, member: 122000, whole: 118000, cost: 108000, stock: 30, unit: "dus"},
		{name: "Air Mineral 600ml (dus isi 24)", cat: "Minuman", price: 52000, member: 50000, whole: 48000, cost: 44000, stock: 40, unit: "dus"},
	}},
	"CAFE": {groups: []string{"gula", "es", "extra"}, products: []sampleProduct{
		{name: "Es Kopi Susu", cat: "Kopi", price: 18000, cost: 7000, options: []string{"gula", "es", "extra"}, variants: &sampleVariant{
			attrs: []VariantAttr{{"Ukuran", []string{"Regular", "Large"}}},
			price: func(v []string) int64 {
				if v[0] == "Large" {
					return 23000
				}
				return 18000
			}, stock: 100}},
		{name: "Americano", cat: "Kopi", price: 15000, cost: 5000, stock: 100, options: []string{"gula", "es", "extra"}},
		{name: "Kopi Tubruk", cat: "Kopi", price: 10000, cost: 3000, stock: 100, options: []string{"gula"}},
		{name: "Teh Lemon", cat: "Non-kopi", price: 12000, cost: 4000, stock: 100, options: []string{"gula", "es"}},
		{name: "Matcha Latte", cat: "Non-kopi", price: 22000, cost: 9000, stock: 100, options: []string{"gula", "es", "extra"}},
		{name: "Roti Bakar Cokelat", cat: "Makanan", price: 15000, cost: 6000, stock: 30},
		{name: "Kentang Goreng", cat: "Makanan", price: 15000, cost: 6000, stock: 30},
	}},
	"LAUNDRY": {groups: []string{"kilat"}, products: []sampleProduct{
		{name: "Cuci Kering Setrika", cat: "Kiloan", price: 7000, typ: "SERVICE", unit: "kg", decimal: true, options: []string{"kilat"}},
		{name: "Cuci Kering", cat: "Kiloan", price: 5000, typ: "SERVICE", unit: "kg", decimal: true, options: []string{"kilat"}},
		{name: "Setrika Saja", cat: "Kiloan", price: 4000, typ: "SERVICE", unit: "kg", decimal: true, options: []string{"kilat"}},
		{name: "Bed Cover", cat: "Satuan", price: 25000, typ: "SERVICE", unit: "pcs", options: []string{"kilat"}},
		{name: "Jas / Blazer", cat: "Satuan", price: 20000, typ: "SERVICE", unit: "pcs", options: []string{"kilat"}},
		{name: "Cuci Sepatu", cat: "Satuan", price: 30000, typ: "SERVICE", unit: "pasang"},
	}},
	"BENGKEL": {counters: []string{"Bay 1", "Bay 2"}, products: []sampleProduct{
		{name: "Jasa Ganti Oli", cat: "Jasa", price: 15000, typ: "SERVICE", unit: "jasa"},
		{name: "Servis Ringan", cat: "Jasa", price: 50000, typ: "SERVICE", unit: "jasa"},
		{name: "Tune Up", cat: "Jasa", price: 80000, typ: "SERVICE", unit: "jasa"},
		{name: "Tambal Ban", cat: "Jasa", price: 15000, typ: "SERVICE", unit: "jasa"},
		{name: "Oli Mesin 1L", cat: "Suku cadang", price: 55000, cost: 45000, stock: 20, unit: "botol"},
		{name: "Kampas Rem Depan", cat: "Suku cadang", price: 45000, cost: 32000, stock: 10, unit: "set"},
		{name: "Busi", cat: "Suku cadang", price: 25000, cost: 17000, stock: 15},
	}},
	"SALON": {groups: []string{"salon"}, staff: []string{"Kapster 1", "Kapster 2"}, counters: []string{"Kursi 1", "Kursi 2"}, products: []sampleProduct{
		{name: "Potong Rambut", cat: "Rambut", price: 35000, typ: "SERVICE", unit: "jasa", options: []string{"salon"}},
		{name: "Potong + Cuci", cat: "Rambut", price: 45000, typ: "SERVICE", unit: "jasa", options: []string{"salon"}},
		{name: "Cukur Jenggot", cat: "Rambut", price: 20000, typ: "SERVICE", unit: "jasa"},
		{name: "Creambath", cat: "Perawatan", price: 60000, typ: "SERVICE", unit: "jasa"},
		{name: "Pewarnaan Rambut", cat: "Perawatan", price: 150000, typ: "SERVICE", unit: "jasa"},
		{name: "Pomade", cat: "Produk", price: 65000, cost: 40000, stock: 12},
	}},
	"ANTREAN": {services: []QueueService{
		{Name: "Pendaftaran", Prefix: "A", Counters: []string{"Loket 1", "Loket 2"}},
		{Name: "Konsultasi", Prefix: "B", Counters: []string{"Ruang 1", "Ruang 2"}},
		{Name: "Pengambilan", Prefix: "C", Counters: []string{"Loket 3"}},
	}},
}

// SeedSampleData: isi data contoh di dalam transaksi pendaftaran. Mengembalikan jumlah produk.
func SeedSampleData(tx *sql.Tx, tenantID, businessType, userID string) (int, error) {
	set, ok := sampleSets[businessType]
	if !ok {
		set = retailSet
	}
	now := Now().Unix()
	cats := map[string]string{}
	catID := func(name string) (string, error) {
		if id, ok := cats[name]; ok {
			return id, nil
		}
		id := NewUUID()
		_, err := tx.Exec(`INSERT INTO categories (id, tenant_id, name) VALUES (?, ?, ?)`, id, tenantID, name)
		cats[name] = id
		return id, err
	}
	groupIDs := map[string]string{}
	for _, k := range set.groups {
		g := sampleGroups[k]
		id := NewUUID()
		minSel := 0
		if g.required {
			minSel = 1
		}
		if _, err := tx.Exec(`INSERT INTO option_groups (id, tenant_id, name, min_select, max_select, active, created_at) VALUES (?, ?, ?, ?, ?, 1, ?)`, id, tenantID, g.name, minSel, g.max, now); err != nil {
			return 0, err
		}
		for i, it := range g.items {
			if _, err := tx.Exec(`INSERT INTO option_items (id, group_id, name, price, sort, active) VALUES (?, ?, ?, ?, ?, 1)`, NewUUID(), id, it[0], it[1], i); err != nil {
				return 0, err
			}
		}
		groupIDs[k] = id
	}
	insert := func(id, sku, name, cat, desc, typ, unit string, price, member, whole, cost int64, decimal bool, minStock, stock float64, parent, label, options any, hasVariants bool) error {
		_, err := tx.Exec(`INSERT INTO products (id, tenant_id, category_id, sku, name, description, product_type, unit, price, member_price, wholesale_price, cost, decimal_stock,
			min_stock, stock, parent_id, variant_label, variant_options, has_variants, active, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)`,
			id, tenantID, cat, sku, name, desc, typ, unit, price, member, whole, cost, decimal, minStock, stock, parent, label, options, hasVariants, now)
		return err
	}
	move := func(pid string, qty float64) error {
		_, err := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'RESTOCK', ?, 'Stok contoh', ?)`,
			NewUUID(), tenantID, pid, userID, qty, now)
		return err
	}
	link := func(pid string, opts []string) error {
		for i, k := range opts {
			if g, ok := groupIDs[k]; ok {
				if _, err := tx.Exec(`INSERT INTO product_option_groups (product_id, group_id, sort) VALUES (?, ?, ?)`, pid, g, i); err != nil {
					return err
				}
			}
		}
		return nil
	}
	n := 0
	for i, p := range set.products {
		sku := fmt.Sprintf("%s%03d", SamplePrefix, i+1)
		typ := p.typ
		if typ == "" {
			typ = "PRODUCT"
		}
		unit := p.unit
		if unit == "" {
			unit = "pcs"
			if typ == "SERVICE" {
				unit = "jasa"
			}
		}
		member := p.price
		if p.member != 0 {
			member = p.member
		}
		whole := member
		if p.whole != 0 {
			whole = p.whole
		}
		minStock := 5.0
		if typ == "SERVICE" {
			minStock = 0
		}
		cid, err := catID(p.cat)
		if err != nil {
			return 0, err
		}
		desc := "Contoh. Ubah atau hapus sesuai usaha kamu."
		pid := NewUUID()
		if p.variants != nil {
			combos := [][]string{{}}
			for _, a := range p.variants.attrs {
				var next [][]string
				for _, prev := range combos {
					for _, v := range a.values() {
						next = append(next, append(append([]string{}, prev...), v))
					}
				}
				combos = next
			}
			prices := make([]int64, len(combos))
			minP := int64(-1)
			for j, c := range combos {
				prices[j] = p.variants.price(c)
				if minP < 0 || prices[j] < minP {
					minP = prices[j]
				}
			}
			if err := insert(pid, sku, p.name, cid, desc, typ, unit, minP, minP, minP, p.cost, p.decimal, minStock, 0, nil, nil, JSONStringify(p.variants.attrs), true); err != nil {
				return 0, err
			}
			for j, values := range combos {
				label := variantLabel(values)
				stock := p.variants.stock
				if typ == "SERVICE" {
					stock = 0
				}
				cidv := NewUUID()
				if err := insert(cidv, fmt.Sprintf("%s-%d", sku, j+1), p.name+" - "+label, cid, desc, typ, unit, prices[j], prices[j], prices[j], p.cost, p.decimal, minStock, stock, pid, label, nil, false); err != nil {
					return 0, err
				}
				if stock > 0 {
					if err := move(cidv, stock); err != nil {
						return 0, err
					}
				}
			}
		} else {
			stock := p.stock
			if typ == "SERVICE" {
				stock = 0
			}
			if err := insert(pid, sku, p.name, cid, desc, typ, unit, p.price, member, whole, p.cost, p.decimal, minStock, stock, nil, nil, nil, false); err != nil {
				return 0, err
			}
			if stock > 0 {
				if err := move(pid, stock); err != nil {
					return 0, err
				}
			}
		}
		if err := link(pid, p.options); err != nil {
			return 0, err
		}
		n++
	}
	if set.staff != nil || set.counters != nil || set.services != nil {
		q := DefaultQueueSettings(businessType)
		if set.staff != nil {
			q.Staff = set.staff
		}
		if set.counters != nil {
			q.Counters = set.counters
		}
		if set.services != nil {
			q.Services = set.services
		}
		if _, err := tx.Exec(`UPDATE tenants SET queue_settings = ? WHERE id = ?`, JSONStringify(q), tenantID); err != nil {
			return 0, err
		}
	}
	return n, nil
}

func (a VariantAttr) values() []string { return a.Values }

func (s *Store) HasSampleData(tenantID string) bool {
	var x string
	return s.DB.QueryRow(`SELECT id FROM products WHERE tenant_id = ? AND sku LIKE ? LIMIT 1`, tenantID, SamplePrefix+"%").Scan(&x) == nil
}

// RemoveSampleData: hapus semua produk contoh (penjualan tetap utuh, tautannya ke produk dilepas),
// lalu grup pilihan dan kategori contoh yang tidak dipakai lagi.
func (s *Store) RemoveSampleData(tenantID string) (int, error) {
	removed := 0
	err := s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id, category_id FROM products WHERE tenant_id = ? AND sku LIKE ?`, tenantID, SamplePrefix+"%")
		if err != nil {
			return err
		}
		var ids []any
		catSeen := map[string]bool{}
		var cats []string
		for rows.Next() {
			var id string
			var cat *string
			if rows.Scan(&id, &cat) == nil {
				ids = append(ids, id)
				if cat != nil && !catSeen[*cat] {
					catSeen[*cat] = true
					cats = append(cats, *cat)
				}
			}
		}
		rows.Close()
		if len(ids) == 0 {
			return nil
		}
		removed = len(ids)
		ph := placeholders(len(ids))
		grows, err := tx.Query(`SELECT DISTINCT group_id FROM product_option_groups WHERE product_id IN (`+ph+`)`, ids...)
		if err != nil {
			return err
		}
		var groups []string
		for grows.Next() {
			var g string
			if grows.Scan(&g) == nil {
				groups = append(groups, g)
			}
		}
		grows.Close()
		if _, err := tx.Exec(`UPDATE sale_items SET product_id = NULL WHERE product_id IN (`+ph+`)`, ids...); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM products WHERE id IN (`+ph+`) AND parent_id IS NOT NULL`, ids...); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM products WHERE id IN (`+ph+`)`, ids...); err != nil {
			return err
		}
		for _, g := range groups {
			var used int
			tx.QueryRow(`SELECT count(*) FROM product_option_groups WHERE group_id = ?`, g).Scan(&used)
			if used == 0 {
				if _, err := tx.Exec(`DELETE FROM option_groups WHERE id = ? AND tenant_id = ?`, g, tenantID); err != nil {
					return err
				}
			}
		}
		for _, c := range cats {
			var x string
			if tx.QueryRow(`SELECT id FROM products WHERE tenant_id = ? AND category_id = ? LIMIT 1`, tenantID, c).Scan(&x) != nil {
				if _, err := tx.Exec(`DELETE FROM categories WHERE tenant_id = ? AND id = ?`, tenantID, c); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return removed, err
}
