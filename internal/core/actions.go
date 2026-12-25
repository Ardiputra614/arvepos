package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/text/unicode/norm"
)

// Padanan app/actions/* yang dibuka lewat POST /api/v1/actions/<nama>. Hasil berupa objek yang digabung ke
// { ok: true, ... }; error BusinessError → 422, ForbiddenError → 403.

type ForbiddenError string

func (e ForbiddenError) Error() string { return string(e) }

const errNoPermission = ForbiddenError("Kamu tidak punya izin untuk aksi ini.")

// ActionCtx: kebutuhan aksi dari lapisan server (batas laju dan rahasia tiket upload).
type ActionCtx struct {
	Store  *Store
	User   *CurrentUser
	Secret string
	Limit  func(key string, max int, window time.Duration) (ok bool, retryAfter int)
}

type ActionResult map[string]any

type actionFn func(ActionCtx, Form) (ActionResult, error)

var actions = map[string]actionFn{
	"categories.save":         actSaveCategory,
	"categories.update":       actUpdateCategory,
	"categories.delete":       actDeleteCategory,
	"products.delete":         actDeleteProduct,
	"products.save":           actSaveProduct,
	"products.imageSignature": actImageSignature,
	"stock.change":            actStockChange,
	"stock.opname":            actStockOpname,
	"materials.add":           actAddMaterial,
	"materials.purchase":      actPurchaseMaterial,
	"materials.recipe":        actSaveRecipe,
	"materials.produce":       actProduce,
	"materials.waste":         actWaste,
	"operations.supplier":     actAddSupplier,
	"operations.expense":      actAddExpense,
	"users.add":               actAddUser,
	"users.update":            actUpdateUser,
	"settings.save":           actSaveSettings,
	"stores.create":           actCreateStore,
	"stores.setBranchActive":  actSetBranchActive,
	"notifications.read":      actNotificationRead,
	"notifications.delete":    actNotificationDelete,
	"notifications.deleteRead": func(c ActionCtx, f Form) (ActionResult, error) {
		n, err := c.Store.DeleteReadNotifications(c.User)
		if err != nil {
			return nil, err
		}
		return ActionResult{"deleted": n}, nil
	},
	"customers.add":  actAddCustomer,
	"options.save":   actSaveOptionGroup,
	"options.delete": actDeleteOptionGroup,
}

func IsAction(name string) bool { _, ok := actions[name]; return ok }

func RunAction(ctx ActionCtx, name string, f Form) (ActionResult, error) {
	fn, ok := actions[name]
	if !ok {
		return nil, BusinessError("Aksi tidak dikenal.")
	}
	return fn(ctx, f)
}

func assertPerm(u *CurrentUser, perm string) error {
	if !UserCan(u, perm) {
		return errNoPermission
	}
	if u.Locked {
		return ForbiddenError(SeatLockedMessage)
	}
	return nil
}

func okMsg(msg string) ActionResult { return ActionResult{"ok": msg} }

var planFeatureLabel = map[string]string{
	"fPriceTiers": "Harga member & grosir", "fVariants": "Varian produk (ukuran, warna)", "fOptions": "Pilihan tambahan (gula, es, extra)",
	"fMaterials": "Bahan baku, resep & HPP", "fQueue": "Antrean & layar TV", "fGroupReport": "Laporan gabungan semua cabang",
}

func planHas(p Plan, key string) bool {
	switch key {
	case "fPriceTiers":
		return p.FPriceTiers
	case "fVariants":
		return p.FVariants
	case "fOptions":
		return p.FOptions
	case "fMaterials":
		return p.FMaterials
	case "fQueue":
		return p.FQueue
	case "fGroupReport":
		return p.FGroupReport
	}
	return false
}

func (s *Store) planFeatureError(tenantID, key string) error {
	p := s.EntitlementForTenant(tenantID, Now())
	if !planHas(p, key) {
		return BusinessError(planFeatureLabel[key] + " tidak termasuk paket " + p.Name + ". Naikkan paket di menu Langganan.")
	}
	return nil
}

func LimitLabel(n int) string {
	if n < 0 {
		return "tanpa batas"
	}
	return itoa(n)
}

