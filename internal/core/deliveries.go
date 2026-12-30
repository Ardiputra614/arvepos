package core

import (
	"database/sql"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// Pengiriman barang (toko bangunan, grosir). Satu nota bisa punya beberapa kiriman: "kirim sebagian" memecah kiriman
// yang belum berangkat, jadi jumlah semua kiriman yang tidak dibatalkan selalu sama dengan barang di nota.
// Stok sudah berkurang saat nota dibuat; kiriman hanya mencatat barang mana yang berangkat kapan dan dengan siapa.

const (
	DeliveryPending   = "PENDING"
	DeliveryOnWay     = "ON_WAY"
	DeliveryDone      = "DONE"
	DeliveryCancelled = "CANCELLED"
)

var DeliveryStatusLabel = map[string]string{DeliveryPending: "Belum dikirim", DeliveryOnWay: "Di jalan", DeliveryDone: "Sampai", DeliveryCancelled: "Dibatalkan"}

// Perpindahan status yang boleh, termasuk mundur satu langkah bila salah tekan.
var deliveryMoves = map[string][]string{
	DeliveryPending: {DeliveryOnWay, DeliveryDone},
	DeliveryOnWay:   {DeliveryDone, DeliveryPending},
	DeliveryDone:    {DeliveryOnWay},
}

const maxDeliveryFee = 1_000_000_000

// CanDeliver: kasir dan gudang sama-sama menyiapkan kiriman.
func CanDeliver(role string) bool { return Can(role, PermPosUse) || Can(role, PermStockManage) }

// DeliveryInput: isian pengiriman di kasir dan di halaman Pengiriman. Semua boleh kosong.
type DeliveryInput struct{ Date, Driver, Recipient, Phone, Address, Note string }

func (in *DeliveryInput) clean() error {
	for _, f := range []struct {
		v     *string
		limit int
		label string
	}{{&in.Driver, 60, "Nama sopir"}, {&in.Recipient, 80, "Nama penerima"}, {&in.Phone, 30, "Nomor HP penerima"}, {&in.Address, 200, "Alamat kirim"}, {&in.Note, 200, "Catatan kiriman"}} {
		*f.v = strings.TrimSpace(*f.v)
		if utf8.RuneCountInString(*f.v) > f.limit {
			return BusinessError(f.label + " maksimal " + itoa(f.limit) + " karakter")
		}
	}
	in.Date = strings.TrimSpace(in.Date)
	if in.Date != "" {
		if _, err := time.ParseInLocation("2006-01-02", in.Date, WIB); err != nil {
			return BusinessError("Tanggal antar tidak valid")
		}
	}
	return nil
}

func (in *CheckoutInput) delivery() DeliveryInput {
	return DeliveryInput{Date: trimPtr(in.DeliveryDate), Driver: trimPtr(in.DeliveryDriver), Recipient: trimPtr(in.DeliveryRecipient),
		Phone: trimPtr(in.DeliveryPhone), Address: trimPtr(in.DeliveryAddress), Note: trimPtr(in.DeliveryNote)}
}

// createDelivery: kiriman pertama untuk satu nota, berisi semua barangnya kecuali jasa.
func createDelivery(tx *sql.Tx, tenantID, saleID string, in DeliveryInput, now time.Time) error {
	id := NewUUID()
	if _, err := tx.Exec(`INSERT INTO deliveries (id, tenant_id, sale_id, seq, status, send_date, driver, recipient, phone, address, note, created_at, updated_at)
		VALUES (?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, tenantID, saleID, DeliveryPending, nilIfEmpty(in.Date), nilIfEmpty(in.Driver), nilIfEmpty(in.Recipient),
		nilIfEmpty(in.Phone), nilIfEmpty(in.Address), nilIfEmpty(in.Note), now.Unix(), now.Unix()); err != nil {
		return err
	}
	r, err := tx.Exec(`INSERT INTO delivery_items (delivery_id, sale_item_id, qty) SELECT ?, i.id, i.qty - coalesce(r.qty, 0) FROM sale_items i
		LEFT JOIN products p ON p.id = i.product_id
		LEFT JOIN (SELECT sale_item_id, sum(qty) AS qty FROM sale_return_items GROUP BY sale_item_id) r ON r.sale_item_id = i.id
		WHERE i.sale_id = ? AND coalesce(p.product_type, 'PRODUCT') <> 'SERVICE' AND i.qty - coalesce(r.qty, 0) > 0`, id, saleID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 { // hanya jasa: tidak ada yang diantar
		_, err = tx.Exec(`DELETE FROM deliveries WHERE id = ?`, id)
	}
	return err
}

type DeliveryItem struct {
	SaleItemID string  `json:"saleItemId"`
	Name       string  `json:"name"`
	Options    *string `json:"options"`
	Qty        float64 `json:"qty"`
	Unit       string  `json:"unit"`
	Decimal    bool    `json:"decimal"`
}

type Delivery struct {
	ID           string         `json:"id"`
	SaleID       string         `json:"saleId"`
	Number       string         `json:"number"`
	Seq          int            `json:"seq"`
	Trips        int            `json:"trips"`
	Status       string         `json:"status"`
	Date         *string        `json:"date"`
	Driver       *string        `json:"driver"`
	Recipient    *string        `json:"recipient"`
	Phone        *string        `json:"phone"`
	Address      *string        `json:"address"`
	Note         *string        `json:"note"`
	CustomerName *string        `json:"customerName"`
	Due          int64          `json:"due"`
	Late         bool           `json:"late"`
	CanOpenSale  bool           `json:"canOpenSale"`
	SentAt       *string        `json:"sentAt"`
	DeliveredAt  *string        `json:"deliveredAt"`
	Items        []DeliveryItem `json:"items"`
}

type DeliveryCounts struct {
	Today  int `json:"today"`     // belum sampai: hari ini, terlambat, atau tanpa tanggal
	Later  int `json:"later"`     // dijadwalkan setelah hari ini
	OnWay  int `json:"onWay"`     // sedang di jalan
	DoneTo int `json:"doneToday"` // sampai hari ini
}

const maxDeliveryRows = 200

// Deliveries: filter "" = hari ini (termasuk yang terlambat, tanpa tanggal, dan sudah di jalan), "later", "done".
func (s *Store) Deliveries(actor *CurrentUser, filter, query, driver string, now time.Time) ([]Delivery, DeliveryCounts, []string, error) {
	var cnt DeliveryCounts
	if !CanDeliver(actor.Role) {
		return nil, cnt, nil, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	today := DayKey(now)
	open := `d.status IN ('PENDING', 'ON_WAY')`
	where, args, order := `d.tenant_id = ?`, []any{actor.TenantID}, ` ORDER BY coalesce(d.send_date, ?), coalesce(d.driver, ''), d.rowid`
	var tail []any
	switch filter {
	case "later":
		where += ` AND d.status = 'PENDING' AND d.send_date > ?`
		args, tail = append(args, today), []any{today}
	case "done":
		where += ` AND d.status = 'DONE'`
		order = ` ORDER BY d.delivered_at DESC, d.rowid DESC`
	default:
		where += ` AND ` + open + ` AND (d.status = 'ON_WAY' OR d.send_date IS NULL OR d.send_date <= ?)`
		args, tail = append(args, today), []any{today}
	}
	if driver != "" {
		where += ` AND d.driver = ?`
		args = append(args, driver)
	}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		where += ` AND (lower(s.number) LIKE ? OR lower(coalesce(c.name, '')) LIKE ? OR lower(coalesce(d.recipient, '')) LIKE ? OR lower(coalesce(d.address, '')) LIKE ?)`
		like := "%" + q + "%"
		args = append(args, like, like, like, like)
	}
	var list []Delivery
	var drivers []string
	var err error
	Par(func() { list, err = s.deliveryRows(actor, where, order, append(args, tail...), now) }, func() {
		start := wibStart(today).Unix()
		_ = s.DB.QueryRow(`SELECT coalesce(sum(CASE WHEN `+open+` AND (d.status = 'ON_WAY' OR d.send_date IS NULL OR d.send_date <= ?) THEN 1 ELSE 0 END), 0),
			coalesce(sum(CASE WHEN d.status = 'PENDING' AND d.send_date > ? THEN 1 ELSE 0 END), 0), coalesce(sum(CASE WHEN d.status = 'ON_WAY' THEN 1 ELSE 0 END), 0),
			coalesce(sum(CASE WHEN d.status = 'DONE' THEN 1 ELSE 0 END), 0) FROM deliveries d
			WHERE d.tenant_id = ? AND (`+open+` OR (d.status = 'DONE' AND d.delivered_at >= ?))`, today, today, actor.TenantID, start).Scan(&cnt.Today, &cnt.Later, &cnt.OnWay, &cnt.DoneTo)
	}, func() { drivers = s.Drivers(actor.TenantID, now) })
	return list, cnt, drivers, err
}

// SaleDeliveries: semua kiriman satu nota.
func (s *Store) SaleDeliveries(actor *CurrentUser, saleID string, now time.Time) []Delivery {
	list, _ := s.deliveryRows(actor, `d.tenant_id = ? AND d.sale_id = ?`, ` ORDER BY d.seq`, []any{actor.TenantID, saleID}, now)
	return list
}

func (s *Store) deliveryRows(actor *CurrentUser, where, order string, args []any, now time.Time) ([]Delivery, error) {
	out := []Delivery{}
	rows, err := s.DB.Query(`SELECT d.id, d.sale_id, s.number, d.seq, (SELECT count(*) FROM deliveries x WHERE x.sale_id = d.sale_id AND x.status <> 'CANCELLED'), d.status, d.send_date,
		d.driver, d.recipient, d.phone, d.address, d.note, c.name, s.due_amount, s.cashier_id, d.sent_at, d.delivered_at
		FROM deliveries d JOIN sales s ON s.id = d.sale_id LEFT JOIN customers c ON c.id = s.customer_id WHERE `+where+order+` LIMIT `+itoa(maxDeliveryRows), args...)
	if err != nil {
		return out, err
	}
	at := map[string]int{}
	today := DayKey(now)
	when := func(v *int64) *string {
		if v == nil {
			return nil
		}
		t := FormatDateTime(time.Unix(*v, 0))
		return &t
	}
	for rows.Next() {
		d := Delivery{Items: []DeliveryItem{}}
		var cashier string
		var sent, done *int64
		if err := rows.Scan(&d.ID, &d.SaleID, &d.Number, &d.Seq, &d.Trips, &d.Status, &d.Date, &d.Driver, &d.Recipient, &d.Phone, &d.Address, &d.Note, &d.CustomerName,
			&d.Due, &cashier, &sent, &done); err != nil {
			rows.Close()
			return out, err
		}
		d.SentAt, d.DeliveredAt = when(sent), when(done)
		d.Late = d.Date != nil && *d.Date < today && (d.Status == DeliveryPending || d.Status == DeliveryOnWay)
		// Kasir hanya membuka nota miliknya (sama dengan daftar penjualan); gudang tidak melihat uang.
		d.CanOpenSale = Can(actor.Role, PermSalesView) && (actor.Role != "CASHIER" || cashier == actor.ID)
		if !Can(actor.Role, PermSalesView) {
			d.Due = 0
		}
		at[d.ID] = len(out)
		out = append(out, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	ids := make([]any, len(out))
	for i, d := range out {
		ids[i] = d.ID
	}
	irows, err := s.DB.Query(`SELECT di.delivery_id, di.sale_item_id, i.name, i.options, di.qty, coalesce(i.unit_name, p.unit, ''), i.product_id, i.unit_factor, coalesce(p.decimal_stock, 0)
		FROM delivery_items di JOIN sale_items i ON i.id = di.sale_item_id LEFT JOIN products p ON p.id = i.product_id
		WHERE di.delivery_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`) ORDER BY i.rowid`, ids...)
	if err != nil {
		return out, err
	}
	defer irows.Close()
	for irows.Next() {
		var did string
		var it DeliveryItem
		var pid *string
		var factor float64
		var dec sql.NullBool
		if err := irows.Scan(&did, &it.SaleItemID, &it.Name, &it.Options, &it.Qty, &it.Unit, &pid, &factor, &dec); err != nil {
			return out, err
		}
		it.Decimal = pid == nil || (factor == 1 && dec.Valid && dec.Bool)
		if i, ok := at[did]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, irows.Err()
}

// Drivers: nama sopir yang dipakai 90 hari terakhir, untuk pilihan cepat.
func (s *Store) Drivers(tenantID string, now time.Time) []string {
	out := []string{}
	rows, err := s.DB.Query(`SELECT driver FROM deliveries WHERE tenant_id = ? AND driver IS NOT NULL AND created_at >= ? GROUP BY driver ORDER BY count(*) DESC, driver LIMIT 20`,
		tenantID, now.AddDate(0, 0, -90).Unix())
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			out = append(out, n)
		}
	}
	return out
}

