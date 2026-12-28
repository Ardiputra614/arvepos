package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/queue/{route,next,[id],[id]/ticket}.

func (s *Server) apiQueueBoard(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	s = s.reading(c)
	b, err := s.store.BoardFor(a.User.TenantID, core.Now())
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	labels := map[string]string{}
	for _, st := range core.QueueStatuses {
		labels[st] = core.StatusLabel(b["businessType"].(string), st)
	}
	b["labels"] = labels
	c.JSON(200, b)
}

// optTrim: string opsional yang di-trim dengan batas panjang (seperti z.string().trim().max(n).optional()).
func optTrim(m map[string]json.RawMessage, key string, max int) (*string, bool) {
	v, has := m[key]
	if !has {
		return nil, true
	}
	var s string
	if json.Unmarshal(v, &s) != nil || string(v) == "null" {
		return nil, false
	}
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return nil, false
	}
	return &s, true
}

// bodyObject: body JSON objek; body kosong atau tidak sah dianggap {} (seperti readJson(req) ?? {}).
func bodyObject(c *gin.Context) (map[string]json.RawMessage, bool) {
	var raw json.RawMessage
	if !readJSON(c, &raw) || string(raw) == "null" {
		return map[string]json.RawMessage{}, true
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil, false
	}
	return m, true
}

var ticketFieldMsg = map[string]string{
	"customerName": "Nama maksimal 60 karakter", "phone": "Nomor HP maksimal 20 karakter", "note": "Catatan maksimal 200 karakter",
	"vehiclePlate": "Nomor polisi maksimal 15 karakter", "staff": "Nama petugas maksimal 40 karakter", "service": "Nama layanan maksimal 40 karakter",
}

func (s *Server) apiQueueTake(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	// Body kosong atau JSON tidak sah dianggap {} (readJson(req) ?? {}); selain itu divalidasi seperti zod.
	var body any = map[string]any{}
	var raw json.RawMessage
	if readJSON(c, &raw) && string(raw) != "null" {
		var x any
		if json.Unmarshal(raw, &x) == nil {
			body = x
		}
	}
	parsed, issue := core.Parse(core.TicketInputSchema, body)
	if issue != nil {
		apiError(c, 422, "rejected", issue.Message)
		return
	}
	pm := parsed.(map[string]any)
	var in core.TicketInput
	for key, dst := range map[string]**string{"customerName": &in.CustomerName, "phone": &in.Phone, "note": &in.Note,
		"vehiclePlate": &in.VehiclePlate, "staff": &in.Staff, "service": &in.Service} {
		if v, ok := pm[key].(string); ok {
			*dst = &v
		}
	}
	in.Kiosk, _ = pm["kiosk"].(bool)
	t, tenant, err := s.store.TakeTicket(a.User, in)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	s.afterTicketCreated(tenant, t)
	c.JSON(201, gin.H{"ok": true, "message": "Nomor " + core.TicketLabel(t.Prefix, t.Number) + " dibuat", "ticket": core.TicketJSON(t)})
}

func (s *Server) apiQueueNext(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	m, _ := bodyObject(c)
	str := func(k string) string {
		var v string
		if raw, ok := m[k]; ok && json.Unmarshal(raw, &v) == nil {
			return strings.TrimSpace(v)
		}
		return ""
	}
	before, t, tenant, msg, err := s.store.CallNext(a.User, str("counter"), str("staff"), str("service"))
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	s.afterTicketStatus(tenant, before, t)
	c.JSON(200, gin.H{"ok": true, "message": msg, "ticket": core.TicketJSON(t)})
}

func (s *Server) apiQueueSet(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	bad := func() { apiError(c, 422, "rejected", "Aksi antrean tidak dikenal") }
	m, ok := bodyObject(c)
	if !ok {
		bad()
		return
	}
	var action string
	if v, has := m["action"]; !has || json.Unmarshal(v, &action) != nil {
		bad()
		return
	}
	counter, ok1 := optTrim(m, "counter", 30)
	staff, ok2 := optTrim(m, "staff", 40)
	if !ok1 || !ok2 {
		bad()
		return
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	before, t, tenant, msg, err := s.store.SetTicket(a.User, c.Param("id"), action, deref(counter), deref(staff))
	if err != nil {
		code := 422
		if err == core.ErrTicketNotFound {
			code = 404
		}
		apiError(c, code, "rejected", err.Error())
		return
	}
	s.afterTicketStatus(tenant, before, t)
	c.JSON(200, gin.H{"ok": true, "message": msg, "ticket": core.TicketJSON(t)})
}

func (s *Server) apiQueueTicketPrint(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	t := s.store.TicketByID(a.User.TenantID, c.Param("id"))
	if t == nil {
		apiError(c, 404, "not_found", "Tiket tidak ditemukan.")
		return
	}
	width := 58
	if f, err := strconv.ParseFloat(strings.TrimSpace(c.Query("width")), 64); err == nil && f == 80 {
		width = 80
	}
	tenant, err := s.store.Tenant(t.TenantID)
	if err != nil || tenant == nil {
		apiError(c, 404, "not_found", "Tiket tidak ditemukan.")
		return
	}
	var lines []string
	for _, p := range []*string{t.CustomerName, t.VehiclePlate, t.Staff} {
		if p != nil && *p != "" {
			lines = append(lines, *p)
		}
	}
	bytes := core.BuildQueueTicket(core.QueueTicketPrint{ShopName: tenant.Name, Label: core.TicketLabel(t.Prefix, t.Number), Lines: lines, DateText: core.FormatDateTime(t.CreatedAt)}, width)
	c.Header("Cache-Control", "no-store")
	c.Data(200, "application/octet-stream", bytes)
}

// Hook WA + realtime setelah tiket dibuat / berubah status (diisi di tahap WA/realtime).
// afterTicketCreated / afterTicketStatus: WA ke pelanggan (di latar belakang) dan sinyal realtime ke layar yang terbuka.
func (s *Server) afterTicketCreated(tenant *core.Tenant, t *core.Ticket) {
	s.publish(tenant.ID, "queue")
	s.store.NotifyTicketCreated(tenant, t)
}

func (s *Server) afterTicketStatus(tenant *core.Tenant, before, after *core.Ticket) {
	s.publish(tenant.ID, "queue")
	if after.SaleID != nil {
		s.publish(tenant.ID, "sales")
	}
	s.store.AfterTicketStatus(tenant, before, after)
}
