package server

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/sales/[id]/{route,receipt,void,returns,order-status,service-info}.

func (s *Server) apiSaleDetail(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesView)
	if a == nil {
		return
	}
	id := c.Param("id")
	var number, status, method, cashier string
	var customerID *string
	var subtotal, discount, tax, service, total, paid, change, created int64
	err := s.db.QueryRow(`SELECT number, status, payment_method, subtotal, discount, tax, service_charge, total, paid, change, customer_id, created_at, cashier_id
		FROM sales WHERE id = ? AND tenant_id = ?`, id, a.User.TenantID).
		Scan(&number, &status, &method, &subtotal, &discount, &tax, &service, &total, &paid, &change, &customerID, &created, &cashier)
	if err != nil || (a.User.Role == "CASHIER" && cashier != a.User.ID) {
		apiError(c, 404, "not_found", "Penjualan tidak ditemukan.")
		return
	}
	rows, err := s.db.Query(`SELECT id, product_id, name, options, price, qty, subtotal, is_custom FROM sale_items WHERE sale_id = ? ORDER BY rowid`, id)
	if err != nil {
		apiError(c, 500, "internal", "Data gagal dimuat.")
		return
	}
	defer rows.Close()
	type item struct {
		ID        string  `json:"id"`
		ProductID *string `json:"productId"`
		Name      string  `json:"name"`
		Options   *string `json:"options"`
		Price     int64   `json:"price"`
		Qty       float64 `json:"qty"`
		Subtotal  int64   `json:"subtotal"`
		IsCustom  bool    `json:"isCustom"`
	}
	items := []item{}
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.ProductID, &it.Name, &it.Options, &it.Price, &it.Qty, &it.Subtotal, &it.IsCustom) == nil {
			items = append(items, it)
		}
	}
	c.JSON(200, gin.H{"id": id, "number": number, "status": status, "paymentMethod": method, "subtotal": subtotal, "discount": discount,
		"tax": tax, "serviceCharge": service, "total": total, "paid": paid, "change": change, "customerId": customerID, "createdAt": core.JSTime(time.Unix(created, 0)), "items": items})
}

func paperWidth(raw string) int {
	if raw == "58" {
		return 58
	}
	return 80
}

func (s *Server) apiSaleReceipt(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesView)
	if a == nil {
		return
	}
	d, err := s.store.ReceiptFor(a.User, c.Param("id"))
	if err != nil || d == nil {
		apiError(c, 404, "not_found", "Struk tidak ditemukan.")
		return
	}
	width := paperWidth(c.Query("width"))
	bytes := core.BuildReceipt(*d, width)
	if c.Query("format") == "json" {
		c.JSON(200, gin.H{"width": width, "columns": core.ColumnsFor(width), "receipt": d, "escposBase64": base64.StdEncoding.EncodeToString(bytes)})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(200, "application/octet-stream", bytes)
}

func (s *Server) apiSaleVoid(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesVoid)
	if a == nil {
		return
	}
	if err := s.store.VoidSale(a.User, c.Param("id")); err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) apiSaleReturn(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesVoid)
	if a == nil {
		return
	}
	var body struct {
		Items []struct {
			SaleItemID string   `json:"saleItemId"`
			Qty        *float64 `json:"qty"`
		} `json:"items"`
		Reason *string `json:"reason"`
	}
	if !readJSON(c, &body) {
		apiError(c, 400, "invalid_request", "Pilih barang yang dikembalikan")
		return
	}
	if len(body.Items) == 0 {
		apiError(c, 400, "invalid_request", "Pilih barang yang dikembalikan")
		return
	}
	requested := map[string]float64{}
	for _, it := range body.Items {
		if it.SaleItemID == "" || it.Qty == nil || *it.Qty <= 0 {
			apiError(c, 400, "invalid_request", "Jumlah retur tidak valid")
			return
		}
		requested[it.SaleItemID] += *it.Qty
	}
	reason := ""
	if body.Reason != nil {
		if len([]rune(*body.Reason)) > 200 {
			apiError(c, 400, "invalid_request", "Alasan retur maksimal 200 karakter")
			return
		}
		reason = *body.Reason
	}
	id, amount, err := s.store.ReturnSale(a.User, c.Param("id"), requested, reason)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(201, gin.H{"ok": true, "returnId": id, "amount": amount})
}

func (s *Server) apiOrderStatus(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	var body struct {
		Status *string `json:"status"`
	}
	if !readJSON(c, &body) || body.Status == nil {
		apiError(c, 400, "invalid_request", "Kirim status pesanan.")
		return
	}
	msg, err := s.store.SetOrderStatus(a.User, c.Param("id"), *body.Status)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	s.afterOrderStatus(a.User.TenantID, c.Param("id"), *body.Status)
	c.JSON(200, gin.H{"ok": true, "message": msg, "status": *body.Status})
}

// afterOrderStatus: WA "pesanan selesai" dan kabar realtime.
func (s *Server) afterOrderStatus(tenantID, saleID, status string) {
	if status == "SELESAI" {
		s.store.NotifyOrderDone(tenantID, saleID)
	}
	s.publish(tenantID, "queue")
	s.publish(tenantID, "sales")
}

func (s *Server) apiServiceInfo(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	var raw map[string]json.RawMessage
	if !readJSON(c, &raw) {
		apiError(c, 400, "invalid_request", "Body harus berisi vehiclePlate dan serviceWorker.")
		return
	}
	get := func(k string, max int) (string, bool) {
		v, ok := raw[k]
		if !ok || string(v) == "null" {
			return "", !ok
		}
		var s string
		if json.Unmarshal(v, &s) != nil || len([]rune(s)) > max {
			return "", false
		}
		return s, true
	}
	plate, ok1 := get("vehiclePlate", 40)
	worker, ok2 := get("serviceWorker", 120)
	if !ok1 || !ok2 {
		apiError(c, 400, "invalid_request", "Body harus berisi vehiclePlate dan serviceWorker.")
		return
	}
	msg, err := s.store.SetServiceInfo(a.User, c.Param("id"), plate, worker)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": true, "message": msg})
}