func UpgradeMessage(p Plan, what string, limit int) string {
	return "Paket " + p.Name + " maksimal " + LimitLabel(limit) + " " + what + ". Naikkan paket di menu Langganan."
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" || err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// ---------- Kategori, pelanggan, notifikasi ----------

func actSaveCategory(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, true,
		zStr("name", zStrOpt{min: 1, max: 60}),
	); err != nil {
		return nil, err
	}
	name, present, ok := f.text("name", 60)
	if !present || name == "" {
		return nil, BusinessError("Nama kategori wajib diisi")
	}
	if !ok {
		return nil, BusinessError("Nama kategori maksimal 60 karakter")
	}
	desc := strings.TrimSpace(f.Str("description"))
	if r := []rune(desc); len(r) > 300 {
		desc = strings.TrimSpace(string(r[:300]))
	}
	now := Now().Unix()
	err := c.Store.tx(func(tx *sql.Tx) error {
		var id string
		if tx.QueryRow(`SELECT id FROM categories WHERE tenant_id = ? AND name = ?`, u.TenantID, name).Scan(&id) == nil {
			_, err := tx.Exec(`UPDATE categories_meta SET description = ? WHERE category_id = ?`, nilIfEmpty(desc), id)
			return err
		}
		id = NewUUID()
		if _, err := tx.Exec(`INSERT INTO categories (id, tenant_id, name) VALUES (?, ?, ?)`, id, u.TenantID, name); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO categories_meta (id, tenant_id, category_id, description, created_at) VALUES (?, ?, ?, ?, ?)`, NewUUID(), u.TenantID, id, nilIfEmpty(desc), now)
		return err
	})
	if err != nil {
		return nil, asBusiness(err, "Kategori gagal disimpan.", "simpan kategori gagal")
	}
	return ActionResult{}, nil
}

var emailRe = regexp.MustCompile(`^[A-Za-z0-9_'+\-.]*[A-Za-z0-9_+-]@([A-Za-z0-9][A-Za-z0-9\-]*\.)+[A-Za-z]{2,}$`)

// ValidEmail: mengikuti aturan email zod (tanpa titik di awal dan tanpa dua titik berurutan).
func ValidEmail(e string) bool {
	return emailRe.MatchString(e) && !strings.HasPrefix(e, ".") && !strings.Contains(e, "..")
}

func actAddCustomer(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermCustomersManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("name", zStrOpt{min: 1, max: 100}),
		zStr("phone", zStrOpt{max: 30, optional: true}),
		zEmail("email", "", true, false),
		zEnum("customerType", true, "GENERAL", "MEMBER", "WHOLESALE"),
	); err != nil {
		return nil, err
	}
	name, present, ok := f.text("name", 100)
	if !present || name == "" {
		return nil, BusinessError("Nama pelanggan wajib diisi")
	}
	if !ok {
		return nil, BusinessError("Nama pelanggan maksimal 100 karakter")
	}
	phone, _, ok := f.text("phone", 30)
	if !ok {
		return nil, BusinessError("Nomor HP maksimal 30 karakter")
	}
	email := ""
	if raw, has := f.Get("email"); has && raw != "" {
		email = strings.TrimSpace(raw)
		if !ValidEmail(email) {
			return nil, BusinessError("Email tidak valid")
		}
	}
	ctype := "GENERAL"
	if v, has := f.Get("customerType"); has {
		if v != "GENERAL" && v != "MEMBER" && v != "WHOLESALE" {
			return nil, BusinessError("Jenis pelanggan tidak valid")
		}
		ctype = v
	}
	address, _, ok := f.text("address", 200)
	if !ok {
		return nil, BusinessError("Alamat maksimal 200 karakter")
	}
	_, err := c.Store.DB.Exec(`INSERT INTO customers (id, tenant_id, name, phone, email, customer_type, created_at, address) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		NewUUID(), u.TenantID, name, nilIfEmpty(phone), nilIfEmpty(email), ctype, Now().Unix(), nilIfEmpty(address))
	if err != nil {
		return nil, asBusiness(err, "Pelanggan gagal disimpan.", "tambah pelanggan gagal")
	}
	return ActionResult{}, nil
}

func actNotificationRead(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermDashboardView); err != nil {
		return nil, err
	}
	_, err := c.Store.DB.Exec(`UPDATE notifications SET read_at = ? WHERE id = ? AND tenant_id = ?`, Now().Unix(), f.Str("id"), u.TenantID)
	if err != nil {
		return nil, asBusiness(err, "Notifikasi gagal diperbarui.", "tandai notifikasi gagal")
	}
	return ActionResult{}, nil
}

// Hapus notifikasi toko (Owner/Admin). Notifikasi berlaku untuk seluruh pengguna toko, jadi kasir tidak bisa menghapus.
func actNotificationDelete(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermSettingsManage); err != nil {
		return nil, err
	}
	if _, err := c.Store.DB.Exec(`DELETE FROM notifications WHERE id = ? AND tenant_id = ?`, f.Str("id"), u.TenantID); err != nil {
		return nil, asBusiness(err, "Notifikasi gagal dihapus.", "hapus notifikasi gagal")
	}
	return ActionResult{}, nil
}

// DeleteReadNotifications: hapus semua notifikasi toko yang sudah dibaca. Mengembalikan jumlah yang dihapus.
func (s *Store) DeleteReadNotifications(u *CurrentUser) (int64, error) {
	if err := assertPerm(u, PermSettingsManage); err != nil {
		return 0, err
	}
	res, err := s.DB.Exec(`DELETE FROM notifications WHERE tenant_id = ? AND read_at IS NOT NULL`, u.TenantID)
	if err != nil {
		return 0, asBusiness(err, "Notifikasi gagal dihapus.", "hapus notifikasi dibaca gagal")
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// MarkAllNotificationsRead: dipakai web (tombol "Tandai semua dibaca").
func (s *Store) MarkAllNotificationsRead(u *CurrentUser) error {
	if err := assertPerm(u, PermDashboardView); err != nil {
		return err
	}
	_, err := s.DB.Exec(`UPDATE notifications SET read_at = ? WHERE tenant_id = ? AND read_at IS NULL`, Now().Unix(), u.TenantID)
	return err
}

// ---------- Upload gambar ----------

func actImageSignature(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	if ok, retry := c.Limit("upload:"+u.ID, 30, time.Minute); !ok {
		return nil, BusinessError("Terlalu banyak percobaan. Coba lagi dalam " + itoa(int(math.Ceil(float64(retry)/60))) + " menit.")
	}
	sig, err := UploadSignature(c.Secret, "pos/"+u.TenantID, Now())
	if err != nil {
		return nil, err
	}
	return ActionResult(sig), nil
}

// ---------- Stok ----------

func actStockChange(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermStockManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("productId", zStrOpt{min: 1, minMsg: "Produk wajib dipilih", noTrim: true}),
		zEnum("type", false, "RESTOCK", "ADJUST"),
		zNum("qty", zNumOpt{min: -1_000_000, max: 1_000_000}),
		zStr("note", zStrOpt{max: 200, optional: true}),
	); err != nil {
		return nil, err
	}
	pid := f.Str("productId")
	if pid == "" {
		return nil, BusinessError("Produk wajib dipilih")
	}
	typ := f.Str("type")
	if typ != "RESTOCK" && typ != "ADJUST" {
		return nil, BusinessError("Jenis penyesuaian tidak valid")
	}
	qty, ok := f.num("qty", nil, -1_000_000, 1_000_000, false)
	if !ok {
		return nil, BusinessError("Jumlah tidak valid")
	}
	note, _, ok := f.text("note", 200)
	if !ok {
		return nil, BusinessError("Catatan maksimal 200 karakter")
	}
	msg, err := c.Store.AdjustStock(u, pid, typ, qty, note, StockAdjustmentOptions{UnitID: f.Str("unitId")})
	if err != nil {
		return nil, err
	}
	return okMsg(msg), nil
}

func actStockOpname(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermStockManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("productId", zStrOpt{min: 1, noTrim: true}),
		zNum("actual", zNumOpt{min: 0, max: 1_000_000}),
		zStr("note", zStrOpt{max: 200, optional: true}),
	); err != nil {
		return nil, err
	}
	pid := f.Str("productId")
	if pid == "" {
		return nil, BusinessError("Produk wajib dipilih")
	}
	actual, ok := f.num("actual", nil, 0, 1_000_000, false)
	if !ok {
		return nil, BusinessError("Stok fisik tidak valid")
	}
	note, _, ok := f.text("note", 200)
	if !ok {
		return nil, BusinessError("Catatan maksimal 200 karakter")
	}
	var name string
	var diff float64
	now := Now().Unix()
	err := c.Store.txT(c.User.TenantID, func(tx *sql.Tx) error {
		var ptype string
		var hasVariants, decimal bool
		var stock float64
		e := tx.QueryRow(`SELECT name, product_type, has_variants, decimal_stock, stock FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, pid, u.TenantID).
			Scan(&name, &ptype, &hasVariants, &decimal, &stock)
		if e == sql.ErrNoRows {
			return BusinessError("Produk tidak ditemukan")
		}
		if e != nil {
			return e
		}
		switch {
		case ptype == "SERVICE":
			return BusinessError("Layanan tidak memakai stok")
		case hasVariants:
			return BusinessError("Stok diatur per varian. Pilih variannya.")
		case !decimal && actual != math.Trunc(actual):
			return BusinessError("Produk ini hanya memakai satuan utuh")
		}
		diff = actual - stock
		if _, e := tx.Exec(`UPDATE products SET stock = ? WHERE id = ? AND tenant_id = ?`, actual, pid, u.TenantID); e != nil {
			return e
		}
		if _, e := tx.Exec(`INSERT INTO stock_opnames (id, tenant_id, user_id, product_id, system_stock, actual_stock, difference, note, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), u.TenantID, u.ID, pid, stock, actual, diff, nilIfEmpty(note), now); e != nil {
			return e
		}
		if diff != 0 {
			mnote := note
			if mnote == "" {
				mnote = "Stock opname"
			}
			if _, e := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'OPNAME', ?, ?, ?)`,
				NewUUID(), u.TenantID, pid, u.ID, diff, mnote, now); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return nil, asBusiness(err, "Stock opname gagal.", "stock opname gagal")
	}
	sign := ""
	if diff >= 0 {
		sign = "+"
	}
	return okMsg("Opname " + name + " selesai (" + sign + JSNum(diff) + ")"), nil
}

// ---------- Bahan baku ----------

func quantity(f Form, k string, min float64, def *float64) (float64, error) {
	v, ok := f.num(k, def, min, 1_000_000, false)
	if !ok {
		return v, BusinessError("Jumlah tidak valid")
	}
	return v, nil
}

type material struct {
	ID, Name            string
	Stock, PurchaseCost float64
}

// materialLow: bahan yang baru saja turun ke stok minimum karena dipakai sebanyak used.
func materialLow(tx *sql.Tx, m *material, used float64) []LowStockItem {
	var min float64
	var unit string
	if tx.QueryRow(`SELECT min_stock, unit FROM materials WHERE id = ?`, m.ID).Scan(&min, &unit) != nil || !crossedMin(m.Stock, m.Stock-used, min) {
		return nil
	}
	return []LowStockItem{{Name: m.Name, Stock: m.Stock - used, MinStock: min, Unit: unit}}
}

func materialOf(tx *sql.Tx, tenantID, id string) *material {
	var m material
	if tx.QueryRow(`SELECT id, name, stock, purchase_cost FROM materials WHERE id = ? AND tenant_id = ?`, id, tenantID).Scan(&m.ID, &m.Name, &m.Stock, &m.PurchaseCost) != nil {
		return nil
	}
	return &m
}

func actAddMaterial(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermStockManage); err != nil {
		return nil, err
	}
	if err := c.Store.planFeatureError(u.TenantID, "fMaterials"); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("sku", zStrOpt{min: 1, minMsg: "SKU wajib diisi", max: 40}),
		zStr("name", zStrOpt{min: 1, minMsg: "Nama bahan wajib diisi", max: 120}),
		zStr("barcode", zStrOpt{max: 80, optional: true}),
		zStr("unit", zStrOpt{min: 1, max: 20}),
		zNum("purchaseCost", zNumOpt{min: 0, max: 1_000_000_000, hasDefault: true}),
		zQuantity("stock", 0, true),
	); err != nil {
		return nil, err
	}
	sku, _, ok := f.text("sku", 40)
	if sku == "" {
		return nil, BusinessError("SKU wajib diisi")
	} else if !ok {
		return nil, BusinessError("SKU maksimal 40 karakter")
	}
	name, _, ok := f.text("name", 120)
	if name == "" {
		return nil, BusinessError("Nama bahan wajib diisi")
	} else if !ok {
		return nil, BusinessError("Nama bahan maksimal 120 karakter")
	}
	barcode, _, ok := f.text("barcode", 80)
	if !ok {
		return nil, BusinessError("Barcode maksimal 80 karakter")
	}
	unit, _, ok := f.text("unit", 20)
	if unit == "" || !ok {
		return nil, BusinessError("Satuan wajib diisi (maksimal 20 karakter)")
	}
	cost, ok := f.num("purchaseCost", ptrF(0), 0, 1_000_000_000, false)
	if !ok {
		return nil, BusinessError("Harga beli tidak valid")
	}
	stock, err := quantity(f, "stock", 0, ptrF(0))
	if err != nil {
		return nil, err
	}
	_, e := c.Store.DB.Exec(`INSERT INTO materials (id, tenant_id, barcode, sku, name, unit, purchase_cost, stock, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		NewUUID(), u.TenantID, nilIfEmpty(barcode), sku, name, unit, cost, stock, Now().Unix())
	if isUnique(e) {
		return nil, BusinessError("SKU bahan \"" + sku + "\" sudah dipakai")
	}
	if e != nil {
		return nil, asBusiness(e, "Bahan gagal ditambahkan.", "tambah bahan gagal")
	}
	return okMsg("Bahan ditambahkan"), nil
}

func actPurchaseMaterial(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermStockManage); err != nil {
		return nil, err
	}
	if err := c.Store.planFeatureError(u.TenantID, "fMaterials"); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("materialId", zStrOpt{min: 1, minMsg: "Bahan wajib dipilih", noTrim: true}),
		zQuantity("qty", 0.0001, false),
		zNum("unitCost", zNumOpt{min: 0, max: 1_000_000_000}),
		zStr("supplier", zStrOpt{max: 120, optional: true}),
		zStr("supplierId", zStrOpt{optional: true, noTrim: true}),
	); err != nil {
		return nil, err
	}
	mid := f.Str("materialId")
	if mid == "" {
		return nil, BusinessError("Bahan wajib dipilih")
	}
	qty, err := quantity(f, "qty", 0.0001, nil)
	if err != nil {
		return nil, err
	}
	unitCost, ok := f.num("unitCost", nil, 0, 1_000_000_000, false)
	if !ok {
		return nil, BusinessError("Harga satuan tidak valid")
	}
	supplier, _, ok := f.text("supplier", 120)
	if !ok {
		return nil, BusinessError("Nama supplier maksimal 120 karakter")
	}
	supplierID := f.Str("supplierId")
	now := Now().Unix()
	err = c.Store.tx(func(tx *sql.Tx) error {
		m := materialOf(tx, u.TenantID, mid)
		if m == nil {
			return BusinessError("Bahan tidak ditemukan")
		}
		if supplierID != "" {
			var x string
			if tx.QueryRow(`SELECT id FROM suppliers WHERE id = ? AND tenant_id = ?`, supplierID, u.TenantID).Scan(&x) != nil {
				return BusinessError("Supplier tidak ditemukan")
			}
		}
		next := unitCost
		if m.Stock+qty > 0 {
			next = (m.Stock*m.PurchaseCost + qty*unitCost) / (m.Stock + qty)
		}
		if _, e := tx.Exec(`UPDATE materials SET stock = stock + ?, purchase_cost = ? WHERE id = ?`, qty, next, m.ID); e != nil {
			return e
		}
		if _, e := tx.Exec(`INSERT INTO material_purchases (id, tenant_id, material_id, qty, unit_cost, total_cost, supplier, supplier_id, purchased_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), u.TenantID, m.ID, qty, unitCost, qty*unitCost, nilIfEmpty(supplier), nilIfEmpty(supplierID), now); e != nil {
			return e
		}
		_, e := tx.Exec(`INSERT INTO material_movements (id, tenant_id, material_id, user_id, type, qty, unit_cost, note, created_at) VALUES (?, ?, ?, ?, 'PURCHASE', ?, ?, ?, ?)`,
			NewUUID(), u.TenantID, m.ID, u.ID, qty, unitCost, nilIfEmpty(supplier), now)
		return e
	})
	if err != nil {
		return nil, asBusiness(err, "Pembelian gagal dicatat", "purchaseMaterial gagal")
	}
	return okMsg("Pembelian dicatat"), nil
}

