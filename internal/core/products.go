package core

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"math"
	"strings"
)

// Padanan app/actions/products.ts (saveProduct): produk, varian, dan pemasangan pilihan tambahan.

// JSONStringify: seperti JSON.stringify (tanpa escape <, >, &).
func JSONStringify(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimRight(b.String(), "\n")
}

type variantRow struct {
	ID                                 string
	Values                             []string
	SKU, Barcode                       string
	Price, MemberPrice, WholesalePrice int64
	Cost                               int64
	Stock                              float64
	Active                             bool
}

type variantsPayload struct {
	Attrs []VariantAttr
	Rows  []variantRow
}

func variantLabel(values []string) string { return strings.Join(values, " / ") }

func variantKey(values []string) string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = strings.ToLower(strings.TrimSpace(v))
	}
	return strings.Join(out, "\x01")
}

func variantName(product, label string) string { return product + " - " + label }

func parseVariantValues(raw json.RawMessage, minOne string) ([]string, error) {
	var vals []json.RawMessage
	if json.Unmarshal(raw, &vals) != nil {
		return nil, BusinessError("Data varian tidak valid")
	}
	if len(vals) < 1 {
		return nil, BusinessError(minOne)
	}
	if len(vals) > 30 {
		return nil, BusinessError("Maksimal 30 nilai per pilihan varian")
	}
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return nil, BusinessError("Data varian tidak valid")
		}
		s = strings.TrimSpace(s)
		if s == "" || JSLen(s) > 30 {
			return nil, BusinessError("Nilai varian 1 sampai 30 karakter")
		}
		if strings.Contains(s, "/") {
			return nil, BusinessError("Nilai varian tidak boleh memakai garis miring (/)")
		}
		out = append(out, s)
	}
	return out, nil
}

func money(v json.RawMessage, has bool, def int64) (int64, bool) {
	if !has {
		return def, true
	}
	n := coerceJSON(v)
	if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || n < 0 || n > 1_000_000_000 {
		return 0, false
	}
	return int64(n), true
}

