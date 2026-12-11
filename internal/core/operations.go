package core

import (
	"database/sql"
	"math"
	"strings"
	"time"
)

// Padanan lib/services/operations.ts (shift kasir) dan lib/services/stock.ts (penyesuaian stok).

type Shift struct {
	ID           string
	OpenedAt     time.Time
	OpeningCash  int64
	CashSales    int64
	CashRefunds  int64
	CashIn       int64 // kas masuk selama shift (mis. tambahan uang kembalian)
	CashOut      int64 // kas keluar selama shift (mis. beli es batu)
	ExpectedCash int64
}

type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

// cashDrawer: isi laci kasir selama satu shift.
type cashDrawer struct{ sales, refunds, in, out, expected int64 }

// expectedCash = modal + penjualan tunai (dibayar - kembalian) - retur tunai atas transaksi kasir ini + kas masuk - kas keluar.
func expectedCashFor(q rowQuerier, tenantID, userID, shiftID string, openedAt, openingCash, until int64) cashDrawer {
	var d cashDrawer
	q.QueryRow(`SELECT COALESCE(SUM(MAX(0, paid - change)), 0) FROM sales
		WHERE tenant_id = ? AND cashier_id = ? AND status = 'PAID' AND payment_method = 'CASH' AND created_at >= ? AND created_at <= ?`,
		tenantID, userID, openedAt, until).Scan(&d.sales)
	q.QueryRow(`SELECT COALESCE(SUM(r.amount - r.due_reduced), 0) FROM sale_returns r JOIN sales s ON r.sale_id = s.id
		WHERE r.tenant_id = ? AND s.cashier_id = ? AND s.payment_method = 'CASH' AND r.created_at >= ? AND r.created_at <= ?`,
		tenantID, userID, openedAt, until).Scan(&d.refunds)
	q.QueryRow(`SELECT COALESCE(SUM(CASE WHEN type = 'IN' THEN amount END), 0), COALESCE(SUM(CASE WHEN type = 'OUT' THEN amount END), 0)
		FROM cash_movements WHERE shift_id = ?`, shiftID).Scan(&d.in, &d.out)
	d.expected = openingCash + d.sales - d.refunds + d.in - d.out
	return d
}

func openShiftOf(q rowQuerier, actor *CurrentUser) (id string, openedAt, openingCash int64, ok bool) {
	err := q.QueryRow(`SELECT id, opened_at, opening_cash FROM cashier_shifts WHERE tenant_id = ? AND user_id = ? AND closed_at IS NULL ORDER BY opened_at DESC LIMIT 1`,
		actor.TenantID, actor.ID).Scan(&id, &openedAt, &openingCash)
	return id, openedAt, openingCash, err == nil
}

// CurrentShift: shift terbuka milik akun ini beserta kas yang diharapkan sampai saat ini.
func (s *Store) CurrentShift(actor *CurrentUser) *Shift {
	id, openedAt, opening, ok := openShiftOf(s.DB, actor)
	if !ok {
		return nil
	}
	d := expectedCashFor(s.DB, actor.TenantID, actor.ID, id, openedAt, opening, Now().Unix())
	return &Shift{ID: id, OpenedAt: time.Unix(openedAt, 0), OpeningCash: opening, CashSales: d.sales, CashRefunds: d.refunds, CashIn: d.in, CashOut: d.out,
		ExpectedCash: d.expected}
}

func (s *Store) OpenShift(actor *CurrentUser, openingCash float64) (string, error) {
	if !Can(actor.Role, PermPosUse) {
		return "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if !isInt(openingCash) || openingCash < 0 || openingCash > 1_000_000_000 {
		return "", BusinessError("Modal awal tidak valid")
	}
	id := NewUUID()
	err := s.txT(actor.TenantID, func(tx *sql.Tx) error {
		if _, _, _, open := openShiftOf(tx, actor); open {
			return BusinessError("Masih ada shift kasir yang terbuka.")
		}
		_, err := tx.Exec(`INSERT INTO cashier_shifts (id, tenant_id, user_id, opened_at, opening_cash) VALUES (?, ?, ?, ?, ?)`,
			id, actor.TenantID, actor.ID, Now().Unix(), int64(openingCash))
		return err
	})
	if err != nil {
		return "", asBusiness(err, "Shift gagal dibuka", "openShift gagal")
	}
	return id, nil
}

// CloseShift: tanpa shiftID, shift terbuka milik akun ini yang ditutup.
func (s *Store) CloseShift(actor *CurrentUser, shiftID *string, closingCash float64, note *string) (expected, difference int64, err error) {
	if !Can(actor.Role, PermPosUse) {
		return 0, 0, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if !isInt(closingCash) || closingCash < 0 || closingCash > 1_000_000_000 {
		return 0, 0, BusinessError("Kas akhir tidak valid")
	}
	err = s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var id string
		var openedAt, opening int64
		found := false
		if shiftID != nil && *shiftID != "" {
			var closedAt *int64
			e := tx.QueryRow(`SELECT id, opened_at, opening_cash, closed_at FROM cashier_shifts WHERE id = ? AND tenant_id = ? AND user_id = ?`,
				*shiftID, actor.TenantID, actor.ID).Scan(&id, &openedAt, &opening, &closedAt)
			found = e == nil && closedAt == nil
		} else {
			id, openedAt, opening, found = openShiftOf(tx, actor)
		}
		if !found {
			return BusinessError("Shift tidak ditemukan atau sudah ditutup")
		}
		now := Now().Unix()
		expected = expectedCashFor(tx, actor.TenantID, actor.ID, id, openedAt, opening, now).expected
		difference = int64(closingCash) - expected
		var n *string
		if note != nil {
			t := []rune(strings.TrimSpace(*note))
			if len(t) > 200 {
				t = t[:200]
			}
			if len(t) > 0 {
				v := string(t)
				n = &v
			}
		}
		_, e := tx.Exec(`UPDATE cashier_shifts SET closed_at = ?, closing_cash = ?, expected_cash = ?, difference = ?, note = ? WHERE id = ?`,
			now, int64(closingCash), expected, difference, n, id)
		return e
	})
	if err != nil {
		return 0, 0, asBusiness(err, "Gagal menutup shift", "closeShift gagal")
	}
	return expected, difference, nil
}

