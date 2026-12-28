package core

import (
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"
)

// Padanan lib/queue.ts bagian papan petugas: ambil nomor, panggil, ubah status, data papan.
// Pesan WA dan kabar realtime dijalankan oleh lapisan server lewat hook setelah perubahan tersimpan.

var queueNext = map[string]struct {
	from []string
	to   string
}{
	"call":    {[]string{"MENUNGGU", "LEWAT", "DIPANGGIL"}, "DIPANGGIL"},
	"recall":  {[]string{"DIPANGGIL", "SIAP"}, "DIPANGGIL"},
	"start":   {[]string{"MENUNGGU", "DIPANGGIL", "LEWAT", "SIAP"}, "DIPROSES"},
	"ready":   {[]string{"MENUNGGU", "DIPANGGIL", "DIPROSES"}, "SIAP"},
	"done":    {[]string{"MENUNGGU", "DIPANGGIL", "DIPROSES", "SIAP"}, "SELESAI"},
	"skip":    {[]string{"MENUNGGU", "DIPANGGIL"}, "LEWAT"},
	"cancel":  {[]string{"MENUNGGU", "DIPANGGIL", "DIPROSES", "SIAP", "LEWAT"}, "BATAL"},
	"requeue": {[]string{"LEWAT", "DIPANGGIL"}, "MENUNGGU"},
}

const arrivalOrder = ` ORDER BY created_at ASC, rowid ASC`

func jsTimePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return JSTime(*t)
}

// TicketJSON: baris tiket seperti hasil drizzle (kolom camelCase, waktu ISO), ditambah label.
func TicketJSON(t *Ticket) map[string]any {
	return map[string]any{
		"id": t.ID, "tenantId": t.TenantID, "day": t.Day, "number": t.Number, "prefix": t.Prefix, "status": t.Status, "source": t.Source,
		"customerName": t.CustomerName, "phone": t.Phone, "note": t.Note, "vehiclePlate": t.VehiclePlate, "staff": t.Staff, "counter": t.Counter,
		"service": t.Service, "saleId": t.SaleID, "customerId": t.CustomerID, "publicToken": t.PublicToken, "notifiedAhead": t.NotifiedAhead,
		"createdBy": t.CreatedBy, "createdAt": JSTime(t.CreatedAt), "calledAt": jsTimePtr(t.CalledAt), "startedAt": jsTimePtr(t.StartedAt),
		"readyAt": jsTimePtr(t.ReadyAt), "etaMinutes": t.EtaMinutes, "doneAt": jsTimePtr(t.DoneAt), "label": TicketLabel(t.Prefix, t.Number),
	}
}

