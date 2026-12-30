package core

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Padanan lib/reports.ts, lib/report-range.ts, lib/highlights.ts dan lib/queue-report.ts.
// Semua agregasi di database, tanggal memakai WIB (UTC+7).

const dayDur = 24 * time.Hour

// ---------- Rentang laporan ----------

var Presets = map[string]string{
	"today": "Hari ini", "yesterday": "Kemarin", "last7": "7 hari terakhir", "thisMonth": "Bulan ini",
	"lastMonth": "Bulan lalu", "thisYear": "Tahun ini", "lastYear": "Tahun lalu", "custom": "Pilih tanggal",
}

type Range struct {
	Preset      string
	From, To    string
	FromDate    time.Time
	ToExclusive time.Time
	Label       string
	Limited     bool
}

var ymdRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// validYMD: pola YYYY-MM-DD dengan bulan 1-12 dan tanggal 1-31 (tanggal lewat batas bulan digeser seperti Date di JS).
func validYMD(s string) bool {
	if !ymdRe.MatchString(s) {
		return false
	}
	m, _ := strconv.Atoi(s[5:7])
	d, _ := strconv.Atoi(s[8:10])
	return m >= 1 && m <= 12 && d >= 1 && d <= 31
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func ymdRaw(y, m, d int) string {
	ys := strconv.Itoa(y)
	for len(ys) < 4 {
		ys = "0" + ys
	}
	return ys + "-" + pad2(m) + "-" + pad2(d)
}

// wibStart: awal hari WIB dari "YYYY-MM-DD" (tanggal lewat batas digeser, seperti JS).
func wibStart(s string) time.Time {
	y, _ := strconv.Atoi(s[0:4])
	m, _ := strconv.Atoi(s[5:7])
	d, _ := strconv.Atoi(s[8:10])
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, WIB)
}

func ResolveRange(preset, from, to string, maxDays int, now time.Time) Range {
	if _, ok := Presets[preset]; !ok {
		preset = "thisMonth"
	}
	t := now.In(WIB)
	ty, tm, td := t.Year(), int(t.Month()), t.Day()
	lastDay := func(y, m int) int { return time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day() }
	var f, e string
	switch preset {
	case "today":
		f, e = ymdRaw(ty, tm, td), ymdRaw(ty, tm, td)
	case "yesterday":
		f = DayKey(now.Add(-dayDur))
		e = f
	case "last7":
		f, e = DayKey(now.Add(-6*dayDur)), ymdRaw(ty, tm, td)
	case "lastMonth":
		y, m := ty, tm-1
		if tm == 1 {
			y, m = ty-1, 12
		}
		f, e = ymdRaw(y, m, 1), ymdRaw(y, m, lastDay(y, m))
	case "thisYear":
		f, e = ymdRaw(ty, 1, 1), ymdRaw(ty, 12, 31)
	case "lastYear":
		f, e = ymdRaw(ty-1, 1, 1), ymdRaw(ty-1, 12, 31)
	case "custom":
		a, b := ymdRaw(ty, tm, 1), ymdRaw(ty, tm, td)
		if validYMD(from) {
			a = from
		}
		if validYMD(to) {
			b = to
		}
		if a <= b {
			f, e = a, b
		} else {
			f, e = b, a
		}
	default:
		f, e = ymdRaw(ty, tm, 1), ymdRaw(ty, tm, lastDay(ty, tm))
	}
	fromDate := wibStart(f)
	toExclusive := wibStart(e).Add(dayDur)
	if toExclusive.Sub(fromDate) > 5*366*dayDur {
		fromDate = toExclusive.Add(-5 * 366 * dayDur)
		f = DayKey(fromDate)
	}
	limited := false
	if maxDays > 0 {
		min := DayKey(now.Add(-time.Duration(maxDays-1) * dayDur))
		if f < min {
			f = min
			fromDate = wibStart(min)
			limited = true
			if e < min {
				e = min
			}
		}
	}
	label := f
	if f != e {
		label = f + " s/d " + e
	}
	if limited && toExclusive.Before(fromDate) {
		toExclusive = fromDate.Add(dayDur)
	}
	return Range{Preset: preset, From: f, To: e, FromDate: fromDate, ToExclusive: toExclusive, Label: label, Limited: limited}
}

func ResolveGroup(raw string, r *Range) string {
	if raw == "day" || raw == "month" || raw == "year" {
		return raw
	}
	if r != nil && (r.Preset == "thisYear" || r.Preset == "lastYear") {
		return "month"
	}
	return "day"
}

// ---------- Dashboard ----------

type DayTotal struct {
	Day   string `json:"day"`
	Total int64  `json:"total"`
}

type TopProduct struct {
	Name    string  `json:"name"`
	Qty     float64 `json:"qty"`
	Revenue int64   `json:"revenue"`
}

type MethodTotal struct {
	Method string `json:"method"`
	Total  int64  `json:"total"`
}

