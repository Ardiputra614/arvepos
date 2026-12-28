package server

import (
	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// apiPromos: promo toko untuk aplikasi kasir (disimpan di HP supaya promo tetap berlaku saat offline).
func (s *Server) apiPromos(c *gin.Context) {
	a := s.authenticate(c, core.PermPosUse)
	if a == nil {
		return
	}
	s = s.reading(c)
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"promos": s.store.Promos(a.User.TenantID), "pos": a.User.Pos})
}
