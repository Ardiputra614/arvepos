package server

import (
	"encoding/json"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Permintaan hapus akun (syarat Google Play): dari aplikasi HP (token) dan dari halaman web /hapus-akun (sesi).
func (s *Server) apiAccountDeleteRequest(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	var body map[string]json.RawMessage
	if !readJSON(c, &body) || body == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	f := core.FormFromJSON(body)
	msg, err := s.store.RequestAccountDeletion(a.User, f["password"], f["reason"], "app", s.limitFn())
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": true, "message": msg})
}

func (s *Server) webAccountDeleteRequest(c *gin.Context) {
	if !s.webGuard(c) {
		return
	}
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	f := s.webBody(c)
	msg, err := s.store.RequestAccountDeletion(a.User, f["password"], f["reason"], "web", s.limitFn())
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": msg})
}