func (s *Store) ticketsWhere(where string, args ...any) []*Ticket {
	out := []*Ticket{}
	rows, err := s.DB.Query(`SELECT `+ticketCols+` FROM queue_tickets WHERE `+where, args...)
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

func (s *Store) TicketByID(tenantID, id string) *Ticket {
	t, err := ScanTicket(s.DB.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE id = ? AND tenant_id = ?`, id, tenantID))
	if err != nil {
		return nil
	}
	return t
}

func (s *Store) TicketsOfDay(tenantID, day string) []*Ticket {
	return s.ticketsWhere(`tenant_id = ? AND day = ?`+arrivalOrder, tenantID, day)
}

// CarriedOver: pesanan aktif dari hari sebelumnya (maks. 30 hari) yang belum diambil.
func (s *Store) CarriedOver(tenantID, day string) []*Ticket {
	return s.ticketsWhere(`tenant_id = ? AND day < ? AND status IN ('DIPROSES','SIAP','MENUNGGU') AND sale_id IS NOT NULL AND day >= ?
		ORDER BY day ASC, number ASC`, tenantID, day, DayKey(time.Now().Add(-30*dayDur)))
}

// AvgServiceMinutes: rata-rata dipanggil→selesai dari 60 tiket terakhir (bukan pesanan kasir).
func (s *Store) AvgServiceMinutes(t *Tenant) int {
	rows, err := s.DB.Query(`SELECT called_at, started_at, ready_at, done_at FROM queue_tickets WHERE tenant_id = ? AND status = 'SELESAI' AND source <> 'SALE'
		ORDER BY created_at DESC LIMIT 60`, t.ID)
	var mins []float64
	if err == nil {
		for rows.Next() {
			var a, st, r, d sql.NullInt64
			if rows.Scan(&a, &st, &r, &d) != nil {
				continue
			}
			start, end := a, r
			if !start.Valid {
				start = st
			}
			if !end.Valid {
				end = d
			}
			if start.Valid && end.Valid {
				if m := float64(end.Int64-start.Int64) / 60; m > 0 && m < 240 {
					mins = append(mins, m)
				}
			}
		}
		rows.Close()
	}
	if len(mins) < 3 {
		if v, ok := defaultServiceMin[t.BusinessType]; ok {
			return int(v)
		}
		return 10
	}
	sum := 0.0
	for _, m := range mins {
		sum += m
	}
	return int(JSRound(sum / float64(len(mins))))
}

func BoardTicket(t *Ticket, businessType string, saleNumber *string) map[string]any {
	return map[string]any{
		"id": t.ID, "label": TicketLabel(t.Prefix, t.Number), "day": t.Day, "status": t.Status, "statusLabel": StatusLabel(businessType, t.Status),
		"source": t.Source, "customerName": t.CustomerName, "phone": t.Phone, "note": t.Note, "vehiclePlate": t.VehiclePlate, "staff": t.Staff,
		"counter": t.Counter, "service": t.Service, "saleId": t.SaleID, "saleNumber": saleNumber, "token": t.PublicToken,
		"createdAt": JSTime(t.CreatedAt), "calledAt": jsTimePtr(t.CalledAt), "startedAt": jsTimePtr(t.StartedAt), "readyAt": jsTimePtr(t.ReadyAt),
		"doneAt": jsTimePtr(t.DoneAt), "etaMinutes": t.EtaMinutes,
	}
}

// BoardFor: papan antrean hari ini plus pesanan aktif dari hari sebelumnya.
func (s *Store) BoardFor(tenantID string, now time.Time) (map[string]any, error) {
	tenant, err := s.Tenant(tenantID)
	if err != nil || tenant == nil {
		return nil, BusinessError("Usaha tidak ditemukan")
	}
	settings := s.QueueSettingsOf(tenant)
	day := DayKey(now)
	var carried, todays []*Ticket
	var avgService int
	Par(func() { carried = s.CarriedOver(tenantID, day) }, func() { todays = s.TicketsOfDay(tenantID, day) },
		func() { avgService = s.AvgServiceMinutes(tenant) })
	rows := append(carried, todays...)
	numbers := map[string]string{}
	var ids []any
	for _, r := range rows {
		if r.SaleID != nil {
			ids = append(ids, *r.SaleID)
		}
	}
	if len(ids) > 0 {
		if rs, err := s.DB.Query(`SELECT id, number FROM sales WHERE id IN (`+placeholders(len(ids))+`)`, ids...); err == nil {
			for rs.Next() {
				var id, n string
				if rs.Scan(&id, &n) == nil {
					numbers[id] = n
				}
			}
			rs.Close()
		}
	}
	tickets := make([]map[string]any, 0, len(rows))
	var waiting, inService, ready, served, total int
	var waits []float64
	for _, t := range rows {
		var num *string
		if t.SaleID != nil {
			if n, ok := numbers[*t.SaleID]; ok {
				num = &n
			}
		}
		tickets = append(tickets, BoardTicket(t, tenant.BusinessType, num))
		if t.Status == "DIPANGGIL" || t.Status == "DIPROSES" {
			inService++
		}
		if t.Status == "SIAP" {
			ready++
		}
		if t.Day != day {
			continue
		}
		switch t.Status {
		case "MENUNGGU":
			waiting++
		case "SELESAI":
			served++
		}
		if t.Status != "BATAL" {
			total++
		}
		if c := firstTime(t.CalledAt, t.StartedAt); c != nil {
			if m := float64(c.UnixMilli()-t.CreatedAt.UnixMilli()) / 60000; m >= 0 {
				waits = append(waits, m)
			}
		}
	}
	var avgWait any
	if a := avgOf(waits); a != nil {
		avgWait = *a
	}
	services := make([]map[string]any, 0, len(settings.Services))
	for _, v := range settings.Services {
		n := 0
		for _, t := range rows {
			if t.Day == day && t.Status == "MENUNGGU" && t.Service != nil && *t.Service == v.Name {
				n++
			}
		}
		services = append(services, map[string]any{"name": v.Name, "prefix": v.Prefix, "counters": v.Counters, "waiting": n})
	}
	return map[string]any{
		"businessType": tenant.BusinessType, "tenantName": tenant.Name, "settings": settings, "words": QueueWordsFor(tenant.BusinessType),
		"usesReady": UsesReady(tenant.BusinessType), "day": day, "tickets": tickets,
		"stats": map[string]any{"waiting": waiting, "inService": inService, "ready": ready, "served": served, "total": total,
			"avgWaitMin": avgWait, "avgServiceMin": avgService},
		"counters": CountersOf(settings), "services": services,
	}, nil
}

type TicketInput struct {
	CustomerName, Phone, Note, VehiclePlate, Staff, Service *string
	Kiosk                                                   bool
}

// TakeTicket: petugas mengambilkan nomor (walk-in).
func (s *Store) TakeTicket(actor *CurrentUser, in TicketInput) (*Ticket, *Tenant, error) {
	if !Can(actor.Role, PermPosUse) {
		return nil, nil, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	tenant, err := s.Tenant(actor.TenantID)
	if err != nil || tenant == nil {
		return nil, nil, BusinessError("Usaha tidak ditemukan")
	}
	if !s.QueueSettingsOf(tenant).Enabled {
		return nil, nil, BusinessError("Antrean belum diaktifkan. Aktifkan di Antrean → Pengaturan.")
	}
	source := "STAFF"
	if in.Kiosk {
		source = "KIOSK"
	}
	uid := actor.ID
	var t *Ticket
	err = s.txT(actor.TenantID, func(tx *sql.Tx) error {
		var e error
		t, e = s.InsertTicket(tx, tenant, NewTicket{CustomerName: in.CustomerName, Phone: in.Phone, Note: in.Note, VehiclePlate: in.VehiclePlate,
			Staff: in.Staff, Service: in.Service, Source: source, CreatedBy: &uid}, Now())
		return e
	})
	if err != nil {
		return nil, nil, asBusiness(err, "Nomor antrean gagal dibuat", "ambil nomor gagal")
	}
	return t, tenant, nil
}

func cut(s string, max int) string {
	if utf8.RuneCountInString(s) > max {
		return string([]rune(s)[:max])
	}
	return s
}

// applyStatus: ubah status tiket (dan status pesanan Laundry/Bengkel yang terhubung) dalam satu transaksi.
func (s *Store) applyStatus(tenant *Tenant, t *Ticket, to string, now time.Time, counter, staff string) (*Ticket, error) {
	var updated *Ticket
	err := s.txT(tenant.ID, func(tx *sql.Tx) error {
		sets, args := stampsFor(to, now, t)
		q := `UPDATE queue_tickets SET status = ?` + sets
		args = append([]any{to}, args...)
		if counter != "" && (to == "DIPANGGIL" || t.Counter == nil || *t.Counter == "") {
			q += `, counter = ?`
			args = append(args, cut(counter, 30))
		}
		if staff != "" && (t.Staff == nil || *t.Staff == "") && (to == "DIPANGGIL" || to == "DIPROSES") {
			q += `, staff = ?`
			args = append(args, cut(staff, 40))
		}
		if _, err := tx.Exec(q+` WHERE id = ?`, append(args, t.ID)...); err != nil {
			return err
		}
		if t.SaleID != nil && contains(OrderStatusTypes, tenant.BusinessType) && toOrder[to] != "" {
			if _, err := tx.Exec(`UPDATE sales SET order_status = ? WHERE id = ? AND tenant_id = ? AND status = 'PAID'`, toOrder[to], *t.SaleID, tenant.ID); err != nil {
				return err
			}
		}
		var e error
		updated, e = ScanTicket(tx.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE id = ?`, t.ID))
		return e
	})
	if err != nil {
		return nil, asBusiness(err, "Status antrean gagal diubah", "ubah status antrean gagal")
	}
	return updated, nil
}

