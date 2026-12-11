package server

import (
	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// POST /api/v1/stores/:id/active: Owner menonaktifkan atau mengaktifkan kembali cabang.
func (s *Server) apiStoreActive(c *gin.Context) {
	a := s.authenticate(c, core.PermSettingsManage)
	if a == nil {
		return
	}
	var body struct {
		Active *bool `json:"active"`
	}
	if !readJSON(c, &body) || body.Active == nil {
		apiError(c, 400, "invalid_request", "Pilihan tidak valid")
		return
	}
	if err := s.store.SetBranchActive(a.User, c.Param("id"), *body.Active); err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