// deliveryTx: kunci toko, pastikan izin dan kirimannya ada, lalu jalankan fn. Mengembalikan id nota.
func (s *Store) deliveryTx(actor *CurrentUser, id string, fn func(tx *sql.Tx, saleID, status string, now time.Time) error) error {
	if !CanDeliver(actor.Role) {
		return BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	now := Now()
	err := s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var saleID, status, saleStatus string
		err := tx.QueryRow(`SELECT d.sale_id, d.status, s.status FROM deliveries d JOIN sales s ON s.id = d.sale_id WHERE d.id = ? AND d.tenant_id = ?`, id, actor.TenantID).
			Scan(&saleID, &status, &saleStatus)
		if err == sql.ErrNoRows {
			return BusinessError("Kiriman tidak ditemukan")
		}
		if err != nil {
			return err
		}
		if saleStatus != "PAID" || status == DeliveryCancelled {
			return BusinessError("Kiriman ini sudah dibatalkan")
		}
		return fn(tx, saleID, status, now)
	})
	if err != nil {
		return asBusiness(err, "Kiriman gagal disimpan. Coba lagi.", "kiriman gagal")
	}
	return nil
}

// SetDeliveryStatus: belum dikirim → di jalan → sampai, atau mundur satu langkah.
func (s *Store) SetDeliveryStatus(actor *CurrentUser, id, to string) (string, error) {
	err := s.deliveryTx(actor, id, func(tx *sql.Tx, _, status string, now time.Time) error {
		if status == to {
			return nil // ditekan dua kali atau sudah diubah perangkat lain
		}
		if !contains(deliveryMoves[status], to) {
			return BusinessError("Status kiriman sudah berubah. Muat ulang halaman ini.")
		}
		set, args := `status = ?, updated_at = ?`, []any{to, now.Unix()}
		switch to {
		case DeliveryPending:
			set += `, sent_at = NULL`
		case DeliveryOnWay:
			set += `, sent_at = coalesce(sent_at, ?), delivered_at = NULL`
			args = append(args, now.Unix())
		case DeliveryDone:
			set += `, sent_at = coalesce(sent_at, ?), delivered_at = ?`
			args = append(args, now.Unix(), now.Unix())
		}
		_, err := tx.Exec(`UPDATE deliveries SET `+set+` WHERE id = ?`, append(args, id)...)
		return err
	})
	if err != nil {
		return "", err
	}
	return "Kiriman: " + DeliveryStatusLabel[to], nil
}

