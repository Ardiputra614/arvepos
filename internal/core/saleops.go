package core

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// Padanan lib/receipt.ts (receiptFor), voidSaleAs (lib/services/sales.ts), returnSaleAs (lib/services/operations.ts),
// dan lib/services/orders.ts.

var methodLabel = map[string]string{"CASH": "Tunai", "QRIS": "QRIS", "CARD": "Kartu", "TRANSFER": "Transfer", "TEMPO": "Tempo (piutang)"}

// ReceiptBranding: baris promosi di struk untuk paket yang memakainya (Gratis), menurut paket saat transaksi.
func (s *Store) ReceiptBranding(tenantID string, at time.Time) *string {
	if !s.EntitlementForTenant(tenantID, at).ReceiptBranding {
		return nil
	}
	b := "Dibuat dengan " + s.Brand().Name
	return &b
}

// ReceiptFor: data struk satu transaksi. Kasir hanya struk miliknya. nil = tidak ada izin/tidak ditemukan.
func (s *Store) ReceiptFor(actor *CurrentUser, saleID string) (*ReceiptData, error) {
	if !Can(actor.Role, PermSalesView) {
		return nil, nil
	}
	var number, cashierID, method, status string
	var customerID, plate, worker, bank, ref, orderStatus, dine, source, table, orderName, note *string
	var subtotal, discount, tax, service, total, paid, change, created, credit, due, promoDiscount, rounding, fee int64
	var dueAt, readyAt *int64
	var delivery *string
	err := s.DB.QueryRow(`SELECT number, cashier_id, customer_id, subtotal, discount, tax, service_charge, total, paid, change, payment_method, payment_bank,
		payment_ref, status, order_status, dine_option, vehicle_plate, service_worker, created_at, credit_amount, due_amount, due_at, delivery_address,
		promo_discount, rounding, order_source, table_no, order_name, note, ready_at, delivery_fee FROM sales WHERE id = ? AND tenant_id = ?`, saleID, actor.TenantID).
		Scan(&number, &cashierID, &customerID, &subtotal, &discount, &tax, &service, &total, &paid, &change, &method, &bank, &ref, &status, &orderStatus,
			&dine, &plate, &worker, &created, &credit, &due, &dueAt, &delivery, &promoDiscount, &rounding,
			&source, &table, &orderName, &note, &readyAt, &fee)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if actor.Role == "CASHIER" && cashierID != actor.ID {
		return nil, nil
	}
	createdAt := time.Unix(created, 0)
	t, _ := s.Tenant(actor.TenantID)
	var cashierName string
	_ = s.DB.QueryRow(`SELECT name FROM users WHERE id = ?`, cashierID).Scan(&cashierName)
	if cashierName == "" {
		cashierName = "-"
	}
	d := &ReceiptData{Number: number, DateText: FormatDateTime(createdAt), Cashier: cashierName, Subtotal: subtotal, Discount: max(0, discount-promoDiscount),
		Tax: tax, Service: service, Total: total, Paid: paid, Change: change, Voided: status == "VOID", ExtraLines: []ExtraLine{}, Items: []ReceiptLine{},
		Rounding: rounding, DeliveryFee: fee}
	if prows, err := s.DB.Query(`SELECT name, kind, amount FROM sale_promos WHERE sale_id = ? ORDER BY rowid`, saleID); err == nil {
		for prows.Next() {
			var name, kind string
			var amount int64
			if prows.Scan(&name, &kind, &amount) == nil {
				d.Saved += amount
				if kind == PromoBXGY || kind == PromoMinSpend {
					d.Promos = append(d.Promos, ReceiptPromo{name, amount})
				}
			}
		}
		prows.Close()
	}
	d.ShopName = "Toko"
	if t != nil {
		d.ShopName, d.Address, d.Phone, d.Footer = t.Name, t.Address, t.Phone, t.ReceiptFooter
		d.ServiceLabel = t.ServiceName()
	}
	if l, ok := methodLabel[method]; ok {
		d.PaymentMethod = l
	} else {
		d.PaymentMethod = method
	}
	rows, err := s.DB.Query(`SELECT i.name, i.options, i.qty, i.price, i.subtotal, coalesce(i.unit_name, ''), coalesce(p.unit, '') FROM sale_items i LEFT JOIN products p ON p.id = i.product_id WHERE i.sale_id = ? ORDER BY i.rowid`, saleID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it ReceiptLine
		var opts *string
		if rows.Scan(&it.Name, &opts, &it.Qty, &it.Price, &it.Subtotal, &it.Unit, &it.BaseUnit) == nil {
			if opts != nil && *opts != "" {
				for _, o := range strings.Split(*opts, ", ") {
					if o != "" {
						it.Options = append(it.Options, o)
					}
				}
				if it.Options == nil {
					it.Options = []string{}
				}
			}
			d.Items = append(d.Items, it)
		}
	}
	rows.Close()

	tk, _ := ScanTicket(s.DB.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE tenant_id = ? AND sale_id = ?`, actor.TenantID, saleID))
	if customerID != nil {
		var name string
		var phone, addr *string
		if s.DB.QueryRow(`SELECT name, phone, address FROM customers WHERE id = ?`, *customerID).Scan(&name, &phone, &addr) == nil {
			d.ExtraLines = append(d.ExtraLines, ExtraLine{"Pelanggan", name})
			d.Customer = &NotaCustomer{Name: name, Phone: deref(phone), Address: deref(addr)}
		}
	}
	d.ExtraLines = append(d.ExtraLines, creditLines(credit, due, dueAt, paid)...)
	d.Credit, d.Due, d.DeliveryAddress = credit, due, deref(delivery)
	if dueAt != nil && due > 0 {
		d.DueDate = FormatDate(time.Unix(*dueAt, 0))
	}
	add := func(label string, v *string) {
		if v != nil && *v != "" {
			d.ExtraLines = append(d.ExtraLines, ExtraLine{label, *v})
		}
	}
	add("Nopol", plate)
	workerLabel, bankLabel := "Mekanik", "Bank"
	if t != nil && t.BusinessType == "SALON" {
		workerLabel = "Kapster"
	}
	if method == "QRIS" {
		bankLabel = "Lewat"
	}
	add(workerLabel, worker)
	add(bankLabel, bank)
	add("Ref", ref)
	add("Meja", table)
	add("Atas nama", orderName)
	if source != nil && OrderSourceLabel[*source] != "" {
		d.ExtraLines = append(d.ExtraLines, ExtraLine{"Pesanan", OrderSourceLabel[*source]})
	}
	if readyAt != nil {
		d.ExtraLines = append(d.ExtraLines, ExtraLine{"Selesai", FormatDateTime(time.Unix(*readyAt, 0))})
	}
	add("Catatan", note)
	if orderStatus != nil && *orderStatus != "" {
		l := *orderStatus
		if x, ok := OrderStatusLabel[l]; ok {
			l = x
		}
		d.ExtraLines = append(d.ExtraLines, ExtraLine{"Status", l})
	}
	// Penjualan topup: nomor tujuan, status, dan SN/token.
	var custNo, tStatus string
	var sn *string
	if s.DB.QueryRow(`SELECT customer_no, status, sn FROM topup_orders WHERE sale_id = ?`, saleID).Scan(&custNo, &tStatus, &sn) == nil {
		no, zone, _ := strings.Cut(custNo, "|")
		if zone != "" {
			no = no + " (" + zone + ")"
		}
		d.ExtraLines = append(d.ExtraLines, ExtraLine{"Tujuan", no})
		st := "DIPROSES"
		if tStatus == "SUCCESS" {
			st = "BERHASIL"
		} else if tStatus == "FAILED" {
			st = "GAGAL"
		}
		d.ExtraLines = append(d.ExtraLines, ExtraLine{"Status topup", st})
		add("SN", sn)
	}
	if tk != nil {
		l := TicketLabel(tk.Prefix, tk.Number)
		d.QueueLabel, d.QueueEtaMinutes = &l, tk.EtaMinutes
		if tk.EtaMinutes != nil && *tk.EtaMinutes != 0 {
			r := FormatTime(tk.CreatedAt.Add(time.Duration(*tk.EtaMinutes) * time.Minute))
			d.QueueReadyText = &r
		}
	}
	if dine != nil {
		if l, ok := DineLabel[*dine]; ok {
			d.DineLabel = &l
		}
	}
	d.Branding = s.ReceiptBranding(actor.TenantID, createdAt)
	if logo := s.ReceiptLogoFor(t); logo != nil {
		raster, _ := base64.StdEncoding.DecodeString(logo.Raster)
		d.Logo = &RasterLogo{W: logo.W, H: logo.H, Raster: raster}
	}
	return d, nil
}

func asBusiness(err error, fallback, logMsg string) error {
	var be BusinessError
	if errors.As(err, &be) {
		return be
	}
	slog.Error(logMsg, "err", err)
	return BusinessError(fallback)
}

// VoidSale: batalkan penjualan; stok dan poin dikembalikan, tiket antrean ikut batal.
func (s *Store) VoidSale(actor *CurrentUser, saleID string) error {
	if !Can(actor.Role, PermSalesVoid) {
		return BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	now := Now()
	err := s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var number, status string
		var customerID *string
		var earned, redeemed, total int64
		err := tx.QueryRow(`SELECT number, status, customer_id, points_earned, points_redeemed, total FROM sales WHERE id = ? AND tenant_id = ?`, saleID, actor.TenantID).
			Scan(&number, &status, &customerID, &earned, &redeemed, &total)
		if err == sql.ErrNoRows {
			return BusinessError("Transaksi tidak ditemukan")
		}
		if err != nil {
			return err
		}
		if status == "VOID" {
			return BusinessError("Transaksi sudah dibatalkan")
		}
		var x string
		if tx.QueryRow(`SELECT id FROM sale_returns WHERE sale_id = ? LIMIT 1`, saleID).Scan(&x) == nil {
			return BusinessError("Transaksi ini sudah ada retur. Retur sisa barangnya saja, tidak bisa dibatalkan.")
		}
		if tx.QueryRow(`SELECT id FROM receivable_payments WHERE sale_id = ? LIMIT 1`, saleID).Scan(&x) == nil {
			return BusinessError("Nota tempo ini sudah ada pembayaran piutangnya. Pakai retur, tidak bisa dibatalkan.")
		}
		rows, err := tx.Query(`SELECT product_id, qty * unit_factor FROM sale_items WHERE sale_id = ? AND product_id IS NOT NULL ORDER BY rowid`, saleID)
		if err != nil {
			return err
		}
		type item struct {
			pid string
			qty float64
		}
		var items []item
		for rows.Next() {
			var it item
			if rows.Scan(&it.pid, &it.qty) == nil {
				items = append(items, it)
			}
		}
		rows.Close()
		for _, it := range items {
			if _, err := tx.Exec(`UPDATE products SET stock = stock + ? WHERE id = ? AND tenant_id = ?`, it.qty, it.pid, actor.TenantID); err != nil {
				return err
			}
			if err := restoreBatches(tx, actor.TenantID, saleID, it.pid, -1); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'VOID', ?, ?, ?)`,
				NewUUID(), actor.TenantID, it.pid, actor.ID, it.qty, "Batal "+number, now.Unix()); err != nil {
				return err
			}
		}
		if customerID != nil {
			if _, err := tx.Exec(`UPDATE customers SET points = max(0, points - ? + ?) WHERE id = ? AND tenant_id = ?`, earned, redeemed, *customerID, actor.TenantID); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO point_transactions (id, tenant_id, customer_id, sale_id, user_id, type, points, note, created_at) VALUES (?, ?, ?, ?, ?, 'VOID', ?, ?, ?)`,
				NewUUID(), actor.TenantID, *customerID, saleID, actor.ID, redeemed-earned, "Batal "+number, now.Unix()); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE sales SET status = 'VOID', due_amount = 0 WHERE id = ?`, saleID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE queue_tickets SET status = 'BATAL', done_at = ? WHERE tenant_id = ? AND sale_id = ? AND status IN ('MENUNGGU','DIPANGGIL','DIPROSES','SIAP','LEWAT')`,
			now.Unix(), actor.TenantID, saleID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE deliveries SET status = 'CANCELLED', updated_at = ? WHERE sale_id = ?`, now.Unix(), saleID); err != nil {
			return err
		}
		return s.audit(tx, actor.TenantID, &actor.ID, "SALE_VOID", &saleID, "Batal "+number+" (total "+itoa(int(total))+")", now)
	})
	if err != nil {
		return asBusiness(err, "Pembatalan gagal. Coba lagi.", "void gagal")
	}
	return nil
}

