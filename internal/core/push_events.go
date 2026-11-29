package core

import (
	"strconv"
	"strings"
	"time"
)

// Isi notifikasi untuk tiap kejadian. Hanya kalimat singkat; data lengkap dibuka di aplikasi/web.

func businessLabelFor(code string) string {
	if p, ok := BusinessTypeInfo[code]; ok && code != "" {
		return " (" + strings.Split(p.Label, " (")[0] + ")"
	}
	return ""
}

func (s *Store) pushTenantName(id string) string { return PlainName(s.tenantName(id), 60) }

// pushPaymentPaid: tagihan langganan baru saja lunas.
func (s *Store) pushPaymentPaid(p *paymentRow) {
	planName := p.Plan
	if pl, _ := s.PlanByCode(p.Plan); pl != nil {
		planName = pl.Name
	}
	months := strconv.Itoa(max(1, p.Months)) + " bulan"
	s.PushTenant(p.TenantID, PushMsg{Topic: TopicPayment, Title: "Langganan aktif",
		Body: "Pembayaran " + FormatRupiah(float64(p.Amount)) + " diterima. Paket " + planName + " " + months + " sudah aktif.", Screen: "subscription"})
	s.PushSuperAdmins(PushMsg{Topic: TopicSubscription, Title: "Langganan lunas: " + s.pushTenantName(p.TenantID),
		Body: "Paket " + planName + " " + months + " · " + FormatRupiah(float64(p.Amount)) + ".", Screen: "/admin"})
}

// PushOnlineTicket: pelanggan mengambil nomor dari tautan/QR antrean.
func (s *Store) PushOnlineTicket(tenantID, label string, t *Ticket) {
	var parts []string
	for _, p := range []*string{t.CustomerName, t.Service, t.Staff, t.Note} {
		if p != nil && strings.TrimSpace(*p) != "" {
			parts = append(parts, PlainName(*p, 60))
		}
	}
	body := "Pelanggan mengambil nomor lewat online."
	if len(parts) > 0 {
		body = strings.Join(parts, " · ")
	}
	s.PushTenant(tenantID, PushMsg{Topic: TopicQueue, Title: "Antrean online " + label, Body: body, Screen: "queue", Tag: "antrean"})
}

// LowStockItem: barang yang baru saja turun ke stok minimum atau di bawahnya.
type LowStockItem struct {
	Name     string
	Stock    float64
	MinStock float64
	Unit     string
}

// PushLowStock: dikirim sekali saat stok melewati batas minimum (bukan setiap transaksi berikutnya).
func (s *Store) PushLowStock(tenantID string, items []LowStockItem) {
	if len(items) == 0 {
		return
	}
	var lines []string
	for i, it := range items {
		if i == 4 {
			lines = append(lines, "dan "+strconv.Itoa(len(items)-4)+" lainnya")
			break
		}
		lines = append(lines, PlainName(it.Name, 40)+" sisa "+JSNum(it.Stock)+" "+it.Unit)
	}
	title := "Stok menipis: " + PlainName(items[0].Name, 40)
	if len(items) > 1 {
		title = strconv.Itoa(len(items)) + " barang stok menipis"
	}
	s.PushTenant(tenantID, PushMsg{Topic: TopicStock, Title: title, Body: strings.Join(lines, ", ") + ".", Screen: "stock"})
}

// crossedMin: stok sebelumnya di atas minimum, sesudahnya sudah di minimum atau di bawahnya.
func crossedMin(before, after, min float64) bool { return before > min && after <= min }

