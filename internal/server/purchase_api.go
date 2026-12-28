package server

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// API aplikasi HP: hutang pemasok, batch/kedaluwarsa, buku resep. Mencatat barang datang tetap dari web.

// GET /api/v1/purchases?status=due|overdue|paid&q=
func (s *Server) apiPurchases(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	s = s.reading(c)
	items, sum, err := s.store.Purchases(a.User.TenantID, c.Query("status"), c.Query("q"), parseLimit(c.Query("limit"), 200, 500))
	if err != nil {
		apiError(c, 500, "server_error", "Daftar pembelian gagal dimuat.")
		return
	}
	c.JSON(200, gin.H{"items": items, "summary": sum,
		"suppliers": s.store.Rows([]string{"id:s", "name:s"}, `SELECT id, name FROM suppliers WHERE tenant_id = ? AND active = 1 ORDER BY name ASC`, a.User.TenantID)})
}

// POST /api/v1/purchases : catat barang datang (isi sama dengan form web).
func (s *Server) apiPurchaseCreate(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	var in struct {
		core.PurchaseInput
		OfflineAt string `json:"offlineAt"`
	}
	if !readJSON(c, &in) {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	ref, at, ok := offlineHeader(c, in.OfflineAt)
	if !ok {
		return
	}
	in.PurchaseInput.ClientRef, in.PurchaseInput.OfflineAt = ref, at
	id, number, err := s.store.CreatePurchase(a.User, in.PurchaseInput)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	s.publish(a.User.TenantID, "products")
	c.JSON(201, gin.H{"ok": true, "id": id, "number": number})
}

// POST /api/v1/purchases/:id/void
func (s *Server) apiPurchaseVoid(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	if err := s.store.VoidPurchase(a.User, c.Param("id")); err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	s.publish(a.User.TenantID, "products")
	c.JSON(201, gin.H{"ok": true})
}

// POST /api/v1/batches {productId, batchNo, expiresAt, qty} : batch untuk stok yang sudah ada.
func (s *Server) apiBatchAdd(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	var m map[string]json.RawMessage
	if !readJSON(c, &m) || m == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	f := core.FormFromJSON(m)
	if err := s.store.AddBatch(a.User, f["productId"], f["batchNo"], f["expiresAt"], coerceNumber(m["qty"])); err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(201, gin.H{"ok": true})
}

// GET /api/v1/purchases/:id
func (s *Server) apiPurchase(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	s = s.reading(c)
	d, ok := s.store.PurchaseDetail(a.User.TenantID, c.Param("id"))
	if !ok {
		apiError(c, 404, "not_found", "Pembelian tidak ditemukan.")
		return
	}
	c.JSON(200, d)
}

// POST /api/v1/purchases/:id/pay {amount, method, note, fromDrawer}
func (s *Server) apiPurchasePay(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	var m map[string]json.RawMessage
	if !readJSON(c, &m) || m == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	f := core.FormFromJSON(m)
	var drawer bool
	_ = json.Unmarshal(m["fromDrawer"], &drawer)
	ref, at, ok := offlineHeader(c, f["offlineAt"])
	if !ok {
		return
	}
	left, err := s.store.PayPayableRef(a.User, c.Param("id"), coerceNumber(m["amount"]), f["method"], f["note"], drawer, ref, at)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(201, gin.H{"ok": true, "remaining": left, "paidOff": left == 0})
}

// GET /api/v1/batches?filter=expired|30|90&q=
func (s *Server) apiBatches(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	s = s.reading(c)
	items, sum, err := s.store.Batches(a.User.TenantID, c.Query("filter"), c.Query("q"))
	if err != nil {
		apiError(c, 500, "server_error", "Daftar batch gagal dimuat.")
		return
	}
	c.JSON(200, gin.H{"items": items, "summary": sum})
}

// POST /api/v1/batches/:id/dispose {reason}
func (s *Server) apiBatchDispose(c *gin.Context) {
	a := s.authenticate(c, core.PermStockManage)
	if a == nil {
		return
	}
	var m map[string]json.RawMessage
	if !readJSON(c, &m) || m == nil {
		m = map[string]json.RawMessage{}
	}
	if err := s.store.DisposeBatchReplay(a.User, c.Param("id"), core.FormFromJSON(m)["reason"], strings.TrimSpace(c.GetHeader("Idempotency-Key")) != ""); err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	s.publish(a.User.TenantID, "products")
	c.JSON(201, gin.H{"ok": true})
}

// GET /api/v1/rx?q= : buku resep.
func (s *Server) apiRx(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesView)
	if a == nil {
		return
	}
	s = s.reading(c)
	c.JSON(200, gin.H{"items": s.store.PrescriptionSales(a.User.TenantID, c.Query("q"), parseLimit(c.Query("limit"), 200, 500))})
}

// GET /api/v1/rx-products : id produk (termasuk varian) yang wajib resep. Disimpan HP saat sinkron katalog supaya
// kasir offline tetap meminta data resep.
func (s *Server) apiRxProducts(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	s = s.reading(c)
	ids := []string{}
	for _, r := range s.store.Rows([]string{"id:s"}, `SELECT id FROM products WHERE tenant_id = ? AND deleted_at IS NULL AND drug_class IN ('KERAS', 'PSIKOTROPIKA', 'NARKOTIKA')`, a.User.TenantID) {
		if id, ok := r["id"].(string); ok {
			ids = append(ids, id)
		}
	}
	c.JSON(200, gin.H{"ids": ids})
}

// offlineHeader membaca kunci unik (Idempotency-Key) dan waktu offline (offlineAt, RFC3339) kiriman dari HP.
func offlineHeader(c *gin.Context, rawAt string) (ref string, at *time.Time, ok bool) {
	ref = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if rawAt = strings.TrimSpace(rawAt); rawAt != "" {
		t, err := time.Parse(time.RFC3339, rawAt)
		if err != nil {
			apiError(c, 422, "rejected", "Waktu kiriman offline tidak valid")
			return "", nil, false
		}
		at = &t
	}
	return ref, at, true
}
