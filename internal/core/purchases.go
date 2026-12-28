package core

import (
	"database/sql"
	"math"
	"strings"
	"time"
)

// Pembelian barang ke pemasok + hutang pemasok, batch & kedaluwarsa (FEFO: yang paling dulu kedaluwarsa keluar dulu).
//
// Stok tetap satu angka per produk (products.stock). Batch adalah lapisan di atasnya: produk yang punya batch
// dikurangi per batch saat dijual, dan dikembalikan ke batch yang sama saat nota dibatalkan atau diretur.
// Produk tanpa batch berjalan persis seperti sebelumnya.

var DrugClasses = []string{"BEBAS", "BEBAS_TERBATAS", "KERAS", "PSIKOTROPIKA", "NARKOTIKA"}
var DrugClassLabel = map[string]string{"BEBAS": "Obat bebas", "BEBAS_TERBATAS": "Bebas terbatas", "KERAS": "Obat keras (resep)", "PSIKOTROPIKA": "Psikotropika (resep)", "NARKOTIKA": "Narkotika (resep)"}

// NeedsPrescription: golongan yang hanya boleh diserahkan dengan resep dokter.
func NeedsPrescription(class string) bool {
	return class == "KERAS" || class == "PSIKOTROPIKA" || class == "NARKOTIKA"
}

type PurchaseItemInput struct {
	ProductID string  `json:"productId"`
	Qty       float64 `json:"qty"`      // satuan dasar
	UnitCost  float64 `json:"unitCost"` // harga beli per satuan dasar
	BatchNo   string  `json:"batchNo"`
	ExpiresAt string  `json:"expiresAt"` // YYYY-MM-DD, kosong = tanpa kedaluwarsa
}

type PurchaseInput struct {
	SupplierID string              `json:"supplierId"`
	InvoiceNo  string              `json:"invoiceNo"`
	Note       string              `json:"note"`
	Paid       float64             `json:"paid"`    // dibayar saat barang datang; sisanya menjadi hutang
	DueDate    string              `json:"dueDate"` // jatuh tempo hutang, kosong = 30 hari
	UpdateCost *bool               `json:"updateCost"`
	FromDrawer bool                `json:"fromDrawer"` // pembayaran tunai diambil dari laci kasir (shift terbuka)
	Items      []PurchaseItemInput `json:"items"`
	// Dari HP saat offline: kunci unik (kiriman ulang tidak tercatat dua kali) dan waktu barang dicatat.
	ClientRef string     `json:"-"`
	OfflineAt *time.Time `json:"-"`
}

// offlineRef memeriksa kunci dan waktu kiriman offline dari HP. Mengembalikan waktu yang dipakai (sekarang bila online).
func offlineRef(ref string, at *time.Time) (time.Time, error) {
	now := Now()
	if ref != "" && (len(ref) > 100 || !clientRefRe.MatchString(ref)) {
		return now, BusinessError("Referensi kiriman tidak valid")
	}
	if at == nil {
		return now, nil
	}
	if ref == "" {
		return now, BusinessError("Kiriman offline wajib memakai referensi")
	}
	if at.After(now.Add(offlineClockSkew)) || at.Before(now.Add(-OfflineMaxAgeDays*day)) {
		return now, BusinessError("Waktu kiriman offline di luar batas")
	}
	return *at, nil
}

func parseDay(raw, label string) (*int64, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}
	d, err := time.ParseInLocation("2006-01-02", v, WIB)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return nil, BusinessError(label + " tidak valid")
	}
	t := endOfDayWIB(d)
	return &t, nil
}

func nextDocNumber(tx *sql.Tx, table, tenantID, prefix string, at time.Time) (string, error) {
	p := prefix + strings.ReplaceAll(DayKey(at), "-", "") + "-"
	var count int
	if err := tx.QueryRow(`SELECT count(*) FROM `+table+` WHERE tenant_id = ? AND number LIKE ?`, tenantID, p+"%").Scan(&count); err != nil {
		return "", err
	}
	return p + pad4(count+1), nil
}

