package core

import (
	"crypto/rand"
	"database/sql"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Padanan lib/queue.ts (bagian yang dipakai kasir). Bagian papan, layar TV, dan WA ada di queue_board.go.

type Ticket struct {
	ID, TenantID, Day   string
	Number              int
	Prefix, Status      string
	Source              string
	CustomerName, Phone *string
	Note, VehiclePlate  *string
	Staff, Counter      *string
	Service             *string
	SaleID, CustomerID  *string
	PublicToken         string
	NotifiedAhead       bool
	CreatedBy           *string
	CreatedAt           time.Time
	CalledAt, StartedAt *time.Time
	ReadyAt, DoneAt     *time.Time
	EtaMinutes          *int
}

const ticketCols = `id, tenant_id, day, number, prefix, status, source, customer_name, phone, note, vehicle_plate, staff, counter,
	service, sale_id, customer_id, public_token, notified_ahead, created_by, created_at, called_at, started_at, ready_at, eta_minutes, done_at`

func ScanTicket(r scanner) (*Ticket, error) {
	var t Ticket
	var created int64
	var called, started, ready, done sql.NullInt64
	var eta sql.NullInt64
	if err := r.Scan(&t.ID, &t.TenantID, &t.Day, &t.Number, &t.Prefix, &t.Status, &t.Source, &t.CustomerName, &t.Phone, &t.Note,
		&t.VehiclePlate, &t.Staff, &t.Counter, &t.Service, &t.SaleID, &t.CustomerID, &t.PublicToken, &t.NotifiedAhead, &t.CreatedBy,
		&created, &called, &started, &ready, &eta, &done); err != nil {
		return nil, err
	}
	t.CreatedAt = time.Unix(created, 0)
	t.CalledAt, t.StartedAt, t.ReadyAt, t.DoneAt = toTime(called), toTime(started), toTime(ready), toTime(done)
	if eta.Valid {
		v := int(eta.Int64)
		t.EtaMinutes = &v
	}
	return &t, nil
}

func TicketLabel(prefix string, number int) string {
	if prefix == "" {
		return itoa(number)
	}
	return prefix + "-" + itoa(number)
}

var DineLabel = map[string]string{"DINE_IN": "Makan di sini", "TAKE_AWAY": "Bawa pulang"}

var defaultServiceMin = map[string]float64{"SALON": 20, "BENGKEL": 30, "CAFE": 5, "LAUNDRY": 0}

// toOrder: status antrean → status pesanan (Laundry, Bengkel).
var toOrder = map[string]string{"MENUNGGU": "DITERIMA", "DIPANGGIL": "DITERIMA", "DIPROSES": "DIPROSES", "SIAP": "SELESAI", "SELESAI": "DIAMBIL"}

var nonDigit = regexp.MustCompile(`\D`)

// NormalizePhone: 08xx / 8xx / 628xx → 628xx (9 sampai 15 digit), selain itu nil.
func NormalizePhone(raw *string) *string {
	if raw == nil {
		return nil
	}
	d := nonDigit.ReplaceAllString(*raw, "")
	if strings.HasPrefix(d, "0") {
		d = "62" + d[1:]
	}
	if strings.HasPrefix(d, "8") {
		d = "62" + d
	}
	if len(d) < 9 || len(d) > 15 {
		return nil
	}
	return &d
}

func randToken() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return b64.EncodeToString(b)
}

func trimCut(s *string, max int) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if utf8.RuneCountInString(v) > max {
		v = string([]rune(v)[:max])
	}
	if v == "" {
		return nil
	}
	return &v
}

type NewTicket struct {
	CustomerName, Phone, Note, VehiclePlate, Staff, Service *string
	Source                                                  string
	SaleID, CustomerID, CreatedBy                           *string
	Status, Day                                             string
	EtaMinutes                                              *int
}