// UpdateDelivery: jadwal, sopir, penerima, alamat. Yang sudah sampai tidak diubah lagi.
func (s *Store) UpdateDelivery(actor *CurrentUser, id string, in DeliveryInput) error {
	if err := in.clean(); err != nil {
		return err
	}
	return s.deliveryTx(actor, id, func(tx *sql.Tx, _, status string, now time.Time) error {
		if status == DeliveryDone {
			return BusinessError("Kiriman ini sudah sampai, jadi tidak bisa diubah")
		}
		_, err := tx.Exec(`UPDATE deliveries SET send_date = ?, driver = ?, recipient = ?, phone = ?, address = ?, note = ?, updated_at = ? WHERE id = ?`,
			nilIfEmpty(in.Date), nilIfEmpty(in.Driver), nilIfEmpty(in.Recipient), nilIfEmpty(in.Phone), nilIfEmpty(in.Address), nilIfEmpty(in.Note), now.Unix(), id)
		return err
	})
}

// SplitDelivery: kirim sebagian. send = saleItemId → jumlah yang ikut kiriman ini; sisanya menjadi kiriman baru.
func (s *Store) SplitDelivery(actor *CurrentUser, id string, send map[string]float64, restDate string) error {
	rest := DeliveryInput{Date: restDate}
	if err := rest.clean(); err != nil {
		return err
	}
	return s.deliveryTx(actor, id, func(tx *sql.Tx, saleID, status string, now time.Time) error {
		if status != DeliveryPending {
			return BusinessError("Hanya kiriman yang belum berangkat yang bisa dibagi")
		}
		rows, err := tx.Query(`SELECT di.sale_item_id, di.qty, i.name, i.product_id, i.unit_factor, p.decimal_stock FROM delivery_items di JOIN sale_items i ON i.id = di.sale_item_id
			LEFT JOIN products p ON p.id = i.product_id WHERE di.delivery_id = ? ORDER BY i.rowid`, id)
		if err != nil {
			return err
		}
		type part struct {
			item      string
			now, left float64
		}
		var parts []part
		var sending, leaving float64
		for rows.Next() {
			var item, name string
			var have, factor float64
			var pid *string
			var dec sql.NullBool
			if err := rows.Scan(&item, &have, &name, &pid, &factor, &dec); err != nil {
				rows.Close()
				return err
			}
			q, ok := send[item]
			if !ok {
				q = 0
			}
			if math.IsNaN(q) || q < 0 || q > have {
				rows.Close()
				return BusinessError("Jumlah " + name + " harus antara 0 dan " + JSNum(have))
			}
			if !(pid == nil || (factor == 1 && dec.Valid && dec.Bool)) && !isInt(q) {
				rows.Close()
				return BusinessError("Jumlah " + name + " harus satuan utuh")
			}
			left := math.Round((have-q)*1000) / 1000
			parts = append(parts, part{item, q, left})
			sending, leaving = sending+q, leaving+left
		}
		rows.Close()
		if sending == 0 {
			return BusinessError("Isi jumlah barang yang dikirim sekarang")
		}
		if leaving == 0 {
			return BusinessError("Semua barang ikut dikirim, jadi tidak ada sisa untuk kiriman berikutnya")
		}
		var seq int
		if err := tx.QueryRow(`SELECT max(seq) FROM deliveries WHERE sale_id = ?`, saleID).Scan(&seq); err != nil {
			return err
		}
		if seq >= 50 {
			return BusinessError("Satu nota paling banyak 50 kiriman")
		}
		next := NewUUID()
		if _, err := tx.Exec(`INSERT INTO deliveries (id, tenant_id, sale_id, seq, status, send_date, driver, recipient, phone, address, note, created_at, updated_at)
			SELECT ?, tenant_id, sale_id, ?, 'PENDING', ?, NULL, recipient, phone, address, note, ?, ? FROM deliveries WHERE id = ?`,
			next, seq+1, nilIfEmpty(rest.Date), now.Unix(), now.Unix(), id); err != nil {
			return err
		}
		for _, p := range parts {
			if p.left > 0 {
				if _, err := tx.Exec(`INSERT INTO delivery_items (delivery_id, sale_item_id, qty) VALUES (?, ?, ?)`, next, p.item, p.left); err != nil {
					return err
				}
			}
			if p.now > 0 {
				_, err = tx.Exec(`UPDATE delivery_items SET qty = ? WHERE delivery_id = ? AND sale_item_id = ?`, p.now, id, p.item)
			} else {
				_, err = tx.Exec(`DELETE FROM delivery_items WHERE delivery_id = ? AND sale_item_id = ?`, id, p.item)
			}
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(`UPDATE deliveries SET updated_at = ? WHERE id = ?`, now.Unix(), id)
		return err
	})
}

// StartDelivery: nota yang dibuat tanpa pengiriman (atau dari aplikasi lama) dijadikan kiriman belakangan.
func (s *Store) StartDelivery(actor *CurrentUser, saleID string, in DeliveryInput) error {
	if !CanDeliver(actor.Role) {
		return BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if err := in.clean(); err != nil {
		return err
	}
	if in.Address == "" {
		return BusinessError("Isi alamat kirim dulu")
	}
	now := Now()
	err := s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var n int
		err := tx.QueryRow(`SELECT (SELECT count(*) FROM deliveries d WHERE d.sale_id = s.id) FROM sales s WHERE s.id = ? AND s.tenant_id = ? AND s.status = 'PAID'`, saleID, actor.TenantID).Scan(&n)
		if err == sql.ErrNoRows {
			return BusinessError("Transaksi tidak ditemukan atau sudah dibatalkan")
		}
		if err != nil {
			return err
		}
		if n > 0 {
			return BusinessError("Nota ini sudah punya kiriman")
		}
		if err := createDelivery(tx, actor.TenantID, saleID, in, now); err != nil {
			return err
		}
		if tx.QueryRow(`SELECT count(*) FROM delivery_items di JOIN deliveries d ON d.id = di.delivery_id WHERE d.sale_id = ?`, saleID).Scan(&n) == nil && n == 0 {
			return BusinessError("Tidak ada barang yang bisa dikirim di nota ini")
		}
		_, err = tx.Exec(`UPDATE sales SET delivery_address = ? WHERE id = ?`, in.Address, saleID)
		return err
	})
	if err != nil {
		return asBusiness(err, "Kiriman gagal disimpan. Coba lagi.", "kiriman gagal")
	}
	return nil
}

