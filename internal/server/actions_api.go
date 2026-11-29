package server

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/actions/[name]: aksi yang sama dengan web, dipanggil dengan body JSON berisi field form.

func (s *Server) apiAction(c *gin.Context) {
	name := c.Param("name")
	if !core.IsAction(name) {
		apiError(c, 404, "not_found", "Aksi tidak dikenal.")
		return
	}
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	var raw json.RawMessage
	if !readJSON(c, &raw) || !strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	ctx := core.ActionCtx{Store: s.store, User: a.User, Secret: s.secret,
		Limit: func(key string, max int, window time.Duration) (bool, int) { return s.limit.Hit(key, max, window) }}
	res, err := core.RunAction(ctx, name, core.FormFromJSON(m))
	if err != nil {
		switch e := err.(type) {
		case core.BusinessError:
			apiError(c, 422, "rejected", e.Error())
		case core.ForbiddenError:
			if e.Error() == core.SeatLockedMessage {
				apiError(c, 403, "subscription_locked", e.Error())
			} else {
				apiError(c, 403, "forbidden", e.Error())
			}
		default:
			apiError(c, 500, "internal", "Aksi gagal dijalankan. Coba lagi.")
		}
		return
	}
	out := gin.H{"ok": true}
	for k, v := range res {
		out[k] = v
	}
	c.JSON(200, out)
}