var ErrTicketNotFound = BusinessError("Tiket tidak ditemukan")

// SetTicket: aksi petugas pada satu tiket. Mengembalikan tiket sebelum dan sesudah (untuk WA/realtime).
func (s *Store) SetTicket(actor *CurrentUser, ticketID, action, counter, staff string) (before, after *Ticket, tenant *Tenant, msg string, err error) {
	if !Can(actor.Role, PermPosUse) {
		return nil, nil, nil, "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	rule, ok := queueNext[action]
	if !ok {
		return nil, nil, nil, "", BusinessError("Aksi antrean tidak dikenal")
	}
	tenant, e := s.Tenant(actor.TenantID)
	if e != nil || tenant == nil {
		return nil, nil, nil, "", BusinessError("Usaha tidak ditemukan")
	}
	t := s.TicketByID(actor.TenantID, ticketID)
	if t == nil {
		return nil, nil, nil, "", ErrTicketNotFound
	}
	if !contains(rule.from, t.Status) {
		return nil, nil, nil, "", BusinessError("Tiket " + TicketLabel(t.Prefix, t.Number) + " sudah " + strings.ToLower(StatusLabel(tenant.BusinessType, t.Status)))
	}
	to := rule.to
	if action == "ready" && !UsesReady(tenant.BusinessType) {
		to = "SELESAI"
	}
	u, err := s.applyStatus(tenant, t, to, Now(), counter, staff)
	if err != nil {
		return nil, nil, nil, "", err
	}
	return t, u, tenant, TicketLabel(u.Prefix, u.Number) + ": " + StatusLabel(tenant.BusinessType, to), nil
}

// CallNext: panggil nomor menunggu berikutnya (urut waktu ambil), bisa dibatasi petugas, layanan, atau loket.
func (s *Store) CallNext(actor *CurrentUser, counter, staff, service string) (before, after *Ticket, tenant *Tenant, msg string, err error) {
	if !Can(actor.Role, PermPosUse) {
		return nil, nil, nil, "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	tenant, e := s.Tenant(actor.TenantID)
	if e != nil || tenant == nil {
		return nil, nil, nil, "", BusinessError("Usaha tidak ditemukan")
	}
	settings := s.QueueSettingsOf(tenant)
	var allowed map[string]bool
	if len(settings.Services) > 0 {
		allowed = map[string]bool{}
		var list []QueueService
		if service != "" {
			for _, v := range settings.Services {
				if v.Name == service {
					list = append(list, v)
				}
			}
		} else {
			list = settings.Services
			if counter != "" {
				var mine []QueueService
				for _, v := range settings.Services {
					if contains(v.Counters, counter) {
						mine = append(mine, v)
					}
				}
				if len(mine) > 0 {
					list = mine
				}
			}
		}
		for _, v := range list {
			allowed[v.Name] = true
		}
		if len(allowed) == 0 {
			return nil, nil, nil, "", BusinessError("Layanan antrean tidak tersedia")
		}
	}
	now := Now()
	var next *Ticket
	for _, t := range s.ticketsWhere(`tenant_id = ? AND day = ? AND status = 'MENUNGGU'`+arrivalOrder, tenant.ID, DayKey(now)) {
		if (t.Staff == nil || *t.Staff == "" || staff == "" || *t.Staff == staff) && (allowed == nil || t.Service == nil || *t.Service == "" || allowed[*t.Service]) {
			next = t
			break
		}
	}
	if next == nil {
		return nil, nil, nil, "", BusinessError("Tidak ada antrean yang menunggu")
	}
	u, err := s.applyStatus(tenant, next, "DIPANGGIL", now, counter, staff)
	if err != nil {
		return nil, nil, nil, "", err
	}
	return next, u, tenant, "Memanggil " + TicketLabel(u.Prefix, u.Number), nil
}