type DashboardToday struct {
	Date        string `json:"date"`
	Revenue     int64  `json:"revenue"`    // omzet (total transaksi lunas)
	Returns     int64  `json:"returns"`    // nilai retur hari ini
	NetRevenue  int64  `json:"netRevenue"` // omzet dikurangi retur
	Count       int64  `json:"count"`
	GrossProfit int64  `json:"grossProfit"`
	Expenses    int64  `json:"expenses"`
	NetProfit   int64  `json:"netProfit"`
}

type Dashboard struct {
	Today          DashboardToday `json:"today"`
	LowStock       int64          `json:"lowStock"`
	Last7Days      []DayTotal     `json:"last7Days"`
	TopProducts    []TopProduct   `json:"topProducts"`
	PaymentMethods []MethodTotal  `json:"paymentMethods"`
	Highlights     []Highlight    `json:"highlights"`
}

// topProducts: produk terlaris dari transaksi lunas, dikurangi jumlah dan nilai barang yang sudah diretur.
func (s *Store) topProducts(where string, args []any, limit int) []TopProduct {
	out := []TopProduct{}
	rows, err := s.DB.Query(`SELECT si.name, sum((si.qty - coalesce(r.qty, 0)) * si.unit_factor) AS net_qty, sum(si.subtotal - coalesce(r.amount, 0))
		FROM sale_items si JOIN sales ON si.sale_id = sales.id
		LEFT JOIN (SELECT sale_item_id, sum(qty) AS qty, sum(amount) AS amount FROM sale_return_items GROUP BY sale_item_id) r ON r.sale_item_id = si.id
		WHERE `+where+` GROUP BY si.name HAVING sum((si.qty - coalesce(r.qty, 0)) * si.unit_factor) > 0 ORDER BY net_qty DESC LIMIT `+strconv.Itoa(limit), args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p TopProduct
		if rows.Scan(&p.Name, &p.Qty, &p.Revenue) == nil {
			out = append(out, p)
		}
	}
	return out
}

func (s *Store) DashboardSummary(tenantID string, now time.Time) Dashboard {
	since := now.Add(-30 * dayDur).Unix()
	paid := `sales.tenant_id = ? AND sales.status = 'PAID' AND sales.created_at >= ?`
	args := []any{tenantID, since}

	type dayRow struct{ count, total, cogs, net int64 }
	type retRow struct{ amount, cogs int64 }
	days, rets := map[string]dayRow{}, map[string]retRow{}
	methods, top := []MethodTotal{}, []TopProduct{}
	var low, expenses int64
	today := DayKey(now)
	Par(func() {
		if rows, err := s.DB.Query(`SELECT date(created_at, 'unixepoch', '+7 hours'), count(*), coalesce(sum(total), 0), coalesce(sum(cogs), 0),
		coalesce(sum(subtotal - discount), 0) FROM sales WHERE `+paid+` GROUP BY 1`, args...); err == nil {
			for rows.Next() {
				var d string
				var r dayRow
				if rows.Scan(&d, &r.count, &r.total, &r.cogs, &r.net) == nil {
					days[d] = r
				}
			}
			rows.Close()
		}
	}, func() {
		s.DB.QueryRow(`SELECT count(*) FROM products WHERE tenant_id = ? AND active = 1 AND has_variants = 0 AND product_type = 'PRODUCT' AND stock <= min_stock`, tenantID).Scan(&low)
	}, func() {
		// Retur per hari (tanggal retur): nilai barang dan HPP-nya dikembalikan dari laba.
		if rows, err := s.DB.Query(`SELECT date(r.created_at, 'unixepoch', '+7 hours'), coalesce(sum(i.amount), 0), coalesce(sum(i.cogs), 0)
		FROM sale_returns r JOIN sale_return_items i ON i.return_id = r.id WHERE r.tenant_id = ? AND r.created_at >= ? GROUP BY 1`, tenantID, since); err == nil {
			for rows.Next() {
				var d string
				var r retRow
				if rows.Scan(&d, &r.amount, &r.cogs) == nil {
					rets[d] = r
				}
			}
			rows.Close()
		}
	}, func() {
		s.DB.QueryRow(`SELECT coalesce(sum(amount), 0) FROM expenses WHERE tenant_id = ? AND expense_at >= ? AND expense_at >= ?`,
			tenantID, since, StartOfWibDay(today).Unix()).Scan(&expenses)
	}, func() {
		if rows, err := s.DB.Query(`SELECT CASE WHEN credit_amount > 0 THEN 'TEMPO' ELSE payment_method END, coalesce(sum(total), 0) FROM sales WHERE `+paid+` GROUP BY 1`, args...); err == nil {
			for rows.Next() {
				var m MethodTotal
				if rows.Scan(&m.Method, &m.Total) == nil {
					methods = append(methods, m)
				}
			}
			rows.Close()
		}
	}, func() { top = s.topProducts(paid, args, 5) })

	tr := days[today]
	rt := rets[today]
	gross := tr.net - tr.cogs - rt.amount + rt.cogs
	last7 := make([]DayTotal, 7)
	for i := 0; i < 7; i++ {
		d := DayKey(now.Add(-time.Duration(6-i) * dayDur))
		last7[i] = DayTotal{Day: d, Total: days[d].total - rets[d].amount}
	}
	return Dashboard{
		Today: DashboardToday{Date: today, Revenue: tr.total, Returns: rt.amount, NetRevenue: tr.total - rt.amount, Count: tr.count,
			GrossProfit: gross, Expenses: expenses, NetProfit: gross - expenses},
		LowStock:       low,
		Last7Days:      last7,
		TopProducts:    top,
		PaymentMethods: methods,
	}
}