// readVariants: nil = tidak dikirim (varian tidak diubah).
func readVariants(f Form) (*variantsPayload, error) {
	raw, has := f.Get("variants")
	if !has || raw == "" {
		return nil, nil
	}
	var top map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &top) != nil {
		var x any
		if json.Unmarshal([]byte(raw), &x) != nil {
			return nil, BusinessError("Data varian tidak valid")
		}
		return nil, BusinessError("Data varian tidak valid")
	}
	var attrsRaw, rowsRaw []map[string]json.RawMessage
	if json.Unmarshal(top["attrs"], &attrsRaw) != nil || json.Unmarshal(top["rows"], &rowsRaw) != nil || top["attrs"] == nil || top["rows"] == nil {
		return nil, BusinessError("Data varian tidak valid")
	}
	v := &variantsPayload{Attrs: []VariantAttr{}, Rows: []variantRow{}}
	for _, a := range attrsRaw {
		var name string
		if json.Unmarshal(a["name"], &name) != nil {
			return nil, BusinessError("Nama pilihan varian wajib diisi")
		}
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, BusinessError("Nama pilihan varian wajib diisi")
		}
		if JSLen(name) > 30 {
			return nil, BusinessError("Nama pilihan varian maksimal 30 karakter")
		}
		vals, err := parseVariantValues(a["values"], "Isi minimal satu nilai varian")
		if err != nil {
			return nil, err
		}
		v.Attrs = append(v.Attrs, VariantAttr{name, vals})
	}
	for _, r := range rowsRaw {
		var row variantRow
		row.Active = true
		if x, ok := r["id"]; ok && string(x) != "null" {
			if json.Unmarshal(x, &row.ID) != nil {
				return nil, BusinessError("Data varian tidak valid")
			}
		}
		vals, err := parseVariantValues(r["values"], "Data varian tidak lengkap. Muat ulang halaman.")
		if err != nil {
			return nil, err
		}
		row.Values = vals
		var sku string
		if json.Unmarshal(r["sku"], &sku) != nil {
			return nil, BusinessError("SKU varian wajib diisi")
		}
		row.SKU = strings.TrimSpace(sku)
		if row.SKU == "" {
			return nil, BusinessError("SKU varian wajib diisi")
		}
		if JSLen(row.SKU) > 40 {
			return nil, BusinessError("SKU varian maksimal 40 karakter")
		}
		if x, ok := r["barcode"]; ok && string(x) != "null" {
			var b string
			if json.Unmarshal(x, &b) != nil || JSLen(strings.TrimSpace(b)) > 80 {
				return nil, BusinessError("Barcode varian maksimal 80 karakter")
			}
			row.Barcode = strings.TrimSpace(b)
		}
		var ok bool
		p, has := r["price"]
		if row.Price, ok = money(p, has, 0); !ok || !has {
			return nil, BusinessError("Harga varian tidak valid")
		}
		for _, m := range []struct {
			key string
			dst *int64
		}{{"memberPrice", &row.MemberPrice}, {"wholesalePrice", &row.WholesalePrice}, {"cost", &row.Cost}} {
			x, has := r[m.key]
			if has && string(x) == "null" {
				return nil, BusinessError("Harga varian tidak valid")
			}
			if *m.dst, ok = money(x, has, 0); !ok {
				return nil, BusinessError("Harga varian tidak valid")
			}
		}
		if x, has := r["stock"]; has {
			n := coerceJSON(x)
			if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1_000_000 {
				return nil, BusinessError("Stok varian tidak valid")
			}
			row.Stock = n
		}
		if x, has := r["active"]; has && string(x) != "null" {
			if json.Unmarshal(x, &row.Active) != nil {
				return nil, BusinessError("Data varian tidak valid")
			}
		}
		v.Rows = append(v.Rows, row)
	}
	if len(v.Attrs) > 3 {
		return nil, BusinessError("Maksimal 3 jenis pilihan varian")
	}
	if len(v.Rows) > 100 {
		return nil, BusinessError("Maksimal 100 varian per produk")
	}
	if len(v.Attrs) == 0 || len(v.Rows) == 0 {
		return &variantsPayload{Attrs: []VariantAttr{}, Rows: []variantRow{}}, nil
	}
	keys, skus := map[string]bool{}, map[string]bool{}
	for _, row := range v.Rows {
		if len(row.Values) != len(v.Attrs) {
			return nil, BusinessError("Data varian tidak lengkap. Muat ulang halaman.")
		}
		k := variantKey(row.Values)
		if keys[k] {
			return nil, BusinessError("Varian " + variantLabel(row.Values) + " dobel")
		}
		keys[k] = true
		if skus[strings.ToLower(row.SKU)] {
			return nil, BusinessError("SKU varian \"" + row.SKU + "\" dobel")
		}
		skus[strings.ToLower(row.SKU)] = true
	}
	return v, nil
}

// productRec: kolom produk yang dipakai saat menyimpan.
type productRec struct {
	ID, Name, SKU, ProductType, Unit   string
	CategoryID, Description, ImageURL  *string
	Barcode, ParentID, VariantLabel    *string
	Price, MemberPrice, WholesalePrice int64
	Cost                               int64
	Stock, MinStock                    float64
	DecimalStock, Active, HasVariants  bool
}

const productRecCols = `id, name, sku, product_type, unit, category_id, description, image_url, barcode, parent_id, variant_label,
	price, member_price, wholesale_price, cost, stock, min_stock, decimal_stock, active, has_variants`