// CreatePurchase: catat barang datang dari pemasok. Stok bertambah, batch dibuat bila nomor batch atau tanggal
// kedaluwarsa diisi, harga modal diperbarui (rata-rata tertimbang), dan sisa yang belum dibayar menjadi hutang.
func (s *Store) CreatePurchase(actor *CurrentUser, in PurchaseInput) (id, number string, err error) {
	if !UserCan(actor, PermStockManage) {
		return "", "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if len(in.Items) == 0 {
		return "", "", BusinessError("Isi minimal satu barang")
	}
	if len(in.Items) > 200 {
		return "", "", BusinessError("Maksimal 200 baris per pembelian")
	}
	invoice, note := strings.TrimSpace(in.InvoiceNo), strings.TrimSpace(in.Note)
	if JSLen(invoice) > 60 || JSLen(note) > 200 {
		return "", "", BusinessError("Nomor faktur maksimal 60 dan catatan maksimal 200 karakter")
	}
	type line struct {
		PurchaseItemInput
		expires  *int64
		subtotal int64
	}
	lines := make([]line, 0, len(in.Items))
	var total int64
	for i, it := range in.Items {
		row := "Baris " + itoa(i+1) + ": "
		if it.ProductID == "" {
			return "", "", BusinessError(row + "pilih barangnya")
		}
		if math.IsNaN(it.Qty) || it.Qty <= 0 || it.Qty > MaxUnitStock {
			return "", "", BusinessError(row + "jumlah harus lebih dari 0")
		}
		if !isInt(it.UnitCost) || it.UnitCost < 0 || it.UnitCost > 1e12 {
			return "", "", BusinessError(row + "harga beli harus rupiah bulat")
		}
		it.BatchNo = strings.TrimSpace(it.BatchNo)
		if JSLen(it.BatchNo) > 40 {
			return "", "", BusinessError(row + "nomor batch maksimal 40 karakter")
		}
		exp, e := parseDay(it.ExpiresAt, row+"tanggal kedaluwarsa")
		if e != nil {
			return "", "", e
		}
		sub := int64(JSRound(it.Qty * it.UnitCost))
		total += sub
		lines = append(lines, line{it, exp, sub})
	}
	if total > 9e14 {
		return "", "", BusinessError("Total pembelian terlalu besar")
	}
	if !isInt(in.Paid) || in.Paid < 0 || int64(in.Paid) > total {
		return "", "", BusinessError("Jumlah dibayar harus antara 0 dan total pembelian")
	}
	paid := int64(in.Paid)
	due := total - paid
	now, err := offlineRef(in.ClientRef, in.OfflineAt)
	if err != nil {
		return "", "", err
	}
	var dueAt *int64
	if due > 0 {
		if in.SupplierID == "" {
			return "", "", BusinessError("Pembelian yang belum lunas wajib memilih pemasok")
		}
		d, e := creditDueAt(&in.DueDate, now)
		if e != nil {
			return "", "", e
		}
		dueAt = &d
	}
	updateCost := in.UpdateCost == nil || *in.UpdateCost
	replayed := false
	_ = replayed
	id = NewUUID()
	err = s.txT(actor.TenantID, func(tx *sql.Tx) error {
		if in.SupplierID != "" {
			var x string
			if tx.QueryRow(`SELECT id FROM suppliers WHERE id = ? AND tenant_id = ?`, in.SupplierID, actor.TenantID).Scan(&x) != nil {
				return BusinessError("Pemasok tidak ditemukan")
			}
		}
		if in.ClientRef != "" {
			// Kiriman ulang dari HP: pembelian ini sudah tersimpan, kembalikan yang lama.
			var oldID, oldNumber string
			if tx.QueryRow(`SELECT id, number FROM purchases WHERE tenant_id = ? AND client_ref = ?`, actor.TenantID, in.ClientRef).Scan(&oldID, &oldNumber) == nil {
				id, number, replayed = oldID, oldNumber, true
				return nil
			}
		}
		var e error
		if number, e = nextDocNumber(tx, "purchases", actor.TenantID, "PB-", now); e != nil {
			return e
		}
		if _, e = tx.Exec(`INSERT INTO purchases (id, tenant_id, supplier_id, user_id, number, invoice_no, total, paid, due_amount, due_at, note, status, created_at, client_ref)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'POSTED', ?, ?)`, id, actor.TenantID, nilIfEmpty(in.SupplierID), actor.ID, number, nilIfEmpty(invoice), total, paid, due, dueAt, nilIfEmpty(note), now.Unix(), nilIfEmpty(in.ClientRef)); e != nil {
			return e
		}
		for i, l := range lines {
			row := "Baris " + itoa(i+1) + ": "
			var name, ptype string
			var hasVariants, decimal bool
			var stock float64
			var cost int64
			e := tx.QueryRow(`SELECT name, product_type, has_variants, decimal_stock, stock, cost FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, l.ProductID, actor.TenantID).
				Scan(&name, &ptype, &hasVariants, &decimal, &stock, &cost)
			if e == sql.ErrNoRows {
				return BusinessError(row + "barang tidak ditemukan")
			}
			if e != nil {
				return e
			}
			if ptype == "SERVICE" || hasVariants {
				return BusinessError(row + name + " tidak punya stok (layanan atau induk varian). Pilih variannya.")
			}
			if !decimal && !isInt(l.Qty) {
				return BusinessError(row + "jumlah " + name + " harus bulat")
			}
			if stock+l.Qty > MaxUnitStock {
				return BusinessError(row + "stok " + name + " melebihi batas")
			}
			newCost := cost
			if updateCost && l.UnitCost > 0 {
				if stock > 0 {
					newCost = int64(JSRound((stock*float64(cost) + l.Qty*l.UnitCost) / (stock + l.Qty)))
				} else {
					newCost = int64(l.UnitCost)
				}
			}
			if _, e = tx.Exec(`UPDATE products SET stock = stock + ?, cost = ? WHERE id = ? AND tenant_id = ?`, l.Qty, newCost, l.ProductID, actor.TenantID); e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'RESTOCK', ?, ?, ?)`,
				NewUUID(), actor.TenantID, l.ProductID, actor.ID, l.Qty, "Pembelian "+number, now.Unix()); e != nil {
				return e
			}
			var batchID any
			if l.BatchNo != "" || l.expires != nil {
				bid := NewUUID()
				batchID = bid
				if _, e = tx.Exec(`INSERT INTO product_batches (id, tenant_id, product_id, batch_no, expires_at, qty, initial_qty, purchase_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					bid, actor.TenantID, l.ProductID, l.BatchNo, l.expires, l.Qty, l.Qty, id, now.Unix()); e != nil {
					return e
				}
			}
			if _, e = tx.Exec(`INSERT INTO purchase_items (id, tenant_id, purchase_id, product_id, name, qty, unit_cost, subtotal, batch_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				NewUUID(), actor.TenantID, id, l.ProductID, name, l.Qty, int64(l.UnitCost), l.subtotal, batchID, now.Unix()); e != nil {
				return e
			}
		}
		if paid > 0 {
			if e := payableCash(tx, actor, in.FromDrawer, paid, "Bayar pembelian "+number, now); e != nil {
				return e
			}
			if _, e := tx.Exec(`INSERT INTO payable_payments (id, tenant_id, purchase_id, supplier_id, user_id, amount, method, note, created_at) VALUES (?, ?, ?, ?, ?, ?, 'CASH', ?, ?)`,
				NewUUID(), actor.TenantID, id, nilIfEmpty(in.SupplierID), actor.ID, paid, "Dibayar saat barang datang", now.Unix()); e != nil {
				return e
			}
		}
		return s.audit(tx, actor.TenantID, &actor.ID, "PURCHASE", &id, "Pembelian "+number+" total "+FormatRupiah(float64(total))+", hutang "+FormatRupiah(float64(due)), now)
	})
	return id, number, err
}

// payableCash: uang keluar dari laci kasir untuk membayar pemasok (hanya bila diminta dan shift terbuka).
func payableCash(tx *sql.Tx, actor *CurrentUser, fromDrawer bool, amount int64, note string, now time.Time) error {
	if !fromDrawer {
		return nil
	}
	shiftID, _, _, ok := openShiftOf(tx, actor)
	if !ok {
		return BusinessError("Tidak ada shift terbuka untuk mengambil uang dari laci. Buka shift dulu atau hilangkan centang \"ambil dari laci\".")
	}
	_, e := tx.Exec(`INSERT INTO cash_movements (id, tenant_id, shift_id, user_id, type, amount, note, created_at) VALUES (?, ?, ?, ?, 'OUT', ?, ?, ?)`,
		NewUUID(), actor.TenantID, shiftID, actor.ID, amount, note, now.Unix())
	return e
}

// PayPayable: bayar (cicil atau lunasi) hutang satu pembelian. Mengembalikan sisa hutang.
func (s *Store) PayPayable(actor *CurrentUser, purchaseID string, amount float64, method, noteRaw string, fromDrawer bool) (remaining int64, err error) {
	return s.PayPayableRef(actor, purchaseID, amount, method, noteRaw, fromDrawer, "", nil)
}

// PayPayableRef: sama, dengan kunci unik dan waktu bayar dari HP yang sedang offline.
func (s *Store) PayPayableRef(actor *CurrentUser, purchaseID string, amount float64, method, noteRaw string, fromDrawer bool, clientRef string, paidAt *time.Time) (remaining int64, err error) {
	at, err := offlineRef(clientRef, paidAt)
	if err != nil {
		return 0, err
	}
	if !UserCan(actor, PermStockManage) {
		return 0, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if !isInt(amount) || amount < 1 {
		return 0, BusinessError("Jumlah bayar harus rupiah bulat, minimal 1")
	}
	switch method {
	case "":
		method = "CASH"
	case "CASH", "TRANSFER":
	default:
		return 0, BusinessError("Cara bayar tidak dikenal")
	}
	if method != "CASH" && fromDrawer {
		return 0, BusinessError("Hanya pembayaran tunai yang bisa diambil dari laci")
	}
	note := strings.TrimSpace(noteRaw)
	if JSLen(note) > 100 {
		return 0, BusinessError("Catatan maksimal 100 karakter")
	}
	err = s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var number, status string
		var due int64
		var supplierID *string
		if e := tx.QueryRow(`SELECT number, status, due_amount, supplier_id FROM purchases WHERE id = ? AND tenant_id = ?`, purchaseID, actor.TenantID).Scan(&number, &status, &due, &supplierID); e != nil {
			return BusinessError("Pembelian tidak ditemukan")
		}
		if clientRef != "" {
			var x string
			if tx.QueryRow(`SELECT id FROM payable_payments WHERE tenant_id = ? AND client_ref = ?`, actor.TenantID, clientRef).Scan(&x) == nil {
				remaining = due
				return nil
			}
		}
		if status != "POSTED" {
			return BusinessError("Pembelian ini sudah dibatalkan")
		}
		if due <= 0 {
			return BusinessError("Pembelian ini sudah lunas")
		}
		if int64(amount) > due {
			return BusinessError("Jumlah bayar melebihi sisa hutang (" + FormatRupiah(float64(due)) + ")")
		}
		now := at
		if e := payableCash(tx, actor, fromDrawer, int64(amount), "Bayar hutang "+number, now); e != nil {
			return e
		}
		if _, e := tx.Exec(`INSERT INTO payable_payments (id, tenant_id, purchase_id, supplier_id, user_id, amount, method, note, created_at, client_ref) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), actor.TenantID, purchaseID, supplierID, actor.ID, int64(amount), method, nilIfEmpty(note), now.Unix(), nilIfEmpty(clientRef)); e != nil {
			return e
		}
		if _, e := tx.Exec(`UPDATE purchases SET due_amount = due_amount - ?, paid = paid + ? WHERE id = ? AND tenant_id = ?`, int64(amount), int64(amount), purchaseID, actor.TenantID); e != nil {
			return e
		}
		remaining = due - int64(amount)
		return s.audit(tx, actor.TenantID, &actor.ID, "PAYABLE_PAYMENT", &purchaseID, "Bayar hutang "+number+" "+FormatRupiah(amount)+", sisa "+FormatRupiah(float64(remaining)), now)
	})
	return remaining, err
}

// VoidPurchase: batalkan pembelian yang salah catat. Hanya bila belum ada pembayaran dan barangnya belum terpakai:
// stok dan batch dikembalikan seperti sebelum pembelian. Harga modal tidak dihitung mundur.
func (s *Store) VoidPurchase(actor *CurrentUser, purchaseID string) error {
	if !UserCan(actor, PermStockManage) {
		return BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	return s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var number, status string
		if e := tx.QueryRow(`SELECT number, status FROM purchases WHERE id = ? AND tenant_id = ?`, purchaseID, actor.TenantID).Scan(&number, &status); e != nil {
			return BusinessError("Pembelian tidak ditemukan")
		}
		if status != "POSTED" {
			return BusinessError("Pembelian ini sudah dibatalkan")
		}
		var x string
		if tx.QueryRow(`SELECT id FROM payable_payments WHERE purchase_id = ? LIMIT 1`, purchaseID).Scan(&x) == nil {
			return BusinessError("Pembelian ini sudah ada pembayarannya, tidak bisa dibatalkan.")
		}
		rows, e := tx.Query(`SELECT product_id, name, qty, batch_id FROM purchase_items WHERE purchase_id = ? ORDER BY rowid`, purchaseID)
		if e != nil {
			return e
		}
		type item struct {
			pid, name string
			qty       float64
			batch     *string
		}
		var items []item
		for rows.Next() {
			var it item
			if e := rows.Scan(&it.pid, &it.name, &it.qty, &it.batch); e != nil {
				rows.Close()
				return e
			}
			items = append(items, it)
		}
		rows.Close()
		now := Now()
		for _, it := range items {
			if it.batch != nil {
				r, e := tx.Exec(`UPDATE product_batches SET qty = 0 WHERE id = ? AND tenant_id = ? AND qty = initial_qty`, *it.batch, actor.TenantID)
				if e != nil {
					return e
				}
				if n, _ := r.RowsAffected(); n != 1 {
					return BusinessError("Batch " + it.name + " dari pembelian ini sudah terjual sebagian, tidak bisa dibatalkan.")
				}
			}
			r, e := tx.Exec(`UPDATE products SET stock = stock - ? WHERE id = ? AND tenant_id = ? AND stock >= ?`, it.qty, it.pid, actor.TenantID, it.qty)
			if e != nil {
				return e
			}
			if n, _ := r.RowsAffected(); n != 1 {
				return BusinessError("Stok " + it.name + " sudah kurang dari jumlah yang dibeli, tidak bisa dibatalkan.")
			}
			if _, e := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'ADJUST', ?, ?, ?)`,
				NewUUID(), actor.TenantID, it.pid, actor.ID, -it.qty, "Batal pembelian "+number, now.Unix()); e != nil {
				return e
			}
		}
		if _, e := tx.Exec(`UPDATE purchases SET status = 'VOID', due_amount = 0 WHERE id = ? AND tenant_id = ?`, purchaseID, actor.TenantID); e != nil {
			return e
		}
		return s.audit(tx, actor.TenantID, &actor.ID, "PURCHASE_VOID", &purchaseID, "Batal pembelian "+number, now)
	})
}

