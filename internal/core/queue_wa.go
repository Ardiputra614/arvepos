package core

import (
	"os"
	"strconv"
	"strings"
)

// Padanan bagian WhatsApp di lib/queue.ts: nomor dibuat, dipanggil, sebentar lagi giliran, siap diambil.

func AppURL() string { return strings.TrimRight(strings.TrimSpace(os.Getenv("APP_URL")), "/") }

func TicketURL(token string) string {
	if b := AppURL(); b != "" {
		return b + "/antrean/tiket/" + token
	}
	return ""
}

func (s *Store) waQueueOn() bool {
	_, _, ok := WaConfigured()
	return ok && s.WaSettings().Queue
}

// NotifyTicketCreated: WA "nomor antrean kamu" untuk tiket yang punya nomor HP.
func (s *Store) NotifyTicketCreated(t *Tenant, tk *Ticket) {
	if !s.waQueueOn() || tk == nil || tk.Phone == nil || *tk.Phone == "" {
		return
	}
	name := PlainName(ps(tk.CustomerName), 40)
	text := "Halo"
	if name != "" {
		text += " " + name
	}
	text += ", nomor antrean kamu di *" + PlainName(t.Name, 60) + "*:\n\n*" + TicketLabel(tk.Prefix, tk.Number) + "*\n\n"
	if u := TicketURL(tk.PublicToken); u != "" {
		text += "Pantau posisimu di sini:\n" + u + "\n\n"
	}
	s.waSendAsync(t.ID, *tk.Phone, text+"Kami kabari lewat WA saat giliranmu hampir tiba.", "antre:"+tk.ID)
}

func (s *Store) NotifyTicketCreatedByID(ticketID string) {
	tk, err := ScanTicket(s.DB.QueryRow(`SELECT `+ticketCols+` FROM queue_tickets WHERE id = ?`, ticketID))
	if err != nil {
		return
	}
	if t, _ := s.Tenant(tk.TenantID); t != nil {
		s.NotifyTicketCreated(t, tk)
	}
}

func (s *Store) readyWaOn(t *Tenant) bool {
	if _, _, ok := WaConfigured(); !ok {
		return false
	}
	w := s.WaSettings()
	if contains(LeftBehindTypes, t.BusinessType) {
		return w.OrderDone
	}
	return w.Queue
}

// AfterTicketStatus: WA siap diambil / dipanggil, lalu kabari yang sebentar lagi giliran.
func (s *Store) AfterTicketStatus(t *Tenant, before, tk *Ticket) {
	if t == nil || tk == nil {
		return
	}
	if tk.Status == "SIAP" && (before == nil || before.Status != "SIAP") && tk.Phone != nil && *tk.Phone != "" && s.readyWaOn(t) {
		if !(tk.SaleID != nil && contains(OrderStatusTypes, t.BusinessType)) {
			what := "Pesanan kamu sudah siap"
			switch t.BusinessType {
			case "BENGKEL":
				what = "Kendaraan sudah selesai"
				if tk.VehiclePlate != nil && *tk.VehiclePlate != "" {
					what = "Kendaraan " + *tk.VehiclePlate + " sudah selesai"
				}
			case "LAUNDRY":
				what = "Cucian kamu sudah selesai"
			}
			s.waSendAsync(t.ID, *tk.Phone, what+" dan bisa diambil.\nNomor: *"+TicketLabel(tk.Prefix, tk.Number)+"*\n\n"+PlainName(t.Name, 60), "siap:"+tk.ID)
		}
	}
	if !s.waQueueOn() {
		return
	}
	if tk.Status == "DIPANGGIL" && tk.Phone != nil && *tk.Phone != "" {
		where := " ke petugas"
		if c := PlainName(ps(tk.Counter), 30); c != "" {
			where = " ke *" + c + "*"
		}
		var calledMs int64
		if tk.CalledAt != nil {
			calledMs = tk.CalledAt.UnixMilli()
		}
		s.waSendAsync(t.ID, *tk.Phone, "Nomor *"+TicketLabel(tk.Prefix, tk.Number)+"*, sekarang giliranmu. Silakan"+where+".\n\n"+PlainName(t.Name, 60),
			"panggil:"+tk.ID+":"+strconv.FormatInt(calledMs, 10))
	}
	switch tk.Status {
	case "DIPANGGIL", "DIPROSES", "SELESAI", "LEWAT", "BATAL", "SIAP":
		s.notifyAhead(t, tk.Day)
	}
}

func (s *Store) notifyAhead(t *Tenant, day string) {
	settings := s.QueueSettingsOf(t)
	if settings.NotifyAhead <= 0 {
		return
	}
	waiting := s.ticketsWhere(`tenant_id = ? AND day = ? AND status = 'MENUNGGU'`+arrivalOrder, t.ID, day)
	groups := map[string][]*Ticket{}
	var order []string
	for _, w := range waiting {
		k := ps(w.Service)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], w)
	}
	for _, k := range order {
		g := groups[k]
		if len(g) > settings.NotifyAhead {
			g = g[:settings.NotifyAhead]
		}
		for i, w := range g {
			if w.NotifiedAhead || w.Phone == nil || *w.Phone == "" {
				continue
			}
			_, _ = s.DB.Exec(`UPDATE queue_tickets SET notified_ahead = 1 WHERE id = ?`, w.ID)
			left := "tinggal " + itoa(i) + " nomor lagi"
			if i == 0 {
				left = "kamu berikutnya"
			}
			text := "Sebentar lagi giliranmu di *" + PlainName(t.Name, 60) + "* (" + left + ").\nNomor: *" + TicketLabel(w.Prefix, w.Number) + "*"
			if u := TicketURL(w.PublicToken); u != "" {
				text += "\n\n" + u
			}
			s.waSendAsync(t.ID, *w.Phone, text+"\n\nMohon sudah berada di lokasi.", "dekat:"+w.ID)
		}
	}
}
