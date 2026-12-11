package core

import (
	"database/sql"
	"strings"
	"time"
)

// Piutang / jual tempo.
//
// Penjualan tempo disimpan sebagai penjualan biasa (status PAID, masuk omzet saat barang keluar) dengan
// credit_amount = piutang awal dan due_amount = sisa yang belum dibayar. Uang muka = sales.paid.
// Setiap pembayaran dicatat di receivable_payments; pembayaran tunai saat shift terbuka juga dicatat sebagai
// kas masuk shift, jadi hitungan uang di laci tetap benar tanpa mengubah rumus shift.

const maxCreditDays = 365

// creditDueAt: jatuh tempo (akhir hari WIB) dari "YYYY-MM-DD"; kosong = 30 hari setelah transaksi.
func creditDueAt(raw *string, saleAt time.Time) (int64, error) {
	v := trimPtr(raw)
	if v == "" {
		return endOfDayWIB(saleAt.AddDate(0, 0, 30)), nil
	}
	d, err := time.ParseInLocation("2006-01-02", v, WIB)
	if err != nil {
		return 0, BusinessError("Tanggal jatuh tempo tidak valid")
	}
	due := endOfDayWIB(d)
	if due < saleAt.Unix() {
		return 0, BusinessError("Jatuh tempo tidak boleh sebelum tanggal transaksi")
	}
	if due > saleAt.AddDate(0, 0, maxCreditDays).Unix() {
		return 0, BusinessError("Jatuh tempo paling lama 1 tahun")
	}
	return due, nil
}

func endOfDayWIB(t time.Time) int64 {
	y, m, d := t.In(WIB).Date()
	return time.Date(y, m, d, 23, 59, 59, 0, WIB).Unix()
}

type Receivable struct {
	SaleID       string  `json:"saleId"`
	Number       string  `json:"number"`
	CustomerID   *string `json:"customerId"`
	CustomerName string  `json:"customerName"`
	Phone        *string `json:"customerPhone"`
	Total        int64   `json:"total"`
	Credit       int64   `json:"creditAmount"`
	Due          int64   `json:"dueAmount"`
	DueAt        *int64  `json:"-"`
	DueAtText    *string `json:"dueAt"`
	CreatedAt    string  `json:"createdAt"`
	Overdue      bool    `json:"overdue"`
	DaysLeft     int     `json:"daysLeft"`
}

type ReceivableSummary struct {
	Total        int64 `json:"total"`        // sisa piutang semua pelanggan
	Overdue      int64 `json:"overdue"`      // yang sudah lewat jatuh tempo
	Count        int   `json:"count"`        // jumlah nota belum lunas
	OverdueCount int   `json:"overdueCount"` // jumlah nota lewat jatuh tempo
}

