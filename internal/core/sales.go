package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	mrand "math/rand/v2"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	posdb "posgo/internal/db"
)

// Padanan lib/services/sales.ts (checkoutAs) dan lib/options.ts (resolveOptions).

const (
	offlineDailyFactor = 2
	offlineClockSkew   = 10 * time.Minute
)

type CheckoutItem struct {
	ProductID string   `json:"productId"`
	UnitID    string   `json:"unitId"`
	Qty       float64  `json:"qty"`
	Options   []string `json:"options"`
	// PromoID: baris tebus murah (harga mengikuti promo, tidak digabung dengan baris biasa).
	PromoID string `json:"promoId"`
}

type CustomItem struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Price       float64 `json:"price"`
	Qty         float64 `json:"qty"`
}

type OfflineInfo struct {
	CreatedAt   string  `json:"createdAt"`
	Total       float64 `json:"total"`
	LocalNumber *string `json:"localNumber"`
}

type CheckoutInput struct {
	Items          []CheckoutItem `json:"items"`
	CustomItems    []CustomItem   `json:"customItems"`
	CustomerID     *string        `json:"customerId"`
	Discount       float64        `json:"discount"`
	VehiclePlate   *string        `json:"vehiclePlate"`
	ServiceWorker  *string        `json:"serviceWorker"`
	PointsRedeemed float64        `json:"pointsRedeemed"`
	PaymentMethod  string         `json:"paymentMethod"`
	Paid           *float64       `json:"paid"`
	PaymentBank    *string        `json:"paymentBank"`
	PaymentRef     *string        `json:"paymentRef"`
	QueueTicketID  *string        `json:"queueTicketId"`
	DineOption     *string        `json:"dineOption"`
	ClientRef      *string        `json:"clientRef"`
	Offline        *OfflineInfo   `json:"offline"`
	// Credit: jual tempo (piutang). Wajib ada pelanggan. Paid = uang muka (boleh 0) dengan PaymentMethod sebagai cara
	// bayar uang muka; sisanya menjadi piutang sampai dilunasi (lihat receivables.go).
	Credit bool `json:"credit"`
	// DueDate: jatuh tempo "YYYY-MM-DD" (WIB). Kosong = 30 hari.
	DueDate *string `json:"dueDate"`
	// DeliveryAddress: alamat kirim untuk surat jalan (opsional).
	DeliveryAddress *string `json:"deliveryAddress"`
	// DeliveryFee: ongkir. Ditambahkan ke total setelah diskon dan pajak, tidak menghasilkan poin, dan tidak ikut diretur.
	DeliveryFee float64 `json:"deliveryFee"`
	// Rincian kiriman (lihat deliveries.go), semuanya opsional. Kiriman dicatat bila alamat, tanggal, atau sopir diisi.
	DeliveryDate      *string `json:"deliveryDate"` // "YYYY-MM-DD" WIB
	DeliveryDriver    *string `json:"deliveryDriver"`
	DeliveryRecipient *string `json:"deliveryRecipient"`
	DeliveryPhone     *string `json:"deliveryPhone"`
	DeliveryNote      *string `json:"deliveryNote"`
	// Resep dokter (apotek): nomor resep, nama dokter, nama pasien. Opsional; dicatat bila diisi.
	RxNumber  *string `json:"rxNumber"`
	RxDoctor  *string `json:"rxDoctor"`
	RxPatient *string `json:"rxPatient"`
	// Approval: PIN supervisor untuk diskon di atas batas kasir (lihat PosSettings.PinDiscount).
	Approval *Approval `json:"approval"`
	// OrderSource: asal pesanan (lihat OrderSources). Kosong = di toko.
	OrderSource *string `json:"orderSource"`
	// TableNo dan OrderName: nomor meja dan nama pemesan (kafe). Note: catatan transaksi. Semuanya opsional.
	TableNo   *string `json:"tableNo"`
	OrderName *string `json:"orderName"`
	Note      *string `json:"note"`
	// ReadyAt: perkiraan selesai, "YYYY-MM-DDTHH:MM" waktu WIB (laundry).
	ReadyAt *string `json:"readyAt"`
	// OrderStatus: status pesanan awal (bengkel, laundry). Kosong = DITERIMA, sama seperti sebelumnya.
	OrderStatus *string `json:"orderStatus"`
}

// OrderSources: asal pesanan selain di toko. Pemilik memilih mana yang tampil di kasir (PosSettings.OrderSources).
var OrderSources = []string{"WHATSAPP", "GOFOOD", "GRABFOOD", "SHOPEEFOOD"}
var OrderSourceLabel = map[string]string{"WHATSAPP": "WhatsApp", "GOFOOD": "GoFood", "GRABFOOD": "GrabFood", "SHOPEEFOOD": "ShopeeFood"}

const readyAtLayout = "2006-01-02T15:04"

type QueueRef struct {
	Label      string `json:"label"`
	Token      string `json:"token"`
	EtaMinutes *int   `json:"etaMinutes"`
}

type CheckoutResult struct {
	SaleID   string
	Number   string
	Total    int64
	Replayed bool
	Queue    *QueueRef
	// Tiket baru dari transaksi ini (untuk notifikasi WA/realtime setelah tersimpan).
	CreatedTicketID string
}

var clientRefRe = regexp.MustCompile(`^[A-Za-z0-9._:-]+$`)
var longDigits = regexp.MustCompile(`\d{12,}`)

func isInt(v float64) bool { return v == math.Trunc(v) && !math.IsInf(v, 0) }