// ---------- Laporan penjualan ----------

type ReportSums struct {
	Period      string `json:"period,omitempty"`
	Count       int64  `json:"count"`
	Subtotal    int64  `json:"subtotal"`
	Discount    int64  `json:"discount"`
	Tax         int64  `json:"tax"`
	Total       int64  `json:"total"`
	Cogs        int64  `json:"cogs"`        // HPP bersih (HPP barang yang diretur dikembalikan)
	Returns     int64  `json:"returns"`     // nilai barang yang diretur pada periode ini
	GrossProfit int64  `json:"grossProfit"` // subtotal − diskon − retur − HPP bersih
}

type ReportSummary struct {
	ReportSums
	AverageTicket int64 `json:"averageTicket"`
	Refunds       int64 `json:"refunds"`
	RefundCount   int64 `json:"refundCount"`
	NetRevenue    int64 `json:"netRevenue"`
	VoidCount     int64 `json:"voidCount"`
	VoidTotal     int64 `json:"voidTotal"`
}

type MethodCount struct {
	Method string `json:"method"`
	Count  int64  `json:"count"`
	Total  int64  `json:"total"`
	// Channels: rincian per dompet (QRIS) atau bank (kartu, transfer) yang dicatat kasir. Name kosong = tidak dicatat.
	Channels []NamedCount `json:"channels,omitempty"`
}

type NamedCount struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
	Total int64  `json:"total"`
}

// addNamed menambahkan ke baris bernama sama (huruf besar/kecil diabaikan: "bca" dan "BCA" satu baris).
func addNamed(list []NamedCount, name string, count, total int64) []NamedCount {
	name = strings.TrimSpace(name)
	for i := range list {
		if strings.EqualFold(list[i].Name, name) {
			list[i].Count += count
			list[i].Total += total
			return list
		}
	}
	return append(list, NamedCount{name, count, total})
}

func sortNamed(list []NamedCount) {
	sort.SliceStable(list, func(a, b int) bool { return list[a].Total > list[b].Total })
}

type CashierCount struct {
	CashierID string `json:"cashierId"`
	Name      string `json:"name"`
	Count     int64  `json:"count"`
	Total     int64  `json:"total"`
}

type SalesReport struct {
	Range struct {
		From   string `json:"from"`
		To     string `json:"to"`
		Label  string `json:"label"`
		Preset string `json:"preset"`
	} `json:"range"`
	GroupBy  string        `json:"groupBy"`
	Summary  ReportSummary `json:"summary"`
	Periods  []ReportSums  `json:"periods"`
	ByMethod []MethodCount `json:"byMethod"`
	// BySource: asal pesanan (GoFood, WhatsApp, dst.); kosong bila semua penjualan di toko.
	BySource    []NamedCount   `json:"bySource,omitempty"`
	DeliveryFee int64          `json:"deliveryFee,omitempty"` // ongkir yang ikut di omzet
	ByCashier   []CashierCount `json:"byCashier"`
	TopProducts []TopProduct   `json:"topProducts"`
}

var periodSQL = map[string]string{"day": "%Y-%m-%d", "month": "%Y-%m", "year": "%Y"}

const sumCols = `count(*), coalesce(sum(sales.subtotal), 0), coalesce(sum(sales.discount), 0), coalesce(sum(sales.tax), 0), coalesce(sum(sales.total), 0), coalesce(sum(sales.cogs), 0)`