// Receivables: nota tempo. status "open" (belum lunas, bawaan), "paid" (sudah lunas), atau "all".
// Kasir hanya melihat nota miliknya, sama seperti daftar penjualan.
func (s *Store) Receivables(actor *CurrentUser, status, customerID, query string, limit int) ([]Receivable, ReceivableSummary, error) {
	out, sum := []Receivable{}, ReceivableSummary{}
	if !Can(actor.Role, PermSalesView) {
		return out, sum, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	where := `s.tenant_id = ? AND s.credit_amount > 0 AND s.status = 'PAID'`
	args := []any{actor.TenantID}
	switch status {
	case "paid":
		where += ` AND s.due_amount = 0`
	case "all":
	default:
		where += ` AND s.due_amount > 0`
	}
	if actor.Role == "CASHIER" {
		where += ` AND s.cashier_id = ?`
		args = append(args, actor.ID)
	}
	if customerID != "" {
		where += ` AND s.customer_id = ?`
		args = append(args, customerID)
	}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		where += ` AND (lower(s.number) LIKE ? OR lower(coalesce(c.name, '')) LIKE ?)`
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.DB.Query(`SELECT s.id, s.number, s.customer_id, coalesce(c.name, '-'), c.phone, s.total, s.credit_amount, s.due_amount, s.due_at, s.created_at
		FROM sales s LEFT JOIN customers c ON c.id = s.customer_id WHERE `+where+` ORDER BY CASE WHEN s.due_amount > 0 THEN 0 ELSE 1 END, s.due_at, s.created_at LIMIT `+itoa(limit), args...)
	if err != nil {
		return out, sum, err
	}
	defer rows.Close()
	now := Now()
	for rows.Next() {
		var r Receivable
		var created int64
		if err := rows.Scan(&r.SaleID, &r.Number, &r.CustomerID, &r.CustomerName, &r.Phone, &r.Total, &r.Credit, &r.Due, &r.DueAt, &created); err != nil {
			return out, sum, err
		}
		r.CreatedAt = FormatDate(time.Unix(created, 0))
		if r.DueAt != nil {
			t := FormatDate(time.Unix(*r.DueAt, 0))
			r.DueAtText = &t
			r.DaysLeft = int((*r.DueAt - now.Unix()) / 86400)
			r.Overdue = r.Due > 0 && *r.DueAt < now.Unix()
		}
		if r.Due > 0 {
			sum.Total += r.Due
			sum.Count++
			if r.Overdue {
				sum.Overdue += r.Due
				sum.OverdueCount++
			}
		}
		out = append(out, r)
	}
	return out, sum, rows.Err()
}

type ReceivablePayment struct {
	ID        string  `json:"id"`
	Amount    int64   `json:"amount"`
	Method    string  `json:"method"`
	Note      *string `json:"note"`
	UserName  string  `json:"userName"`
	CreatedAt string  `json:"createdAt"`
}

// ReceivablePayments: riwayat pembayaran satu nota tempo.
func (s *Store) ReceivablePayments(tenantID, saleID string) []ReceivablePayment {
	out := []ReceivablePayment{}
	rows, err := s.DB.Query(`SELECT p.id, p.amount, p.method, p.note, coalesce(u.name, '-'), p.created_at FROM receivable_payments p
		LEFT JOIN users u ON u.id = p.user_id WHERE p.tenant_id = ? AND p.sale_id = ? ORDER BY p.rowid`, tenantID, saleID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p ReceivablePayment
		var created int64
		if rows.Scan(&p.ID, &p.Amount, &p.Method, &p.Note, &p.UserName, &created) == nil {
			if l, ok := methodLabel[p.Method]; ok {
				p.Method = l
			}
			p.CreatedAt = FormatDateTime(time.Unix(created, 0))
			out = append(out, p)
		}
	}
	return out
}

// PayReceivable: terima pembayaran (cicilan atau pelunasan) satu nota tempo. Mengembalikan sisa piutang.
func (s *Store) PayReceivable(actor *CurrentUser, saleID string, amount float64, method, noteRaw string) (remaining int64, err error) {
	return s.PayReceivableRef(actor, saleID, amount, method, noteRaw, "", nil)
}

// PayReceivableRef: sama, dengan clientRef (kunci unik dari HP supaya kiriman ulang tidak tercatat dua kali) dan
// paidAt (waktu pembayaran diterima saat HP offline; nil = sekarang).
func (s *Store) PayReceivableRef(actor *CurrentUser, saleID string, amount float64, method, noteRaw, clientRef string, paidAt *time.Time) (remaining int64, err error) {
	if clientRef != "" && (len(clientRef) > 100 || !clientRefRe.MatchString(clientRef)) {
		return 0, BusinessError("Referensi pembayaran tidak valid")
	}
	if paidAt != nil {
		if clientRef == "" {
			return 0, BusinessError("Pembayaran offline wajib memakai referensi")
		}
		if n := Now(); paidAt.After(n.Add(offlineClockSkew)) || paidAt.Before(n.Add(-OfflineMaxAgeDays*day)) {
			return 0, BusinessError("Waktu pembayaran offline di luar batas")
		}
	}
	if !Can(actor.Role, PermPosUse) {
		return 0, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if !isInt(amount) || amount < 1 {
		return 0, BusinessError("Jumlah bayar harus rupiah bulat, minimal 1")
	}
	switch method {
	case "":
		method = "CASH"
	case "CASH", "QRIS", "CARD", "TRANSFER":
	default:
		return 0, BusinessError("Cara bayar tidak dikenal")
	}
	note := strings.TrimSpace(noteRaw)
	if JSLen(note) > 100 {
		return 0, BusinessError("Catatan maksimal 100 karakter")
	}
	err = s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var number, status string
		var due int64
		var customerID *string
		if e := tx.QueryRow(`SELECT number, status, due_amount, customer_id FROM sales WHERE id = ? AND tenant_id = ? AND credit_amount > 0`, saleID, actor.TenantID).
			Scan(&number, &status, &due, &customerID); e != nil {
			return BusinessError("Nota tempo tidak ditemukan")
		}
		if clientRef != "" {
			// Kiriman ulang dari HP (koneksi putus setelah tersimpan): jangan dicatat dua kali.
			var x string
			if tx.QueryRow(`SELECT id FROM receivable_payments WHERE tenant_id = ? AND client_ref = ?`, actor.TenantID, clientRef).Scan(&x) == nil {
				remaining = due
				return nil
			}
		}
		if status != "PAID" {
			return BusinessError("Nota ini sudah dibatalkan")
		}
		if due <= 0 {
			return BusinessError("Nota ini sudah lunas")
		}
		if int64(amount) > due {
			return BusinessError("Jumlah bayar melebihi sisa piutang (" + FormatRupiah(float64(due)) + ")")
		}
		now := Now()
		if paidAt != nil {
			now = *paidAt
		}
		var noteVal any
		if note != "" {
			noteVal = note
		}
		if _, e := tx.Exec(`INSERT INTO receivable_payments (id, tenant_id, sale_id, customer_id, user_id, amount, method, note, created_at, client_ref) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), actor.TenantID, saleID, customerID, actor.ID, int64(amount), method, noteVal, now.Unix(), nilIfEmpty(clientRef)); e != nil {
			return e
		}
		if _, e := tx.Exec(`UPDATE sales SET due_amount = due_amount - ? WHERE id = ? AND tenant_id = ?`, int64(amount), saleID, actor.TenantID); e != nil {
			return e
		}
		remaining = due - int64(amount)
		// Tunai masuk laci kasir yang menerima: dicatat sebagai kas masuk shift (bila shift terbuka).
		if method == "CASH" {
			if shiftID, _, _, ok := openShiftOf(tx, actor); ok {
				if _, e := tx.Exec(`INSERT INTO cash_movements (id, tenant_id, shift_id, user_id, type, amount, note, created_at) VALUES (?, ?, ?, ?, 'IN', ?, ?, ?)`,
					NewUUID(), actor.TenantID, shiftID, actor.ID, int64(amount), "Bayar piutang "+number, now.Unix()); e != nil {
					return e
				}
			}
		}
		detail := "Terima pembayaran piutang " + number + " " + FormatRupiah(amount) + " (" + method + "), sisa " + FormatRupiah(float64(remaining))
		return s.audit(tx, actor.TenantID, &actor.ID, "RECEIVABLE_PAYMENT", &saleID, detail, now)
	})
	return remaining, err
}

// creditLines: baris tambahan struk untuk nota tempo.
func creditLines(credit, due int64, dueAt *int64, paid int64) []ExtraLine {
	if credit <= 0 {
		return nil
	}
	out := []ExtraLine{{"Pembayaran", "TEMPO"}}
	if paid > 0 {
		out = append(out, ExtraLine{"Uang muka", FormatMoney(float64(paid))})
	}
	if credit-due > 0 {
		out = append(out, ExtraLine{"Sudah dicicil", FormatMoney(float64(credit - due))})
	}
	if due > 0 {
		out = append(out, ExtraLine{"Sisa piutang", FormatMoney(float64(due))})
		if dueAt != nil {
			out = append(out, ExtraLine{"Jatuh tempo", FormatDate(time.Unix(*dueAt, 0))})
		}
	} else {
		out = append(out, ExtraLine{"Status", "LUNAS"})
	}
	return out
}
