package server

import (
	"encoding/base64"
	"encoding/json"
	"html"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Piutang / jual tempo dan dokumen besar (nota 9,5 x 5,5 inci, surat jalan).

// GET /api/v1/receivables?status=open|paid|all&customerId=&q=
func (s *Server) apiReceivables(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesView)
	if a == nil {
		return
	}
	s = s.reading(c)
	items, sum, err := s.store.Receivables(a.User, c.Query("status"), c.Query("customerId"), c.Query("q"), parseLimit(c.Query("limit"), 200, 500))
	if err != nil {
		apiError(c, 403, "forbidden", err.Error())
		return
	}
	c.JSON(200, gin.H{"items": items, "summary": sum})
}

// GET /api/v1/receivables/:saleId: riwayat pembayaran satu nota.
func (s *Server) apiReceivablePayments(c *gin.Context) {
	a := s.authenticate(c, core.PermSalesView)
	if a == nil {
		return
	}
	s = s.reading(c)
	items, _, _ := s.store.Receivables(a.User, "all", "", "", 500)
	for _, it := range items {
		if it.SaleID == c.Param("saleId") {
			c.JSON(200, gin.H{"receivable": it, "payments": s.store.ReceivablePayments(a.User.TenantID, it.SaleID)})
			return
		}
	}
	apiError(c, 404, "not_found", "Nota tempo tidak ditemukan.")
}

// POST /api/v1/receivables/:saleId/pay {amount, method, note}
func (s *Server) apiReceivablePay(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	var m map[string]json.RawMessage
	if !readJSON(c, &m) || m == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	f := core.FormFromJSON(m)
	// Idempotency-Key: kunci unik dari HP. offlineAt: waktu uang diterima saat HP tidak tersambung.
	ref := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	var paidAt *time.Time
	if raw := f["offlineAt"]; raw != "" {
		t, perr := time.Parse(time.RFC3339, raw)
		if perr != nil {
			apiError(c, 422, "rejected", "Waktu pembayaran offline tidak valid")
			return
		}
		paidAt = &t
	}
	left, err := s.store.PayReceivableRef(a.User, c.Param("saleId"), coerceNumber(m["amount"]), f["method"], f["note"], ref, paidAt)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	s.publish(a.User.TenantID, "sales")
	c.JSON(201, gin.H{"ok": true, "remaining": left, "paidOff": left == 0})
}

// notaDoc: "nota" atau "surat-jalan" dari ?doc=, kosong bila bukan dokumen besar.
func notaDoc(c *gin.Context) string {
	switch c.Query("doc") {
	case "nota":
		return "nota"
	case "surat-jalan":
		return "surat-jalan"
	}
	return ""
}

// writeNota: ?as=text → teks polos (untuk pratinjau dan cetak browser), ?as=json → teks + byte base64, selain itu
// byte ESC/P mentah untuk dikirim langsung ke printer dot matrix.
func writeNota(c *gin.Context, d *core.ReceiptData, doc string) {
	c.Header("Cache-Control", "no-store")
	switch c.Query("as") {
	case "text":
		c.Data(200, "text/plain; charset=utf-8", []byte(core.NotaText(d, doc)))
	case "html":
		// Halaman cetak mandiri (dimuat di iframe tersembunyi lalu dicetak): tiap halaman nota = satu lembar 9,5 x 5,5 inci.
		var b strings.Builder
		b.WriteString(`<!doctype html><html lang="id"><head><meta charset="utf-8"><title>` + html.EscapeString(d.Number) + `</title><style>
@page{size:9.5in 5.5in;margin:0}
html,body{margin:0;padding:0;background:#fff;color:#000}
pre{margin:0;padding:0.18in 0.35in 0 0.45in;font:12pt/0.1667in "Courier New",Courier,monospace;height:5.5in;box-sizing:border-box;overflow:hidden;page-break-after:always;break-after:page;white-space:pre}
pre:last-child{page-break-after:auto;break-after:auto}
@media screen{body{background:#ddd}pre{background:#fff;width:9.5in;margin:12px auto;box-shadow:0 1px 4px #0003}}
</style></head><body>`)
		for _, p := range core.BuildNota(d, doc) {
			b.WriteString("<pre>" + html.EscapeString(strings.Join(p, "\n")) + "</pre>")
		}
		b.WriteString("</body></html>")
		c.Data(200, "text/html; charset=utf-8", []byte(b.String()))
	case "json":
		c.JSON(200, gin.H{"doc": doc, "text": core.NotaText(d, doc), "bytesBase64": base64.StdEncoding.EncodeToString(core.BuildNotaBytes(d, doc)), "columns": 80, "pageLines": 33})
	default:
		c.Data(200, "application/octet-stream", core.BuildNotaBytes(d, doc))
	}
}
