package server

import (
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Super Admin › Upload media sosial (web): status, daftar channel Buffer, tanda tangan upload, dan buat draft.

func (s *Server) socialGuard(c *gin.Context, action string) *APIAuth {
	a := s.authenticate(c, core.PermPlatformManage)
	if a == nil {
		return nil
	}
	max := 20
	if action == "draft" {
		max = 5
	}
	if ok, _ := s.limit.Hit("sosmed:"+action+":"+a.User.ID+":"+clientIP(c), max, time.Minute); !ok {
		apiError(c, 429, "rate_limited", "Terlalu banyak permintaan. Coba lagi sebentar.")
		return nil
	}
	return a
}

func (s *Server) socialStatus(c *gin.Context) {
	if s.authenticate(c, core.PermPlatformManage) == nil {
		return
	}
	c.JSON(200, core.SocialStatus())
}

func (s *Server) socialChannels(c *gin.Context) {
	if s.socialGuard(c, "channels") == nil {
		return
	}
	chs, err := core.ListSocialChannels()
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"channels": chs})
}

func (s *Server) socialSignature(c *gin.Context) {
	if s.socialGuard(c, "signature") == nil {
		return
	}
	f := s.webBody(c)
	sig, err := core.SocialUploadSignature(f["mediaType"])
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"upload": sig})
}

func (s *Server) socialDraft(c *gin.Context) {
	if s.socialGuard(c, "draft") == nil {
		return
	}
	f := s.webBody(c)
	msg, err := core.CreateSocialDraft(f["url"], f["channelId"], f["caption"])
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": msg})
}
