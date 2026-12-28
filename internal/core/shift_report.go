package core

import (
	"database/sql"
	"strings"
	"time"
)

// Laporan shift kasir (terinspirasi rekap shift Moka): isi laci kasir, kas masuk/keluar, penjualan per metode
// bayar, barang terjual dan diretur, lalu bisa dicetak ke printer struk.

type CashMovement struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"` // IN atau OUT
	Amount    int64     `json:"amount"`
	Note      string    `json:"note"`
	User      string    `json:"user"`
	CreatedAt time.Time `json:"-"`
}

type ShiftMethod struct {
	Method string `json:"method"`
	Label  string `json:"label"`
	Count  int64  `json:"count"`
	Total  int64  `json:"total"`
}

type ShiftReport struct {
	ID            string         `json:"id"`
	UserID        string         `json:"userId"`
	UserName      string         `json:"userName"`
	StoreName     string         `json:"storeName"`
	OpenedAt      time.Time      `json:"-"`
	ClosedAt      *time.Time     `json:"-"`
	OpeningCash   int64          `json:"openingCash"`
	CashSales     int64          `json:"cashSales"`
	CashRefunds   int64          `json:"cashRefunds"`
	CashIn        int64          `json:"cashIn"`
	CashOut       int64          `json:"cashOut"`
	ExpectedCash  int64          `json:"expectedCash"`
	ClosingCash   *int64         `json:"closingCash"`
	Difference    *int64         `json:"difference"`
	Note          *string        `json:"note"`
	Transactions  int64          `json:"transactions"`
	SalesTotal    int64          `json:"salesTotal"`
	ItemsSold     float64        `json:"itemsSold"`
	ItemsReturned float64        `json:"itemsReturned"`
	Voids         int64          `json:"voids"`
	ByMethod      []ShiftMethod  `json:"byMethod"`
	Movements     []CashMovement `json:"movements"`
}

// JSON siap kirim (waktu dalam format yang sama dengan bagian lain API).
func (r *ShiftReport) JSON() map[string]any {
	moves := make([]map[string]any, 0, len(r.Movements))
	for _, m := range r.Movements {
		moves = append(moves, map[string]any{"id": m.ID, "type": m.Type, "amount": m.Amount, "note": m.Note, "user": m.User, "createdAt": JSTime(m.CreatedAt)})
	}
	var closed any
	if r.ClosedAt != nil {
		closed = JSTime(*r.ClosedAt)
	}
	return map[string]any{
		"id": r.ID, "userId": r.UserID, "userName": r.UserName, "storeName": r.StoreName, "openedAt": JSTime(r.OpenedAt), "closedAt": closed,
		"openingCash": r.OpeningCash, "cashSales": r.CashSales, "cashRefunds": r.CashRefunds, "cashIn": r.CashIn, "cashOut": r.CashOut,
		"expectedCash": r.ExpectedCash, "closingCash": r.ClosingCash, "difference": r.Difference, "note": r.Note,
		"transactions": r.Transactions, "salesTotal": r.SalesTotal, "itemsSold": r.ItemsSold, "itemsReturned": r.ItemsReturned, "voids": r.Voids,
		"byMethod": r.ByMethod, "movements": moves,
	}
}

