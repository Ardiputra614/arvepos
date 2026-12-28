package core

import (
	"database/sql"
	"encoding/json"
	"reflect"
	"strings"
	"time"
)

const MaxUnitStock = 1_000_000

// Nil prices follow the corresponding base price. An explicit zero is a price override.
type ProductUnit struct {
	ID                                                  string `json:"id"`
	Name                                                string `json:"name"`
	Factor                                              int64  `json:"factor"`
	Barcode                                             string `json:"barcode"`
	Price                                               *int64 `json:"price"`
	MemberPrice                                         *int64 `json:"memberPrice"`
	WholesalePrice                                      *int64 `json:"wholesalePrice"`
	effectivePrice, effectiveMember, effectiveWholesale int64
}

const productUnitCols = "id, name, factor, barcode, price, member_price, wholesale_price, effective_price, effective_member_price, effective_wholesale_price"

func scanUnit(sc scanner, u *ProductUnit) error {
	return sc.Scan(&u.ID, &u.Name, &u.Factor, &u.Barcode, &u.Price, &u.MemberPrice, &u.WholesalePrice, &u.effectivePrice, &u.effectiveMember, &u.effectiveWholesale)
}

// ListTenantProductUnits: satuan semua produk toko sekaligus, tanpa daftar ID. Dipakai halaman yang memuat seluruh
// katalog, supaya bisa dibaca bersamaan dengan produknya.
func ListTenantProductUnits(q querier, tenantID string) (map[string][]ProductUnit, error) {
	return listUnits(q, ``, tenantID)
}

func ListProductUnits(q querier, tenantID string, ids []string) (map[string][]ProductUnit, error) {
	if len(ids) == 0 {
		return map[string][]ProductUnit{}, nil
	}
	return listUnits(q, ` AND product_id IN (`+placeholders(len(ids))+`)`, append([]any{tenantID}, toAny(ids)...)...)
}