// ReturnSale: retur sebagian. requested = saleItemId → qty, dibatasi sisa yang belum diretur.
func (s *Store) ReturnSale(actor *CurrentUser, saleID string, requested map[string]float64, reasonRaw string) (string, int64, error) {
	if !Can(actor.Role, PermSalesVoid) {
		return "", 0, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	reason := strings.TrimSpace(reasonRaw)
	if utf8.RuneCountInString(reason) > 200 {
		reason = string([]rune(reason)[:200])
	}
	now := Now()
	var retID string
	var amount int64
	err := s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var number string
		var customerID *string
		var earned, redeemed int64
		err := tx.QueryRow(`SELECT number, customer_id, points_earned, points_redeemed FROM sales WHERE id = ? AND tenant_id = ? AND status = 'PAID'`, saleID, actor.TenantID).
			Scan(&number, &customerID, &earned, &redeemed)
		if err == sql.ErrNoRows {
			return BusinessError("Transaksi tidak ditemukan atau sudah dibatalkan")
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT i.id, i.product_id, i.qty, i.price, i.cost, i.unit_factor, p.decimal_stock FROM sale_items i
			LEFT JOIN products p ON p.id = i.product_id AND p.tenant_id = ? WHERE i.sale_id = ? ORDER BY i.rowid`, actor.TenantID, saleID)
		if err != nil {
			return err
		}
		type item struct {
			id          string
			pid         *string
			qty         float64
			price, cost int64
			factor      float64
			decimal     sql.NullBool
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.pid, &it.qty, &it.price, &it.cost, &it.factor, &it.decimal); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		returned := map[string]float64{}
		rr, err := tx.Query(`SELECT ri.sale_item_id, coalesce(sum(ri.qty), 0) FROM sale_return_items ri JOIN sale_returns r ON ri.return_id = r.id
			WHERE r.sale_id = ? GROUP BY ri.sale_item_id`, saleID)
		if err != nil {
			return err
		}
		for rr.Next() {
			var id string
			var q float64
			if rr.Scan(&id, &q) == nil {
				returned[id] = q
			}
		}
		rr.Close()
		type sel struct {
			id           string
			pid          *string
			qty, baseQty float64
			amount, cogs int64
		}
		var selected []sel
		for _, it := range items {
			remaining := math.Max(0, it.qty-returned[it.id])
			wanted := requested[it.id]
			if math.IsNaN(wanted) || math.IsInf(wanted, 0) {
				wanted = 0
			}
			qty := math.Min(math.Max(wanted, 0), remaining)
			if qty == 0 {
				continue
			}
			isDecimal := it.pid == nil || (it.factor == 1 && it.decimal.Valid && it.decimal.Bool)
			if !isDecimal && !isInt(qty) {
				return BusinessError("Jumlah retur harus satuan utuh")
			}
			a := int64(JSRound(float64(it.price) * qty))
			amount += a
			selected = append(selected, sel{it.id, it.pid, qty, qty * it.factor, a, int64(JSRound(float64(it.cost) * qty))})
		}
		if len(selected) == 0 {
			return BusinessError("Pilih barang yang dikembalikan")
		}
		// Uang kembali tidak pernah melebihi sisa total nota (diskon, promo, dan pembulatan sudah memotong total). Ongkir
		// tidak ikut dikembalikan.
		var saleTotal, alreadyReturned int64
		_ = tx.QueryRow(`SELECT total - delivery_fee FROM sales WHERE id = ?`, saleID).Scan(&saleTotal)
		_ = tx.QueryRow(`SELECT coalesce(sum(amount), 0) FROM sale_returns WHERE sale_id = ?`, saleID).Scan(&alreadyReturned)
		if left := max(0, saleTotal-alreadyReturned); amount > left {
			amount = left
		}
		retID = NewUUID()
		var reasonVal any
		if reason != "" {
			reasonVal = reason
		}
		// Nota tempo: retur mengurangi sisa piutang lebih dulu; hanya kelebihannya yang dikembalikan sebagai uang.
		var due int64
		_ = tx.QueryRow(`SELECT due_amount FROM sales WHERE id = ?`, saleID).Scan(&due)
		dueReduced := due
		if amount < dueReduced {
			dueReduced = amount
		}
		if dueReduced > 0 {
			if _, err := tx.Exec(`UPDATE sales SET due_amount = due_amount - ? WHERE id = ?`, dueReduced, saleID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO sale_returns (id, tenant_id, sale_id, user_id, amount, reason, created_at, due_reduced) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			retID, actor.TenantID, saleID, actor.ID, amount, reasonVal, now.Unix(), dueReduced); err != nil {
			return err
		}
		// Poin ikut proporsi nota: poin hasil belanja yang diretur ditarik, poin yang dipakai dikembalikan.
		if customerID != nil && saleTotal > 0 && amount > 0 {
			oldRet, newRet := float64(alreadyReturned), float64(alreadyReturned+amount)
			share := func(p int64, r float64) int64 { return int64(JSRound(float64(p) * r / float64(saleTotal))) }
			back := share(redeemed, newRet) - share(redeemed, oldRet)
			took := share(earned, newRet) - share(earned, oldRet)
			if delta := back - took; delta != 0 {
				if _, err := tx.Exec(`UPDATE customers SET points = max(0, points + ?) WHERE id = ? AND tenant_id = ?`, delta, *customerID, actor.TenantID); err != nil {
					return err
				}
				if _, err := tx.Exec(`INSERT INTO point_transactions (id, tenant_id, customer_id, sale_id, user_id, type, points, note, created_at) VALUES (?, ?, ?, ?, ?, 'RETURN', ?, ?, ?)`,
					NewUUID(), actor.TenantID, *customerID, saleID, actor.ID, delta, "Retur "+number, now.Unix()); err != nil {
					return err
				}
			}
		}
		for _, it := range selected {
			if _, err := tx.Exec(`INSERT INTO sale_return_items (id, return_id, sale_item_id, qty, amount, cogs) VALUES (?, ?, ?, ?, ?, ?)`,
				NewUUID(), retID, it.id, it.qty, it.amount, it.cogs); err != nil {
				return err
			}
			if it.pid != nil {
				if _, err := tx.Exec(`UPDATE products SET stock = stock + ? WHERE id = ? AND tenant_id = ?`, it.baseQty, *it.pid, actor.TenantID); err != nil {
					return err
				}
				if err := restoreBatches(tx, actor.TenantID, saleID, *it.pid, it.baseQty); err != nil {
					return err
				}
				if _, err := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'RETURN', ?, ?, ?)`,
					NewUUID(), actor.TenantID, *it.pid, actor.ID, it.baseQty, "Retur "+number, now.Unix()); err != nil {
					return err
				}
			}
		}
		return trimPendingDeliveries(tx, saleID, now)
	})
	if err != nil {
		return "", 0, asBusiness(err, "Retur gagal disimpan", "returnSale gagal")
	}
	return retID, amount, nil
}

