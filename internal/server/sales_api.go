package server

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/sales/route.ts.

func (s *Server) apiSalesList(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesView)
	if a == nil {
		return
	}
	s = s.reading(c)
	limit := parseLimit(c.Query("limit"), 50, 200)
	where, args := `tenant_id = ?`, []any{a.User.TenantID}
	if a.User.Role == "CASHIER" {
		where += ` AND cashier_id = ?`
		args = append(args, a.User.ID)
	}
	// Kursor ?before=<waktu ISO>_<nomor invoice> dari nextBefore halaman sebelumnya.
	if raw := c.Query("before"); raw != "" {
		sep := strings.Index(raw, "_")
		var at time.Time
		var err error
		if sep >= 0 {
			at, err = time.Parse(time.RFC3339Nano, raw[:sep])
		}
		if sep < 0 || err != nil || raw[sep+1:] == "" {
			apiError(c, 400, "invalid_request", "Parameter before tidak valid. Pakai nilai nextBefore dari balasan sebelumnya.")
			return
		}
		where += ` AND (created_at < ? OR (created_at = ? AND number < ?))`
		args = append(args, at.Unix(), at.Unix(), raw[sep+1:])
	}
	args = append(args, limit)
	rows, err := s.db.Query(`SELECT id, number, status, payment_method, payment_bank, payment_ref, total, cashier_id, customer_id, order_status,
		vehicle_plate, created_at FROM sales WHERE `+where+` ORDER BY created_at DESC, number DESC LIMIT ?`, args...)
	if err != nil {
		apiError(c, 500, "internal", "Data gagal dimuat.")
		return
	}
	defer rows.Close()
	type sale struct {
		ID            string      `json:"id"`
		Number        string      `json:"number"`
		Status        string      `json:"status"`
		PaymentMethod string      `json:"paymentMethod"`
		PaymentBank   *string     `json:"paymentBank"`
		PaymentRef    *string     `json:"paymentRef"`
		Total         int64       `json:"total"`
		CashierID     string      `json:"cashierId"`
		CustomerID    *string     `json:"customerId"`
		OrderStatus   *string     `json:"orderStatus"`
		VehiclePlate  *string     `json:"vehiclePlate"`
		CreatedAt     core.JSTime `json:"createdAt"`
	}
	items := []sale{}
	for rows.Next() {
		var x sale
		var at int64
		if rows.Scan(&x.ID, &x.Number, &x.Status, &x.PaymentMethod, &x.PaymentBank, &x.PaymentRef, &x.Total, &x.CashierID, &x.CustomerID,
			&x.OrderStatus, &x.VehiclePlate, &at) == nil {
			x.CreatedAt = core.JSTime(time.Unix(at, 0))
			items = append(items, x)
		}
	}
	var next any
	if len(items) == limit && limit > 0 {
		last := items[len(items)-1]
		b, _ := last.CreatedAt.MarshalJSON()
		next = strings.Trim(string(b), `"`) + "_" + last.Number
	}
	c.JSON(200, gin.H{"items": items, "nextBefore": next})
}

func (s *Server) apiCheckout(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	var raw map[string]json.RawMessage
	if !readJSON(c, &raw) || raw == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	var in core.CheckoutInput
	b, _ := json.Marshal(raw)
	if err := json.Unmarshal(b, &in); err != nil {
		apiError(c, 422, "rejected", "Data transaksi tidak valid.")
		return
	}
	// Idempotency-Key melindungi dari transaksi ganda saat aplikasi mengulang permintaan karena koneksi putus.
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" && in.ClientRef != nil {
		key = *in.ClientRef
	}
	// Diperiksa dari hasil baca, bukan nama kunci mentah: encoding/json tidak membedakan huruf besar, jadi "Offline"
	// juga terbaca sebagai offline dan harus ikut aturan yang sama.
	if in.Offline != nil {
		if a.TokenKind != "DEVICE" {
			apiError(c, 400, "invalid_request", "Penjualan offline hanya bisa dikirim dari aplikasi kasir.")
			return
		}
		if key == "" {
			apiError(c, 400, "invalid_request", "Penjualan offline wajib memakai header Idempotency-Key.")
			return
		}
	}
	// Akun di luar kuota pengguna hanya boleh mengirim transaksi offline yang dibuat sebelum paket turun
	// (dan setelah login aplikasi di HP ini).
	if a.User.Locked {
		ok := false
		if in.Offline != nil {
			at, err := time.Parse(time.RFC3339Nano, in.Offline.CreatedAt)
			company, _ := s.store.CompanyOf(a.User.TenantID)
			if err == nil && company != nil {
				since := core.AccessOf(company, core.Now()).FreeSince
				loginAt := a.TokenCreatedAt.Add(-10 * time.Minute)
				ok = since != nil && at.Before(*since) && !at.Before(loginAt)
			}
		}
		if !ok {
			apiError(c, 403, "subscription_locked", core.SeatLockedMessage)
			return
		}
	}
	if key != "" {
		in.ClientRef = &key
	} else {
		in.ClientRef = nil
	}
	since := a.TokenCreatedAt
	res, err := s.store.Checkout(a.User, in, &since)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	var queue any
	if res.Queue != nil {
		queue = res.Queue
	}
	out := gin.H{"saleId": res.SaleID, "number": res.Number, "total": res.Total, "queue": queue}
	if res.Replayed {
		out["replayed"] = true
		c.Header("Idempotent-Replayed", "true")
		c.JSON(200, out)
		return
	}
	s.afterCheckout(a.User.TenantID, res)
	c.JSON(201, out)
}

// afterCheckout: WA nomor antrean dan kabar realtime setelah transaksi tersimpan.
func (s *Server) afterCheckout(tenantID string, res *core.CheckoutResult) {
	if res.CreatedTicketID != "" {
		s.store.NotifyTicketCreatedByID(res.CreatedTicketID)
		s.publish(tenantID, "queue")
	}
	s.publish(tenantID, "sales")
}