func actSaveRecipe(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	if err := c.Store.planFeatureError(u.TenantID, "fMaterials"); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("productId", zStrOpt{min: 1, minMsg: "Produk wajib dipilih", noTrim: true}),
		zStr("materialId", zStrOpt{min: 1, minMsg: "Bahan wajib dipilih", noTrim: true}),
		zQuantity("qtyPerUnit", 0.0001, false),
	); err != nil {
		return nil, err
	}
	pid, mid := f.Str("productId"), f.Str("materialId")
	if pid == "" {
		return nil, BusinessError("Produk wajib dipilih")
	}
	if mid == "" {
		return nil, BusinessError("Bahan wajib dipilih")
	}
	q, err := quantity(f, "qtyPerUnit", 0.0001, nil)
	if err != nil {
		return nil, err
	}
	err = c.Store.tx(func(tx *sql.Tx) error {
		var hasVariants bool
		if tx.QueryRow(`SELECT has_variants FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, pid, u.TenantID).Scan(&hasVariants) != nil {
			return BusinessError("Produk tidak ditemukan")
		}
		if hasVariants {
			return BusinessError("Resep dipasang per varian. Pilih variannya.")
		}
		if materialOf(tx, u.TenantID, mid) == nil {
			return BusinessError("Bahan tidak ditemukan")
		}
		_, e := tx.Exec(`INSERT INTO recipes (id, tenant_id, product_id, material_id, qty_per_unit, created_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (product_id, material_id) DO UPDATE SET qty_per_unit = excluded.qty_per_unit`, NewUUID(), u.TenantID, pid, mid, q, Now().Unix())
		return e
	})
	if err != nil {
		return nil, asBusiness(err, "Resep gagal disimpan", "saveRecipe gagal")
	}
	return okMsg("Resep disimpan"), nil
}

func actProduce(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermStockManage); err != nil {
		return nil, err
	}
	if err := c.Store.planFeatureError(u.TenantID, "fMaterials"); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("productId", zStrOpt{min: 1, minMsg: "Produk wajib dipilih", noTrim: true}),
		zNum("qty", zNumOpt{isInt: true, min: 1, minMsg: "Jumlah minimal 1", max: 100_000}),
	); err != nil {
		return nil, err
	}
	pid := f.Str("productId")
	if pid == "" {
		return nil, BusinessError("Produk wajib dipilih")
	}
	qty, ok := f.num("qty", nil, 1, 100_000, true)
	if !ok {
		if !math.IsNaN(qty) && qty < 1 {
			return nil, BusinessError("Jumlah minimal 1")
		}
		return nil, BusinessError("Jumlah produksi tidak valid")
	}
	now := Now().Unix()
	var low []LowStockItem
	err := c.Store.txT(c.User.TenantID, func(tx *sql.Tx) error {
		low = nil // fungsi bisa diulang (lihat Store.tx)
		var name string
		var hasVariants bool
		if tx.QueryRow(`SELECT name, has_variants FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, pid, u.TenantID).Scan(&name, &hasVariants) != nil {
			return BusinessError("Produk tidak ditemukan")
		}
		if hasVariants {
			return BusinessError("Produksi dicatat per varian. Pilih variannya.")
		}
		rows, e := tx.Query(`SELECT material_id, qty_per_unit FROM recipes WHERE product_id = ? AND tenant_id = ?`, pid, u.TenantID)
		if e != nil {
			return e
		}
		type rec struct {
			mid string
			q   float64
		}
		var recipe []rec
		for rows.Next() {
			var r rec
			if rows.Scan(&r.mid, &r.q) == nil {
				recipe = append(recipe, r)
			}
		}
		rows.Close()
		if len(recipe) == 0 {
			return BusinessError("Resep produk belum dibuat")
		}
		total := 0.0
		for _, r := range recipe {
			m := materialOf(tx, u.TenantID, r.mid)
			if m == nil {
				return BusinessError("Bahan pada resep tidak ditemukan")
			}
			need := r.q * qty
			if m.Stock < need {
				return BusinessError("Bahan " + m.Name + " kurang. Sisa " + JSNum(m.Stock))
			}
			total += need * m.PurchaseCost
			if _, e := tx.Exec(`UPDATE materials SET stock = stock - ? WHERE id = ? AND tenant_id = ?`, need, m.ID, u.TenantID); e != nil {
				return e
			}
			low = append(low, materialLow(tx, m, need)...)
			if _, e := tx.Exec(`INSERT INTO material_movements (id, tenant_id, material_id, user_id, type, qty, unit_cost, note, created_at) VALUES (?, ?, ?, ?, 'PRODUCTION', ?, ?, ?, ?)`,
				NewUUID(), u.TenantID, m.ID, u.ID, -need, m.PurchaseCost, "Produksi "+JSNum(qty)+" "+name, now); e != nil {
				return e
			}
		}
		if _, e := tx.Exec(`UPDATE products SET stock = stock + ?, cost = ? WHERE id = ? AND tenant_id = ?`, qty, int64(JSRound(total/qty)), pid, u.TenantID); e != nil {
			return e
		}
		_, e = tx.Exec(`INSERT INTO productions (id, tenant_id, product_id, user_id, qty, total_cost, note, created_at) VALUES (?, ?, ?, ?, ?, ?, 'Produksi dari bahan', ?)`,
			NewUUID(), u.TenantID, pid, u.ID, qty, total, now)
		return e
	})
	if err != nil {
		return nil, asBusiness(err, "Produksi gagal", "produce gagal")
	}
	c.Store.PushLowStock(u.TenantID, low)
	return okMsg("Produksi selesai"), nil
}