var fromOrder = map[string]string{"DITERIMA": "MENUNGGU", "DIPROSES": "DIPROSES", "SELESAI": "SIAP", "DIAMBIL": "SELESAI"}

// SetOrderStatus: status pesanan Laundry/Bengkel; tiket antrean ikut menyesuaikan.
func (s *Store) SetOrderStatus(actor *CurrentUser, saleID, status string) (string, error) {
	if !Can(actor.Role, PermPosUse) {
		return "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if _, ok := OrderStatusLabel[status]; !ok {
		return "", BusinessError("Status pesanan tidak dikenal")
	}
	if !contains(OrderStatusTypes, actor.BusinessType) {
		return "", BusinessError("Toko ini tidak memakai status pesanan")
	}
	r, err := s.DB.Exec(`UPDATE sales SET order_status = ? WHERE id = ? AND tenant_id = ? AND status = 'PAID'`, status, saleID, actor.TenantID)
	if err != nil {
		return "", err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return "", BusinessError("Transaksi tidak ditemukan atau sudah dibatalkan")
	}
	s.syncTicketFromOrder(actor.TenantID, saleID, status, Now())
	return "Status diubah menjadi " + OrderStatusLabel[status], nil
}

func (s *Store) syncTicketFromOrder(tenantID, saleID, orderStatus string, now time.Time) {
	to := fromOrder[orderStatus]
	if to == "" {
		return
	}
	t, err := ScanTicket(s.DB.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE tenant_id = ? AND sale_id = ?`, tenantID, saleID))
	if err != nil || t.Status == to || t.Status == "SELESAI" || t.Status == "BATAL" {
		return
	}
	sets, args := stampsFor(to, now, t)
	_, _ = s.DB.Exec(`UPDATE queue_tickets SET status = ?`+sets+` WHERE id = ?`, append(append([]any{to}, args...), t.ID)...)
}

// stampsFor: kolom waktu yang ikut berubah saat status tiket berganti.
func stampsFor(to string, now time.Time, t *Ticket) (string, []any) {
	switch to {
	case "DIPANGGIL":
		return ", called_at = ?", []any{now.Unix()}
	case "DIPROSES":
		if t.StartedAt == nil {
			return ", started_at = ?", []any{now.Unix()}
		}
	case "SIAP":
		return ", ready_at = ?", []any{now.Unix()}
	case "SELESAI", "BATAL":
		return ", done_at = ?", []any{now.Unix()}
	case "MENUNGGU":
		return ", called_at = NULL", nil
	}
	return "", nil
}

// SetServiceInfo: nomor polisi dan mekanik (bengkel).
func (s *Store) SetServiceInfo(actor *CurrentUser, saleID, plate, worker string) (string, error) {
	if !Can(actor.Role, PermPosUse) {
		return "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if actor.BusinessType != "BENGKEL" {
		return "", BusinessError("Data ini hanya untuk toko bengkel")
	}
	cut := func(v string, n int) any {
		if utf8.RuneCountInString(v) > n {
			v = string([]rune(v)[:n])
		}
		if v == "" {
			return nil
		}
		return v
	}
	r, err := s.DB.Exec(`UPDATE sales SET vehicle_plate = ?, service_worker = ? WHERE id = ? AND tenant_id = ? AND status = 'PAID'`,
		cut(strings.ToUpper(strings.TrimSpace(plate)), 15), cut(strings.TrimSpace(worker), 80), saleID, actor.TenantID)
	if err != nil {
		return "", err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return "", BusinessError("Transaksi tidak ditemukan atau sudah dibatalkan")
	}
	return "Data kendaraan disimpan", nil
}

// WithSupervisor: kasir tanpa izin batal/retur boleh melakukannya bila toko mengizinkan (PinVoid) dan Owner/Admin/
// Manager memasukkan PIN di perangkat kasir. Mengembalikan pengguna dengan izin sementara (ID tetap kasir) dan nama
// supervisor untuk catatan. Bila kasir sudah punya izin, approval diabaikan.
func (s *Store) WithSupervisor(actor *CurrentUser, ap *Approval, action string) (*CurrentUser, string, error) {
	if Can(actor.Role, PermSalesVoid) {
		return actor, "", nil
	}
	if actor.Role != "CASHIER" || !s.PosSettingsOf(actor.TenantID).PinVoid {
		return nil, "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if ap == nil {
		return nil, "", BusinessError("Perlu PIN supervisor untuk " + action)
	}
	ap.Offline = false // batal/retur selalu online: PIN diperiksa server
	name, err := s.CheckApproval(actor.TenantID, ap, false)
	if err != nil {
		return nil, "", err
	}
	elevated := *actor
	elevated.Role = "MANAGER"
	return &elevated, name, nil
}

// LogSupervisorApproval: catatan audit persetujuan supervisor.
func (s *Store) LogSupervisorApproval(actor *CurrentUser, saleID, detail string) {
	var entity any
	if saleID != "" {
		entity = saleID
	}
	s.execAudit(actor.TenantID, actor.ID, "SUPERVISOR_APPROVAL", entity, detail)
}