// ShiftReportFor: laporan satu shift. id kosong = shift yang sedang dibuka akun ini.
// Kasir hanya shift miliknya; Owner/Admin/Manager semua shift di usaha ini. nil = tidak ada / tanpa izin.
func (s *Store) ShiftReportFor(actor *CurrentUser, id string) (*ShiftReport, error) {
	if !Can(actor.Role, PermPosUse) && !Can(actor.Role, PermDashboardView) {
		return nil, nil
	}
	if id == "" {
		sid, _, _, ok := openShiftOf(s.DB, actor)
		if !ok {
			return nil, nil
		}
		id = sid
	}
	r := &ShiftReport{ID: id, ByMethod: []ShiftMethod{}, Movements: []CashMovement{}}
	var opened int64
	var closed, closing, diff sql.NullInt64
	err := s.DB.QueryRow(`SELECT s.user_id, us.name, s.opened_at, s.closed_at, s.opening_cash, s.closing_cash, s.difference, s.note
		FROM cashier_shifts s JOIN users us ON us.id = s.user_id WHERE s.id = ? AND s.tenant_id = ?`, id, actor.TenantID).
		Scan(&r.UserID, &r.UserName, &opened, &closed, &r.OpeningCash, &closing, &diff, &r.Note)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.UserID != actor.ID && !Can(actor.Role, PermDashboardView) {
		return nil, nil
	}
	r.OpenedAt = time.Unix(opened, 0)
	until := Now().Unix()
	if closed.Valid {
		t := time.Unix(closed.Int64, 0)
		r.ClosedAt, until = &t, closed.Int64
	}
	if closing.Valid {
		v := closing.Int64
		r.ClosingCash = &v
	}
	if diff.Valid {
		v := diff.Int64
		r.Difference = &v
	}
	if t, _ := s.Tenant(actor.TenantID); t != nil {
		r.StoreName = t.Name
	}
	win := []any{actor.TenantID, r.UserID, opened, until}
	Par(func() {
		d := expectedCashFor(s.DB, actor.TenantID, r.UserID, id, opened, r.OpeningCash, until)
		r.CashSales, r.CashRefunds, r.CashIn, r.CashOut, r.ExpectedCash = d.sales, d.refunds, d.in, d.out, d.expected
	}, func() {
		if rows, err := s.DB.Query(`SELECT CASE WHEN credit_amount > 0 THEN 'TEMPO' ELSE payment_method END, count(*), COALESCE(SUM(total), 0) FROM sales
		WHERE tenant_id = ? AND cashier_id = ? AND status = 'PAID' AND created_at >= ? AND created_at <= ? GROUP BY 1 ORDER BY 3 DESC`, win...); err == nil {
			for rows.Next() {
				var m ShiftMethod
				if rows.Scan(&m.Method, &m.Count, &m.Total) == nil {
					m.Label = methodLabel[m.Method]
					if m.Label == "" {
						m.Label = m.Method
					}
					r.ByMethod = append(r.ByMethod, m)
					r.Transactions += m.Count
					r.SalesTotal += m.Total
				}
			}
			rows.Close()
		}
	}, func() {
		s.DB.QueryRow(`SELECT COALESCE(SUM(i.qty), 0) FROM sale_items i JOIN sales s ON s.id = i.sale_id
		WHERE s.tenant_id = ? AND s.cashier_id = ? AND s.status = 'PAID' AND s.created_at >= ? AND s.created_at <= ?`, win...).Scan(&r.ItemsSold)
	}, func() {
		s.DB.QueryRow(`SELECT COALESCE(SUM(ri.qty), 0) FROM sale_return_items ri JOIN sale_returns rt ON rt.id = ri.return_id JOIN sales s ON s.id = rt.sale_id
		WHERE rt.tenant_id = ? AND s.cashier_id = ? AND rt.created_at >= ? AND rt.created_at <= ?`, win...).Scan(&r.ItemsReturned)
	}, func() {
		s.DB.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id = ? AND cashier_id = ? AND status = 'VOID' AND created_at >= ? AND created_at <= ?`, win...).Scan(&r.Voids)
	}, func() {
		if rows, err := s.DB.Query(`SELECT m.id, m.type, m.amount, m.note, us.name, m.created_at FROM cash_movements m JOIN users us ON us.id = m.user_id
		WHERE m.shift_id = ? ORDER BY m.created_at`, id); err == nil {
			for rows.Next() {
				var m CashMovement
				var at int64
				if rows.Scan(&m.ID, &m.Type, &m.Amount, &m.Note, &m.User, &at) == nil {
					m.CreatedAt = time.Unix(at, 0)
					r.Movements = append(r.Movements, m)
				}
			}
			rows.Close()
		}
	})
	return r, nil
}

// AddCashMovement: kas masuk (IN) atau keluar (OUT) di laci kasir selama shift terbuka milik akun ini.
func (s *Store) AddCashMovement(actor *CurrentUser, typ string, amount float64, noteRaw string) (string, error) {
	if !Can(actor.Role, PermPosUse) {
		return "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if typ != "IN" && typ != "OUT" {
		return "", BusinessError("Pilih kas masuk atau kas keluar")
	}
	if !isInt(amount) || amount < 1 || amount > 1_000_000_000 {
		return "", BusinessError("Jumlah harus rupiah bulat, minimal 1")
	}
	note := strings.TrimSpace(noteRaw)
	if note == "" {
		return "", BusinessError("Tulis keterangan, mis. beli es batu atau tambah uang kembalian")
	}
	if JSLen(note) > 100 {
		return "", BusinessError("Keterangan maksimal 100 karakter")
	}
	label := map[string]string{"IN": "Kas masuk", "OUT": "Kas keluar"}[typ]
	err := s.txT(actor.TenantID, func(tx *sql.Tx) error {
		id, openedAt, opening, ok := openShiftOf(tx, actor)
		if !ok {
			return BusinessError("Buka shift dulu sebelum mencatat kas masuk/keluar.")
		}
		if typ == "OUT" {
			if d := expectedCashFor(tx, actor.TenantID, actor.ID, id, openedAt, opening, Now().Unix()); float64(d.expected) < amount {
				return BusinessError("Kas keluar melebihi uang di laci (" + FormatRupiah(float64(d.expected)) + ")")
			}
		}
		now := Now()
		if _, err := tx.Exec(`INSERT INTO cash_movements (id, tenant_id, shift_id, user_id, type, amount, note, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			NewUUID(), actor.TenantID, id, actor.ID, typ, int64(amount), note, now.Unix()); err != nil {
			return err
		}
		uid := actor.ID
		return s.audit(tx, actor.TenantID, &uid, "CASH_"+typ, &id, label+" "+FormatRupiah(amount)+": "+note, now)
	})
	if err != nil {
		return "", asBusiness(err, "Gagal mencatat "+strings.ToLower(label), "kas shift gagal")
	}
	return label + " " + FormatRupiah(amount) + " dicatat", nil
}