type PurchaseRow struct {
	ID           string  `json:"id"`
	Number       string  `json:"number"`
	InvoiceNo    *string `json:"invoiceNo"`
	SupplierID   *string `json:"supplierId"`
	SupplierName string  `json:"supplierName"`
	Total        int64   `json:"total"`
	Paid         int64   `json:"paid"`
	Due          int64   `json:"dueAmount"`
	DueAt        *string `json:"dueAt"`
	Overdue      bool    `json:"overdue"`
	DaysLeft     int     `json:"daysLeft"`
	Status       string  `json:"status"`
	Note         *string `json:"note"`
	CreatedAt    string  `json:"createdAt"`
}

type PayableSummary struct {
	Total        int64 `json:"total"`
	Overdue      int64 `json:"overdue"`
	Count        int   `json:"count"`
	OverdueCount int   `json:"overdueCount"`
}

// Purchases: daftar pembelian. status: "" semua, "due" belum lunas, "overdue" lewat tempo, "paid" lunas.
func (s *Store) Purchases(tenantID, status, query string, limit int) ([]PurchaseRow, PayableSummary, error) {
	out, sum := []PurchaseRow{}, PayableSummary{}
	now := Now().Unix()
	where, args := `p.tenant_id = ?`, []any{tenantID}
	switch status {
	case "due":
		where += ` AND p.status = 'POSTED' AND p.due_amount > 0`
	case "overdue":
		where += ` AND p.status = 'POSTED' AND p.due_amount > 0 AND p.due_at < ?`
		args = append(args, now)
	case "paid":
		where += ` AND p.status = 'POSTED' AND p.due_amount = 0`
	}
	if q := strings.TrimSpace(query); q != "" {
		where += ` AND (lower(p.number) LIKE ? OR lower(coalesce(p.invoice_no, '')) LIKE ? OR lower(coalesce(sp.name, '')) LIKE ?)`
		like := "%" + strings.ToLower(q) + "%"
		args = append(args, like, like, like)
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var err, errSum error
	Par(func() { out, err = s.purchaseRows(where, args, now, limit) }, func() {
		// Ringkasan selalu dari seluruh hutang toko, bukan hanya baris yang sedang tampil.
		errSum = s.DB.QueryRow(`SELECT coalesce(sum(due_amount), 0), count(*), coalesce(sum(CASE WHEN due_at < ? THEN due_amount ELSE 0 END), 0), coalesce(sum(CASE WHEN due_at < ? THEN 1 ELSE 0 END), 0)
		FROM purchases WHERE tenant_id = ? AND status = 'POSTED' AND due_amount > 0`, now, now, tenantID).Scan(&sum.Total, &sum.Count, &sum.Overdue, &sum.OverdueCount)
	})
	if err == nil {
		err = errSum
	}
	return out, sum, err
}

func (s *Store) purchaseRows(where string, args []any, now int64, limit int) ([]PurchaseRow, error) {
	out := []PurchaseRow{}
	rows, err := s.DB.Query(`SELECT p.id, p.number, p.invoice_no, p.supplier_id, coalesce(sp.name, '(tanpa pemasok)'), p.total, p.paid, p.due_amount, p.due_at, p.status, p.note, p.created_at
		FROM purchases p LEFT JOIN suppliers sp ON sp.id = p.supplier_id WHERE `+where+` ORDER BY p.created_at DESC, p.rowid DESC LIMIT `+itoa(limit), args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r PurchaseRow
		var dueAt *int64
		var created int64
		if err := rows.Scan(&r.ID, &r.Number, &r.InvoiceNo, &r.SupplierID, &r.SupplierName, &r.Total, &r.Paid, &r.Due, &dueAt, &r.Status, &r.Note, &created); err != nil {
			return out, err
		}
		r.CreatedAt = FormatDate(time.Unix(created, 0))
		if dueAt != nil && r.Due > 0 {
			t := FormatDate(time.Unix(*dueAt, 0))
			r.DueAt = &t
			r.DaysLeft = int((*dueAt - now) / 86400)
			r.Overdue = *dueAt < now
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PurchaseDetail: satu pembelian dengan barang dan riwayat pembayarannya.
func (s *Store) PurchaseDetail(tenantID, id string) (map[string]any, bool) {
	list, _, err := s.purchaseByID(tenantID, id)
	if err != nil || len(list) == 0 {
		return nil, false
	}
	items := rowsAs(s.DB, []string{"id:s", "productId:s", "name:s", "qty:n", "unitCost:n", "subtotal:n", "batchNo:s", "expiresAt:t", "unit:s"},
		`SELECT i.id, i.product_id, i.name, i.qty, i.unit_cost, i.subtotal, b.batch_no, b.expires_at, pr.unit FROM purchase_items i
		LEFT JOIN product_batches b ON b.id = i.batch_id LEFT JOIN products pr ON pr.id = i.product_id WHERE i.purchase_id = ? AND i.tenant_id = ? ORDER BY i.rowid`, id, tenantID)
	pays := rowsAs(s.DB, []string{"id:s", "amount:n", "method:s", "note:s", "userName:s", "createdAt:t"},
		`SELECT p.id, p.amount, p.method, p.note, coalesce(u.name, '-'), p.created_at FROM payable_payments p LEFT JOIN users u ON u.id = p.user_id
		WHERE p.purchase_id = ? AND p.tenant_id = ? ORDER BY p.rowid`, id, tenantID)
	return map[string]any{"purchase": list[0], "items": items, "payments": pays}, true
}

func (s *Store) purchaseByID(tenantID, id string) ([]PurchaseRow, PayableSummary, error) {
	out := []PurchaseRow{}
	now := Now().Unix()
	var r PurchaseRow
	var dueAt *int64
	var created int64
	err := s.DB.QueryRow(`SELECT p.id, p.number, p.invoice_no, p.supplier_id, coalesce(sp.name, '(tanpa pemasok)'), p.total, p.paid, p.due_amount, p.due_at, p.status, p.note, p.created_at
		FROM purchases p LEFT JOIN suppliers sp ON sp.id = p.supplier_id WHERE p.id = ? AND p.tenant_id = ?`, id, tenantID).
		Scan(&r.ID, &r.Number, &r.InvoiceNo, &r.SupplierID, &r.SupplierName, &r.Total, &r.Paid, &r.Due, &dueAt, &r.Status, &r.Note, &created)
	if err != nil {
		return out, PayableSummary{}, err
	}
	r.CreatedAt = FormatDate(time.Unix(created, 0))
	if dueAt != nil && r.Due > 0 {
		t := FormatDate(time.Unix(*dueAt, 0))
		r.DueAt = &t
		r.DaysLeft = int((*dueAt - now) / 86400)
		r.Overdue = *dueAt < now
	}
	return append(out, r), PayableSummary{}, nil
}

// ---------- Batch & kedaluwarsa ----------

type BatchRow struct {
	ID          string  `json:"id"`
	ProductID   string  `json:"productId"`
	ProductName string  `json:"productName"`
	Unit        string  `json:"unit"`
	BatchNo     string  `json:"batchNo"`
	ExpiresAt   *string `json:"expiresAt"`
	DaysLeft    *int    `json:"daysLeft"`
	Expired     bool    `json:"expired"`
	Qty         float64 `json:"qty"`
	Value       int64   `json:"value"` // nilai modal sisa batch
}

type BatchSummary struct {
	Expired      int   `json:"expired"`
	ExpiredValue int64 `json:"expiredValue"`
	Soon         int   `json:"soon"` // <= 90 hari
	SoonValue    int64 `json:"soonValue"`
}

// Batches: batch yang masih ada isinya, paling dekat kedaluwarsa di atas. filter: "expired", "30", "90", "" semua.
func (s *Store) Batches(tenantID, filter, query string) ([]BatchRow, BatchSummary, error) {
	out, sum := []BatchRow{}, BatchSummary{}
	now := Now().Unix()
	rows, err := s.DB.Query(`SELECT b.id, b.product_id, p.name, p.unit, b.batch_no, b.expires_at, b.qty, p.cost FROM product_batches b JOIN products p ON p.id = b.product_id
		WHERE b.tenant_id = ? AND b.qty > 0 AND p.deleted_at IS NULL ORDER BY CASE WHEN b.expires_at IS NULL THEN 1 ELSE 0 END, b.expires_at, b.rowid LIMIT 2000`, tenantID)
	if err != nil {
		return out, sum, err
	}
	defer rows.Close()
	q := strings.ToLower(strings.TrimSpace(query))
	for rows.Next() {
		var r BatchRow
		var exp *int64
		var cost int64
		if err := rows.Scan(&r.ID, &r.ProductID, &r.ProductName, &r.Unit, &r.BatchNo, &exp, &r.Qty, &cost); err != nil {
			return out, sum, err
		}
		r.Value = int64(JSRound(r.Qty * float64(cost)))
		days := 1 << 30
		if exp != nil {
			t := FormatDate(time.Unix(*exp, 0))
			r.ExpiresAt = &t
			d := int(math.Floor(float64(*exp-now) / 86400))
			r.DaysLeft = &d
			r.Expired = *exp < now
			days = d
			if r.Expired {
				sum.Expired++
				sum.ExpiredValue += r.Value
			} else if d <= 90 {
				sum.Soon++
				sum.SoonValue += r.Value
			}
		}
		switch filter {
		case "expired":
			if !r.Expired {
				continue
			}
		case "30":
			if r.Expired || days > 30 {
				continue
			}
		case "90":
			if r.Expired || days > 90 {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(r.ProductName), q) && !strings.Contains(strings.ToLower(r.BatchNo), q) {
			continue
		}
		out = append(out, r)
	}
	return out, sum, rows.Err()
}

// AddBatch: catat batch untuk stok yang SUDAH ada di rak (stok awal). Tidak mengubah angka stok.
// Jumlah semua batch satu produk tidak boleh melebihi stoknya.
func (s *Store) AddBatch(actor *CurrentUser, productID, batchNo, expiresRaw string, qty float64) error {
	if !UserCan(actor, PermStockManage) {
		return BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	batchNo = strings.TrimSpace(batchNo)
	if JSLen(batchNo) > 40 {
		return BusinessError("Nomor batch maksimal 40 karakter")
	}
	exp, err := parseDay(expiresRaw, "Tanggal kedaluwarsa")
	if err != nil {
		return err
	}
	if batchNo == "" && exp == nil {
		return BusinessError("Isi nomor batch atau tanggal kedaluwarsa")
	}
	if math.IsNaN(qty) || qty <= 0 || qty > MaxUnitStock {
		return BusinessError("Jumlah harus lebih dari 0")
	}
	return s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var name string
		var stock, inBatch float64
		if e := tx.QueryRow(`SELECT name, stock FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL AND product_type <> 'SERVICE' AND has_variants = 0`, productID, actor.TenantID).Scan(&name, &stock); e != nil {
			return BusinessError("Barang tidak ditemukan")
		}
		if e := tx.QueryRow(`SELECT coalesce(sum(qty), 0) FROM product_batches WHERE product_id = ? AND tenant_id = ?`, productID, actor.TenantID).Scan(&inBatch); e != nil {
			return e
		}
		if inBatch+qty > stock+1e-9 {
			return BusinessError("Jumlah batch melebihi stok " + name + " (stok " + JSNum(stock) + ", sudah tercatat di batch " + JSNum(inBatch) + ")")
		}
		now := Now()
		_, e := tx.Exec(`INSERT INTO product_batches (id, tenant_id, product_id, batch_no, expires_at, qty, initial_qty, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), actor.TenantID, productID, batchNo, exp, qty, qty, now.Unix())
		return e
	})
}

// DisposeBatch: musnahkan/keluarkan sisa satu batch (kedaluwarsa, rusak, retur ke pemasok). Stok produk berkurang
// sebesar sisa batch dan tercatat di riwayat stok.
func (s *Store) DisposeBatch(actor *CurrentUser, batchID, reasonRaw string) error {
	return s.DisposeBatchReplay(actor, batchID, reasonRaw, false)
}

// DisposeBatchReplay: replaySafe = kiriman dari antrean HP; batch yang sudah kosong dianggap berhasil (kiriman ulang
// setelah koneksi putus, atau batch itu sudah habis lebih dulu).
func (s *Store) DisposeBatchReplay(actor *CurrentUser, batchID, reasonRaw string, replaySafe bool) error {
	if !UserCan(actor, PermStockManage) {
		return BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	reason := strings.TrimSpace(reasonRaw)
	if JSLen(reason) > 100 {
		return BusinessError("Alasan maksimal 100 karakter")
	}
	if reason == "" {
		reason = "Kedaluwarsa"
	}
	return s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var pid, batchNo, name string
		var qty, stock float64
		if e := tx.QueryRow(`SELECT b.product_id, b.batch_no, b.qty, p.name, p.stock FROM product_batches b JOIN products p ON p.id = b.product_id WHERE b.id = ? AND b.tenant_id = ?`, batchID, actor.TenantID).
			Scan(&pid, &batchNo, &qty, &name, &stock); e != nil {
			return BusinessError("Batch tidak ditemukan")
		}
		if qty <= 0 {
			if replaySafe {
				return nil
			}
			return BusinessError("Batch ini sudah kosong")
		}
		out := math.Min(qty, math.Max(stock, 0)) // stok tidak dibuat minus bila angka stok sudah lebih kecil dari batch
		now := Now()
		if _, e := tx.Exec(`UPDATE product_batches SET qty = 0 WHERE id = ? AND tenant_id = ?`, batchID, actor.TenantID); e != nil {
			return e
		}
		if out > 0 {
			if _, e := tx.Exec(`UPDATE products SET stock = stock - ? WHERE id = ? AND tenant_id = ?`, out, pid, actor.TenantID); e != nil {
				return e
			}
			label := reason
			if batchNo != "" {
				label += " (batch " + batchNo + ")"
			}
			if _, e := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'ADJUST', ?, ?, ?)`,
				NewUUID(), actor.TenantID, pid, actor.ID, -out, label, now.Unix()); e != nil {
				return e
			}
		}
		return s.audit(tx, actor.TenantID, &actor.ID, "BATCH_DISPOSE", &batchID, "Keluarkan batch "+batchNo+" "+name+" "+JSNum(qty)+": "+reason, now)
	})
}

// allocateBatches: kurangi batch produk untuk satu penjualan, FEFO. Batch kedaluwarsa tidak pernah diambil.
// strict (kasir online): bila yang tersisa untuk memenuhi jumlah hanyalah batch kedaluwarsa, penjualan ditolak.
// Produk tanpa batch, atau bagian stok yang tidak tercatat di batch mana pun, lolos tanpa alokasi.
func allocateBatches(tx *sql.Tx, tenantID, saleID, productID, productName string, qty float64, at time.Time, strict bool) error {
	rows, err := tx.Query(`SELECT id, qty, expires_at FROM product_batches WHERE tenant_id = ? AND product_id = ? AND qty > 0
		ORDER BY CASE WHEN expires_at IS NULL THEN 1 ELSE 0 END, expires_at, rowid`, tenantID, productID)
	if err != nil {
		return err
	}
	type batch struct {
		id  string
		qty float64
		exp *int64
	}
	var list []batch
	for rows.Next() {
		var b batch
		if err := rows.Scan(&b.id, &b.qty, &b.exp); err != nil {
			rows.Close()
			return err
		}
		list = append(list, b)
	}
	rows.Close()
	if len(list) == 0 {
		return nil
	}
	need, expired := qty, 0.0
	for _, b := range list {
		if b.exp != nil && *b.exp < at.Unix() {
			expired += b.qty
			continue
		}
		if need <= 1e-9 {
			continue
		}
		take := math.Min(need, b.qty)
		if _, err := tx.Exec(`UPDATE product_batches SET qty = qty - ? WHERE id = ? AND tenant_id = ?`, take, b.id, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO sale_batches (id, tenant_id, sale_id, product_id, batch_id, qty, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), tenantID, saleID, productID, b.id, take, at.Unix()); err != nil {
			return err
		}
		need -= take
	}
	if strict && need > 1e-9 && expired > 0 {
		// Sisa kebutuhan hanya bisa dipenuhi dari stok di luar batch. Bila stok di luar batch tidak cukup, berarti
		// yang akan terjual adalah barang kedaluwarsa.
		var stock, inBatch float64
		if err := tx.QueryRow(`SELECT stock FROM products WHERE id = ? AND tenant_id = ?`, productID, tenantID).Scan(&stock); err != nil {
			return err
		}
		if err := tx.QueryRow(`SELECT coalesce(sum(qty), 0) FROM product_batches WHERE product_id = ? AND tenant_id = ?`, productID, tenantID).Scan(&inBatch); err != nil {
			return err
		}
		// stock sudah dikurangi qty penjualan ini; inBatch sudah dikurangi alokasi di atas (tinggal batch kedaluwarsa).
		if stock < inBatch-1e-9 {
			return BusinessError("Stok " + productName + " yang belum kedaluwarsa tidak cukup. Keluarkan dulu batch kedaluwarsa di menu Kedaluwarsa.")
		}
	}
	return nil
}

// restoreBatches: kembalikan alokasi batch satu penjualan (batal: qty < 0 = semua; retur: sebesar qty).
func restoreBatches(tx *sql.Tx, tenantID, saleID, productID string, qty float64) error {
	rows, err := tx.Query(`SELECT id, batch_id, qty FROM sale_batches WHERE tenant_id = ? AND sale_id = ? AND product_id = ? AND qty > 0 ORDER BY rowid DESC`, tenantID, saleID, productID)
	if err != nil {
		return err
	}
	type alloc struct {
		id, batch string
		qty       float64
	}
	var list []alloc
	for rows.Next() {
		var a alloc
		if err := rows.Scan(&a.id, &a.batch, &a.qty); err != nil {
			rows.Close()
			return err
		}
		list = append(list, a)
	}
	rows.Close()
	left := qty
	for _, a := range list {
		back := a.qty
		if qty >= 0 {
			if left <= 1e-9 {
				break
			}
			back = math.Min(left, a.qty)
			left -= back
		}
		if _, err := tx.Exec(`UPDATE product_batches SET qty = qty + ? WHERE id = ? AND tenant_id = ?`, back, a.batch, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE sale_batches SET qty = qty - ? WHERE id = ?`, back, a.id); err != nil {
			return err
		}
	}
	return nil
}

// ---------- Buku resep (apotek) ----------

// PrescriptionSales: penjualan yang membawa data resep atau berisi obat golongan resep, terbaru di atas.
func (s *Store) PrescriptionSales(tenantID, query string, limit int) []map[string]any {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	where, args := `s.tenant_id = ? AND s.status = 'PAID' AND (s.rx_number IS NOT NULL OR s.rx_doctor IS NOT NULL OR s.rx_patient IS NOT NULL OR EXISTS (
		SELECT 1 FROM sale_items i JOIN products p ON p.id = i.product_id WHERE i.sale_id = s.id AND p.drug_class IN ('KERAS', 'PSIKOTROPIKA', 'NARKOTIKA')))`, []any{tenantID}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		where += ` AND (lower(s.number) LIKE ? OR lower(coalesce(s.rx_number, '')) LIKE ? OR lower(coalesce(s.rx_doctor, '')) LIKE ? OR lower(coalesce(s.rx_patient, '')) LIKE ?)`
		like := "%" + q + "%"
		args = append(args, like, like, like, like)
	}
	list := rowsAs(s.DB, []string{"id:s", "number:s", "createdAt:t", "rxNumber:s", "rxDoctor:s", "rxPatient:s", "total:n", "cashier:s"},
		`SELECT s.id, s.number, s.created_at, s.rx_number, s.rx_doctor, s.rx_patient, s.total, coalesce(u.name, '-') FROM sales s LEFT JOIN users u ON u.id = s.cashier_id
		WHERE `+where+` ORDER BY s.created_at DESC LIMIT `+itoa(limit), args...)
	for _, row := range list {
		id, _ := row["id"].(string)
		row["items"] = rowsAs(s.DB, []string{"name:s", "qty:n", "unit:s", "drugClass:s"},
			`SELECT i.name, i.qty, coalesce(i.unit_name, p.unit), p.drug_class FROM sale_items i LEFT JOIN products p ON p.id = i.product_id WHERE i.sale_id = ? ORDER BY i.rowid`, id)
	}
	return list
}