// InsertTicket: buat tiket di dalam transaksi. Nomor = nomor terakhir hari itu (per awalan) + 1.
func (s *Store) InsertTicket(tx *sql.Tx, t *Tenant, in NewTicket, now time.Time) (*Ticket, error) {
	settings := s.QueueSettingsOf(t)
	day := in.Day
	if day == "" {
		day = DayKey(now)
	}
	var service *QueueService
	if len(settings.Services) > 0 {
		service = &settings.Services[0]
		if in.Service != nil && *in.Service != "" {
			service = nil
			for i := range settings.Services {
				if settings.Services[i].Name == *in.Service {
					service = &settings.Services[i]
				}
			}
			if service == nil {
				return nil, BusinessError("Layanan antrean tidak tersedia")
			}
		}
	}
	prefix := settings.Prefix
	var serviceName *string
	if service != nil {
		prefix, serviceName = service.Prefix, &service.Name
	}
	prefix = strings.ToUpper(prefix)
	var last sql.NullInt64
	if err := tx.QueryRow(`SELECT max(number) FROM queue_tickets WHERE tenant_id = ? AND day = ? AND prefix = ?`, t.ID, day, prefix).Scan(&last); err != nil {
		return nil, err
	}
	status := in.Status
	if status == "" {
		status = "MENUNGGU"
	}
	source := in.Source
	if source == "" {
		source = "STAFF"
	}
	var started, ready, done any
	switch status {
	case "DIPROSES":
		started = now.Unix()
	case "SIAP":
		ready = now.Unix()
	case "SELESAI":
		done = now.Unix()
	}
	plate := trimCut(in.VehiclePlate, 15)
	if plate != nil {
		up := strings.ToUpper(*plate)
		plate = &up
	}
	id := NewUUID()
	_, err := tx.Exec(`INSERT INTO queue_tickets (id, tenant_id, day, number, prefix, service, status, source, customer_name, phone, note,
		vehicle_plate, staff, sale_id, customer_id, created_by, eta_minutes, public_token, created_at, called_at, started_at, ready_at, done_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?)`,
		id, t.ID, day, last.Int64+1, prefix, serviceName, status, source, trimCut(in.CustomerName, 60), NormalizePhone(in.Phone),
		trimCut(in.Note, 200), plate, trimCut(in.Staff, 40), in.SaleID, in.CustomerID, in.CreatedBy, in.EtaMinutes, randToken(),
		now.Unix(), started, ready, done)
	if err != nil {
		return nil, err
	}
	return ScanTicket(tx.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE id = ?`, id))
}

// CafeEtaMinutes: rata-rata dibuat→siap dari 30 pesanan terakhir (bawaan per jenis usaha), + 1 menit per pesanan di depan. 1..90 menit.
func CafeEtaMinutes(q querier, t *Tenant, now time.Time) int {
	rows, err := q.Query(`SELECT created_at, ready_at FROM queue_tickets WHERE tenant_id = ? AND source = 'SALE' AND ready_at IS NOT NULL
		ORDER BY created_at DESC LIMIT 30`, t.ID)
	var mins []float64
	if err == nil {
		for rows.Next() {
			var c, r int64
			if rows.Scan(&c, &r) == nil {
				if m := float64(r-c) / 60; m > 0 && m <= 60 {
					mins = append(mins, m)
				}
			}
		}
		rows.Close()
	}
	base, ok := defaultServiceMin[t.BusinessType]
	if !ok {
		base = 5
	}
	if len(mins) >= 3 {
		sum := 0.0
		for _, m := range mins {
			sum += m
		}
		base = sum / float64(len(mins))
	}
	var ahead int
	_ = q.QueryRow(`SELECT count(*) FROM queue_tickets WHERE tenant_id = ? AND day = ? AND status IN ('MENUNGGU','DIPROSES')`, t.ID, DayKey(now)).Scan(&ahead)
	return int(math.Min(90, math.Max(1, JSRound(base+float64(ahead)))))
}

type SaleForTicket struct {
	ID, OrderStatus string
	CreatedAt       time.Time
	CustomerID      *string
	VehiclePlate    *string
	ServiceWorker   *string
	DineOption      *string
	Notes           []string // meja, asal pesanan, catatan kasir
}

type CheckoutTicketOpts struct {
	TicketID      string
	CustomerName  *string
	CustomerPhone *string
	Offline       bool
	ActorID       string
	Now           time.Time
}

// TicketForCheckout: hubungkan tiket walk-in yang dibayar, atau buat nomor pesanan (Laundry, Bengkel, Kafe).
func (s *Store) TicketForCheckout(tx *sql.Tx, t *Tenant, sale SaleForTicket, o CheckoutTicketOpts) (*Ticket, error) {
	settings := s.QueueSettingsOf(t)
	typ := t.BusinessType
	if o.TicketID != "" {
		tk, err := ScanTicket(tx.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE id = ? AND tenant_id = ?`, o.TicketID, t.ID))
		if err == sql.ErrNoRows {
			return nil, BusinessError("Tiket antrean tidak ditemukan")
		}
		if err != nil {
			return nil, err
		}
		if tk.SaleID != nil {
			return nil, BusinessError("Tiket " + TicketLabel(tk.Prefix, tk.Number) + " sudah dibayar")
		}
		if tk.Status == "BATAL" {
			return nil, BusinessError("Tiket " + TicketLabel(tk.Prefix, tk.Number) + " sudah dibatalkan")
		}
		to := "SELESAI"
		if contains(PayFirst, typ) {
			switch {
			case typ == "CAFE":
				to = "DIPROSES"
			case tk.Status == "LEWAT":
				to = "MENUNGGU"
			default:
				to = tk.Status
			}
		}
		sets := []string{"sale_id = ?", "customer_id = ?", "status = ?"}
		cust := tk.CustomerID
		if sale.CustomerID != nil {
			cust = sale.CustomerID
		}
		args := []any{sale.ID, cust, to}
		now := o.Now.Unix()
		switch to {
		case "DIPANGGIL":
			sets = append(sets, "called_at = ?")
			args = append(args, now)
		case "DIPROSES":
			if tk.StartedAt == nil {
				sets = append(sets, "started_at = ?")
				args = append(args, now)
			}
		case "SIAP":
			sets = append(sets, "ready_at = ?")
			args = append(args, now)
		case "SELESAI", "BATAL":
			sets = append(sets, "done_at = ?")
			args = append(args, now)
		case "MENUNGGU":
			sets = append(sets, "called_at = NULL")
		}
		if sale.VehiclePlate != nil && tk.VehiclePlate == nil {
			sets = append(sets, "vehicle_plate = ?")
			args = append(args, *sale.VehiclePlate)
		}
		if sale.ServiceWorker != nil {
			sets = append(sets, "staff = ?")
			args = append(args, *sale.ServiceWorker)
		}
		if tk.Phone == nil && o.CustomerPhone != nil {
			sets = append(sets, "phone = ?")
			args = append(args, NormalizePhone(o.CustomerPhone))
		}
		if tk.CustomerName == nil && o.CustomerName != nil && *o.CustomerName != "" {
			sets = append(sets, "customer_name = ?")
			args = append(args, *o.CustomerName)
		}
		args = append(args, tk.ID)
		if _, err := tx.Exec(`UPDATE queue_tickets SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
			return nil, err
		}
		if contains(OrderStatusTypes, typ) && toOrder[to] != "" {
			if _, err := tx.Exec(`UPDATE sales SET order_status = ? WHERE id = ?`, toOrder[to], sale.ID); err != nil {
				return nil, err
			}
		}
		return ScanTicket(tx.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE id = ?`, tk.ID))
	}
	if !settings.Enabled || !settings.FromSales || !contains(queueFromSales, typ) {
		return nil, nil
	}
	late := o.Offline && o.Now.Sub(sale.CreatedAt) > 2*time.Hour
	status := "MENUNGGU"
	if typ == "CAFE" {
		status = "DIPROSES"
		if late {
			status = "SELESAI"
		}
	}
	parts := sale.Notes
	if sale.DineOption != nil {
		if l, ok := DineLabel[*sale.DineOption]; ok {
			parts = append([]string{l}, parts...)
		}
	}
	var note *string
	if len(parts) > 0 {
		v := strings.Join(parts, " · ")
		note = &v
	}
	var eta *int
	if typ == "CAFE" && status == "DIPROSES" {
		e := CafeEtaMinutes(tx, t, o.Now)
		eta = &e
	}
	saleID, actor := sale.ID, o.ActorID
	return s.InsertTicket(tx, t, NewTicket{Source: "SALE", SaleID: &saleID, CustomerID: sale.CustomerID, CustomerName: o.CustomerName,
		Phone: o.CustomerPhone, VehiclePlate: sale.VehiclePlate, Staff: sale.ServiceWorker, CreatedBy: &actor, Status: status,
		Day: DayKey(sale.CreatedAt), Note: note, EtaMinutes: eta}, o.Now)
}

// JSRound: pembulatan seperti Math.round JavaScript (setengah dibulatkan ke atas, termasuk untuk bilangan negatif).
func JSRound(x float64) float64 { return math.Floor(x + 0.5) }