func trimPtr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// ValidateCheckout: aturan sama dengan checkoutSchema (zod) di versi Next.js.
func ValidateCheckout(in *CheckoutInput) error {
	if len(in.Items) > 0 {
		for _, it := range in.Items {
			if it.ProductID == "" || len(it.UnitID) > 60 {
				return BusinessError("Produk tidak valid")
			}
			if !(it.Qty > 0) || it.Qty > 10000 || (it.UnitID != "" && !isInt(it.Qty)) {
				return BusinessError("Jumlah barang tidak valid")
			}
			if len(it.Options) > 30 {
				return BusinessError("Pilihan terlalu banyak")
			}
			if len(it.PromoID) > 60 {
				return BusinessError("Promo tidak valid")
			}
		}
	}
	for _, c := range in.CustomItems {
		if n := utf8.RuneCountInString(c.Name); n < 1 || n > 120 {
			return BusinessError("Nama item manual wajib diisi (maks. 120 karakter)")
		}
		if c.Description != nil && utf8.RuneCountInString(*c.Description) > 500 {
			return BusinessError("Keterangan item manual maksimal 500 karakter")
		}
		if !isInt(c.Price) || c.Price < 0 || c.Price > 1_000_000_000 {
			return BusinessError("Harga item manual tidak valid")
		}
		if !(c.Qty > 0) || c.Qty > 10000 {
			return BusinessError("Jumlah item manual tidak valid")
		}
	}
	if !isInt(in.Discount) || in.Discount < 0 {
		return BusinessError("Diskon tidak valid")
	}
	if !isInt(in.PointsRedeemed) || in.PointsRedeemed < 0 {
		return BusinessError("Poin tidak valid")
	}
	switch in.PaymentMethod {
	case "CASH", "QRIS", "CARD", "TRANSFER":
	default:
		return BusinessError(`Invalid option: expected one of "CASH"|"QRIS"|"CARD"|"TRANSFER"`) // pesan zod, sama dengan Next
	}
	if in.Paid == nil || !isInt(*in.Paid) || *in.Paid < 0 {
		return BusinessError("Jumlah bayar tidak valid")
	}
	for _, v := range []*string{in.RxNumber, in.RxDoctor, in.RxPatient} {
		if utf8.RuneCountInString(trimPtr(v)) > 80 {
			return BusinessError("Data resep maksimal 80 karakter per isian")
		}
	}
	if !isInt(in.DeliveryFee) || in.DeliveryFee < 0 || in.DeliveryFee > maxDeliveryFee {
		return BusinessError("Ongkir tidak valid")
	}
	d := in.delivery()
	if err := d.clean(); err != nil {
		return err
	}
	if in.Credit && (in.CustomerID == nil || strings.TrimSpace(*in.CustomerID) == "") {
		return BusinessError("Jual tempo wajib memilih pelanggan")
	}
	if utf8.RuneCountInString(trimPtr(in.VehiclePlate)) > 15 || utf8.RuneCountInString(trimPtr(in.ServiceWorker)) > 80 {
		return BusinessError("Isian kendaraan atau mekanik terlalu panjang")
	}
	if utf8.RuneCountInString(trimPtr(in.PaymentBank)) > 40 {
		return BusinessError("Nama bank maksimal 40 karakter")
	}
	if utf8.RuneCountInString(trimPtr(in.PaymentRef)) > 40 {
		return BusinessError("Referensi pembayaran maksimal 40 karakter")
	}
	if in.QueueTicketID != nil {
		if n := utf8.RuneCountInString(trimPtr(in.QueueTicketID)); n < 1 || n > 60 {
			return BusinessError("Tiket antrean tidak valid")
		}
	}
	if in.DineOption != nil && *in.DineOption != "DINE_IN" && *in.DineOption != "TAKE_AWAY" {
		return BusinessError("Pilihan makan di sini/bawa pulang tidak valid")
	}
	if v := trimPtr(in.OrderSource); v != "" && !contains(OrderSources, v) {
		return BusinessError("Asal pesanan tidak dikenal")
	}
	if utf8.RuneCountInString(trimPtr(in.TableNo)) > 20 || utf8.RuneCountInString(trimPtr(in.OrderName)) > 60 {
		return BusinessError("Nomor meja maksimal 20 karakter dan nama pemesan maksimal 60 karakter")
	}
	if utf8.RuneCountInString(trimPtr(in.Note)) > 200 {
		return BusinessError("Catatan maksimal 200 karakter")
	}
	if v := trimPtr(in.ReadyAt); v != "" {
		if _, err := time.ParseInLocation(readyAtLayout, v, WIB); err != nil {
			return BusinessError("Waktu selesai tidak valid")
		}
	}
	if v := trimPtr(in.OrderStatus); v != "" && !contains(OrderStatuses, v) {
		return BusinessError("Status pesanan tidak dikenal")
	}
	if in.ClientRef != nil {
		r := strings.TrimSpace(*in.ClientRef)
		if n := utf8.RuneCountInString(r); n < 1 || n > 100 || !clientRefRe.MatchString(r) {
			return BusinessError("Idempotency-Key hanya boleh huruf, angka, titik, titik dua, garis bawah, dan strip")
		}
		in.ClientRef = &r
	}
	if in.Offline != nil {
		if _, err := time.Parse(time.RFC3339Nano, in.Offline.CreatedAt); err != nil {
			return BusinessError("Waktu transaksi offline tidak valid")
		}
		if !isInt(in.Offline.Total) || in.Offline.Total < 0 {
			return BusinessError("Total transaksi offline tidak valid")
		}
		if in.Offline.LocalNumber != nil && utf8.RuneCountInString(strings.TrimSpace(*in.Offline.LocalNumber)) > 40 {
			return BusinessError("Nomor nota HP terlalu panjang")
		}
	}
	return nil
}