// BuildShiftReport: laporan shift sebagai byte ESC/POS (printer struk 58/80 mm).
func BuildShiftReport(r *ShiftReport, width int) []byte {
	cols := ColumnsFor(width)
	dash := strings.Repeat("-", cols)
	var b []byte
	line := func(s string) { b = append(b, s...); b = append(b, lf) }
	align := func(n byte) { b = append(b, esc, 0x61, n) }
	bold := func(on bool) {
		v := byte(0)
		if on {
			v = 1
		}
		b = append(b, esc, 0x45, v)
	}
	money := func(n int64) string { return FormatMoney(float64(n)) }
	b = append(b, esc, 0x40)
	align(1)
	bold(true)
	line("LAPORAN SHIFT")
	bold(false)
	for _, l := range Wrap(r.StoreName, cols) {
		line(l)
	}
	align(0)
	line(dash)
	line(Row("Kasir", ascii(r.UserName), cols))
	line(Row("Mulai", FormatDateTime(r.OpenedAt), cols))
	if r.ClosedAt != nil {
		line(Row("Selesai", FormatDateTime(*r.ClosedAt), cols))
	} else {
		line(Row("Dicetak", FormatDateTime(Now()), cols))
	}
	line(dash)
	line(Row("Transaksi", itoa(int(r.Transactions)), cols))
	line(Row("Barang terjual", JSNum(r.ItemsSold), cols))
	if r.ItemsReturned > 0 {
		line(Row("Barang diretur", JSNum(r.ItemsReturned), cols))
	}
	if r.Voids > 0 {
		line(Row("Transaksi batal", itoa(int(r.Voids)), cols))
	}
	for _, m := range r.ByMethod {
		line(Row(ascii(m.Label)+" ("+itoa(int(m.Count))+")", money(m.Total), cols))
	}
	bold(true)
	line(Row("Total penjualan", money(r.SalesTotal), cols))
	bold(false)
	line(dash)
	bold(true)
	line("LACI KASIR (TUNAI)")
	bold(false)
	line(Row("Modal awal", money(r.OpeningCash), cols))
	line(Row("Penjualan tunai", money(r.CashSales), cols))
	if r.CashRefunds > 0 {
		line(Row("Retur tunai", "-"+money(r.CashRefunds), cols))
	}
	if r.CashIn > 0 {
		line(Row("Kas masuk", money(r.CashIn), cols))
	}
	if r.CashOut > 0 {
		line(Row("Kas keluar", "-"+money(r.CashOut), cols))
	}
	bold(true)
	line(Row("Uang diharapkan", money(r.ExpectedCash), cols))
	bold(false)
	if r.ClosingCash != nil {
		line(Row("Uang dihitung", money(*r.ClosingCash), cols))
	}
	if r.Difference != nil {
		sign := ""
		if *r.Difference > 0 {
			sign = "+"
		}
		line(Row("Selisih", sign+FormatMoney(float64(*r.Difference)), cols))
	}
	if len(r.Movements) > 0 {
		line(dash)
		line("Kas masuk/keluar:")
		for _, m := range r.Movements {
			amt := money(m.Amount)
			if m.Type == "OUT" {
				amt = "-" + amt
			}
			line(Row(FormatTime(m.CreatedAt)+" "+ascii(m.Note), amt, cols))
		}
	}
	if r.Note != nil && *r.Note != "" {
		line(dash)
		for _, l := range Wrap("Catatan: "+*r.Note, cols) {
			line(l)
		}
	}
	line(dash)
	align(1)
	line("Tanda tangan kasir")
	b = append(b, lf, lf, lf)
	line("( " + strings.Repeat(".", cols-6) + " )")
	b = append(b, lf, lf, lf)
	b = append(b, gs, 0x56, 0x42, 0x00)
	return b
}
