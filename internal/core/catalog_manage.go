package core

import (
	"database/sql"
	"strings"
)

// Mengubah dan menghapus kategori, serta menghapus produk.
//
// Produk dihapus secara lunak: deleted_at diisi dan active = 0, jadi produk hilang dari daftar, kasir,
// dan katalog aplikasi HP, tetapi riwayat penjualan, laporan, dan transaksi offline dari HP yang masih
// menyimpan produk itu tetap utuh. SKU diberi akhiran supaya bisa dipakai lagi untuk produk baru.

// actUpdateCategory: ubah nama dan keterangan kategori.
func actUpdateCategory(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	id := f.Str("id")
	name, _, ok := f.text("name", 60)
	if name == "" {
		return nil, BusinessError("Nama kategori wajib diisi")
	}
	if !ok {
		return nil, BusinessError("Nama kategori maksimal 60 karakter")
	}
	desc, _, ok := f.text("description", 300)
	if !ok {
		return nil, BusinessError("Keterangan maksimal 300 karakter")
	}
	now := Now()
	err := c.Store.tx(func(tx *sql.Tx) error {
		var old string
		if tx.QueryRow(`SELECT name FROM categories WHERE id = ? AND tenant_id = ?`, id, u.TenantID).Scan(&old) != nil {
			return BusinessError("Kategori tidak ditemukan")
		}
		var dup string
		if tx.QueryRow(`SELECT id FROM categories WHERE tenant_id = ? AND name = ? AND id != ?`, u.TenantID, name, id).Scan(&dup) == nil {
			return BusinessError("Nama kategori sudah dipakai")
		}
		if _, err := tx.Exec(`UPDATE categories SET name = ? WHERE id = ? AND tenant_id = ?`, name, id, u.TenantID); err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE categories_meta SET description = ? WHERE category_id = ? AND tenant_id = ?`, nilIfEmpty(desc), id, u.TenantID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if _, err := tx.Exec(`INSERT INTO categories_meta (id, tenant_id, category_id, description, created_at) VALUES (?, ?, ?, ?, ?)`,
				NewUUID(), u.TenantID, id, nilIfEmpty(desc), now.Unix()); err != nil {
				return err
			}
		}
		uid := u.ID
		detail := "Kategori " + name
		if old != name {
			detail = "Kategori " + old + " → " + name
		}
		return c.Store.audit(tx, u.TenantID, &uid, "CATEGORY_UPDATE", &id, detail, now)
	})
	if err != nil {
		return nil, err
	}
	return okMsg("Kategori disimpan"), nil
}

// actDeleteCategory: hapus kategori. Produk di dalamnya tetap ada, tanpa kategori.
func actDeleteCategory(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	id := f.Str("id")
	var name string
	var moved int64
	now := Now()
	err := c.Store.tx(func(tx *sql.Tx) error {
		if tx.QueryRow(`SELECT name FROM categories WHERE id = ? AND tenant_id = ?`, id, u.TenantID).Scan(&name) != nil {
			return BusinessError("Kategori tidak ditemukan")
		}
		res, err := tx.Exec(`UPDATE products SET category_id = NULL WHERE category_id = ? AND tenant_id = ?`, id, u.TenantID)
		if err != nil {
			return err
		}
		moved, _ = res.RowsAffected()
		if _, err := tx.Exec(`DELETE FROM categories WHERE id = ? AND tenant_id = ?`, id, u.TenantID); err != nil {
			return err
		}
		uid := u.ID
		return c.Store.audit(tx, u.TenantID, &uid, "CATEGORY_DELETE", &id, "Kategori "+name+" dihapus ("+itoa(int(moved))+" produk jadi tanpa kategori)", now)
	})
	if err != nil {
		return nil, err
	}
	msg := "Kategori " + name + " dihapus"
	if moved > 0 {
		msg += ". " + itoa(int(moved)) + " produk sekarang tanpa kategori."
	}
	return okMsg(msg), nil
}

// actDeleteProduct: hapus produk (beserta variannya) dari daftar dan kasir.
func actDeleteProduct(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	id := f.Str("id")
	var name string
	now := Now()
	err := c.Store.tx(func(tx *sql.Tx) error {
		var parent sql.NullString
		if tx.QueryRow(`SELECT name, parent_id FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, id, u.TenantID).Scan(&name, &parent) != nil {
			return BusinessError("Produk tidak ditemukan")
		}
		if parent.Valid && parent.String != "" {
			return BusinessError("Varian dihapus dari halaman ubah produk induknya")
		}
		// Induk dan semua variannya. SKU diberi akhiran unik supaya SKU lama bisa dipakai lagi.
		rows, err := tx.Query(`SELECT id, sku FROM products WHERE tenant_id = ? AND deleted_at IS NULL AND (id = ? OR parent_id = ?)`, u.TenantID, id, id)
		if err != nil {
			return err
		}
		type rec struct{ id, sku string }
		var all []rec
		for rows.Next() {
			var r rec
			if rows.Scan(&r.id, &r.sku) == nil {
				all = append(all, r)
			}
		}
		rows.Close()
		for _, r := range all {
			if _, err := tx.Exec(`UPDATE product_packagings SET retired_at = ? WHERE tenant_id = ? AND product_id = ? AND retired_at IS NULL`, now.Unix(), u.TenantID, r.id); err != nil {
				return err
			}
			sku := deletedSKU(r.sku, r.id)
			if _, err := tx.Exec(`UPDATE products SET deleted_at = ?, active = 0, sku = ? WHERE id = ? AND tenant_id = ?`, now.Unix(), sku, r.id, u.TenantID); err != nil {
				return err
			}
		}
		// Resep dan pilihan tambahan produk ini tidak dipakai lagi.
		if _, err := tx.Exec(`DELETE FROM recipes WHERE product_id = ? AND tenant_id = ?`, id, u.TenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM product_option_groups WHERE product_id = ?`, id); err != nil {
			return err
		}
		uid := u.ID
		return c.Store.audit(tx, u.TenantID, &uid, "PRODUCT_DELETE", &id, "Produk "+name+" dihapus", now)
	})
	if err != nil {
		return nil, err
	}
	if c.Store.Publish != nil {
		c.Store.Publish(u.TenantID, "products")
	}
	return okMsg("Produk " + name + " dihapus"), nil
}

// deletedSKU: SKU lama + "~hapus-" + 8 karakter id (maks. 40 karakter, sama dengan batas SKU).
func deletedSKU(sku, id string) string {
	suffix := "~hapus-" + strings.ReplaceAll(id, "-", "")[:8]
	r := []rune(sku)
	if max := 40 - len(suffix); len(r) > max {
		r = r[:max]
	}
	return string(r) + suffix
}
