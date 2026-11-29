package core

import (
	"database/sql"
	"sort"
	"strings"
	"time"
)

// Padanan bagian publik lib/queue.ts: layar TV, halaman ambil nomor, status tiket pelanggan, panel pesanan berjalan.

func EstimateMinutes(ahead, avg, servers int) int {
	return int(JSRound(float64(ahead*max(1, avg)) / float64(max(1, servers))))
}

func (s *Store) TenantByQueueKey(key string) *Tenant {
	if key == "" || JSLen(key) > 40 {
		return nil
	}
	t, err := scanTenant(s.DB.QueryRow(`SELECT `+tenantCols+` FROM tenants WHERE queue_key = ?`, key))
	if err != nil || t.Status != "active" {
		return nil
	}
	return t
}

func msPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

func firstName(n *string) any {
	if n == nil || *n == "" {
		return nil
	}
	return strings.Split(*n, " ")[0]
}

// PublicBoard: data layar TV / halaman ambil nomor (tanpa nomor telepon).
func (s *Store) PublicBoard(tenant *Tenant, now time.Time) map[string]any {
	settings := s.QueueSettingsOf(tenant)
	day := DayKey(now)
	rows := append(s.CarriedOver(tenant.ID, day), s.TicketsOfDay(tenant.ID, day)...)
	pick := func(t *Ticket) map[string]any {
		return map[string]any{"id": t.ID, "label": TicketLabel(t.Prefix, t.Number), "name": firstName(t.CustomerName), "counter": t.Counter, "staff": t.Staff,
			"service": t.Service, "calledAt": msPtr(t.CalledAt), "readyAt": msPtr(t.ReadyAt)}
	}
	ms := func(t *time.Time) int64 {
		if t == nil {
			return 0
		}
		return t.UnixMilli()
	}
	filter := func(f func(*Ticket) bool) []*Ticket {
		out := []*Ticket{}
		for _, t := range rows {
			if f(t) {
				out = append(out, t)
			}
		}
		return out
	}
	called := filter(func(t *Ticket) bool { return t.Status == "DIPANGGIL" })
	sort.SliceStable(called, func(i, j int) bool { return ms(called[i].CalledAt) > ms(called[j].CalledAt) })
	serving := filter(func(t *Ticket) bool { return t.Status == "DIPROSES" })
	ready := filter(func(t *Ticket) bool { return t.Status == "SIAP" })
	sort.SliceStable(ready, func(i, j int) bool { return ms(ready[i].ReadyAt) > ms(ready[j].ReadyAt) })
	waiting := filter(func(t *Ticket) bool { return t.Status == "MENUNGGU" && t.Day == day })
	picks := func(list []*Ticket, n int) []map[string]any {
		out := []map[string]any{}
		for i := 0; i < len(list) && i < n; i++ {
			out = append(out, pick(list[i]))
		}
		return out
	}
	avg := s.AvgServiceMinutes(tenant)
	services := []map[string]any{}
	for _, v := range settings.Services {
		n := 0
		for _, t := range waiting {
			if t.Service != nil && *t.Service == v.Name {
				n++
			}
		}
		active := filter(func(t *Ticket) bool {
			return t.Service != nil && *t.Service == v.Name && (t.Status == "DIPANGGIL" || t.Status == "DIPROSES")
		})
		sort.SliceStable(active, func(i, j int) bool { return ms(active[i].CalledAt) > ms(active[j].CalledAt) })
		var now any
		if len(active) > 0 {
			now = TicketLabel(active[0].Prefix, active[0].Number)
		}
		services = append(services, map[string]any{"name": v.Name, "prefix": v.Prefix, "waiting": n, "estimateMin": EstimateMinutes(n, avg, len(v.Counters)), "nowServing": now})
	}
	return map[string]any{
		"shop": tenant.Name, "businessType": tenant.BusinessType, "words": QueueWordsFor(tenant.BusinessType), "usesReady": UsesReady(tenant.BusinessType),
		"online": settings.Enabled && settings.Online, "staff": orEmpty(settings.Staff), "enabled": settings.Enabled,
		"called": picks(called, 6), "serving": picks(serving, 12), "ready": picks(ready, 12), "waiting": picks(waiting, 12),
		"waitingCount": len(waiting), "estimateMin": EstimateMinutes(len(waiting), avg, len(CountersOf(settings))),
		"services": services, "serverTime": now.UnixMilli(),
	}
}