func scanProductRec(sc scanner) (*productRec, error) {
	var p productRec
	err := sc.Scan(&p.ID, &p.Name, &p.SKU, &p.ProductType, &p.Unit, &p.CategoryID, &p.Description, &p.ImageURL, &p.Barcode, &p.ParentID, &p.VariantLabel,
		&p.Price, &p.MemberPrice, &p.WholesalePrice, &p.Cost, &p.Stock, &p.MinStock, &p.DecimalStock, &p.Active, &p.HasVariants)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func childrenOf(tx *sql.Tx, tenantID, parentID string) ([]*productRec, error) {
	rows, err := tx.Query(`SELECT `+productRecCols+` FROM products WHERE tenant_id = ? AND parent_id = ? ORDER BY rowid`, tenantID, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*productRec
	for rows.Next() {
		p, err := scanProductRec(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

const sharedSet = `category_id = ?, description = ?, image_url = ?, product_type = ?, unit = ?, min_stock = ?, decimal_stock = ?`

func sharedArgs(p *productRec) []any {
	return []any{p.CategoryID, p.Description, p.ImageURL, p.ProductType, p.Unit, p.MinStock, p.DecimalStock}
}

func strv(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func syncVariantFields(tx *sql.Tx, tenantID string, parent *productRec) error {
	kids, err := childrenOf(tx, tenantID, parent.ID)
	if err != nil {
		return err
	}
	for _, c := range kids {
		if _, err := tx.Exec(`UPDATE products SET `+sharedSet+`, name = ? WHERE id = ?`, append(sharedArgs(parent), variantName(parent.Name, strv(c.VariantLabel)), c.ID)...); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) saveVariants(tx *sql.Tx, tenantID, userID string, parent *productRec, v *variantsPayload) error {
	existing, err := childrenOf(tx, tenantID, parent.ID)
	if err != nil {
		return err
	}
	byID, byKey := map[string]*productRec{}, map[string]*productRec{}
	for _, x := range existing {
		byID[x.ID] = x
		byKey[variantKey(ValuesOfLabel(x.VariantLabel))] = x
	}
	kept := map[string]bool{}
	now := Now()
	uid := userID
	for _, row := range v.Rows {
		label := variantLabel(row.Values)
		var match *productRec
		if row.ID != "" {
			match = byID[row.ID]
		}
		if match == nil {
			match = byKey[variantKey(row.Values)]
		}
		if err := checkUnitBarcode(tx, tenantID, row.SKU, row.Barcode); err != nil {
			return err
		}
		var dup string
		if tx.QueryRow(`SELECT id FROM products WHERE tenant_id = ? AND sku = ?`, tenantID, row.SKU).Scan(&dup) == nil && (match == nil || dup != match.ID) {
			return BusinessError("SKU \"" + row.SKU + "\" sudah dipakai produk lain")
		}
		name := variantName(parent.Name, label)
		member := row.MemberPrice
		if member == 0 {
			member = row.Price
		}
		wholesale := row.WholesalePrice
		if wholesale == 0 {
			wholesale = member
		}
		var barcode any
		if row.Barcode != "" {
			barcode = row.Barcode
		}
		if match != nil {
			kept[match.ID] = true
			args := append([]any{name, label, row.SKU, barcode, row.Price, member, wholesale, row.Cost, row.Active}, sharedArgs(parent)...)
			if _, err := tx.Exec(`UPDATE products SET name = ?, variant_label = ?, sku = ?, barcode = ?, price = ?, member_price = ?, wholesale_price = ?, cost = ?, active = ?, `+
				sharedSet+` WHERE id = ?`, append(args, match.ID)...); err != nil {
				return err
			}
			if match.Price != row.Price {
				mid := match.ID
				if err := s.audit(tx, tenantID, &uid, "PRICE_CHANGE", &mid, name+": harga umum "+i64s(match.Price)+" → "+i64s(row.Price), now); err != nil {
					return err
				}
			}
			continue
		}
		stock := row.Stock
		if parent.ProductType == "SERVICE" {
			stock = 0
		}
		if !parent.DecimalStock && stock != math.Trunc(stock) {
			return BusinessError("Stok awal " + label + " harus bilangan bulat")
		}
		id := NewUUID()
		args := append([]any{id, tenantID, parent.ID, name, label, row.SKU, barcode, row.Price, member, wholesale, row.Cost, row.Active, stock, now.Unix()}, sharedArgs(parent)...)
		if _, err := tx.Exec(`INSERT INTO products (id, tenant_id, parent_id, name, variant_label, sku, barcode, price, member_price, wholesale_price, cost, active, stock, created_at,
			category_id, description, image_url, product_type, unit, min_stock, decimal_stock) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...); err != nil {
			return err
		}
		kept[id] = true
		if stock > 0 {
			if _, err := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'RESTOCK', ?, 'Stok awal', ?)`,
				NewUUID(), tenantID, id, userID, stock, now.Unix()); err != nil {
				return err
			}
		}
	}
	for _, x := range existing {
		if !kept[x.ID] {
			if _, err := tx.Exec(`UPDATE products SET active = 0, `+sharedSet+`, name = ? WHERE id = ?`, append(sharedArgs(parent), variantName(parent.Name, strv(x.VariantLabel)), x.ID)...); err != nil {
				return err
			}
		}
	}
	if len(v.Rows) > 0 {
		minPrice := v.Rows[0].Price
		for _, r := range v.Rows {
			if r.Price < minPrice {
				minPrice = r.Price
			}
		}
		_, err = tx.Exec(`UPDATE products SET has_variants = 1, variant_options = ?, price = ?, member_price = ?, wholesale_price = ? WHERE id = ?`,
			JSONStringify(v.Attrs), minPrice, minPrice, minPrice, parent.ID)
	} else {
		_, err = tx.Exec(`UPDATE products SET has_variants = 0, variant_options = NULL WHERE id = ?`, parent.ID)
	}
	return err
}

func i64s(n int64) string { return JSNum(float64(n)) }

func readOptionGroupIDs(f Form) []string {
	if _, sent := f.Get("optionGroupsSent"); !sent {
		return nil
	}
	parts := []string{}
	if v, ok := f.Get("optionGroup"); ok {
		parts = append(parts, v)
	}
	parts = append(parts, strings.Split(f.Str("optionGroups"), ",")...)
	seen := map[string]bool{}
	out := []string{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func saveOptionLinks(tx *sql.Tx, tenantID, productID string, ids []string) error {
	if len(ids) > 0 {
		args := append([]any{tenantID}, toAny(ids)...)
		var n int
		tx.QueryRow(`SELECT count(*) FROM option_groups WHERE tenant_id = ? AND id IN (`+placeholders(len(ids))+`)`, args...).Scan(&n)
		if n != len(ids) {
			return BusinessError("Pilihan tambahan tidak ditemukan. Muat ulang halaman.")
		}
	}
	if _, err := tx.Exec(`DELETE FROM product_option_groups WHERE product_id = ?`, productID); err != nil {
		return err
	}
	for i, g := range ids {
		if _, err := tx.Exec(`INSERT INTO product_option_groups (product_id, group_id, sort) VALUES (?, ?, ?)`, productID, g, i); err != nil {
			return err
		}
	}
	return nil
}

func toAny(xs []string) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func actSaveProduct(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("id", zStrOpt{optional: true, noTrim: true}),
		// Pesan dalam bahasa Indonesia (versi Next memakai pesan bawaan zod berbahasa Inggris).
		zStr("sku", zStrOpt{min: 1, minMsg: "SKU wajib diisi", max: 40, maxMsg: "SKU maksimal 40 karakter"}),
		zStr("name", zStrOpt{min: 1, minMsg: "Nama produk wajib diisi", max: 120, maxMsg: "Nama produk maksimal 120 karakter"}),
		zStr("category", zStrOpt{max: 60, maxMsg: "Kategori maksimal 60 karakter", optional: true}),
		zStr("barcode", zStrOpt{max: 80, maxMsg: "Barcode maksimal 80 karakter", optional: true}),
		zStr("description", zStrOpt{max: 500, maxMsg: "Deskripsi maksimal 500 karakter", optional: true}),
		zEnum("productType", true, "PRODUCT", "SERVICE"),
		zStr("unit", zStrOpt{min: 1, minMsg: "Satuan wajib diisi", max: 20, maxMsg: "Satuan maksimal 20 karakter", optional: true}),
		zNum("price", zNumOpt{isInt: true, min: 0, max: 1_000_000_000, emptyIsMissing: true, nanMsg: "Harga jual wajib diisi dengan angka", intMsg: "Harga jual harus rupiah bulat (tanpa koma)", minMsg: "Harga jual tidak boleh negatif", maxMsg: "Harga jual maksimal Rp 1 miliar"}),
		zNum("memberPrice", zNumOpt{isInt: true, min: 0, max: 1_000_000_000, hasDefault: true, nanMsg: "Harga member harus berupa angka", intMsg: "Harga member harus rupiah bulat (tanpa koma)", minMsg: "Harga member tidak boleh negatif", maxMsg: "Harga member maksimal Rp 1 miliar"}),
		zNum("wholesalePrice", zNumOpt{isInt: true, min: 0, max: 1_000_000_000, hasDefault: true, nanMsg: "Harga grosir harus berupa angka", intMsg: "Harga grosir harus rupiah bulat (tanpa koma)", minMsg: "Harga grosir tidak boleh negatif", maxMsg: "Harga grosir maksimal Rp 1 miliar"}),
		zNum("cost", zNumOpt{isInt: true, min: 0, max: 1_000_000_000, hasDefault: true, nanMsg: "Harga modal harus berupa angka", intMsg: "Harga modal harus rupiah bulat (tanpa koma)", minMsg: "Harga modal tidak boleh negatif", maxMsg: "Harga modal maksimal Rp 1 miliar"}),
		zNum("stock", zNumOpt{min: 0, max: 1_000_000, hasDefault: true, nanMsg: "Stok harus berupa angka", minMsg: "Stok tidak boleh negatif", maxMsg: "Stok maksimal 1.000.000"}),
		zNum("minStock", zNumOpt{min: 0, max: 1_000_000, hasDefault: true, nanMsg: "Stok minimum harus berupa angka", minMsg: "Stok minimum tidak boleh negatif", maxMsg: "Stok minimum maksimal 1.000.000"}),
		zStr("decimalStock", zStrOpt{optional: true, noTrim: true}),
		zStr("active", zStrOpt{optional: true, noTrim: true}),
		zStr("imageUrl", zStrOpt{max: 500, optional: true}),
	); err != nil {
		return nil, err
	}
	id := f.Str("id")
	str := func(k string, min, max int, label string) (string, error) {
		v, present, _ := f.text(k, max)
		if min > 0 && (!present || v == "") {
			return "", BusinessError(label + " wajib diisi")
		}
		if JSLen(v) > max {
			return "", BusinessError(label + " maksimal " + itoa(max) + " karakter")
		}
		return v, nil
	}
	sku, err := str("sku", 1, 40, "SKU")
	if err != nil {
		return nil, err
	}
	name, err := str("name", 1, 120, "Nama produk")
	if err != nil {
		return nil, err
	}
	category, err := str("category", 0, 60, "Kategori")
	if err != nil {
		return nil, err
	}
	barcode, err := str("barcode", 0, 80, "Barcode")
	if err != nil {
		return nil, err
	}
	desc, err := str("description", 0, 500, "Deskripsi")
	if err != nil {
		return nil, err
	}
	ptype := "PRODUCT"
	if v, has := f.Get("productType"); has {
		if v != "PRODUCT" && v != "SERVICE" {
			return nil, BusinessError("Jenis produk tidak valid")
		}
		ptype = v
	}
	unit := "pcs"
	if v, has := f.Get("unit"); has {
		v = strings.TrimSpace(v)
		if v == "" || JSLen(v) > 20 {
			return nil, BusinessError("Satuan wajib diisi (maksimal 20 karakter)")
		}
		unit = v
	}
	moneyF := func(k string, def *float64, label string) (int64, error) {
		n, ok := f.num(k, def, 0, 1_000_000_000, true)
		if !ok {
			return 0, BusinessError(label + " harus rupiah bulat, 0 sampai 1 miliar")
		}
		return int64(n), nil
	}
	price, err := moneyF("price", nil, "Harga")
	if err != nil {
		return nil, err
	}
	member, err := moneyF("memberPrice", ptrF(0), "Harga member")
	if err != nil {
		return nil, err
	}
	wholesale, err := moneyF("wholesalePrice", ptrF(0), "Harga grosir")
	if err != nil {
		return nil, err
	}
	cost, err := moneyF("cost", ptrF(0), "Modal")
	if err != nil {
		return nil, err
	}
	stock, ok := f.num("stock", ptrF(0), 0, 1_000_000, false)
	if !ok {
		return nil, BusinessError("Stok tidak valid")
	}
	minStock, ok := f.num("minStock", ptrF(5), 0, 1_000_000, false)
	if !ok {
		return nil, BusinessError("Stok minimum tidak valid")
	}
	image, err := str("imageUrl", 0, 500, "Alamat gambar")
	if err != nil {
		return nil, err
	}
	variants, err := readVariants(f)
	if err != nil {
		return nil, err
	}
	units, err := readProductUnits(f, unit)
	if err != nil {
		return nil, err
	}
	optionIDs := readOptionGroupIDs(f)
	plan := c.Store.EntitlementForTenant(u.TenantID, Now())
	if variants != nil && len(variants.Rows) > 0 && !plan.FVariants {
		return nil, BusinessError("Paket " + plan.Name + " tidak termasuk varian produk. Naikkan paket di Pengaturan › Langganan.")
	}
	if !plan.FPriceTiers {
		member, wholesale = 0, 0
	}
	folder := "pos/" + u.TenantID
	vals := productRec{SKU: sku, Name: name, ProductType: ptype, Unit: unit, Description: nilIfEmpty(desc), Barcode: nilIfEmpty(barcode),
		Price: price, Cost: cost, MinStock: minStock, DecimalStock: f.On("decimalStock"), Active: id == "" || f.On("active")}
	vals.MemberPrice = member
	if vals.MemberPrice == 0 {
		vals.MemberPrice = price
	}
	vals.WholesalePrice = wholesale
	if vals.WholesalePrice == 0 {
		vals.WholesalePrice = vals.MemberPrice
	}
	if image != "" {
		n := NormalizeImageURL(image)
		vals.ImageURL = &n
	}
	now := Now()
	uid := u.ID
	err = c.Store.txT(c.User.TenantID, func(tx *sql.Tx) error {
		if category != "" {
			var cid string
			if tx.QueryRow(`SELECT id FROM categories WHERE tenant_id = ? AND name = ?`, u.TenantID, category).Scan(&cid) != nil {
				cid = NewUUID()
				if _, e := tx.Exec(`INSERT INTO categories (id, tenant_id, name) VALUES (?, ?, ?)`, cid, u.TenantID, category); e != nil {
					return e
				}
			}
			vals.CategoryID = &cid
		}
		if id != "" {
			var parent sql.NullString
			if tx.QueryRow(`SELECT parent_id FROM products WHERE id = ? AND tenant_id = ?`, id, u.TenantID).Scan(&parent) == nil && parent.Valid && parent.String != "" {
				return BusinessError("Ini varian. Ubah lewat produk induknya.")
			}
		}
		if err := checkUnitBarcode(tx, u.TenantID, sku, barcode); err != nil {
			return err
		}
		var dup string
		if tx.QueryRow(`SELECT id FROM products WHERE tenant_id = ? AND sku = ?`, u.TenantID, sku).Scan(&dup) == nil && dup != id {
			return BusinessError("SKU \"" + sku + "\" sudah dipakai produk lain")
		}
		valueArgs := []any{vals.ImageURL, sku, name, vals.CategoryID, vals.Barcode, vals.Description, ptype, unit, price, vals.MemberPrice, vals.WholesalePrice, cost, minStock, vals.DecimalStock, vals.Active}
		const valueCols = `image_url = ?, sku = ?, name = ?, category_id = ?, barcode = ?, description = ?, product_type = ?, unit = ?, price = ?, member_price = ?, wholesale_price = ?, cost = ?, min_stock = ?, decimal_stock = ?, active = ?`
		if id != "" {
			before, e := scanProductRec(tx.QueryRow(`SELECT `+productRecCols+` FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, id, u.TenantID))
			if e != nil {
				return BusinessError("Produk tidak ditemukan")
			}
			if vals.ImageURL != nil && (before.ImageURL == nil || *vals.ImageURL != *before.ImageURL) && !IsAllowedImageURL(*vals.ImageURL, folder) {
				return BusinessError("Gambar harus diunggah lewat aplikasi.")
			}
			r, e := tx.Exec(`UPDATE products SET `+valueCols+` WHERE id = ? AND tenant_id = ?`, append(valueArgs, id, u.TenantID)...)
			if e != nil {
				return e
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return BusinessError("Produk tidak ditemukan")
			}
			for _, ch := range []struct {
				label    string
				from, to int64
			}{{"harga umum", before.Price, price}, {"harga member", before.MemberPrice, vals.MemberPrice}, {"harga grosir", before.WholesalePrice, vals.WholesalePrice}, {"modal", before.Cost, cost}} {
				if ch.from != ch.to {
					pid := id
					if e := c.Store.audit(tx, u.TenantID, &uid, "PRICE_CHANGE", &pid, name+": "+ch.label+" "+i64s(ch.from)+" → "+i64s(ch.to), now); e != nil {
						return e
					}
				}
			}
			if variants != nil && len(variants.Rows) > 0 && !before.HasVariants && before.Stock != 0 {
				return BusinessError("Produk ini masih punya stok " + JSNum(before.Stock) + ". Nolkan stoknya dulu di menu Stok sebelum memakai varian.")
			}
			merged := *before
			merged.ImageURL, merged.SKU, merged.Name, merged.CategoryID, merged.Barcode, merged.Description = vals.ImageURL, sku, name, vals.CategoryID, vals.Barcode, vals.Description
			merged.ProductType, merged.Unit, merged.Price, merged.MemberPrice, merged.WholesalePrice = ptype, unit, price, vals.MemberPrice, vals.WholesalePrice
			merged.Cost, merged.MinStock, merged.DecimalStock, merged.Active = cost, minStock, vals.DecimalStock, vals.Active
			if variants != nil {
				if e := c.Store.saveVariants(tx, u.TenantID, u.ID, &merged, variants); e != nil {
					return e
				}
			} else if before.HasVariants {
				if e := syncVariantFields(tx, u.TenantID, &merged); e != nil {
					return e
				}
			}
			hasVariants := before.HasVariants
			if variants != nil {
				hasVariants = len(variants.Rows) > 0
			}
			if units != nil {
				if len(units) > 0 && (hasVariants || ptype != "PRODUCT") {
					return BusinessError("Satuan tambahan tersedia untuk barang tanpa varian")
				}
				if e := saveProductUnits(tx, u.TenantID, id, units, vals, now); e != nil {
					return e
				}
			} else if hasVariants || ptype != "PRODUCT" || unit != before.Unit ||
				vals.Price != before.Price || vals.MemberPrice != before.MemberPrice || vals.WholesalePrice != before.WholesalePrice {
				active, e := ListProductUnits(tx, u.TenantID, []string{id})
				if e != nil {
					return e
				}
				if len(active[id]) > 0 {
					if hasVariants || ptype != "PRODUCT" || unit != before.Unit {
						return BusinessError("Atur ulang satuan tambahan sebelum mengubah jenis atau satuan dasar")
					}
					if e := saveProductUnits(tx, u.TenantID, id, active[id], vals, now); e != nil {
						return e
					}
				}
			}
			if optionIDs != nil && plan.FOptions {
				return saveOptionLinks(tx, u.TenantID, id, optionIDs)
			}
			return nil
		}
		if vals.ImageURL != nil && !IsAllowedImageURL(*vals.ImageURL, folder) {
			return BusinessError("Gambar harus diunggah lewat aplikasi.")
		}
		var count int
		tx.QueryRow(`SELECT count(*) FROM products WHERE tenant_id = ? AND parent_id IS NULL AND deleted_at IS NULL`, u.TenantID).Scan(&count)
		if !Within(plan.MaxProducts, count+1) {
			return BusinessError(UpgradeMessage(plan, "produk", plan.MaxProducts))
		}
		withVariants := variants != nil && len(variants.Rows) > 0
		initial := stock
		if withVariants {
			initial = 0
		}
		newID := NewUUID()
		if _, e := tx.Exec(`INSERT INTO products (id, tenant_id, image_url, sku, name, category_id, barcode, description, product_type, unit, price, member_price, wholesale_price,
			cost, min_stock, decimal_stock, active, stock, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			append(append([]any{newID, u.TenantID}, valueArgs...), initial, now.Unix())...); e != nil {
			return e
		}
		if len(units) > 0 {
			if withVariants || ptype != "PRODUCT" {
				return BusinessError("Satuan tambahan tersedia untuk barang tanpa varian")
			}
			if e := saveProductUnits(tx, u.TenantID, newID, units, vals, now); e != nil {
				return e
			}
		}
		created := vals
		created.ID, created.Stock = newID, initial
		if withVariants {
			if e := c.Store.saveVariants(tx, u.TenantID, u.ID, &created, variants); e != nil {
				return e
			}
		}
		if optionIDs != nil && plan.FOptions {
			if e := saveOptionLinks(tx, u.TenantID, newID, optionIDs); e != nil {
				return e
			}
		}
		if !withVariants && stock > 0 {
			_, e := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'RESTOCK', ?, 'Stok awal', ?)`,
				NewUUID(), u.TenantID, newID, u.ID, stock, now.Unix())
			return e
		}
		return nil
	})
	if isUnique(err) {
		return nil, BusinessError("SKU \"" + sku + "\" sudah dipakai produk lain")
	}
	if err != nil {
		return nil, asBusiness(err, "Produk gagal disimpan. Coba lagi.", "simpan produk gagal")
	}
	// Golongan obat (apotek): dikirim hanya oleh form yang menampilkannya. Berlaku juga untuk varian produk ini.
	if class, sent := f.Get("drugClass"); sent {
		var val any
		if class != "" {
			if !contains(DrugClasses, class) {
				return nil, BusinessError("Golongan obat tidak dikenal")
			}
			val = class
		}
		if _, e := c.Store.DB.Exec(`UPDATE products SET drug_class = ? WHERE tenant_id = ? AND (sku = ? OR parent_id IN (SELECT id FROM products WHERE tenant_id = ? AND sku = ?))`,
			val, u.TenantID, sku, u.TenantID, sku); e != nil {
			return nil, asBusiness(e, "Golongan obat gagal disimpan.", "simpan golongan obat gagal")
		}
	}
	return ActionResult{}, nil
}