func listUnits(q querier, filter string, args ...any) (map[string][]ProductUnit, error) {
	out := make(map[string][]ProductUnit)
	rows, err := q.Query(`SELECT product_id, `+productUnitCols+` FROM product_packagings
		WHERE tenant_id = ? AND retired_at IS NULL`+filter+` ORDER BY factor, name, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid string
		var u ProductUnit
		if err := rows.Scan(&pid, &u.ID, &u.Name, &u.Factor, &u.Barcode, &u.Price, &u.MemberPrice, &u.WholesalePrice, &u.effectivePrice, &u.effectiveMember, &u.effectiveWholesale); err != nil {
			return nil, err
		}
		out[pid] = append(out[pid], u)
	}
	return out, rows.Err()
}

func findProductUnit(tx *sql.Tx, tenantID, productID, unitID string, offlineAt *time.Time) (ProductUnit, error) {
	var u ProductUnit
	where := "retired_at IS NULL"
	args := []any{tenantID, productID, unitID}
	if offlineAt != nil {
		where = "created_at <= ? AND (retired_at IS NULL OR retired_at >= ?)"
		args = append(args, offlineAt.Add(offlineClockSkew).Unix(), offlineAt.Add(-OfflineMaxAgeDays*day).Unix())
	}
	err := scanUnit(tx.QueryRow(`SELECT `+productUnitCols+` FROM product_packagings
		WHERE tenant_id = ? AND product_id = ? AND id = ? AND `+where, args...), &u)
	if err == sql.ErrNoRows {
		err = BusinessError("Satuan produk sudah berubah atau tidak tersedia. Perbarui katalog.")
	}
	return u, err
}

func readProductUnits(f Form, baseUnit string) ([]ProductUnit, error) {
	raw, has := f.Get("units")
	if !has {
		return nil, nil // old clients preserve the existing configuration
	}
	var units []ProductUnit
	if json.Unmarshal([]byte(raw), &units) != nil || units == nil || len(units) > 20 {
		return nil, BusinessError("Daftar satuan tambahan tidak valid (maksimal 20)")
	}
	names := map[string]bool{strings.ToLower(baseUnit): true}
	barcodes := map[string]bool{}
	for i := range units {
		u := &units[i]
		u.Name = strings.TrimSpace(u.Name)
		u.Barcode = strings.TrimSpace(u.Barcode)
		key := strings.ToLower(u.Name)
		if u.Name == "" || JSLen(u.Name) > 20 || names[key] || u.Factor < 2 || u.Factor > MaxUnitStock {
			return nil, BusinessError("Nama satuan harus unik (maksimal 20 karakter) dan isi harus bulat, 2 sampai 1.000.000")
		}
		names[key] = true
		if JSLen(u.Barcode) > 80 || (u.Barcode != "" && barcodes[u.Barcode]) {
			return nil, BusinessError("Barcode satuan harus unik dan maksimal 80 karakter")
		}
		barcodes[u.Barcode] = true
		for _, price := range []*int64{u.Price, u.MemberPrice, u.WholesalePrice} {
			if price != nil && (*price < 0 || *price > 1_000_000_000) {
				return nil, BusinessError("Harga satuan harus rupiah bulat, 0 sampai 1 miliar")
			}
		}
	}
	return units, nil
}

// Retain historical revisions for pending offline sales. A barcode can be reused only after retirement.
func saveProductUnits(tx *sql.Tx, tenantID, productID string, units []ProductUnit, base productRec, now time.Time) error {
	active, err := ListProductUnits(tx, tenantID, []string{productID})
	if err != nil {
		return err
	}
	before := map[string]ProductUnit{}
	for _, u := range active[productID] {
		before[u.ID] = u
	}
	seen := map[string]bool{}
	keep := map[string]bool{}
	for i := range units {
		u := &units[i]
		u.effectivePrice = valueOr(u.Price, base.Price*u.Factor)
		memberDefault := u.effectivePrice
		if base.MemberPrice != base.Price {
			memberDefault = base.MemberPrice * u.Factor
		}
		u.effectiveMember = valueOr(u.MemberPrice, memberDefault)
		wholesaleDefault := u.effectiveMember
		if base.WholesalePrice != base.MemberPrice {
			wholesaleDefault = base.WholesalePrice * u.Factor
		}
		u.effectiveWholesale = valueOr(u.WholesalePrice, wholesaleDefault)
		if u.ID != "" {
			old, ok := before[u.ID]
			if !ok || seen[u.ID] {
				return BusinessError("Satuan sudah berubah. Buka ulang produk sebelum menyimpan.")
			}
			seen[u.ID] = true
			keep[u.ID] = reflect.DeepEqual(*u, old)
		}
	}
	for id := range before {
		if !keep[id] {
			if _, err := tx.Exec(`UPDATE product_packagings SET retired_at = ? WHERE id = ?`, now.Unix(), id); err != nil {
				return err
			}
		}
	}
	for _, u := range units {
		if keep[u.ID] {
			continue
		}
		if u.Barcode != "" {
			var used bool
			if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM products WHERE tenant_id = ? AND deleted_at IS NULL AND (sku = ? OR barcode = ?)
				UNION ALL SELECT 1 FROM product_packagings WHERE tenant_id = ? AND barcode = ? AND retired_at IS NULL)`,
				tenantID, u.Barcode, u.Barcode, tenantID, u.Barcode).Scan(&used); err != nil {
				return err
			}
			if used {
				return BusinessError("Barcode satuan " + u.Barcode + " sudah dipakai")
			}
		}
		if _, err := tx.Exec(`INSERT INTO product_packagings (id, tenant_id, product_id, name, factor, barcode, price, member_price, wholesale_price, effective_price, effective_member_price, effective_wholesale_price, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, NewUUID(), tenantID, productID, u.Name, u.Factor, u.Barcode, u.Price, u.MemberPrice, u.WholesalePrice, u.effectivePrice, u.effectiveMember, u.effectiveWholesale, now.Unix()); err != nil {
			return err
		}
	}
	return nil
}

func checkUnitBarcode(tx *sql.Tx, tenantID, sku, barcode string) error {
	var used bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM product_packagings WHERE tenant_id = ? AND retired_at IS NULL AND barcode <> '' AND barcode IN (?, ?))`,
		tenantID, sku, barcode).Scan(&used); err != nil {
		return err
	}
	if used {
		return BusinessError("SKU atau barcode sudah dipakai oleh satuan tambahan")
	}
	return nil
}

func valueOr(price *int64, fallback int64) int64 {
	if price != nil {
		return *price
	}
	return fallback
}