func (s *Store) SalesReport(tenantID string, r Range, groupBy, cashierID, method string) SalesReport {
	where := `sales.tenant_id = ? AND sales.created_at >= ? AND sales.created_at < ?`
	args := []any{tenantID, r.FromDate.Unix(), r.ToExclusive.Unix()}
	filt, fargs := "", []any{}
	if cashierID != "" {
		filt += ` AND sales.cashier_id = ?`
		fargs = append(fargs, cashierID)
	}
	if method != "" {
		filt += ` AND sales.payment_method = ?`
		fargs = append(fargs, method)
	}
	inRange := where + filt
	inArgs := append(append([]any{}, args...), fargs...)
	paid := inRange + ` AND sales.status = 'PAID'`

	scanSums := func(sc scanner, withPeriod bool) ReportSums {
		var x ReportSums
		if withPeriod {
			sc.Scan(&x.Period, &x.Count, &x.Subtotal, &x.Discount, &x.Tax, &x.Total, &x.Cogs)
		} else {
			sc.Scan(&x.Count, &x.Subtotal, &x.Discount, &x.Tax, &x.Total, &x.Cogs)
		}
		x.GrossProfit = x.Subtotal - x.Discount - x.Cogs
		return x
	}
	var out SalesReport
	out.Range.From, out.Range.To, out.Range.Label, out.Range.Preset = r.From, r.To, r.Label, r.Preset
	out.GroupBy = groupBy

	var sum ReportSums
	var retAmount, retCogs, voidCount, voidTotal, refundCount, refunds int64
	retPeriods := []ReportSums{} // Period, Returns, Cogs per periode retur
	out.Periods, out.ByMethod, out.ByCashier = []ReportSums{}, []MethodCount{}, []CashierCount{}
	periodArgs := func(rest []any) []any { return append([]any{periodSQL[groupBy]}, rest...) }
	retArgs := inArgs
	// Retur (menurut tanggal retur, filter kasir/metode mengikuti transaksi asalnya): nilai barang dikurangi dari
	// laba dan HPP barang yang kembali tidak dihitung lagi.
	retWhere := `sale_returns.tenant_id = ? AND sale_returns.created_at >= ? AND sale_returns.created_at < ?` + filt
	Par(func() {
		sum = scanSums(s.DB.QueryRow(`SELECT `+sumCols+` FROM sales WHERE `+paid, inArgs...), false)
	}, func() {
		s.DB.QueryRow(`SELECT coalesce(sum(i.amount), 0), coalesce(sum(i.cogs), 0) FROM sale_returns JOIN sales ON sale_returns.sale_id = sales.id
		JOIN sale_return_items i ON i.return_id = sale_returns.id WHERE `+retWhere, retArgs...).Scan(&retAmount, &retCogs)
	}, func() {
		s.DB.QueryRow(`SELECT count(*), coalesce(sum(total), 0) FROM sales WHERE `+inRange+` AND sales.status = 'VOID'`, inArgs...).Scan(&voidCount, &voidTotal)
	}, func() {
		s.DB.QueryRow(`SELECT count(*), coalesce(sum(sale_returns.amount), 0) FROM sale_returns JOIN sales ON sale_returns.sale_id = sales.id
		WHERE sale_returns.tenant_id = ? AND sale_returns.created_at >= ? AND sale_returns.created_at < ?`+filt, retArgs...).Scan(&refundCount, &refunds)
	}, func() {
		if rows, err := s.DB.Query(`SELECT strftime(?, sales.created_at, 'unixepoch', '+7 hours'), `+sumCols+` FROM sales WHERE `+paid+` GROUP BY 1 ORDER BY 1 ASC`, periodArgs(inArgs)...); err == nil {
			for rows.Next() {
				out.Periods = append(out.Periods, scanSums(rows, true))
			}
			rows.Close()
		}
	}, func() {
		// Koreksi retur per periode (periode tanpa penjualan tapi ada retur tetap muncul), supaya jumlah baris = total.
		if rows, err := s.DB.Query(`SELECT strftime(?, sale_returns.created_at, 'unixepoch', '+7 hours'), coalesce(sum(i.amount), 0), coalesce(sum(i.cogs), 0)
		FROM sale_returns JOIN sales ON sale_returns.sale_id = sales.id JOIN sale_return_items i ON i.return_id = sale_returns.id
		WHERE `+retWhere+` GROUP BY 1`, periodArgs(retArgs)...); err == nil {
			for rows.Next() {
				var x ReportSums
				if rows.Scan(&x.Period, &x.Returns, &x.Cogs) == nil {
					retPeriods = append(retPeriods, x)
				}
			}
			rows.Close()
		}
	}, func() {
		if rows, err := s.DB.Query(`SELECT CASE WHEN sales.credit_amount > 0 THEN 'TEMPO' ELSE sales.payment_method END, coalesce(sales.payment_bank, ''), coalesce(sales.order_source, ''),
			count(*), coalesce(sum(sales.total), 0), coalesce(sum(sales.delivery_fee), 0) FROM sales WHERE `+paid+` GROUP BY 1, 2, 3 ORDER BY 5 DESC`, inArgs...); err == nil {
			idx, sources := map[string]int{}, []NamedCount{}
			for rows.Next() {
				var method, bank, source string
				var n, total, fee int64
				if rows.Scan(&method, &bank, &source, &n, &total, &fee) != nil {
					continue
				}
				out.DeliveryFee += fee
				i, ok := idx[method]
				if !ok {
					i = len(out.ByMethod)
					idx[method] = i
					out.ByMethod = append(out.ByMethod, MethodCount{Method: method})
				}
				m := &out.ByMethod[i]
				m.Count += n
				m.Total += total
				if method == "QRIS" || method == "CARD" || method == "TRANSFER" {
					m.Channels = addNamed(m.Channels, bank, n, total)
				}
				label := "Di toko"
				if l := OrderSourceLabel[source]; l != "" {
					label = l
				}
				sources = addNamed(sources, label, n, total)
			}
			rows.Close()
			sort.SliceStable(out.ByMethod, func(a, b int) bool { return out.ByMethod[a].Total > out.ByMethod[b].Total })
			for i := range out.ByMethod {
				m := &out.ByMethod[i]
				if len(m.Channels) == 1 && m.Channels[0].Name == "" {
					m.Channels = nil // tidak ada yang dicatat
				}
				sortNamed(m.Channels)
			}
			if len(sources) > 1 || (len(sources) == 1 && sources[0].Name != "Di toko") {
				sortNamed(sources)
				out.BySource = sources
			}
		}
	}, func() {
		if rows, err := s.DB.Query(`SELECT sales.cashier_id, users.name, count(*), coalesce(sum(sales.total), 0) FROM sales JOIN users ON sales.cashier_id = users.id
		WHERE `+paid+` GROUP BY sales.cashier_id, users.name ORDER BY 4 DESC`, inArgs...); err == nil {
			for rows.Next() {
				var m CashierCount
				if rows.Scan(&m.CashierID, &m.Name, &m.Count, &m.Total) == nil {
					out.ByCashier = append(out.ByCashier, m)
				}
			}
			rows.Close()
		}
	}, func() { out.TopProducts = s.topProducts(paid, inArgs, 10) })

	sum.Cogs -= retCogs
	sum.Returns = retAmount
	sum.GrossProfit -= retAmount - retCogs
	avg := int64(0)
	if sum.Count > 0 {
		avg = int64(JSRound(float64(sum.Total) / float64(sum.Count)))
	}
	out.Summary = ReportSummary{ReportSums: sum, AverageTicket: avg, Refunds: refunds, RefundCount: refundCount,
		NetRevenue: sum.Total - refunds, VoidCount: voidCount, VoidTotal: voidTotal}
	if len(retPeriods) > 0 {
		idx := map[string]int{}
		for i, p := range out.Periods {
			idx[p.Period] = i
		}
		for _, x := range retPeriods {
			i, ok := idx[x.Period]
			if !ok {
				out.Periods = append(out.Periods, ReportSums{Period: x.Period})
				i = len(out.Periods) - 1
				idx[x.Period] = i
			}
			out.Periods[i].Cogs -= x.Cogs
			out.Periods[i].Returns += x.Returns
			out.Periods[i].GrossProfit -= x.Returns - x.Cogs
		}
		sort.Slice(out.Periods, func(a, b int) bool { return out.Periods[a].Period < out.Periods[b].Period })
	}
	return out
}