func orEmpty(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func (s *Store) ticketByToken(token string) *Ticket {
	t, err := ScanTicket(s.DB.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE public_token = ?`, token))
	if err != nil {
		return nil
	}
	return t
}

// PublicTicket: status satu tiket untuk pelanggan (posisi dan perkiraan waktu).
func (s *Store) PublicTicket(token string, now time.Time) map[string]any {
	if token == "" || JSLen(token) > 40 {
		return nil
	}
	t := s.ticketByToken(token)
	if t == nil {
		return nil
	}
	tenant, err := s.Tenant(t.TenantID)
	if err != nil || tenant == nil {
		return nil
	}
	settings := s.QueueSettingsOf(tenant)
	var service *QueueService
	if t.Service != nil {
		for i := range settings.Services {
			if settings.Services[i].Name == *t.Service {
				service = &settings.Services[i]
				break
			}
		}
	}
	sameSvc := func(o *Ticket) bool {
		if t.Service == nil || o.Service == nil {
			return t.Service == nil && o.Service == nil
		}
		return *o.Service == *t.Service
	}
	ahead := 0
	if t.Status == "MENUNGGU" {
		ahead = -1
		idx := 0
		for _, o := range s.ticketsWhere(`tenant_id = ? AND day = ? AND status IN ('MENUNGGU')`+arrivalOrder, t.TenantID, t.Day) {
			if !sameSvc(o) {
				continue
			}
			if o.ID == t.ID {
				ahead = idx
				break
			}
			idx++
		}
	}
	nowServing := []string{}
	for _, o := range s.ticketsWhere(`tenant_id = ? AND day = ? AND status IN ('DIPANGGIL','DIPROSES') ORDER BY called_at DESC`, t.TenantID, t.Day) {
		if t.Service != nil && *t.Service != "" && (o.Service == nil || *o.Service != *t.Service) {
			continue
		}
		if len(nowServing) < 3 {
			nowServing = append(nowServing, TicketLabel(o.Prefix, o.Number))
		}
	}
	est := 0
	if t.Status == "MENUNGGU" {
		servers := len(CountersOf(settings))
		if service != nil {
			servers = len(service.Counters)
		}
		est = EstimateMinutes(ahead, s.AvgServiceMinutes(tenant), servers)
	}
	return map[string]any{
		"label": TicketLabel(t.Prefix, t.Number), "status": t.Status, "statusLabel": StatusLabel(tenant.BusinessType, t.Status), "shop": tenant.Name,
		"shopAddress": tenant.Address, "businessType": tenant.BusinessType, "words": QueueWordsFor(tenant.BusinessType), "usesReady": UsesReady(tenant.BusinessType),
		"counter": t.Counter, "staff": t.Staff, "customerName": t.CustomerName, "ahead": ahead, "estimateMin": est, "service": t.Service,
		"nowServing": nowServing, "cancellable": t.SaleID == nil && (t.Status == "MENUNGGU" || t.Status == "LEWAT"), "day": t.Day, "serverTime": now.UnixMilli(),
	}
}

// TakeTicketOnline: pelanggan mengambil nomor sendiri lewat QR/tautan publik. Input sudah di-trim dan diperiksa panjangnya.
func (s *Store) TakeTicketOnline(key string, in TicketInput, now time.Time) (*Ticket, *Tenant, error) {
	tenant := s.TenantByQueueKey(key)
	if tenant == nil {
		return nil, nil, BusinessError("Antrean tidak ditemukan.")
	}
	settings := s.QueueSettingsOf(tenant)
	if !settings.Enabled || !settings.Online {
		return nil, nil, BusinessError("Ambil nomor sendiri sedang tidak tersedia. Silakan ambil nomor di lokasi.")
	}
	if in.CustomerName == nil || *in.CustomerName == "" {
		return nil, nil, BusinessError("Isi nama kamu")
	}
	phone := NormalizePhone(in.Phone)
	if in.Phone != nil && *in.Phone != "" && phone == nil {
		return nil, nil, BusinessError("Nomor WhatsApp tidak valid")
	}
	if in.Staff != nil && *in.Staff != "" && !contains(settings.Staff, *in.Staff) {
		return nil, nil, BusinessError("Pilihan petugas tidak tersedia")
	}
	var t *Ticket
	err := s.tx(func(tx *sql.Tx) error {
		day := DayKey(now)
		var online int
		tx.QueryRow(`SELECT count(*) FROM queue_tickets WHERE tenant_id = ? AND day = ? AND source = 'ONLINE'`, tenant.ID, day).Scan(&online)
		if online >= settings.OnlineDailyLimit {
			return BusinessError("Kuota ambil nomor online hari ini sudah habis. Silakan ambil nomor di lokasi.")
		}
		if phone != nil {
			var id string
			if tx.QueryRow(`SELECT id FROM queue_tickets WHERE tenant_id = ? AND day = ? AND phone = ? AND status IN ('MENUNGGU','DIPANGGIL') LIMIT 1`,
				tenant.ID, day, *phone).Scan(&id) == nil {
				return BusinessError("Nomor WhatsApp ini masih punya antrean aktif hari ini.")
			}
		}
		var e error
		t, e = s.InsertTicket(tx, tenant, NewTicket{CustomerName: in.CustomerName, Phone: phone, Note: in.Note, VehiclePlate: in.VehiclePlate,
			Staff: in.Staff, Service: in.Service, Source: "ONLINE"}, now)
		return e
	})
	if err != nil {
		return nil, nil, asBusiness(err, "Nomor antrean gagal dibuat", "ambil nomor online gagal")
	}
	return t, tenant, nil
}

// CancelByCustomer: pelanggan membatalkan nomornya sendiri. Mengembalikan tenant untuk sinyal realtime.
func (s *Store) CancelByCustomer(token string, now time.Time) (string, error) {
	t := s.ticketByToken(token)
	if t == nil {
		return "", BusinessError("Tiket tidak ditemukan")
	}
	if t.SaleID != nil {
		return "", BusinessError("Pesanan yang sudah dibayar tidak bisa dibatalkan dari sini. Hubungi petugas.")
	}
	if t.Status != "MENUNGGU" && t.Status != "LEWAT" {
		return "", BusinessError("Tiket ini sudah dipanggil atau selesai.")
	}
	if _, err := s.DB.Exec(`UPDATE queue_tickets SET status = 'BATAL', done_at = ? WHERE id = ?`, now.Unix(), t.ID); err != nil {
		return "", err
	}
	s.publish(t.TenantID, "queue")
	return t.TenantID, nil
}

// TenantOfToken: usaha pemilik tiket (untuk saluran realtime halaman tiket).
func (s *Store) TenantOfToken(token string) string {
	if token == "" || JSLen(token) > 40 {
		return ""
	}
	var id string
	s.DB.QueryRow(`SELECT tenant_id FROM queue_tickets WHERE public_token = ?`, token).Scan(&id)
	return id
}

var activeOrderStatuses = []string{"MENUNGGU", "DIPANGGIL", "DIPROSES", "SIAP"}

// ActiveOrdersFor: panel "Pesanan berjalan" di layar kasir web.
func (s *Store) ActiveOrdersFor(tenantID string, now time.Time, limit int) map[string]any {
	tenant, err := s.Tenant(tenantID)
	if err != nil || tenant == nil {
		return map[string]any{"enabled": false, "orders": []any{}, "total": 0}
	}
	settings := s.QueueSettingsOf(tenant)
	if !settings.Enabled || !UsesReady(tenant.BusinessType) {
		return map[string]any{"enabled": false, "orders": []any{}, "total": 0}
	}
	day := DayKey(now)
	orders := []map[string]any{}
	total := 0
	for _, t := range append(s.CarriedOver(tenantID, day), s.TicketsOfDay(tenantID, day)...) {
		if t.Source != "SALE" || !contains(activeOrderStatuses, t.Status) {
			continue
		}
		total++
		if len(orders) < limit {
			orders = append(orders, BoardTicket(t, tenant.BusinessType, nil))
		}
	}
	return map[string]any{"enabled": true, "total": total, "orders": orders}
}

// TicketForSale: tiket antrean yang terhubung ke satu penjualan.
func (s *Store) TicketForSale(tenantID, saleID string) *Ticket {
	t, err := ScanTicket(s.DB.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE tenant_id = ? AND sale_id = ? LIMIT 1`, tenantID, saleID))
	if err != nil {
		return nil
	}
	return t
}
