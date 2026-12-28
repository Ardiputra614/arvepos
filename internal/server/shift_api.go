package server

import (
	"encoding/base64"
	"encoding/json"
	"strconv"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// POST /api/v1/shifts/cash: kas masuk/keluar laci kasir selama shift terbuka.
func (s *Server) apiShiftCash(c *gin.Context) {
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
	msg, err := s.store.AddCashMovement(a.User, f["type"], coerceNumber(m["amount"]), f["note"])
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	rep, _ := s.store.ShiftReportFor(a.User, "")
	out := gin.H{"ok": true, "message": msg}
	if rep != nil {
		out["report"] = rep.JSON()
	}
	c.JSON(201, out)
}

// GET /api/v1/shifts/:id/report?width=58 (id "current" = shift yang sedang dibuka): rincian dan byte ESC/POS siap cetak.
func (s *Server) apiShiftReport(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	s = s.reading(c)
	id := c.Param("id")
	if id == "current" {
		id = ""
	}
	rep, err := s.store.ShiftReportFor(a.User, id)
	if err != nil || rep == nil {
		apiError(c, 404, "not_found", "Shift tidak ditemukan.")
		return
	}
	width := paperWidth(c.Query("width"))
	c.JSON(200, gin.H{"report": rep.JSON(), "width": width,
		"escposBase64": base64.StdEncoding.EncodeToString(core.BuildShiftReport(rep, width))})
}

// GET /api/shift-report/:id?width=58&density=1: byte ESC/POS untuk web (cetak sebagai gambar atau lewat RawBT).
func (s *Server) webShiftReport(c *gin.Context) {
	u := s.optionalUser(c)
	if u == nil {
		c.String(401, "Sesi berakhir, silakan login kembali.")
		return
	}
	id := c.Param("id")
	if id == "current" {
		id = ""
	}
	rep, err := s.store.ShiftReportFor(u, id)
	if err != nil || rep == nil {
		c.String(404, "Shift tidak ditemukan")
		return
	}
	width := 80
	if n, _ := strconv.ParseFloat(c.Query("width"), 64); n == 58 {
		width = 58
	}
	density, _ := strconv.Atoi(c.Query("density"))
	noStore(c)
	c.Data(200, "application/octet-stream", core.WithDensity(core.BuildShiftReport(rep, width), density))
}