// ---------- Kartu dashboard per jenis usaha ----------

type Highlight struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
	Tone  string `json:"tone"`
	Href  string `json:"href,omitempty"`
}

type queueCounts struct {
	waiting, serving, ready, done int64
	topName                       string
	topN                          int64
}

func (s *Store) queueToday(tenantID string, now time.Time) queueCounts {
	var q queueCounts
	rows, err := s.DB.Query(`SELECT status, staff, count(*) FROM queue_tickets WHERE tenant_id = ? AND day = ? GROUP BY status, staff`, tenantID, DayKey(now))
	if err != nil {
		return q
	}
	defer rows.Close()
	byStaff := map[string]int64{}
	var order []string
	for rows.Next() {
		var st string
		var staff *string
		var n int64
		if rows.Scan(&st, &staff, &n) != nil {
			continue
		}
		switch st {
		case "MENUNGGU":
			q.waiting += n
		case "DIPANGGIL", "DIPROSES":
			q.serving += n
		case "SIAP":
			q.ready += n
		case "SELESAI":
			q.done += n
			if staff != nil && *staff != "" {
				if _, seen := byStaff[*staff]; !seen {
					order = append(order, *staff)
				}
				byStaff[*staff] += n
			}
		}
	}
	// Sama dengan sort stabil JS: urutan pertama muncul dipertahankan saat jumlah sama.
	sort.SliceStable(order, func(i, j int) bool { return byStaff[order[i]] > byStaff[order[j]] })
	if len(order) > 0 {
		q.topName, q.topN = order[0], byStaff[order[0]]
	}
	return q
}