func actWaste(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermStockManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("materialId", zStrOpt{min: 1, minMsg: "Bahan wajib dipilih", noTrim: true}),
		zQuantity("qty", 0.0001, false),
		zStr("reason", zStrOpt{max: 200, optional: true}),
	); err != nil {
		return nil, err
	}
	mid := f.Str("materialId")
	if mid == "" {
		return nil, BusinessError("Bahan wajib dipilih")
	}
	qty, err := quantity(f, "qty", 0.0001, nil)
	if err != nil {
		return nil, err
	}
	reason, _, ok := f.text("reason", 200)
	if !ok {
		return nil, BusinessError("Alasan maksimal 200 karakter")
	}
	now := Now().Unix()
	var low []LowStockItem
	err = c.Store.txT(c.User.TenantID, func(tx *sql.Tx) error {
		m := materialOf(tx, u.TenantID, mid)
		if m == nil {
			return BusinessError("Bahan tidak ditemukan")
		}
		if m.Stock < qty {
			return BusinessError("Stok " + m.Name + " tidak cukup")
		}
		if _, e := tx.Exec(`UPDATE materials SET stock = stock - ? WHERE id = ?`, qty, m.ID); e != nil {
			return e
		}
		low = materialLow(tx, m, qty)
		if _, e := tx.Exec(`INSERT INTO material_waste (id, tenant_id, material_id, user_id, qty, unit_cost, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), u.TenantID, m.ID, u.ID, qty, m.PurchaseCost, nilIfEmpty(reason), now); e != nil {
			return e
		}
		note := reason
		if note == "" {
			note = "Waste"
		}
		_, e := tx.Exec(`INSERT INTO material_movements (id, tenant_id, material_id, user_id, type, qty, unit_cost, note, created_at) VALUES (?, ?, ?, ?, 'WASTE', ?, ?, ?, ?)`,
			NewUUID(), u.TenantID, m.ID, u.ID, -qty, m.PurchaseCost, note, now)
		return e
	})
	if err != nil {
		return nil, asBusiness(err, "Waste gagal dicatat", "recordMaterialWaste gagal")
	}
	c.Store.PushLowStock(u.TenantID, low)
	return okMsg("Waste dicatat"), nil
}

// ---------- Operasional ----------

func actAddSupplier(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("name", zStrOpt{min: 1, minMsg: "Nama supplier wajib diisi", max: 120}),
		zStr("phone", zStrOpt{max: 30, optional: true}),
		zStr("address", zStrOpt{max: 200, optional: true}),
	); err != nil {
		return nil, err
	}
	name, _, ok := f.text("name", 120)
	if name == "" {
		return nil, BusinessError("Nama supplier wajib diisi")
	} else if !ok {
		return nil, BusinessError("Nama supplier maksimal 120 karakter")
	}
	phone, _, ok1 := f.text("phone", 30)
	addr, _, ok2 := f.text("address", 200)
	if !ok1 {
		return nil, BusinessError("Nomor HP maksimal 30 karakter")
	}
	if !ok2 {
		return nil, BusinessError("Alamat maksimal 200 karakter")
	}
	_, err := c.Store.DB.Exec(`INSERT INTO suppliers (id, tenant_id, name, phone, address, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		NewUUID(), u.TenantID, name, nilIfEmpty(phone), nilIfEmpty(addr), Now().Unix())
	if err != nil {
		return nil, asBusiness(err, "Supplier gagal ditambahkan.", "tambah supplier gagal")
	}
	return okMsg("Supplier ditambahkan"), nil
}

func actAddExpense(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermSettingsManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("category", zStrOpt{min: 1, minMsg: "Kategori wajib diisi", max: 60}),
		zNum("amount", zNumOpt{refine: func(n float64) bool { return n > 0 && n <= 1_000_000_000 }, refineMsg: "Jumlah biaya tidak valid"}),
		zStr("note", zStrOpt{max: 200, optional: true}),
	); err != nil {
		return nil, err
	}
	cat, _, ok := f.text("category", 60)
	if cat == "" {
		return nil, BusinessError("Kategori wajib diisi")
	} else if !ok {
		return nil, BusinessError("Kategori maksimal 60 karakter")
	}
	amount, has := math.NaN(), false
	if v, ok := f.Get("amount"); ok {
		amount, has = JSNumberString(v), true
	}
	if !has || math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 || amount > 1_000_000_000 {
		return nil, BusinessError("Jumlah biaya tidak valid")
	}
	note, _, ok := f.text("note", 200)
	if !ok {
		return nil, BusinessError("Catatan maksimal 200 karakter")
	}
	now := Now().Unix()
	_, err := c.Store.DB.Exec(`INSERT INTO expenses (id, tenant_id, user_id, category, amount, note, expense_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		NewUUID(), u.TenantID, u.ID, cat, int64(JSRound(amount)), nilIfEmpty(note), now, now)
	if err != nil {
		return nil, asBusiness(err, "Biaya gagal dicatat.", "catat biaya gagal")
	}
	return okMsg("Biaya dicatat"), nil
}

// ---------- Pengguna ----------

func actAddUser(c ActionCtx, f Form) (ActionResult, error) {
	actor := c.User
	if err := assertPerm(actor, PermUsersManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("name", zStrOpt{min: 2, minMsg: "Nama minimal 2 karakter", max: 80}),
		zEmail("email", "Email tidak valid", false, true),
		zStr("password", zStrOpt{min: 8, minMsg: "Password minimal 8 karakter", max: 72, maxMsg: "Password maksimal 72 karakter", noTrim: true}),
		zAny("role"),
	); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(f.Str("name"))
	if _, has := f.Get("name"); !has || JSLen(name) < 2 {
		return nil, BusinessError("Nama minimal 2 karakter")
	}
	if JSLen(name) > 80 {
		return nil, BusinessError("Nama maksimal 80 karakter")
	}
	email := strings.ToLower(strings.TrimSpace(f.Str("email")))
	if !ValidEmail(email) {
		return nil, BusinessError("Email tidak valid")
	}
	pw, hasPw := f.Get("password")
	if !hasPw || JSLen(pw) < 8 {
		return nil, BusinessError("Password minimal 8 karakter")
	}
	if JSLen(pw) > 72 || len(pw) > 72 {
		return nil, BusinessError("Password maksimal 72 karakter")
	}
	role, hasRole := f.Get("role")
	if !hasRole {
		return nil, BusinessError("Peran wajib dipilih")
	}
	if !contains(AssignableRoles(actor.Role), role) {
		return nil, BusinessError("Kamu tidak boleh membuat pengguna dengan peran ini")
	}
	if ok, retry := c.Limit("add-user:"+actor.TenantID, 20, time.Hour); !ok {
		return nil, BusinessError("Terlalu banyak percobaan. Coba lagi dalam " + itoa(int(math.Ceil(float64(retry)/60))) + " menit.")
	}
	var x string
	if c.Store.DB.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&x) == nil {
		return nil, BusinessError("Email sudah dipakai")
	}
	hash, err := HashPassword(pw)
	if err != nil {
		return nil, asBusiness(err, "Pengguna gagal ditambahkan. Coba lagi.", "hash password gagal")
	}
	plan := c.Store.EntitlementForTenant(actor.TenantID, Now())
	// Email harus dibuktikan oleh pemiliknya, sama seperti saat daftar (bila pengiriman email aktif di server).
	userID, verifyNeeded := NewUUID(), EmailFlowsEnabled()
	err = c.Store.tx(func(tx *sql.Tx) error {
		var n int
		tx.QueryRow(`SELECT count(*) FROM users WHERE tenant_id = ? AND active = 1`, actor.TenantID).Scan(&n)
		if !Within(plan.MaxUsers, n+1) {
			return BusinessError(UpgradeMessage(plan, "pengguna aktif", plan.MaxUsers))
		}
		now := Now().Unix()
		var verifiedAt any = now
		if verifyNeeded {
			verifiedAt = nil
		}
		_, e := tx.Exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role, created_at, email_verified_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			userID, actor.TenantID, name, email, hash, role, now, verifiedAt)
		return e
	})
	if isUnique(err) {
		return nil, BusinessError("Email sudah dipakai")
	}
	if err != nil {
		return nil, asBusiness(err, "Pengguna gagal ditambahkan. Coba lagi.", "addUser gagal")
	}
	if verifyNeeded {
		go c.Store.SendVerifyEmail(userID, name, email)
		return okMsg(name + " ditambahkan. Minta buka email " + email + " dan tekan tautan verifikasi (berlaku 24 jam), baru bisa masuk."), nil
	}
	return ActionResult{}, nil
}

func actUpdateUser(c ActionCtx, f Form) (ActionResult, error) {
	actor := c.User
	if err := assertPerm(actor, PermUsersManage); err != nil {
		return nil, err
	}
	userID, role, active, pw := f.Str("userId"), f.Str("role"), f.On("active"), f.Str("newPassword")
	if userID == actor.ID {
		return nil, BusinessError("Untuk mengubah akunmu sendiri, minta pengguna lain (Owner atau Admin).")
	}
	var tName, tRole string
	var tActive bool
	if c.Store.DB.QueryRow(`SELECT name, role, active FROM users WHERE id = ? AND tenant_id = ?`, userID, actor.TenantID).Scan(&tName, &tRole, &tActive) != nil {
		return nil, BusinessError("Pengguna tidak ditemukan")
	}
	allowed := AssignableRoles(actor.Role)
	if !contains(allowed, tRole) {
		return nil, BusinessError("Kamu tidak boleh mengubah pengguna dengan peran ini")
	}
	if !contains(allowed, role) {
		return nil, BusinessError("Kamu tidak boleh memberi peran ini")
	}
	if active && !tActive {
		plan := c.Store.EntitlementForTenant(actor.TenantID, Now())
		var n int
		c.Store.DB.QueryRow(`SELECT count(*) FROM users WHERE tenant_id = ? AND active = 1`, actor.TenantID).Scan(&n)
		if !Within(plan.MaxUsers, n+1) {
			return nil, BusinessError(UpgradeMessage(plan, "pengguna aktif", plan.MaxUsers))
		}
	}
	var hash string
	if pw != "" {
		if JSLen(pw) < 8 {
			return nil, BusinessError("Password minimal 8 karakter")
		}
		if JSLen(pw) > 72 || len(pw) > 72 {
			return nil, BusinessError("Password maksimal 72 karakter")
		}
		h, err := HashPassword(pw)
		if err != nil {
			return nil, asBusiness(err, "Perubahan gagal disimpan.", "hash password gagal")
		}
		hash = h
	}
	err := c.Store.tx(func(tx *sql.Tx) error {
		q, args := `UPDATE users SET role = ?, active = ?`, []any{role, active}
		if hash != "" {
			q += `, password_hash = ?`
			args = append(args, hash)
		}
		if contains(SupervisorRoles, tRole) && !contains(SupervisorRoles, role) {
			// PIN supervisor pernah dikirim ke HP kasir. Sebagai kasir PIN itu jadi bisa dipakai masuk, jadi harus dibuat baru.
			q += `, pin_hash = NULL, pin_failed = 0, pin_locked_until = NULL`
		}
		if _, e := tx.Exec(q+` WHERE id = ? AND tenant_id = ?`, append(args, userID, actor.TenantID)...); e != nil {
			return e
		}
		if hash != "" {
			uid := actor.ID
			return c.Store.audit(tx, actor.TenantID, &uid, "PASSWORD_RESET", &userID, "Password "+tName+" diganti oleh "+actor.Name, Now())
		}
		return nil
	})
	if err != nil {
		return nil, asBusiness(err, "Perubahan gagal disimpan.", "updateUser gagal")
	}
	extra := ""
	if pw != "" {
		extra = ". Sesi lama pengguna itu sudah dicabut"
	}
	return okMsg("Perubahan untuk " + tName + " disimpan" + extra + "."), nil
}

// ---------- Pengaturan & usaha ----------

func actSaveSettings(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermSettingsManage); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("name", zStrOpt{min: 2, minMsg: "Nama toko minimal 2 karakter", max: 80}),
		zStr("address", zStrOpt{max: 200, optional: true}),
		zStr("phone", zStrOpt{max: 30, optional: true}),
		zNum("taxRate", zNumOpt{min: 0, minMsg: "Pajak tidak boleh negatif", max: 100, maxMsg: "Pajak maksimal 100%"}),
		zStr("businessType", zStrOpt{optional: true, noTrim: true}),
		zStr("receiptFooter", zStrOpt{max: 120, optional: true}),
	); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(f.Str("name"))
	if _, has := f.Get("name"); !has || JSLen(name) < 2 {
		return nil, BusinessError("Nama toko minimal 2 karakter")
	}
	if JSLen(name) > 80 {
		return nil, BusinessError("Nama toko maksimal 80 karakter")
	}
	addr, _, ok := f.text("address", 200)
	if !ok {
		return nil, BusinessError("Alamat maksimal 200 karakter")
	}
	phone, _, ok := f.text("phone", 30)
	if !ok {
		return nil, BusinessError("Telepon maksimal 30 karakter")
	}
	// Alamat lengkap (wilayah): dikirim aplikasi/web versi baru; bila ada, alamat, HP, dan wilayah wajib lengkap.
	_, regionSent := f.Get("provinceCode")
	var loc StoreLocation
	if regionSent {
		loc = StoreLocation{Address: addr, Phone: phone, Province: f.Str("provinceCode"), Regency: f.Str("regencyCode"), District: f.Str("districtCode")}
		if err := loc.Validate(); err != nil {
			return nil, err
		}
		addr, phone = loc.Address, loc.Phone
	}
	tax := math.NaN()
	if v, has := f.Get("taxRate"); has {
		tax = JSNumberString(v)
	}
	switch {
	case math.IsNaN(tax) || math.IsInf(tax, 0):
		return nil, BusinessError("Pajak harus berupa angka")
	case tax < 0:
		return nil, BusinessError("Pajak tidak boleh negatif")
	case tax > 100:
		return nil, BusinessError("Pajak maksimal 100%")
	}
	// Biaya layanan (service charge): hanya diubah bila kolomnya dikirim (aplikasi lama tidak mengirimnya).
	service, serviceSent := 0.0, false
	if v, has := f.Get("serviceRate"); has {
		serviceSent = true
		if strings.TrimSpace(v) != "" {
			service = JSNumberString(v)
		}
		switch {
		case math.IsNaN(service) || math.IsInf(service, 0):
			return nil, BusinessError("Biaya layanan harus berupa angka")
		case service < 0:
			return nil, BusinessError("Biaya layanan tidak boleh negatif")
		case service > 50:
			return nil, BusinessError("Biaya layanan maksimal 50%")
		}
	}
	serviceLabel, serviceLabelSent, ok := f.text("serviceLabel", 30)
	if !ok {
		return nil, BusinessError("Nama biaya layanan maksimal 30 karakter")
	}
	footer, footerSent, ok := f.text("receiptFooter", 120)
	if !ok {
		return nil, BusinessError("Teks bawah struk maksimal 120 karakter")
	}
	if bt, has := f.Get("businessType"); has {
		var cur string
		c.Store.DB.QueryRow(`SELECT business_type FROM tenants WHERE id = ?`, u.TenantID).Scan(&cur)
		if bt != cur {
			return nil, BusinessError("Jenis usaha tidak bisa diubah. Hubungi pengelola platform.")
		}
	}
	q, args := `UPDATE tenants SET name = ?, address = ?, phone = ?, tax_rate = ?`, []any{name, nilIfEmpty(addr), nilIfEmpty(phone), tax}
	if regionSent {
		q += `, province_code = ?, regency_code = ?, district_code = ?`
		args = append(args, loc.Province, loc.Regency, loc.District)
	}
	if serviceSent {
		q += `, service_rate = ?`
		args = append(args, service)
	}
	if serviceLabelSent {
		q += `, service_label = ?`
		args = append(args, nilIfEmpty(serviceLabel))
	}
	if footerSent {
		q += `, receipt_footer = ?`
		args = append(args, nilIfEmpty(footer))
	}
	if _, err := c.Store.DB.Exec(q+` WHERE id = ?`, append(args, u.TenantID)...); err != nil {
		return nil, asBusiness(err, "Pengaturan gagal disimpan.", "simpan pengaturan gagal")
	}
	if _, err := c.Store.SavePosSettings(u.TenantID, f); err != nil {
		return nil, err
	}
	return okMsg("Pengaturan toko disimpan"), nil
}

var slugJunk = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify: seperti lib/format.ts (huruf kecil, NFKD, selain a-z0-9 menjadi "-", maks. 40).
func Slugify(s string) string {
	t := norm.NFKD.String(strings.ToLower(s))
	t = strings.Trim(slugJunk.ReplaceAllString(t, "-"), "-")
	if len(t) > 40 {
		t = t[:40]
	}
	return t
}

func actSetBranchActive(c ActionCtx, f Form) (ActionResult, error) {
	active := f.Str("active") == "1"
	if err := c.Store.SetBranchActive(c.User, f.Str("branchId"), active); err != nil {
		return nil, asBusiness(err, "Cabang gagal diubah. Coba lagi.", "setBranchActive gagal")
	}
	if active {
		return okMsg("Cabang diaktifkan kembali."), nil
	}
	return okMsg("Cabang dinonaktifkan. Datanya tetap tersimpan."), nil
}

func actCreateStore(c ActionCtx, f Form) (ActionResult, error) {
	copied, skipped, _, err := c.Store.CreateStore(c.User, f.Str("name"), f.Str("businessType"), f.On("copyProducts"))
	if err != nil {
		return nil, asBusiness(err, "Usaha gagal dibuat. Coba lagi.", "createStore gagal")
	}
	msg := "Usaha baru dibuat."
	if copied > 0 {
		msg += " " + itoa(copied) + " produk disalin dengan stok 0."
	}
	if skipped > 0 {
		msg += " " + itoa(skipped) + " produk tidak disalin karena batas paket."
	}
	return okMsg(msg + " Pindah ke usaha itu lewat daftar di bawah."), nil
}

// CreateStore: usaha/cabang baru milik Owner, opsional menyalin kategori, produk (stok 0), dan pilihan tambahan.
func (s *Store) CreateStore(actor *CurrentUser, rawName, rawType string, copyProducts bool) (copied, skipped int, tenantID string, err error) {
	if actor.Role != "OWNER" {
		return 0, 0, "", BusinessError("Hanya Owner yang bisa menambah usaha atau cabang.")
	}
	name := strings.TrimSpace(rawName)
	if JSLen(name) < 2 || JSLen(name) > 80 {
		return 0, 0, "", BusinessError("Nama usaha 2 sampai 80 karakter.")
	}
	btype := "UMUM"
	if IsBusinessType(rawType) && rawType != "ANTREAN" {
		btype = rawType
	}
	owned := 0
	for _, r := range s.StoresFor(actor.ID) {
		if r.Role == "OWNER" {
			owned++
		}
	}
	if owned >= MaxStoresPerOwner {
		return 0, 0, "", BusinessError("Maksimal " + itoa(MaxStoresPerOwner) + " usaha per Owner.")
	}
	now := Now()
	company, _ := s.CompanyOf(actor.TenantID)
	if company == nil {
		return 0, 0, "", BusinessError("Toko tidak ditemukan")
	}
	plan := s.EntitlementOf(company, now)
	state := AccessOf(company, now).State
	if state != "paid" {
		if state == "trial" {
			return 0, 0, "", BusinessError("Selama trial hanya 1 usaha. Berlangganan untuk " + company.Name + " dan pilih jumlah cabang di menu Langganan.")
		}
		return 0, 0, "", BusinessError("Paket Gratis hanya 1 usaha. Berlangganan untuk " + company.Name + " dan pilih jumlah cabang di menu Langganan.")
	}
	quota, used := s.EffectiveQuota(company, now), s.UsedQuota(company.ID)
	if used >= quota {
		return 0, 0, "", BusinessError("Kuota cabang penuh (" + itoa(used) + " dari " + itoa(quota) + "). Tambah kuota lewat menu Langganan di " + company.Name + ".")
	}
	ts := now.Unix()
	err = s.tx(func(tx *sql.Tx) error {
		slug := Slugify(name)
		if slug == "" {
			slug = "toko"
		}
		var x string
		if IsReservedSlug(slug) || tx.QueryRow(`SELECT id FROM tenants WHERE slug = ?`, slug).Scan(&x) == nil {
			slug += "-" + NewUUID()[:6]
		}
		tenantID = NewUUID()
		if _, e := tx.Exec(`INSERT INTO tenants (id, name, slug, business_type, parent_tenant_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			tenantID, name, slug, btype, company.ID, ts); e != nil {
			return e
		}
		if _, e := tx.Exec(`INSERT INTO memberships (id, user_id, tenant_id, role, created_at) VALUES (?, ?, ?, 'OWNER', ?)`, NewUUID(), actor.ID, tenantID, ts); e != nil {
			return e
		}
		if copyProducts {
			catMap := map[string]string{}
			cats, _ := tx.Query(`SELECT id, name FROM categories WHERE tenant_id = ? ORDER BY rowid`, actor.TenantID)
			type cat struct{ id, name string }
			var cl []cat
			for cats.Next() {
				var c cat
				if cats.Scan(&c.id, &c.name) == nil {
					cl = append(cl, c)
				}
			}
			cats.Close()
			for _, c := range cl {
				nid := NewUUID()
				if _, e := tx.Exec(`INSERT INTO categories (id, tenant_id, name) VALUES (?, ?, ?)`, nid, tenantID, c.name); e != nil {
					return e
				}
				catMap[c.id] = nid
			}
			type prod struct {
				id                   string
				categoryID, parentID *string
				vals                 []any
			}
			rows, e := tx.Query(`SELECT id, category_id, parent_id, sku, barcode, name, description, image_url, product_type, unit, price, cost, min_stock,
				member_price, wholesale_price, decimal_stock, active, variant_label, variant_options, has_variants FROM products WHERE tenant_id = ? AND deleted_at IS NULL ORDER BY rowid`, actor.TenantID)
			if e != nil {
				return e
			}
			var prods []prod
			for rows.Next() {
				var p prod
				v := make([]any, 17)
				ptrs := []any{&p.id, &p.categoryID, &p.parentID}
				for i := range v {
					ptrs = append(ptrs, &v[i])
				}
				if rows.Scan(ptrs...) == nil {
					p.vals = v
					prods = append(prods, p)
				}
			}
			rows.Close()
			sort.SliceStable(prods, func(i, j int) bool { return prods[i].parentID == nil && prods[j].parentID != nil })
			limit := plan.MaxProducts
			productMap := map[string]string{}
			for _, p := range prods {
				if p.parentID != nil {
					if _, ok := productMap[*p.parentID]; !ok {
						continue
					}
				} else if limit >= 0 && copied >= limit {
					skipped++
					continue
				}
				var catID, parent any
				if p.categoryID != nil {
					if v, ok := catMap[*p.categoryID]; ok {
						catID = v
					}
				}
				if p.parentID != nil {
					parent = productMap[*p.parentID]
				}
				nid := NewUUID()
				args := append([]any{nid, tenantID, catID, parent}, p.vals...)
				if _, e := tx.Exec(`INSERT INTO products (id, tenant_id, category_id, parent_id, sku, barcode, name, description, image_url, product_type, unit, price, cost,
					min_stock, member_price, wholesale_price, decimal_stock, active, variant_label, variant_options, has_variants, stock, created_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`, append(args, ts)...); e != nil {
					return e
				}
				productMap[p.id] = nid
				if p.parentID == nil {
					copied++
				}
			}
			groups, e := tx.Query(`SELECT id, name, min_select, max_select, active FROM option_groups WHERE tenant_id = ? ORDER BY rowid`, actor.TenantID)
			if e != nil {
				return e
			}
			type grp struct {
				id, name string
				min, max int
				active   bool
			}
			var gl []grp
			for groups.Next() {
				var g grp
				if groups.Scan(&g.id, &g.name, &g.min, &g.max, &g.active) == nil {
					gl = append(gl, g)
				}
			}
			groups.Close()
			for _, g := range gl {
				ng := NewUUID()
				if _, e := tx.Exec(`INSERT INTO option_groups (id, tenant_id, name, min_select, max_select, active, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
					ng, tenantID, g.name, g.min, g.max, g.active, ts); e != nil {
					return e
				}
				its, e := tx.Query(`SELECT name, price, sort, active FROM option_items WHERE group_id = ? ORDER BY rowid`, g.id)
				if e != nil {
					return e
				}
				type item struct {
					name        string
					price, sort int64
					active      bool
				}
				var il []item
				for its.Next() {
					var it item
					if its.Scan(&it.name, &it.price, &it.sort, &it.active) == nil {
						il = append(il, it)
					}
				}
				its.Close()
				for _, it := range il {
					if _, e := tx.Exec(`INSERT INTO option_items (id, group_id, name, price, sort, active) VALUES (?, ?, ?, ?, ?, ?)`, NewUUID(), ng, it.name, it.price, it.sort, it.active); e != nil {
						return e
					}
				}
				links, e := tx.Query(`SELECT product_id, sort FROM product_option_groups WHERE group_id = ? ORDER BY rowid`, g.id)
				if e != nil {
					return e
				}
				type link struct {
					pid  string
					sort int
				}
				var ll []link
				for links.Next() {
					var l link
					if links.Scan(&l.pid, &l.sort) == nil {
						ll = append(ll, l)
					}
				}
				links.Close()
				for _, l := range ll {
					if pid, ok := productMap[l.pid]; ok {
						if _, e := tx.Exec(`INSERT INTO product_option_groups (product_id, group_id, sort) VALUES (?, ?, ?)`, pid, ng, l.sort); e != nil {
							return e
						}
					}
				}
			}
		}
		detail := "Usaha \"" + name + "\" dibuat oleh " + actor.Name
		if copyProducts {
			detail += ", " + itoa(copied) + " produk disalin dari " + actor.TenantName
		}
		uid := actor.ID
		return s.audit(tx, tenantID, &uid, "STORE_CREATE", &tenantID, detail, now)
	})
	return copied, skipped, tenantID, err
}

// ---------- Pilihan tambahan ----------

type optionItemIn struct {
	ID     *string `json:"id"`
	Name   string  `json:"name"`
	Price  float64 `json:"price"`
	Active bool    `json:"active"`
}

func parseOptionItems(raw string) ([]optionItemIn, error) {
	var arr []map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &arr) != nil {
		var any_ any
		if json.Unmarshal([]byte(raw), &any_) != nil {
			return nil, BusinessError("Daftar pilihan tidak valid")
		}
		return nil, BusinessError("Tambahkan minimal satu pilihan")
	}
	if len(arr) < 1 {
		return nil, BusinessError("Tambahkan minimal satu pilihan")
	}
	if len(arr) > 40 {
		return nil, BusinessError("Maksimal 40 pilihan per grup")
	}
	out := make([]optionItemIn, 0, len(arr))
	for _, m := range arr {
		var it optionItemIn
		it.Active = true
		if v, ok := m["id"]; ok && string(v) != "null" {
			var s string
			if json.Unmarshal(v, &s) != nil {
				return nil, BusinessError("Daftar pilihan tidak valid")
			}
			it.ID = &s
		}
		var name string
		if v, ok := m["name"]; !ok || json.Unmarshal(v, &name) != nil {
			return nil, BusinessError("Nama pilihan wajib diisi")
		}
		it.Name = strings.TrimSpace(name)
		if it.Name == "" {
			return nil, BusinessError("Nama pilihan wajib diisi")
		}
		if JSLen(it.Name) > 40 {
			return nil, BusinessError("Nama pilihan maksimal 40 karakter")
		}
		if v, ok := m["price"]; ok {
			p := coerceJSON(v)
			if math.IsNaN(p) || p != math.Trunc(p) || p < -1_000_000 || p > 100_000_000 {
				return nil, BusinessError("Harga pilihan tidak valid")
			}
			it.Price = p
		}
		if v, ok := m["active"]; ok && string(v) != "null" {
			if json.Unmarshal(v, &it.Active) != nil {
				return nil, BusinessError("Daftar pilihan tidak valid")
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// coerceJSON: Number(nilai JSON) untuk z.coerce.number().
func coerceJSON(v json.RawMessage) float64 {
	t := strings.TrimSpace(string(v))
	switch {
	case t == "null" || t == "false":
		return 0
	case t == "true":
		return 1
	case strings.HasPrefix(t, `"`):
		var s string
		if json.Unmarshal(v, &s) != nil {
			return math.NaN()
		}
		return JSNumberString(s)
	}
	var n float64
	if json.Unmarshal(v, &n) != nil {
		return math.NaN()
	}
	return n
}

func actSaveOptionGroup(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	if err := c.Store.planFeatureError(u.TenantID, "fOptions"); err != nil {
		return nil, err
	}
	// Validasi sama dengan skema zod di versi Next (pesan galat dan urutan field).
	if err := zodCheck(f, false,
		zStr("id", zStrOpt{optional: true, noTrim: true}),
		zStr("name", zStrOpt{min: 1, minMsg: "Nama grup wajib diisi", max: 40}),
		zStr("required", zStrOpt{optional: true, noTrim: true}),
		zNum("maxSelect", zNumOpt{isInt: true, min: 1, max: 20, hasDefault: true}),
		zStr("active", zStrOpt{optional: true, noTrim: true}),
		zStr("items", zStrOpt{min: 2, minMsg: "Tambahkan minimal satu pilihan", noTrim: true}),
	); err != nil {
		return nil, err
	}
	id := f.Str("id")
	name, _, ok := f.text("name", 40)
	if name == "" {
		return nil, BusinessError("Nama grup wajib diisi")
	} else if !ok {
		return nil, BusinessError("Nama grup maksimal 40 karakter")
	}
	maxSel, ok := f.num("maxSelect", ptrF(1), 1, 20, true)
	if !ok {
		return nil, BusinessError("Batas pilihan 1 sampai 20")
	}
	rawItems, has := f.Get("items")
	if !has || JSLen(rawItems) < 2 {
		return nil, BusinessError("Tambahkan minimal satu pilihan")
	}
	items, err := parseOptionItems(rawItems)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	activeCount := 0
	for _, it := range items {
		seen[strings.ToLower(it.Name)] = true
		if it.Active {
			activeCount++
		}
	}
	if len(seen) != len(items) {
		return nil, BusinessError("Ada nama pilihan yang dobel")
	}
	required := f.On("required")
	if required && activeCount == 0 {
		return nil, BusinessError("Grup wajib harus punya minimal satu pilihan aktif")
	}
	maxSelect := int(math.Min(maxSel, math.Max(1, float64(len(items)))))
	minSelect := 0
	if required {
		minSelect = 1
	}
	active := true
	if id != "" {
		active = f.On("active")
	}
	groupID := id
	err = c.Store.tx(func(tx *sql.Tx) error {
		if groupID != "" {
			r, e := tx.Exec(`UPDATE option_groups SET name = ?, min_select = ?, max_select = ?, active = ? WHERE id = ? AND tenant_id = ?`, name, minSelect, maxSelect, active, groupID, u.TenantID)
			if e != nil {
				return e
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return BusinessError("Grup pilihan tidak ditemukan")
			}
		} else {
			groupID = NewUUID()
			if _, e := tx.Exec(`INSERT INTO option_groups (id, tenant_id, name, min_select, max_select, active, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				groupID, u.TenantID, name, minSelect, maxSelect, active, Now().Unix()); e != nil {
				return e
			}
		}
		var keep []any
		for i, it := range items {
			if it.ID != nil && *it.ID != "" {
				r, e := tx.Exec(`UPDATE option_items SET name = ?, price = ?, sort = ?, active = ? WHERE id = ? AND group_id = ?`, it.Name, int64(it.Price), i, it.Active, *it.ID, groupID)
				if e != nil {
					return e
				}
				if n, _ := r.RowsAffected(); n > 0 {
					keep = append(keep, *it.ID)
					continue
				}
			}
			nid := NewUUID()
			if _, e := tx.Exec(`INSERT INTO option_items (id, group_id, name, price, sort, active) VALUES (?, ?, ?, ?, ?, ?)`, nid, groupID, it.Name, int64(it.Price), i, it.Active); e != nil {
				return e
			}
			keep = append(keep, nid)
		}
		if _, e := tx.Exec(`DELETE FROM option_items WHERE group_id = ? AND id NOT IN (`+placeholders(len(keep))+`)`, append([]any{groupID}, keep...)...); e != nil {
			return e
		}
		verb := "Tambah"
		if id != "" {
			verb = "Ubah"
		}
		uid := u.ID
		return c.Store.audit(tx, u.TenantID, &uid, "OPTION_GROUP", &groupID, verb+" pilihan tambahan \""+name+"\" ("+itoa(len(items))+" pilihan)", Now())
	})
	if err != nil {
		return nil, asBusiness(err, "Pilihan gagal disimpan. Coba lagi.", "simpan pilihan gagal")
	}
	if id != "" {
		return okMsg("Pilihan diperbarui"), nil
	}
	return okMsg("Grup pilihan ditambahkan"), nil
}

func actDeleteOptionGroup(c ActionCtx, f Form) (ActionResult, error) {
	u := c.User
	if err := assertPerm(u, PermProductsManage); err != nil {
		return nil, err
	}
	id := f.Str("id")
	var name string
	if c.Store.DB.QueryRow(`SELECT name FROM option_groups WHERE id = ? AND tenant_id = ?`, id, u.TenantID).Scan(&name) != nil {
		return nil, BusinessError("Grup pilihan tidak ditemukan")
	}
	err := c.Store.tx(func(tx *sql.Tx) error {
		if _, e := tx.Exec(`DELETE FROM option_groups WHERE id = ?`, id); e != nil {
			return e
		}
		uid := u.ID
		return c.Store.audit(tx, u.TenantID, &uid, "OPTION_GROUP", &id, "Hapus pilihan tambahan \""+name+"\"", Now())
	})
	if err != nil {
		return nil, asBusiness(err, "Grup pilihan gagal dihapus.", "hapus pilihan gagal")
	}
	return okMsg("\"" + name + "\" dihapus"), nil
}