// SendDailyPushSummaries: ringkasan penjualan hari ini (mulai 21.00 WIB) ke perangkat yang menerima "Info toko".
func (s *Store) SendDailyPushSummaries(now time.Time) int {
	wib := now.In(WIB)
	if wib.Hour() < 21 || !PushConfigured() {
		return 0
	}
	day := wib.Format("2006-01-02")
	rows, err := s.DB.Query(`SELECT DISTINCT tn.id FROM push_devices d LEFT JOIN api_tokens k ON k.id = d.api_token_id
		JOIN tenants tn ON tn.id = coalesce(k.tenant_id, d.tenant_id)
		WHERE tn.status = 'active' AND tn.slug <> ? AND d.muted NOT LIKE '%info%'`, PlatformSlug)
	if err != nil {
		return 0
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	n := 0
	for _, id := range ids {
		today := s.DashboardSummary(id, now).Today
		if today.Count == 0 || !s.pushOnceRef("harian:"+id+":"+day) {
			continue
		}
		body := "Omzet bersih " + FormatRupiah(float64(today.NetRevenue)) + " dari " + strconv.FormatInt(today.Count, 10) +
			" transaksi. Laba kotor " + FormatRupiah(float64(today.GrossProfit)) + "."
		s.PushTenant(id, PushMsg{Topic: TopicInfo, Perm: PermDashboardView, Title: "Ringkasan hari ini · " + s.pushTenantName(id), Body: body, Screen: "dashboard", Tag: "harian"})
		n++
	}
	return n
}

// TopupLowBalance: batas saldo topup yang dianggap menipis.
const TopupLowBalance = 50_000

// RemindLowTopupBalance: sekali sehari (08.00–20.00 WIB) bila saldo topup di bawah batas dan toko masih jualan topup
// dalam 7 hari terakhir.
func (s *Store) RemindLowTopupBalance(now time.Time) {
	wib := now.In(WIB)
	if wib.Hour() < 8 || wib.Hour() >= 20 || !PushConfigured() {
		return
	}
	rows, err := s.DB.Query(`SELECT t.id, t.deposit_balance FROM tenants t
		WHERE t.status = 'active' AND t.parent_tenant_id IS NULL AND t.deposit_balance < ?
		AND EXISTS (SELECT 1 FROM deposit_ledger l WHERE l.tenant_id = t.id AND l.kind = 'PURCHASE' AND l.created_at >= ?)
		AND EXISTS (SELECT 1 FROM push_devices d LEFT JOIN api_tokens k ON k.id = d.api_token_id WHERE coalesce(k.tenant_id, d.tenant_id) = t.id)`, TopupLowBalance, now.Add(-7*24*time.Hour).Unix())
	if err != nil {
		return
	}
	type low struct {
		id  string
		bal int64
	}
	var list []low
	for rows.Next() {
		var l low
		if rows.Scan(&l.id, &l.bal) == nil {
			list = append(list, l)
		}
	}
	rows.Close()
	day := wib.Format("2006-01-02")
	for _, l := range list {
		if !s.pushOnceRef("saldo:" + l.id + ":" + day) {
			continue
		}
		s.PushTenant(l.id, PushMsg{Topic: TopicPayment, Title: "Saldo topup menipis",
			Body: "Saldo tinggal " + FormatRupiah(float64(l.bal)) + ". Isi saldo supaya penjualan pulsa, token, dan e-wallet tidak terhenti.", Screen: "topup-saldo", Tag: "saldo"})
	}
}

// SendWeeklyRecap: rekap platform minggu lalu (Senin–Minggu) untuk Super Admin, Senin mulai 08.00 WIB.
func (s *Store) SendWeeklyRecap(now time.Time) bool {
	wib := now.In(WIB)
	if wib.Weekday() != time.Monday || wib.Hour() < 8 || !PushConfigured() {
		return false
	}
	end := time.Date(wib.Year(), wib.Month(), wib.Day(), 0, 0, 0, 0, WIB) // Senin 00.00
	start := end.AddDate(0, 0, -7)
	if !s.pushOnceRef("mingguan:" + start.Format("2006-01-02")) {
		return false
	}
	body, title := s.WeeklyRecapText(start, end)
	s.PushSuperAdmins(PushMsg{Topic: TopicWeekly, Title: title, Body: body, Screen: "/admin", Tag: "mingguan"})
	return true
}

// WeeklyRecapText: isi rekap untuk rentang [start, end).
func (s *Store) WeeklyRecapText(start, end time.Time) (body, title string) {
	a, b := start.Unix(), end.Unix()
	var signups, paidCount, active, sales int64
	var paidSum, prevSignups int64
	_ = s.DB.QueryRow(`SELECT count(*) FROM tenants WHERE slug <> ? AND parent_tenant_id IS NULL AND created_at >= ? AND created_at < ?`, PlatformSlug, a, b).Scan(&signups)
	_ = s.DB.QueryRow(`SELECT count(*) FROM tenants WHERE slug <> ? AND parent_tenant_id IS NULL AND created_at >= ? AND created_at < ?`, PlatformSlug, a-7*86400, a).Scan(&prevSignups)
	_ = s.DB.QueryRow(`SELECT count(*), coalesce(sum(amount), 0) FROM payments WHERE status = 'PAID' AND paid_at >= ? AND paid_at < ?`, a, b).Scan(&paidCount, &paidSum)
	_ = s.DB.QueryRow(`SELECT count(DISTINCT tenant_id), count(*) FROM sales WHERE status = 'PAID' AND created_at >= ? AND created_at < ?`, a, b).Scan(&active, &sales)
	trend := ""
	switch {
	case signups > prevSignups:
		trend = " (naik dari " + strconv.FormatInt(prevSignups, 10) + ")"
	case signups < prevSignups:
		trend = " (turun dari " + strconv.FormatInt(prevSignups, 10) + ")"
	}
	title = "Rekap minggu " + start.Format("2 Jan") + " – " + end.AddDate(0, 0, -1).Format("2 Jan")
	title = strings.NewReplacer("May", "Mei", "Aug", "Agu", "Oct", "Okt", "Dec", "Des").Replace(title)
	body = "Pendaftar baru " + strconv.FormatInt(signups, 10) + trend +
		" · Langganan lunas " + strconv.FormatInt(paidCount, 10) + " (" + FormatRupiah(float64(paidSum)) + ")" +
		" · Toko aktif " + strconv.FormatInt(active, 10) + " · Transaksi " + strconv.FormatInt(sales, 10) + "."
	return body, title
}