// trimPendingDeliveries: setelah retur, barang yang batal dibeli tidak lagi ditagih ke sopir. Barang yang sudah
// berangkat dianggap diretur lebih dulu; hanya kelebihannya yang memotong kiriman yang belum jalan.
func trimPendingDeliveries(tx *sql.Tx, saleID string, now time.Time) error {
	rows, err := tx.Query(`SELECT di.delivery_id, di.sale_item_id, di.qty, d.status, i.qty - coalesce((SELECT sum(ri.qty) FROM sale_return_items ri WHERE ri.sale_item_id = i.id), 0)
		FROM delivery_items di JOIN deliveries d ON d.id = di.delivery_id JOIN sale_items i ON i.id = di.sale_item_id
		WHERE d.sale_id = ? AND d.status <> 'CANCELLED' ORDER BY d.seq DESC`, saleID)
	if err != nil {
		return err
	}
	type row struct {
		delivery, item, status string
		qty, keep              float64
	}
	var list []row
	gone := map[string]float64{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.delivery, &r.item, &r.qty, &r.status, &r.keep); err != nil {
			rows.Close()
			return err
		}
		if r.status != DeliveryPending {
			gone[r.item] += r.qty
		}
		list = append(list, r)
	}
	rows.Close()
	pending := map[string]float64{}
	for _, r := range list {
		if r.status == DeliveryPending {
			pending[r.item] += r.qty
		}
	}
	for _, r := range list {
		if r.status != DeliveryPending || gone[r.item] > 0 {
			continue
		}
		over := math.Round((pending[r.item]-r.keep)*1000) / 1000
		if over <= 0 {
			continue
		}
		cut := math.Min(over, r.qty)
		pending[r.item] -= cut
		if left := math.Round((r.qty-cut)*1000) / 1000; left > 0 {
			_, err = tx.Exec(`UPDATE delivery_items SET qty = ? WHERE delivery_id = ? AND sale_item_id = ?`, left, r.delivery, r.item)
		} else {
			_, err = tx.Exec(`DELETE FROM delivery_items WHERE delivery_id = ? AND sale_item_id = ?`, r.delivery, r.item)
		}
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(`UPDATE deliveries SET status = 'CANCELLED', updated_at = ? WHERE sale_id = ? AND status = 'PENDING'
		AND NOT EXISTS (SELECT 1 FROM delivery_items di WHERE di.delivery_id = deliveries.id)`, now.Unix(), saleID)
	return err
}