type ChosenOption struct {
	GroupID string `json:"groupId"`
	Group   string `json:"group"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Price   int64  `json:"price"`
}

// ResolveOptions: periksa pilihan satu baris keranjang. strict=false (offline) menerima pilihan nonaktif
// dan tidak memeriksa jumlah minimal/maksimal karena transaksinya sudah terjadi.
func ResolveOptions(productName string, groups []OptionGroup, chosenIDs []string, strict bool) ([]ChosenOption, error) {
	unique := map[string]bool{}
	for _, id := range chosenIDs {
		unique[id] = true
	}
	chosen := []ChosenOption{}
	found := map[string]bool{}
	for _, g := range groups {
		var picked, usable []OptionItem
		for _, i := range g.Items {
			if unique[i.ID] {
				picked = append(picked, i)
				found[i.ID] = true
				if !strict || i.Active {
					usable = append(usable, i)
				}
			}
		}
		if strict && g.Active {
			if len(usable) != len(picked) {
				return nil, BusinessError("Pilihan untuk " + productName + " sudah tidak tersedia. Muat ulang halaman kasir.")
			}
			if len(usable) < g.MinSelect {
				return nil, BusinessError("Pilih " + g.Name + " untuk " + productName)
			}
			if len(usable) > g.MaxSelect {
				return nil, BusinessError(g.Name + " untuk " + productName + " maksimal " + itoa(g.MaxSelect) + " pilihan")
			}
		}
		for _, i := range usable {
			chosen = append(chosen, ChosenOption{g.ID, g.Name, i.ID, i.Name, i.Price})
		}
	}
	if strict && len(found) != len(unique) {
		return nil, BusinessError("Pilihan untuk " + productName + " tidak dikenal. Muat ulang halaman kasir.")
	}
	return chosen, nil
}

func OptionsText(chosen []ChosenOption) *string {
	if len(chosen) == 0 {
		return nil
	}
	names := make([]string, len(chosen))
	for i, c := range chosen {
		names[i] = c.Name
	}
	s := strings.Join(names, ", ")
	return &s
}

type saleProduct struct {
	ID, Name, ProductType string
	ParentID              *string
	Price, Cost           int64
	MemberPrice           int64
	WholesalePrice        int64
	Stock, MinStock       float64
	Unit                  string
	DecimalStock, Active  bool
	HasVariants           bool
}

type saleLine struct {
	productID string
	unitID    string
	unit      ProductUnit
	price     int64
	qty       float64
	options   []string
	product   *saleProduct
	chosen    []ChosenOption
	extra     int64
	promoID   string
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// Checkout: catat penjualan (padanan checkoutAs). deviceSince = waktu login aplikasi pengirim (offline).
func (s *Store) Checkout(actor *CurrentUser, in CheckoutInput, deviceSince *time.Time) (*CheckoutResult, error) {
	if !Can(actor.Role, PermPosUse) {
		return nil, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	if err := ValidateCheckout(&in); err != nil {
		return nil, err
	}
	if len(in.Items) == 0 && len(in.CustomItems) == 0 {
		return nil, BusinessError("Keranjang masih kosong")
	}
	if in.PaymentMethod == "CARD" && in.PaymentRef != nil && longDigits.MatchString(strings.NewReplacer(" ", "", "\t", "", "-", "").Replace(*in.PaymentRef)) {
		return nil, BusinessError("Jangan masukkan nomor kartu lengkap. Cukup 4 digit terakhir atau kode approval.")
	}
	// Bank/mesin EDC (kartu, transfer) dan dompet yang dipakai pembeli (QRIS) hanya catatan untuk mencocokkan mutasi,
	// jadi boleh kosong. Nomor referensi hanya untuk kartu dan transfer.
	usesPaymentRef := in.PaymentMethod == "CARD" || in.PaymentMethod == "TRANSFER"
	usesPaymentBank := usesPaymentRef || in.PaymentMethod == "QRIS"

	now := Now()
	saleAt := now
	offline := in.Offline != nil
	if offline {
		t, _ := time.Parse(time.RFC3339Nano, in.Offline.CreatedAt)
		if t.After(now.Add(offlineClockSkew)) {
			return nil, BusinessError("Waktu transaksi offline lebih maju dari jam server. Periksa tanggal dan jam di HP kasir.")
		}
		if t.Before(now.Add(-OfflineMaxAgeDays * day)) {
			return nil, BusinessError("Transaksi offline lebih dari " + itoa(OfflineMaxAgeDays) + " hari tidak bisa dikirim. Hubungi admin toko.")
		}
		saleAt = time.Unix(t.Unix(), 0) // disimpan per detik
	}
	beforeDevice := offline && deviceSince != nil && saleAt.Before(deviceSince.Add(-offlineClockSkew))
	planAt := saleAt
	if beforeDevice {
		planAt = now
	}
	plan := s.EntitlementForTenant(actor.TenantID, planAt)

	// Baris dengan produk dan pilihan yang sama digabung; stok dihitung per produk.
	var lines []*saleLine
	lineByKey := map[string]*saleLine{}
	qtyByID := map[string]float64{}
	var productOrder []string
	for _, it := range in.Items {
		set := map[string]bool{}
		opts := []string{}
		for _, o := range it.Options {
			if o != "" && !set[o] {
				set[o] = true
				opts = append(opts, o)
			}
		}
		sort.Strings(opts)
		key := JSONStringify([]any{it.ProductID, it.UnitID, opts, it.PromoID})
		if l, ok := lineByKey[key]; ok {
			l.qty += it.Qty
		} else {
			l := &saleLine{productID: it.ProductID, unitID: it.UnitID, qty: it.Qty, options: opts, promoID: it.PromoID}
			lineByKey[key] = l
			lines = append(lines, l)
		}
		if _, ok := qtyByID[it.ProductID]; !ok {
			productOrder = append(productOrder, it.ProductID)
		}
		qtyByID[it.ProductID] += it.Qty
	}

	res := &CheckoutResult{}
	var lowStock []LowStockItem
	err := s.txT(actor.TenantID, func(tx *sql.Tx) error {
		lowStock = nil // fungsi bisa diulang (lihat Store.tx)
		if in.ClientRef != nil {
			var id, cashier, number string
			var total int64
			err := tx.QueryRow(`SELECT id, cashier_id, number, total FROM sales WHERE tenant_id = ? AND client_ref = ?`, actor.TenantID, *in.ClientRef).
				Scan(&id, &cashier, &number, &total)
			if err == nil {
				if cashier != actor.ID {
					return BusinessError("Idempotency-Key ini sudah dipakai untuk transaksi lain.")
				}
				res.SaleID, res.Number, res.Total, res.Replayed = id, number, total, true
				if tk, err := ScanTicket(tx.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE sale_id = ?`, id)); err == nil {
					res.Queue = &QueueRef{TicketLabel(tk.Prefix, tk.Number), tk.PublicToken, tk.EtaMinutes}
				}
				return nil
			} else if err != sql.ErrNoRows {
				return err
			}
		}
		if plan.MaxSalesPerDay >= 0 {
			start := StartOfWibDay(DayKey(saleAt))
			var count int
			if err := tx.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id = ? AND created_at >= ? AND created_at < ?`,
				actor.TenantID, start.Unix(), start.Add(day).Unix()).Scan(&count); err != nil {
				return err
			}
			factor := 1
			if offline {
				factor = offlineDailyFactor
			}
			if count >= plan.MaxSalesPerDay*factor {
				return BusinessError("Paket " + plan.Name + " maksimal " + itoa(plan.MaxSalesPerDay) + " transaksi per hari. Naikkan paket di menu Langganan untuk tanpa batas.")
			}
		}
		products := map[string]*saleProduct{}
		if len(qtyByID) > 0 {
			args := []any{actor.TenantID}
			for _, id := range productOrder {
				args = append(args, id)
			}
			rows, err := tx.Query(`SELECT id, name, product_type, parent_id, price, cost, member_price, wholesale_price, stock, min_stock, unit, decimal_stock, active, has_variants
				FROM products WHERE tenant_id = ? AND id IN (`+placeholders(len(productOrder))+`)`, args...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var p saleProduct
				if err := rows.Scan(&p.ID, &p.Name, &p.ProductType, &p.ParentID, &p.Price, &p.Cost, &p.MemberPrice, &p.WholesalePrice,
					&p.Stock, &p.MinStock, &p.Unit, &p.DecimalStock, &p.Active, &p.HasVariants); err != nil {
					rows.Close()
					return err
				}
				products[p.ID] = &p
			}
			rows.Close()
		}
		if len(products) != len(qtyByID) {
			return BusinessError("Ada produk yang tidak ditemukan")
		}
		for _, id := range productOrder {
			if p := products[id]; p.HasVariants {
				return BusinessError("Pilih varian " + p.Name + " dulu")
			}
		}
		// Varian ikut nonaktif bila induknya dinonaktifkan.
		if !offline {
			var parents []any
			seen := map[string]bool{}
			for _, id := range productOrder {
				if p := products[id]; p.ParentID != nil && !seen[*p.ParentID] {
					seen[*p.ParentID] = true
					parents = append(parents, *p.ParentID)
				}
			}
			if len(parents) > 0 {
				var name string
				err := tx.QueryRow(`SELECT name FROM products WHERE tenant_id = ? AND active = 0 AND id IN (`+placeholders(len(parents))+`) LIMIT 1`,
					append([]any{actor.TenantID}, parents...)...).Scan(&name)
				if err == nil {
					return BusinessError(name + " sudah tidak aktif")
				}
			}
		}
		ownerOf := func(p *saleProduct) string {
			if p.ParentID != nil {
				return *p.ParentID
			}
			return p.ID
		}
		groupIDs := map[string][]string{}
		if plan.FOptions {
			var owners []string
			seen := map[string]bool{}
			for _, id := range productOrder {
				if o := ownerOf(products[id]); !seen[o] {
					seen[o] = true
					owners = append(owners, o)
				}
			}
			var err error
			if groupIDs, err = ProductGroupIDs(tx, actor.TenantID, owners); err != nil {
				return err
			}
		}
		needsOptions := plan.FOptions && len(groupIDs) > 0
		for _, l := range lines {
			if len(l.options) > 0 {
				needsOptions = needsOptions || plan.FOptions
			}
		}
		var allGroups []OptionGroup
		if needsOptions {
			var err error
			if allGroups, err = ListOptionGroups(tx, actor.TenantID); err != nil {
				return err
			}
		}
		clear(qtyByID)
		var unitAt *time.Time
		if offline {
			unitAt = &saleAt
		}
		for _, l := range lines {
			p := products[l.productID]
			l.unit.Factor = 1
			if l.unitID != "" {
				if p.ProductType != "PRODUCT" || !isInt(l.qty) {
					return BusinessError("Jumlah satuan tambahan harus bulat dan hanya berlaku untuk barang")
				}
				u, err := findProductUnit(tx, actor.TenantID, p.ID, l.unitID, unitAt)
				if err != nil {
					return err
				}
				l.unit = u
				if l.qty*float64(u.Factor) > MaxUnitStock {
					return BusinessError("Jumlah barang dalam satuan dasar maksimal 1.000.000")
				}
			}
			qtyByID[p.ID] += l.qty * float64(l.unit.Factor)
			var groups []OptionGroup
			for _, gid := range groupIDs[ownerOf(p)] {
				for _, g := range allGroups {
					if g.ID == gid && (offline || g.Active) {
						groups = append(groups, g)
					}
				}
			}
			opts := l.options
			if !plan.FOptions {
				opts = nil
			}
			chosen, err := ResolveOptions(p.Name, groups, opts, !offline)
			if err != nil {
				return err
			}
			l.product, l.chosen = p, chosen
			for _, c := range chosen {
				l.extra += c.Price
			}
		}

		var customer struct {
			ID, Name, Type string
			Phone          *string
			Points         int64
		}
		hasCustomer := false
		customerType := "GENERAL"
		if in.CustomerID != nil && *in.CustomerID != "" {
			err := tx.QueryRow(`SELECT id, name, phone, customer_type, points FROM customers WHERE id = ? AND tenant_id = ?`, *in.CustomerID, actor.TenantID).
				Scan(&customer.ID, &customer.Name, &customer.Phone, &customer.Type, &customer.Points)
			if err == sql.ErrNoRows {
				return BusinessError("Pelanggan tidak ditemukan")
			}
			if err != nil {
				return err
			}
			hasCustomer = true
			if plan.FPriceTiers {
				customerType = customer.Type
			}
		}
		priceOf := func(l *saleLine) int64 {
			p, u := l.product, l.unit
			if l.unitID != "" {
				switch customerType {
				case "WHOLESALE":
					return u.effectiveWholesale
				case "MEMBER":
					return u.effectiveMember
				default:
					return u.effectivePrice
				}
			}
			switch {
			case customerType == "WHOLESALE" && p.WholesalePrice > 0:
				return p.WholesalePrice
			case customerType == "MEMBER" && p.MemberPrice > 0:
				return p.MemberPrice
			default:
				return p.Price
			}
		}

		pos := ParsePosSettings(nil)
		var posRaw sql.NullString
		if tx.QueryRow(`SELECT pos_settings FROM tenants WHERE id = ?`, actor.TenantID).Scan(&posRaw) == nil && posRaw.Valid {
			pos = ParsePosSettings(&posRaw.String)
		}
		// Stok boleh minus (pengaturan toko), kecuali barang yang punya batch kedaluwarsa (apotek).
		hasBatch := map[string]bool{}
		if pos.AllowNegativeStock && len(productOrder) > 0 {
			args := []any{actor.TenantID}
			for _, id := range productOrder {
				args = append(args, id)
			}
			rows, err := tx.Query(`SELECT DISTINCT product_id FROM product_batches WHERE tenant_id = ? AND product_id IN (`+placeholders(len(productOrder))+`)`, args...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id string
				if rows.Scan(&id) == nil {
					hasBatch[id] = true
				}
			}
			rows.Close()
		}
		mayGoNegative := func(p *saleProduct) bool { return offline || (pos.AllowNegativeStock && !hasBatch[p.ID]) }

		var subtotal float64
		var cogs float64
		for _, id := range productOrder {
			p, qty := products[id], qtyByID[id]
			if !p.Active && !offline {
				return BusinessError(p.Name + " sudah tidak aktif")
			}
			if p.ProductType != "SERVICE" && !p.DecimalStock && !isInt(qty) {
				return BusinessError(p.Name + " hanya bisa dijual dalam satuan utuh")
			}
			if !mayGoNegative(p) && p.ProductType != "SERVICE" && p.Stock < qty {
				return BusinessError("Stok " + p.Name + " tidak cukup (sisa " + JSNum(p.Stock) + ")")
			}
			if p.ProductType != "SERVICE" {
				cogs += float64(p.Cost) * qty
			}
		}
		var customTotal float64
		for _, c := range in.CustomItems {
			customTotal += c.Price * c.Qty
		}
		// Promo otomatis (harga promo, beli X gratis Y, tebus murah, minimal belanja) menurut waktu transaksi.
		promos, err := PromosOf(tx, actor.TenantID)
		if err != nil {
			return err
		}
		plines := make([]PromoLine, len(lines))
		for i, l := range lines {
			l.price = max(0, priceOf(l)+l.extra)
			pl := PromoLine{ProductID: l.product.ID, Qty: l.qty, Price: l.price, Extra: l.extra, BaseUnit: l.unitID == "", PromoID: l.promoID}
			if l.product.ParentID != nil {
				pl.ParentID = *l.product.ParentID
			}
			plines[i] = pl
		}
		promo := ApplyPromos(promos, plines, customTotal, saleAt)
		var promoNotes []string
		if len(promo.Errors) > 0 {
			if !offline {
				return BusinessError(promo.Errors[0])
			}
			promoNotes = promo.Errors // offline: baris tebus yang tidak sah memakai harga biasa
		}
		for i, l := range lines {
			l.price = promo.Prices[i]
			subtotal += float64(l.price) * l.qty
		}
		subtotal += customTotal
		promoDiscount := math.Min(float64(promo.PromoDiscount), subtotal)
		afterPromo := subtotal - promoDiscount
		var approvedBy any
		var offlineApprover string // PIN hanya diperiksa di HP: server tidak bisa memastikan, jadi ditandai untuk ditinjau
		maxDisc := pos.CashierMax()
		if actor.Role == "CASHIER" && in.Discount*100 > afterPromo*float64(maxDisc) {
			if !pos.PinDiscount {
				return BusinessError("Diskon kasir maksimal " + itoa(maxDisc) + "% dari subtotal. Minta Manager untuk diskon lebih besar.")
			}
			if in.Approval == nil {
				return BusinessError("Diskon kasir maksimal " + itoa(maxDisc) + "% dari subtotal. Minta PIN supervisor untuk diskon lebih besar.")
			}
			name, err := s.CheckApproval(actor.TenantID, in.Approval, offline)
			if err != nil {
				return err
			}
			approvedBy = in.Approval.By
			if in.Approval.Offline {
				offlineApprover = name
			}
			promoNotes = append(promoNotes, "diskon di atas batas kasir disetujui "+name)
		}
		discount := math.Min(in.Discount, afterPromo)
		afterDiscount := afterPromo - discount
		// Poin pelanggan memakai pengaturan toko (Pengaturan › Aturan kasir).
		pointValue := float64(pos.PointValue)
		var pointsUsed float64
		if hasCustomer && in.PointsRedeemed > 0 {
			switch {
			case pos.PointsOff && !offline:
				return BusinessError("Poin pelanggan tidak aktif di toko ini")
			case !offline && pos.PointMinRedeem > 0 && in.PointsRedeemed < float64(pos.PointMinRedeem):
				return BusinessError("Minimal tukar " + thousands(int64(pos.PointMinRedeem)) + " poin")
			}
			if !pos.PointsOff {
				pointsUsed = math.Max(0, math.Min(math.Min(in.PointsRedeemed, float64(customer.Points)), math.Floor(afterDiscount/pointValue)))
			}
		}
		pointDiscount := pointsUsed * pointValue
		taxable := afterDiscount - pointDiscount

		t, err := s.tenantTx(tx, actor.TenantID)
		if err != nil {
			return err
		}
		if t == nil {
			return BusinessError("Toko tidak ditemukan")
		}
		if b := s.BranchStatusOf(t.ID, now); !b.Allowed {
			if b.Reason == "" {
				b.Reason = "Cabang ini belum aktif."
			}
			return BusinessError(b.Reason)
		}
		service, tax := ServiceAndTax(taxable, t.ServiceRate, t.TaxRate)
		total := taxable + service + tax + in.DeliveryFee
		// Pembulatan tunai ke bawah (pengaturan toko); hanya tunai lunas.
		var rounding float64
		if in.PaymentMethod == "CASH" && !in.Credit {
			rounding = CashRoundingOf(total, pos.CashRounding)
			total -= rounding
		}
		paidIn := *in.Paid
		var dueAmount float64
		var dueAt, deliveryAddr any
		if v := trimPtr(in.DeliveryAddress); v != "" {
			deliveryAddr = v
		}
		if in.Credit {
			if !hasCustomer {
				return BusinessError("Jual tempo wajib memilih pelanggan")
			}
			if paidIn >= total {
				return BusinessError("Uang muka harus kurang dari total. Untuk bayar lunas, matikan pilihan tempo.")
			}
			due, err := creditDueAt(in.DueDate, saleAt)
			if err != nil {
				return err
			}
			dueAmount, dueAt = total-paidIn, due
		} else if in.PaymentMethod == "CASH" && paidIn < total {
			return BusinessError("Uang yang dibayar kurang dari total")
		}
		paid := total
		if in.PaymentMethod == "CASH" || in.Credit {
			paid = paidIn
		}
		change := paid - total
		if in.Credit {
			change = 0
		}
		var earned float64
		if hasCustomer && !pos.PointsOff {
			earned = math.Floor(max(0, total-in.DeliveryFee) / float64(pos.PointEarnEvery))
		}
		prefix := "INV-" + strings.ReplaceAll(DayKey(saleAt), "-", "") + "-"
		var count int
		if err := tx.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id = ? AND number LIKE ?`, actor.TenantID, prefix+"%").Scan(&count); err != nil {
			return err
		}
		number := prefix + pad4(count+1)

		var orderStatus, plate, worker, dine, bank, ref, custID any
		if contains(OrderStatusTypes, t.BusinessType) {
			orderStatus = "DITERIMA"
			if v := trimPtr(in.OrderStatus); v != "" {
				orderStatus = v
			}
		}
		if v := strings.ToUpper(trimPtr(in.VehiclePlate)); t.BusinessType == "BENGKEL" && v != "" {
			plate = v
		}
		// Mekanik (bengkel) atau kapster (salon).
		if v := trimPtr(in.ServiceWorker); v != "" && (t.BusinessType == "BENGKEL" || t.BusinessType == "SALON") {
			worker = v
		}
		if t.BusinessType == "CAFE" && in.DineOption != nil {
			dine = *in.DineOption
		}
		if v := trimPtr(in.PaymentBank); usesPaymentBank && v != "" {
			bank = v
		}
		if v := trimPtr(in.PaymentRef); usesPaymentRef && v != "" {
			ref = v
		}
		// Uang muka 0 pada jual tempo: belum ada pembayaran, jadi tidak ada bank yang dicatat.
		if in.Credit && paidIn <= 0 {
			bank, ref = nil, nil
		}
		var readyAt any
		if v := trimPtr(in.ReadyAt); v != "" {
			at, _ := time.ParseInLocation(readyAtLayout, v, WIB)
			readyAt = at.Unix()
		}
		if hasCustomer {
			custID = customer.ID
		}
		var clientRef any
		if in.ClientRef != nil {
			clientRef = *in.ClientRef
		}
		saleID := NewUUID()
		_, err = tx.Exec(`INSERT INTO sales (id, tenant_id, number, cashier_id, customer_id, subtotal, discount, tax, service_charge, total, paid, change,
			points_earned, points_redeemed, customer_type, cogs, gross_profit, payment_method, payment_bank, payment_ref, status, order_status,
			dine_option, client_ref, vehicle_plate, service_worker, created_at, credit_amount, due_amount, due_at, delivery_address, promo_discount, rounding, approved_by,
			order_source, table_no, order_name, note, ready_at, delivery_fee)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'PAID', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			saleID, actor.TenantID, number, actor.ID, custID, int64(subtotal), int64(discount+pointDiscount+promoDiscount), int64(tax), int64(service), int64(total),
			int64(paid), int64(change), int64(earned), int64(pointsUsed), customerType, int64(JSRound(cogs)), int64(JSRound(total-cogs)),
			in.PaymentMethod, bank, ref, orderStatus, dine, clientRef, plate, worker, saleAt.Unix(), int64(dueAmount), int64(dueAmount), dueAt, deliveryAddr,
			int64(promoDiscount), int64(rounding), approvedBy,
			nilIfEmpty(trimPtr(in.OrderSource)), nilIfEmpty(trimPtr(in.TableNo)), nilIfEmpty(trimPtr(in.OrderName)), nilIfEmpty(trimPtr(in.Note)), readyAt, int64(in.DeliveryFee))
		if err != nil {
			return err
		}
		if rxN, rxD, rxP := trimPtr(in.RxNumber), trimPtr(in.RxDoctor), trimPtr(in.RxPatient); rxN != "" || rxD != "" || rxP != "" {
			if _, err := tx.Exec(`UPDATE sales SET rx_number = ?, rx_doctor = ?, rx_patient = ? WHERE id = ?`, nilIfEmpty(rxN), nilIfEmpty(rxD), nilIfEmpty(rxP), saleID); err != nil {
				return err
			}
		}
		res.SaleID, res.Number, res.Total = saleID, number, int64(total)

		for _, l := range lines {
			p := l.product
			price := float64(l.price)
			unitCost := p.Cost * l.unit.Factor
			lineCogs := 0.0
			if p.ProductType != "SERVICE" {
				lineCogs = JSRound(float64(unitCost) * l.qty)
			}
			var optData any
			if len(l.chosen) > 0 {
				b, _ := json.Marshal(l.chosen)
				optData = string(b)
			}
			var promoID any
			if l.promoID != "" && l.price != max(0, priceOf(l)+l.extra) {
				promoID = l.promoID
			}
			if _, err := tx.Exec(`INSERT INTO sale_items (id, sale_id, product_id, name, price, cost, cogs, qty, subtotal, options, option_data, is_custom, unit_name, unit_factor, promo_id)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`, NewUUID(), saleID, p.ID, p.Name, l.price, unitCost, int64(lineCogs), l.qty,
				int64(JSRound(price*l.qty)), OptionsText(l.chosen), optData, nilIfEmpty(l.unit.Name), l.unit.Factor, promoID); err != nil {
				return err
			}
		}
		for _, a := range promo.Applied {
			if a.Amount <= 0 && a.Qty <= 0 {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO sale_promos (id, tenant_id, sale_id, promo_id, name, kind, amount, qty, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				NewUUID(), actor.TenantID, saleID, a.PromoID, a.Name, a.Kind, a.Amount, a.Qty, saleAt.Unix()); err != nil {
				return err
			}
		}
		if approvedBy != nil {
			action, detail := "SUPERVISOR_APPROVAL", number+": diskon di atas batas kasir disetujui supervisor"
			if offlineApprover != "" {
				action = AuditOfflineApproval
				detail = number + ": diskon " + FormatRupiah(discount) + " di atas batas kasir. Menurut HP kasir disetujui " + offlineApprover +
					", tapi PIN-nya tidak diperiksa server. Pastikan ke " + offlineApprover + "."
			}
			if err := s.audit(tx, actor.TenantID, &actor.ID, action, &saleID, detail, now); err != nil {
				return err
			}
		}
		var negative, minus []string
		for _, id := range productOrder {
			p, qty := products[id], qtyByID[id]
			if p.ProductType == "SERVICE" {
				continue
			}
			// Pengurangan bersyarat: gagal bila stok sudah habis oleh transaksi lain. Offline tetap dikurangi walau minus.
			q := `UPDATE products SET stock = stock - ? WHERE id = ? AND tenant_id = ?`
			args := []any{qty, p.ID, actor.TenantID}
			if !mayGoNegative(p) {
				q += ` AND stock >= ?`
				args = append(args, qty)
			}
			r, err := tx.Exec(q, args...)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n != 1 {
				return BusinessError("Stok " + p.Name + " tidak cukup")
			}
			// Batch & kedaluwarsa (FEFO). Transaksi offline tidak pernah ditolak: penjualannya sudah terjadi.
			if err := allocateBatches(tx, actor.TenantID, saleID, p.ID, p.Name, qty, saleAt, !offline); err != nil {
				return err
			}
			if crossedMin(p.Stock, p.Stock-qty, p.MinStock) {
				lowStock = append(lowStock, LowStockItem{Name: p.Name, Stock: p.Stock - qty, MinStock: p.MinStock, Unit: p.Unit})
			}
			if offline && p.Stock-qty < 0 {
				negative = append(negative, p.Name+" ("+JSNum(p.Stock)+" → "+JSNum(p.Stock-qty)+")")
			}
			if !offline && p.Stock-qty < 0 && p.Stock >= 0 {
				minus = append(minus, p.Name)
			}
			movedAt := now.Unix()
			if offline {
				movedAt = saleAt.Unix()
			}
			if _, err := tx.Exec(`INSERT INTO stock_movements (id, tenant_id, product_id, user_id, type, qty, note, created_at) VALUES (?, ?, ?, ?, 'SALE', ?, ?, ?)`,
				NewUUID(), actor.TenantID, p.ID, actor.ID, -qty, number, movedAt); err != nil {
				return err
			}
		}
		for _, c := range in.CustomItems {
			var desc any
			if c.Description != nil && *c.Description != "" {
				desc = *c.Description
			}
			if _, err := tx.Exec(`INSERT INTO sale_items (id, sale_id, product_id, name, price, cost, cogs, qty, subtotal, custom_description, is_custom)
				VALUES (?, ?, NULL, ?, ?, 0, 0, ?, ?, ?, 1)`, NewUUID(), saleID, c.Name, int64(c.Price), c.Qty, int64(JSRound(c.Price*c.Qty)), desc); err != nil {
				return err
			}
		}
		if d := in.delivery(); d.Address != "" || d.Date != "" || d.Driver != "" {
			if d.Phone == "" && hasCustomer {
				d.Phone = deref(customer.Phone)
			}
			if err := createDelivery(tx, actor.TenantID, saleID, d, now); err != nil {
				return err
			}
		}
		if len(minus) > 0 {
			if err := s.audit(tx, actor.TenantID, &actor.ID, "STOCK_NEGATIVE", &saleID, number+": stok menjadi minus: "+strings.Join(minus, ", "), now); err != nil {
				return err
			}
		}
		if offline {
			notes := promoNotes
			if int64(in.Offline.Total) != int64(total) {
				notes = append(notes, "total di HP "+JSNum(in.Offline.Total)+", total server "+JSNum(total)+" (harga atau pajak berubah saat offline)")
			}
			if len(negative) > 0 {
				notes = append(notes, "stok menjadi minus: "+strings.Join(negative, ", "))
			}
			if late := int(math.Floor(now.Sub(saleAt).Hours())); late >= 24 {
				notes = append(notes, "dikirim "+itoa(late)+" jam setelah waktu transaksi")
			}
			if beforeDevice {
				notes = append(notes, "waktu transaksi lebih awal dari login aplikasi di HP ini (jam HP mungkin diubah)")
			}
			if in.PaymentMethod == "CASH" {
				var opened int64
				if tx.QueryRow(`SELECT opened_at FROM cashier_shifts WHERE tenant_id = ? AND user_id = ? AND closed_at IS NULL`, actor.TenantID, actor.ID).Scan(&opened) == nil &&
					saleAt.Unix() < opened {
					notes = append(notes, "tunai dengan waktu sebelum shift kasir dibuka (tidak masuk kas shift)")
				}
			}
			if len(notes) > 0 {
				local := ""
				if in.Offline.LocalNumber != nil && strings.TrimSpace(*in.Offline.LocalNumber) != "" {
					local = " (nota HP " + strings.TrimSpace(*in.Offline.LocalNumber) + ")"
				}
				if err := s.audit(tx, actor.TenantID, &actor.ID, "OFFLINE_SALE", &saleID, "Penjualan offline "+number+local+": "+strings.Join(notes, "; "), now); err != nil {
					return err
				}
			}
		}
		if len(in.CustomItems) > 0 && actor.Role == "CASHIER" {
			parts := make([]string, len(in.CustomItems))
			for i, c := range in.CustomItems {
				parts[i] = c.Name + " " + JSNum(c.Qty) + " × " + JSNum(c.Price)
			}
			detail := "Item manual di " + number + ": " + strings.Join(parts, "; ")
			if utf8.RuneCountInString(detail) > 1000 {
				detail = string([]rune(detail)[:1000])
			}
			if err := s.audit(tx, actor.TenantID, &actor.ID, "CUSTOM_ITEM", &saleID, detail, now); err != nil {
				return err
			}
		}
		st := SaleForTicket{ID: saleID, CreatedAt: saleAt, Notes: ticketNotes(&in)}
		if hasCustomer {
			st.CustomerID = &customer.ID
		}
		if v, ok := plate.(string); ok {
			st.VehiclePlate = &v
		}
		if v, ok := worker.(string); ok {
			st.ServiceWorker = &v
		}
		if v, ok := dine.(string); ok {
			st.DineOption = &v
		}
		opts := CheckoutTicketOpts{Offline: offline, ActorID: actor.ID, Now: now}
		if in.QueueTicketID != nil {
			opts.TicketID = strings.TrimSpace(*in.QueueTicketID)
		}
		if hasCustomer {
			opts.CustomerName, opts.CustomerPhone = &customer.Name, customer.Phone
		}
		if v := trimPtr(in.OrderName); v != "" {
			opts.CustomerName = &v
		}
		tk, err := s.TicketForCheckout(tx, t, st, opts)
		if err != nil {
			return err
		}
		// Status yang dipilih kasir mengalahkan status bawaan tiket.
		if v := trimPtr(in.OrderStatus); v != "" && tk != nil && orderStatus != nil {
			if _, err := tx.Exec(`UPDATE sales SET order_status = ? WHERE id = ?`, v, saleID); err != nil {
				return err
			}
			if to := fromOrder[v]; to != tk.Status {
				sets, args := stampsFor(to, now, tk)
				if _, err := tx.Exec(`UPDATE queue_tickets SET status = ?`+sets+` WHERE id = ?`, append(append([]any{to}, args...), tk.ID)...); err != nil {
					return err
				}
				tk.Status = to
			}
		}
		if tk != nil {
			res.Queue = &QueueRef{TicketLabel(tk.Prefix, tk.Number), tk.PublicToken, tk.EtaMinutes}
			if opts.TicketID == "" && tk.Status != "SELESAI" {
				res.CreatedTicketID = tk.ID
			}
		}
		if hasCustomer {
			if _, err := tx.Exec(`UPDATE customers SET points = ? WHERE id = ? AND tenant_id = ?`, customer.Points-int64(pointsUsed)+int64(earned), customer.ID, actor.TenantID); err != nil {
				return err
			}
			if pointsUsed > 0 {
				if _, err := tx.Exec(`INSERT INTO point_transactions (id, tenant_id, customer_id, sale_id, user_id, type, points, note, created_at) VALUES (?, ?, ?, ?, ?, 'REDEEM', ?, ?, ?)`,
					NewUUID(), actor.TenantID, customer.ID, saleID, actor.ID, -int64(pointsUsed), number, now.Unix()); err != nil {
					return err
				}
			}
			if earned > 0 {
				if _, err := tx.Exec(`INSERT INTO point_transactions (id, tenant_id, customer_id, sale_id, user_id, type, points, note, created_at) VALUES (?, ?, ?, ?, ?, 'EARN', ?, ?, ?)`,
					NewUUID(), actor.TenantID, customer.ID, saleID, actor.ID, int64(earned), number, now.Unix()); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		var be BusinessError
		if errors.As(err, &be) {
			return nil, be
		}
		slog.Error("checkout gagal", "err", err)
		return nil, BusinessError("Transaksi gagal disimpan. Coba lagi.")
	}
	s.PushLowStock(actor.TenantID, lowStock)
	return res, nil
}

// ticketNotes: meja, asal pesanan, dan catatan kasir untuk papan antrean.
func ticketNotes(in *CheckoutInput) []string {
	var out []string
	if v := trimPtr(in.TableNo); v != "" {
		out = append(out, "Meja "+v)
	}
	if l := OrderSourceLabel[trimPtr(in.OrderSource)]; l != "" {
		out = append(out, l)
	}
	if v := trimPtr(in.Note); v != "" {
		out = append(out, v)
	}
	return out
}

func pad4(n int) string {
	s := itoa(n)
	for len(s) < 4 {
		s = "0" + s
	}
	return s
}

// writeTurn: giliran transaksi tulis. SQLite hanya mengizinkan satu penulis sekaligus; antrean di sini (bukan di
// SQLite) membuat penulis lain menunggu tanpa memegang koneksi database. Tanpa ini, saat banyak kasir membayar
// bersamaan semua koneksi habis dipakai menunggu kunci tulis, sementara transaksi yang memegang kunci butuh koneksi
// lain untuk membaca (mis. status cabang) → semua saling menunggu sampai batas 10 detik dan transaksi gagal.
var writeTurn = make(chan struct{}, 1)

// WriteTurnWait: batas menunggu giliran tulis sebelum menyerah (pesan "coba lagi" ke pengguna).
const WriteTurnWait = 15 * time.Second

// tx: jalankan fungsi dalam satu transaksi tulis, bergiliran dengan semua transaksi tulis lain
// (SQLite: BEGIN IMMEDIATE lewat _txlock=immediate; PostgreSQL: kunci advisory global di driver).
func (s *Store) tx(fn func(*sql.Tx) error) error { return s.sqliteTx(fn) }

// txT: transaksi tulis yang hanya mengubah data satu usaha (bayar, retur, stok, antrean, shift).
// Di PostgreSQL toko yang berbeda berjalan bersamaan, sedangkan transaksi untuk toko yang sama tetap bergiliran,
// jadi hasilnya sama dengan SQLite (nomor nota, stok, poin tidak bisa balapan). Jarak ke Neon (±20 ms per perintah)
// tidak lagi membuat semua toko saling menunggu. Di SQLite sama dengan tx.
func (s *Store) txT(tenantID string, fn func(*sql.Tx) error) error {
	if !posdb.IsPostgres(s.DB) || tenantID == "" {
		return s.sqliteTx(fn)
	}
	ctx := posdb.WithTenantLock(context.Background(), tenantID)
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(20*attempt+mrand.IntN(30)) * time.Millisecond)
		}
		var tx *sql.Tx
		if tx, err = s.DB.BeginTx(ctx, nil); err != nil {
			return err
		}
		if err = fn(tx); err != nil {
			_ = tx.Rollback()
			if posdb.IsRetryable(err) { // deadlock baris dengan toko lain: diulang
				continue
			}
			return err
		}
		if err = tx.Commit(); err != nil && posdb.IsRetryable(err) {
			continue
		}
		return err
	}
	return err
}

func (s *Store) sqliteTx(fn func(*sql.Tx) error) error {
	timer := time.NewTimer(WriteTurnWait)
	select {
	case writeTurn <- struct{}{}:
		timer.Stop()
	case <-timer.C:
		return errors.New("antrean tulis database penuh (menunggu lebih dari 15 detik)")
	}
	defer func() { <-writeTurn }()
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Store) tenantTx(tx *sql.Tx, id string) (*Tenant, error) {
	t, err := scanTenant(tx.QueryRow(`SELECT `+tenantCols+` FROM tenants WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

func (s *Store) audit(tx *sql.Tx, tenantID string, userID *string, action string, entityID *string, detail string, now time.Time) error {
	_, err := tx.Exec(`INSERT INTO audit_logs (id, tenant_id, user_id, action, entity_id, detail, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		NewUUID(), tenantID, userID, action, entityID, detail, now.Unix())
	return err
}
