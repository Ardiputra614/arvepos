package core

import (
	"database/sql"
	"regexp"
	"strings"
	"time"
)

// Padanan lib/csv.ts dan isi app/api/export/[kind]. Teks berawalan =, +, -, @ diberi apostrof (CSV injection).

var csvFormula = regexp.MustCompile(`^[=+\-@\t\r]`)
var csvQuote = regexp.MustCompile(`[",\n\r]`)

type CSVNum float64

func FormatJakarta(t time.Time) string { return t.In(WIB).Format("2006-01-02 15:04:05") + "+07:00" }

func CSVCell(v any) string {
	var s string
	switch x := v.(type) {
	case nil:
		return ""
	case CSVNum:
		return JSNum(float64(x))
	case int:
		return itoa(x)
	case int64:
		return i64s(x)
	case float64:
		return JSNum(x)
	case time.Time:
		s = FormatJakarta(x)
	case string:
		s = x
	default:
		s = anyString(x)
	}
	if csvFormula.MatchString(s) {
		s = "'" + s
	}
	if csvQuote.MatchString(s) {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func ToCSV(head []string, rows [][]any) string {
	var b strings.Builder
	b.WriteString("\uFEFF")
	line := func(cells []any) {
		for i, c := range cells {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(CSVCell(c))
		}
		b.WriteString("\r\n")
	}
	h := make([]any, len(head))
	for i, x := range head {
		h[i] = x
	}
	line(h)
	for _, r := range rows {
		line(r)
	}
	return b.String()
}

var ExportPermission = map[string]string{"report": PermDashboardView, "sales": PermSalesView, "products": PermProductsView, "customers": PermCustomersManage, "queue": PermDashboardView}

// ExportCSV: nama file dan isi CSV untuk satu jenis ekspor. q = parameter query.
func (s *Store) ExportCSV(u *CurrentUser, kind string, q func(string) string, now time.Time) (string, string) {
	showCost, showProfit := Can(u.Role, PermProductsManage), Can(u.Role, PermDashboardView)
	stamp := now.UTC().Format("2006-01-02")
	str := func(p *string) any {
		if p == nil {
			return ""
		}
		return *p
	}
	switch kind {
	case "report":
		ent := s.EntitlementForTenant(u.TenantID, now)
		r := ResolveRange(q("preset"), q("from"), q("to"), ent.ReportDays, now)
		g := ResolveGroup(q("group"), &r)
		rep := s.SalesReport(u.TenantID, r, g, q("cashier"), q("method"))
		rows := [][]any{}
		for _, p := range rep.Periods {
			rows = append(rows, []any{p.Period, p.Count, p.Subtotal, p.Discount, p.Tax, p.Total, p.Returns, p.Cogs, p.GrossProfit})
		}
		sm := rep.Summary
		rows = append(rows, []any{"Total", sm.Count, sm.Subtotal, sm.Discount, sm.Tax, sm.Total, sm.Returns, sm.Cogs, sm.GrossProfit},
			[]any{"Omzet bersih", "", "", "", "", sm.NetRevenue, "", "", ""})
		// Uang masuk per cara bayar, dengan rincian dompet/bank dan asal pesanan bila dicatat.
		for _, m := range rep.ByMethod {
			label := methodLabel[m.Method]
			if label == "" {
				label = m.Method
			}
			rows = append(rows, []any{label, m.Count, "", "", "", m.Total, "", "", ""})
			for _, c := range m.Channels {
				name := c.Name
				if name == "" {
					name = "tidak dicatat"
				}
				rows = append(rows, []any{label + " - " + name, c.Count, "", "", "", c.Total, "", "", ""})
			}
		}
		for _, x := range rep.BySource {
			rows = append(rows, []any{"Pesanan " + x.Name, x.Count, "", "", "", x.Total, "", "", ""})
		}
		if rep.DeliveryFee > 0 {
			rows = append(rows, []any{"Ongkir (sudah termasuk omzet)", "", "", "", "", rep.DeliveryFee, "", "", ""})
		}
		return "laporan-" + r.From + "_" + r.To + ".csv", ToCSV([]string{"Periode", "Transaksi", "Subtotal", "Diskon", "Pajak", "Omzet", "Retur", "HPP bersih", "Laba kotor"}, rows)
	case "queue":
		r := QueueRangeOf(q("range"), q("from"), q("to"), now)
		hm := func(t *time.Time) any {
			if t == nil {
				return ""
			}
			return t.In(WIB).Format("15:04")
		}
		mins := func(m *float64) any {
			if !okMinutes(m) {
				return ""
			}
			return itoa(int(JSRound(*m)))
		}
		rows := [][]any{}
		for _, t := range s.QueueTicketsIn(u.TenantID, r) {
			ct := t.CreatedAt
			rows = append(rows, []any{t.Day, TicketLabel(t.Prefix, t.Number), str(t.Service), t.Status, t.Source, str(t.CustomerName), str(t.Counter), str(t.Staff),
				hm(&ct), hm(firstTime(t.CalledAt, t.StartedAt)), hm(firstTime(t.DoneAt, t.ReadyAt)), mins(WaitOf(t)), mins(ServiceTimeOf(t))})
		}
		return "antrean-" + r.From + "_" + r.To + ".csv", ToCSV([]string{"Tanggal", "Nomor", "Layanan", "Status", "Sumber", "Nama", "Loket", "Petugas", "Ambil", "Dipanggil", "Selesai", "Tunggu (mnt)", "Layanan (mnt)"}, rows)
	case "sales":
		where, args := `s.tenant_id = ?`, []any{u.TenantID}
		if u.Role == "CASHIER" {
			where += ` AND s.cashier_id = ?`
			args = append(args, u.ID)
		}
		if q("from") != "" && validYMD(q("from")) {
			where += ` AND s.created_at >= ?`
			args = append(args, wibStart(q("from")).Unix())
		}
		if q("to") != "" && validYMD(q("to")) {
			where += ` AND s.created_at < ?`
			args = append(args, wibStart(q("to")).Add(24*time.Hour).Unix())
		}
		rows := [][]any{}
		rs, err := s.DB.Query(`SELECT s.number, s.created_at, us.name, c.name, s.subtotal, s.discount, s.tax, s.total, s.payment_method, s.payment_bank, s.payment_ref,
			s.status, s.cogs, s.gross_profit, s.order_source, s.table_no, s.order_name, s.note, s.delivery_fee FROM sales s JOIN users us ON us.id = s.cashier_id LEFT JOIN customers c ON c.id = s.customer_id
			WHERE `+where+` ORDER BY s.created_at DESC`, args...)
		if err == nil {
			defer rs.Close()
			for rs.Next() {
				var num, cashier, method, status string
				var cust, bank, ref, source, table, orderName, note sql.NullString
				var created int64
				var sub, disc, tax, total, cogs, gp, fee float64
				if rs.Scan(&num, &created, &cashier, &cust, &sub, &disc, &tax, &total, &method, &bank, &ref, &status, &cogs, &gp, &source, &table, &orderName, &note, &fee) != nil {
					continue
				}
				var c1, c2 any = "", ""
				if showProfit {
					c1, c2 = CSVNum(cogs), CSVNum(gp)
				}
				rows = append(rows, []any{num, time.Unix(created, 0), cashier, cust.String, CSVNum(sub), CSVNum(disc), CSVNum(tax), CSVNum(total), method, bank.String, ref.String, status, c1, c2,
					OrderSourceLabel[source.String], table.String, orderName.String, note.String, CSVNum(fee)})
			}
		}
		return "penjualan-" + stamp + ".csv", ToCSV([]string{"Nomor", "Tanggal", "Kasir", "Pelanggan", "Subtotal", "Diskon", "Pajak", "Total", "Metode", "Bank", "Referensi", "Status", "HPP", "Laba kotor",
			"Pesanan dari", "Meja", "Atas nama", "Catatan", "Ongkir"}, rows)
	case "products":
		rows := [][]any{}
		rs, err := s.DB.Query(`SELECT p.sku, p.barcode, p.name, c.name, p.product_type, p.unit, p.price, p.member_price, p.wholesale_price, p.cost, p.stock, p.active
			FROM products p LEFT JOIN categories c ON c.id = p.category_id WHERE p.tenant_id = ? AND p.deleted_at IS NULL ORDER BY p.name ASC`, u.TenantID)
		if err == nil {
			defer rs.Close()
			for rs.Next() {
				var sku, name, ptype, unit string
				var barcode, cat sql.NullString
				var price, member, wholesale, cost, stock float64
				var active bool
				if rs.Scan(&sku, &barcode, &name, &cat, &ptype, &unit, &price, &member, &wholesale, &cost, &stock, &active) != nil {
					continue
				}
				jenis, aktif := "Barang", "Tidak"
				if ptype == "SERVICE" {
					jenis = "Layanan"
				}
				if active {
					aktif = "Ya"
				}
				var modal any = ""
				if showCost {
					modal = CSVNum(cost)
				}
				rows = append(rows, []any{sku, barcode.String, name, cat.String, jenis, unit, CSVNum(price), CSVNum(member), CSVNum(wholesale), modal, CSVNum(stock), aktif})
			}
		}
		return "produk-" + stamp + ".csv", ToCSV([]string{"SKU", "Barcode", "Nama", "Kategori", "Jenis", "Satuan", "Harga umum", "Harga member", "Harga grosir", "Modal", "Stok", "Aktif"}, rows)
	}
	rows := [][]any{}
	rs, err := s.DB.Query(`SELECT name, phone, email, customer_type, points FROM customers WHERE tenant_id = ? ORDER BY name ASC`, u.TenantID)
	if err == nil {
		defer rs.Close()
		for rs.Next() {
			var name, ctype string
			var phone, email sql.NullString
			var points float64
			if rs.Scan(&name, &phone, &email, &ctype, &points) == nil {
				rows = append(rows, []any{name, phone.String, email.String, ctype, CSVNum(points)})
			}
		}
	}
	return "pelanggan-" + stamp + ".csv", ToCSV([]string{"Nama", "Telepon", "Email", "Jenis", "Poin"}, rows)
}