// DeliveryNoteFor: data surat jalan untuk satu kiriman, hanya barang yang ikut kiriman itu. Tanpa harga, jadi boleh
// dicetak kasir lain dan staf gudang.
func (s *Store) DeliveryNoteFor(actor *CurrentUser, saleID, deliveryID string) (*ReceiptData, error) {
	if !CanDeliver(actor.Role) {
		return nil, nil
	}
	var del *Delivery
	trips := 0
	for _, d := range s.SaleDeliveries(actor, saleID, Now()) {
		trips = d.Trips
		if d.ID == deliveryID {
			x := d
			del = &x
		}
	}
	if del == nil {
		return nil, nil
	}
	viewer := *actor
	viewer.Role = "OWNER" // hanya untuk membaca notanya; yang dikembalikan sudah dibersihkan dari uang
	full, err := s.ReceiptFor(&viewer, saleID)
	if err != nil || full == nil {
		return nil, err
	}
	d := &ReceiptData{ShopName: full.ShopName, Address: full.Address, Phone: full.Phone, Number: full.Number, DateText: full.DateText, Cashier: full.Cashier,
		Customer: full.Customer, DeliveryAddress: deref(del.Address), Voided: full.Voided || del.Status == DeliveryCancelled, Items: []ReceiptLine{}}
	d.Delivery = &DeliveryNote{Driver: deref(del.Driver), Recipient: deref(del.Recipient), Phone: deref(del.Phone), Note: deref(del.Note)}
	if del.Date != nil {
		d.Delivery.Date = FormatDate(wibStart(*del.Date))
	}
	if trips > 1 {
		d.Delivery.Trip = "Kiriman " + itoa(del.Seq) + " dari " + itoa(trips)
	}
	for _, it := range del.Items {
		l := ReceiptLine{Name: it.Name, Qty: it.Qty, Unit: it.Unit, BaseUnit: it.Unit}
		if o := deref(it.Options); o != "" {
			l.Options = strings.Split(o, ", ")
		}
		d.Items = append(d.Items, l)
	}
	return d, nil
}