type StockAdjustmentOptions struct {
	UnitID, ClientRef string
	OfflineAt         *time.Time
}

// AdjustStock records a stock movement in base units. ClientRef deduplicates device retries.
func (s *Store) AdjustStock(actor *CurrentUser, productID, typ string, qty float64, noteRaw string, opts StockAdjustmentOptions) (string, error) {
	if !UserCan(actor, PermStockManage) {
		return "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if typ != "RESTOCK" && typ != "ADJUST" {
		return "", BusinessError("Jenis penyesuaian tidak valid")
	}
	if opts.OfflineAt != nil && (opts.ClientRef == "" || len(opts.ClientRef) > 100 || !clientRefRe.MatchString(opts.ClientRef)) {
		return "", BusinessError("Referensi perubahan stok offline tidak valid")
	}
	note := strings.TrimSpace(noteRaw)
	if math.IsNaN(qty) || math.Abs(qty) > MaxUnitStock {
		return "", BusinessError("Jumlah stok tidak valid")
	}
	if qty == 0 {
		return "", BusinessError("Jumlah tidak boleh nol")
	}
	if typ == "RESTOCK" && qty < 0 {
		return "", BusinessError("Barang masuk harus positif")
	}
	sign := ""
	if qty > 0 {
		sign = "+"
	}
	var name string
	now := Now()
	err := s.txT(actor.TenantID, func(tx *sql.Tx) error {
		movedAt := now
		if opts.OfflineAt != nil {
			var userID string
			err := tx.QueryRow(`SELECT m.user_id, p.name, m.qty FROM stock_movements m JOIN products p ON p.id = m.product_id
				WHERE m.tenant_id = ? AND m.client_ref = ?`, actor.TenantID, opts.ClientRef).Scan(&userID, &name, &qty)
			if err == nil {
				if userID != actor.ID {
					return BusinessError("Referensi perubahan stok sudah dipakai")
				}
				return nil
			}
			if err != sql.ErrNoRows {
				return err
			}
			movedAt = *opts.OfflineAt
			if movedAt.After(now.Add(offlineClockSkew)) || movedAt.Before(now.Add(-OfflineMaxAgeDays*day)) {
				return BusinessError("Waktu perubahan stok offline di luar batas")
			}
		}
		var ptype, baseUnit string
		var hasVariants, decimal bool
		var stock float64
		e := tx.QueryRow(`SELECT name, product_type, has_variants, decimal_stock, stock, unit FROM products WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, productID, actor.TenantID).
			Scan(&name, &ptype, &hasVariants, &decimal, &stock, &baseUnit)
		if e == sql.ErrNoRows {
			return BusinessError("Produk tidak ditemukan")
		}
		if e != nil {
			return e
		}
		if opts.UnitID != "" {
			if len(opts.UnitID) > 60 || !isInt(qty) {
				return BusinessError("Jumlah satuan tambahan harus bulat")
			}
			u, e := findProductUnit(tx, actor.TenantID, productID, opts.UnitID, opts.OfflineAt)
			if e != nil {
				return e
			}
			baseQty := qty * float64(u.Factor)
			if math.Abs(baseQty) > MaxUnitStock {
				return BusinessError("Perubahan stok maksimal 1.000.000 satuan dasar")
			}
			conversion := sign + JSNum(qty) + " " + u.Name + " = " + sign + JSNum(baseQty) + " " + baseUnit
			if note != "" {
				note += " · "
			}
			note += conversion
			qty = baseQty
		}
		switch {
		case ptype == "SERVICE":
			return BusinessError("Layanan tidak memakai stok")
		case hasVariants:
			return BusinessError("Stok diatur per varian. Pilih variannya.")
		case !decimal && qty != math.Trunc(qty):
			return BusinessError("Produk ini hanya memakai satuan utuh")
		case stock+qty < 0:
			return BusinessError("Stok tidak cukup. Saat ini " + JSNum(stock) + ".")
		}
		if _, e := tx.Exec(`UPDATE products SET stock = stock + ? WHERE id = ? AND tenant_id = ?`, qty, productID, actor.TenantID); e != nil {
			return e
		}
		var notePtr *string
		if note != "" {
			notePtr = &note
		}
		if _, e := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at, client_ref) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), actor.TenantID, productID, actor.ID, typ, qty, notePtr, movedAt.Unix(), nilIfEmpty(opts.ClientRef)); e != nil {
			return e
		}
		detail := typ + " " + sign + JSNum(qty) + " " + name
		if note != "" {
			detail += " (" + note + ")"
		}
		uid := actor.ID
		return s.audit(tx, actor.TenantID, &uid, "STOCK_ADJUST", &productID, detail, now)
	})
	if err != nil {
		return "", asBusiness(err, "Stok gagal diperbarui.", "penyesuaian stok gagal")
	}
	return "Stok " + name + " diperbarui (" + sign + JSNum(qty) + ")", nil
}