func (s *Store) TypeHighlights(tenantID, businessType string, now time.Time) []Highlight {
	out := []Highlight{}
	queue := false
	if t, err := s.Tenant(tenantID); err == nil && t != nil {
		queue = s.QueueSettingsOf(t).Enabled
	}
	tone := func(cond bool, yes string) string {
		if cond {
			return yes
		}
		return "white"
	}
	i64 := func(n int64) string { return strconv.FormatInt(n, 10) }

	if businessType == "LAUNDRY" || businessType == "BENGKEL" {
		var working, ready int64
		var oldest *int64
		if rows, err := s.DB.Query(`SELECT order_status, count(*), min(created_at) FROM sales WHERE tenant_id = ? AND status = 'PAID'
			AND order_status IN ('DITERIMA', 'DIPROSES', 'SELESAI') GROUP BY order_status`, tenantID); err == nil {
			for rows.Next() {
				var st string
				var n, min int64
				if rows.Scan(&st, &n, &min) != nil {
					continue
				}
				if st == "SELESAI" {
					ready = n
					m := min
					oldest = &m
				} else {
					working += n
				}
			}
			rows.Close()
		}
		laundry := businessType == "LAUNDRY"
		href := "/sales"
		if queue {
			href = "/queue"
		}
		label, hint := "Kendaraan dikerjakan", "antre & dikerjakan"
		if laundry {
			label, hint = "Cucian sedang diproses", "diterima & dicuci"
		}
		out = append(out, Highlight{Key: "working", Label: label, Value: i64(working), Tone: "blue", Hint: hint, Href: href})
		days := int64(0)
		if oldest != nil {
			days = int64(math.Floor(float64(now.UnixMilli()-*oldest*1000) / float64(dayDur.Milliseconds())))
		}
		rh := "tidak ada"
		if ready > 0 {
			rh = "hari ini"
			if days >= 1 {
				rh = "terlama " + i64(days) + " hari belum diambil"
			}
		}
		out = append(out, Highlight{Key: "ready", Label: "Siap diambil", Value: i64(ready), Tone: tone(ready > 0, "green"), Hint: rh, Href: href})
		if laundry {
			var late int64
			s.DB.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id = ? AND status = 'PAID' AND order_status = 'SELESAI' AND created_at < ?`,
				tenantID, now.Add(-3*dayDur).Unix()).Scan(&late)
			lh := "aman"
			if late > 0 {
				lh = "hubungi pelanggan"
			}
			out = append(out, Highlight{Key: "late", Label: "Belum diambil > 3 hari", Value: i64(late), Tone: tone(late > 0, "coral"), Hint: lh})
		} else {
			q := s.queueToday(tenantID, now)
			out = append(out, Highlight{Key: "queue", Label: "Antrean menunggu", Value: i64(q.waiting), Tone: tone(q.waiting > 0, "yellow"), Hint: i64(q.done) + " selesai hari ini", Href: "/queue"})
		}
	}

	if businessType == "SALON" {
		q := s.queueToday(tenantID, now)
		out = append(out, Highlight{Key: "waiting", Label: "Antrean menunggu", Value: i64(q.waiting), Tone: tone(q.waiting > 0, "yellow"), Hint: i64(q.serving) + " sedang dilayani", Href: "/queue"})
		out = append(out, Highlight{Key: "done", Label: "Pelanggan dilayani hari ini", Value: i64(q.done), Tone: "green", Href: "/queue"})
		top, th := "-", "belum ada"
		if q.topName != "" {
			top, th = q.topName, i64(q.topN)+" pelanggan"
		}
		out = append(out, Highlight{Key: "top", Label: "Kapster tersibuk hari ini", Value: top, Hint: th, Tone: "purple"})
	}

	if businessType == "ANTREAN" {
		q := s.queueToday(tenantID, now)
		r := s.QueueReport(tenantID, QueueRangeOf("1", "", "", now))
		out = append(out, Highlight{Key: "waiting", Label: "Menunggu sekarang", Value: i64(q.waiting), Tone: tone(q.waiting > 0, "yellow"), Hint: i64(q.serving) + " sedang dilayani", Href: "/queue"})
		out = append(out, Highlight{Key: "done", Label: "Dilayani hari ini", Value: i64(q.done), Tone: "green", Hint: "dari " + strconv.Itoa(r.Summary.Total) + " nomor", Href: "/queue/report"})
		v := "-"
		if r.Summary.AvgWait != nil {
			v = strconv.Itoa(*r.Summary.AvgWait) + " mnt"
		}
		h := "hari ini"
		if r.Summary.Skipped > 0 {
			h = strconv.Itoa(r.Summary.Skipped) + " tidak datang"
		}
		out = append(out, Highlight{Key: "avgWait", Label: "Rata-rata menunggu", Value: v, Tone: "blue", Hint: h, Href: "/queue/report"})
	}

	if businessType == "CAFE" {
		q := s.queueToday(tenantID, now)
		if queue {
			out = append(out, Highlight{Key: "preparing", Label: "Pesanan disiapkan", Value: i64(q.serving), Tone: tone(q.serving > 0, "blue"), Hint: i64(q.ready) + " siap diambil", Href: "/queue"})
			out = append(out, Highlight{Key: "orders", Label: "Pesanan hari ini", Value: i64(q.done + q.ready + q.serving + q.waiting), Tone: "green"})
		}
		var name string
		var qty float64
		err := s.DB.QueryRow(`SELECT si.name, sum(si.qty * si.unit_factor) FROM sale_items si JOIN sales ON si.sale_id = sales.id
			WHERE sales.tenant_id = ? AND sales.status = 'PAID' AND sales.created_at >= ? GROUP BY si.name ORDER BY 2 DESC LIMIT 1`,
			tenantID, StartOfWibDay(DayKey(now)).Unix()).Scan(&name, &qty)
		v, h := "-", "belum ada"
		if err == nil {
			v, h = name, JSNum(JSRound(qty))+" terjual"
		}
		out = append(out, Highlight{Key: "topItem", Label: "Menu terlaris hari ini", Value: v, Hint: h, Tone: "purple"})
	}

	if businessType == "RETAIL" || businessType == "GROSIR" || businessType == "UMUM" {
		var value float64
		var outN int64
		s.DB.QueryRow(`SELECT coalesce(sum(case when stock > 0 then stock * cost else 0 end), 0), coalesce(sum(case when stock <= 0 then 1 else 0 end), 0)
			FROM products WHERE tenant_id = ? AND active = 1 AND product_type = 'PRODUCT' AND has_variants = 0`, tenantID).Scan(&value, &outN)
		out = append(out, Highlight{Key: "stockValue", Label: "Nilai stok (modal)", Value: FormatRupiah(JSRound(value)), Tone: "purple", Hint: "stok × harga modal", Href: "/stock"})
		oh := "tidak ada"
		if outN > 0 {
			oh = "segera belanja ulang"
		}
		out = append(out, Highlight{Key: "out", Label: "Stok habis", Value: i64(outN), Tone: tone(outN > 0, "coral"), Hint: oh, Href: "/stock"})
		if businessType == "GROSIR" {
			var n, total int64
			s.DB.QueryRow(`SELECT count(*), coalesce(sum(total), 0) FROM sales WHERE tenant_id = ? AND status = 'PAID' AND customer_type = 'WHOLESALE' AND created_at >= ?`,
				tenantID, now.Add(-30*dayDur).Unix()).Scan(&n, &total)
			out = append(out, Highlight{Key: "wholesale", Label: "Penjualan grosir (30 hari)", Value: FormatRupiah(float64(total)), Hint: i64(n) + " transaksi", Tone: "blue", Href: "/reports"})
		}
	}
	return out
}

// ---------- Laporan antrean ----------

type QueueRange struct {
	From string `json:"from"`
	To   string `json:"to"`
	Key  string `json:"key,omitempty"`
}

func QueueRangeOf(rng, from, to string, now time.Time) QueueRange {
	valid := func(d string) bool { return ymdRe.MatchString(d) }
	if valid(from) && valid(to) {
		if from <= to {
			return QueueRange{From: from, To: to, Key: "custom"}
		}
		return QueueRange{From: to, To: from, Key: "custom"}
	}
	days := 1
	if rng == "30" {
		days = 30
	} else if rng == "7" {
		days = 7
	}
	return QueueRange{From: DayKey(now.Add(-time.Duration(days-1) * dayDur)), To: DayKey(now), Key: strconv.Itoa(days)}
}

type HourCount struct {
	Hour  int `json:"hour"`
	Count int `json:"count"`
}

type QueueSummary struct {
	Total      int  `json:"total"`
	Served     int  `json:"served"`
	Skipped    int  `json:"skipped"`
	Cancelled  int  `json:"cancelled"`
	Online     int  `json:"online"`
	AvgWait    *int `json:"avgWait"`
	MaxWait    *int `json:"maxWait"`
	AvgService *int `json:"avgService"`
}

type QueueGroup struct {
	Name string `json:"name"`
	QueueSummary
}

type QueueDay struct {
	Day string `json:"day"`
	QueueSummary
}

type QueueLongest struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Day     string  `json:"day"`
	Service *string `json:"service"`
	Name    *string `json:"name"`
	Wait    int     `json:"wait"`
}

type QueueReportData struct {
	Range     QueueRange     `json:"range"`
	Summary   QueueSummary   `json:"summary"`
	ByDay     []QueueDay     `json:"byDay"`
	ByHour    []HourCount    `json:"byHour"`
	ByService []QueueGroup   `json:"byService"`
	ByCounter []QueueGroup   `json:"byCounter"`
	ByStaff   []QueueGroup   `json:"byStaff"`
	BySource  []QueueGroup   `json:"bySource"`
	Longest   []QueueLongest `json:"longest"`
}

func minutesBetween(a, b *time.Time) *float64 {
	if a == nil || b == nil {
		return nil
	}
	m := float64(b.UnixMilli()-a.UnixMilli()) / 60000
	return &m
}

func firstTime(a, b *time.Time) *time.Time {
	if a != nil {
		return a
	}
	return b
}

func WaitOf(t *Ticket) *float64 {
	if t.Source == "SALE" {
		return nil
	}
	c := t.CreatedAt
	return minutesBetween(&c, firstTime(t.CalledAt, t.StartedAt))
}

func ServiceTimeOf(t *Ticket) *float64 {
	if t.Source == "SALE" {
		return nil
	}
	return minutesBetween(firstTime(t.CalledAt, t.StartedAt), firstTime(t.ReadyAt, t.DoneAt))
}

func okMinutes(m *float64) bool { return m != nil && *m >= 0 && *m < 12*60 }

func avgOf(xs []float64) *int {
	if len(xs) == 0 {
		return nil
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	v := int(JSRound(s / float64(len(xs))))
	return &v
}

func summarizeTickets(rows []*Ticket) QueueSummary {
	var q QueueSummary
	var waits, services []float64
	for _, t := range rows {
		if t.Status != "BATAL" {
			q.Total++
		}
		if w := WaitOf(t); okMinutes(w) {
			waits = append(waits, *w)
		}
		switch t.Status {
		case "SELESAI":
			q.Served++
			if sv := ServiceTimeOf(t); okMinutes(sv) {
				services = append(services, *sv)
			}
		case "LEWAT":
			q.Skipped++
		case "BATAL":
			q.Cancelled++
		}
		if t.Source == "ONLINE" {
			q.Online++
		}
	}
	q.AvgWait = avgOf(waits)
	if len(waits) > 0 {
		m := waits[0]
		for _, w := range waits {
			m = math.Max(m, w)
		}
		v := int(JSRound(m))
		q.MaxWait = &v
	}
	q.AvgService = avgOf(services)
	return q
}

var sourceLabel = map[string]string{"STAFF": "Diambilkan petugas", "KIOSK": "Kios ambil nomor", "ONLINE": "Online (QR)", "SALE": "Dari kasir"}

func (s *Store) QueueTicketsIn(tenantID string, r QueueRange) []*Ticket {
	out := []*Ticket{}
	rows, err := s.DB.Query(`SELECT `+ticketCols+` FROM queue_tickets WHERE tenant_id = ? AND day >= ? AND day <= ? ORDER BY day ASC, created_at ASC`, tenantID, r.From, r.To)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		if t, err := ScanTicket(rows); err == nil {
			out = append(out, t)
		}
	}
	return out
}

func (s *Store) QueueReport(tenantID string, r QueueRange) QueueReportData {
	rows := s.QueueTicketsIn(tenantID, r)
	group := func(key func(*Ticket) string) []QueueGroup {
		m := map[string][]*Ticket{}
		var order []string
		for _, t := range rows {
			k := key(t)
			if k == "" {
				continue
			}
			if _, ok := m[k]; !ok {
				order = append(order, k)
			}
			m[k] = append(m[k], t)
		}
		out := make([]QueueGroup, 0, len(order))
		for _, k := range order {
			out = append(out, QueueGroup{Name: k, QueueSummary: summarizeTickets(m[k])})
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Total > out[j].Total })
		return out
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	d := QueueReportData{Range: r, Summary: summarizeTickets(rows)}
	start, e1 := time.Parse("2006-01-02", r.From)
	end, e2 := time.Parse("2006-01-02", r.To)
	d.ByDay = []QueueDay{}
	if e1 == nil && e2 == nil {
		for t := start; !t.After(end) && len(d.ByDay) < 400; t = t.Add(dayDur) {
			day := t.Format("2006-01-02")
			var list []*Ticket
			for _, x := range rows {
				if x.Day == day {
					list = append(list, x)
				}
			}
			d.ByDay = append(d.ByDay, QueueDay{Day: day, QueueSummary: summarizeTickets(list)})
		}
	}
	d.ByHour = make([]HourCount, 24)
	for h := range d.ByHour {
		d.ByHour[h].Hour = h
	}
	for _, t := range rows {
		if t.Status != "BATAL" {
			d.ByHour[t.CreatedAt.In(WIB).Hour()].Count++
		}
	}
	type lw struct {
		t *Ticket
		w float64
	}
	var ls []lw
	for _, t := range rows {
		if w := WaitOf(t); okMinutes(w) && *w >= 1 {
			ls = append(ls, lw{t, *w})
		}
	}
	sort.SliceStable(ls, func(i, j int) bool { return ls[i].w > ls[j].w })
	if len(ls) > 5 {
		ls = ls[:5]
	}
	d.Longest = []QueueLongest{}
	for _, x := range ls {
		d.Longest = append(d.Longest, QueueLongest{ID: x.t.ID, Label: TicketLabel(x.t.Prefix, x.t.Number), Day: x.t.Day, Service: x.t.Service, Name: x.t.CustomerName, Wait: int(JSRound(x.w))})
	}
	d.ByService = group(func(t *Ticket) string { return str(t.Service) })
	d.ByCounter = group(func(t *Ticket) string {
		if t.Status == "SELESAI" || t.Status == "DIPROSES" || t.Status == "SIAP" {
			return str(t.Counter)
		}
		return ""
	})
	d.ByStaff = group(func(t *Ticket) string {
		if t.Status == "SELESAI" {
			return str(t.Staff)
		}
		return ""
	})
	d.BySource = group(func(t *Ticket) string {
		if l, ok := sourceLabel[t.Source]; ok {
			return l
		}
		return t.Source
	})
	return d
}
