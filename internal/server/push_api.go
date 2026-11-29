package server

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Push notifikasi.
//
// Aplikasi HP (token perangkat):
//	GET    /api/v1/push/config            → {enabled, firebase:{apiKey,appId,messagingSenderId,projectId}, topics}
//	GET    /api/v1/push/devices?token=…   → {registered, muted}
//	POST   /api/v1/push/devices           {token, muted[], deviceName}
//	PATCH  /api/v1/push/devices           {token, muted[]}
//	DELETE /api/v1/push/devices?token=…
//	POST   /api/v1/push/test              → kirim tes ke perangkat sendiri
//
// Browser Super Admin (sesi cookie + Origin + X-Requested-With):
//	GET/POST/PATCH/DELETE /api/admin/push, POST /api/admin/push/test

type pushBody struct {
	Token      string   `json:"token"`
	Muted      []string `json:"muted"`
	DeviceName string   `json:"deviceName"`
	// Web Push
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (s *Server) appAuth(c *gin.Context) *APIAuth {
	a := s.authenticate(c, "")
	if a == nil {
		return nil
	}
	if a.TokenKind != "DEVICE" {
		apiError(c, 400, "invalid_request", "Notifikasi HP hanya untuk login dari aplikasi.")
		return nil
	}
	return a
}

func (s *Server) apiPushConfig(c *gin.Context) {
	a := s.appAuth(c)
	if a == nil {
		return
	}
	cfg := core.FirebaseClientConfig()
	out := gin.H{"enabled": cfg != nil, "topics": core.PushTopicsFor(a.User.Role)}
	if cfg != nil {
		out["firebase"] = cfg
	}
	c.JSON(200, out)
}

func (s *Server) apiPushDeviceGet(c *gin.Context) {
	a := s.appAuth(c)
	if a == nil {
		return
	}
	muted, ok := s.store.PushDevice(a.User.ID, c.Query("token"))
	c.JSON(200, gin.H{"registered": ok, "muted": muted})
}

func (s *Server) apiPushDeviceSave(c *gin.Context) {
	a := s.appAuth(c)
	if a == nil {
		return
	}
	if ok, retry := s.limit.Hit("push:reg:"+a.User.ID, 30, time.Hour); !ok {
		c.Header("Retry-After", itoa(retry))
		apiError(c, 429, "rate_limited", "Terlalu banyak permintaan. Coba lagi nanti.")
		return
	}
	var b pushBody
	if !readJSON(c, &b) {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	if c.Request.Method == "PATCH" {
		if !s.store.SetPushMuted(a.User, b.Token, b.Muted) {
			apiError(c, 404, "not_found", "Perangkat belum terdaftar untuk notifikasi.")
			return
		}
		c.JSON(200, gin.H{"ok": true})
		return
	}
	if !core.FCMReady() {
		apiError(c, 409, "push_disabled", "Notifikasi HP belum diaktifkan di server.")
		return
	}
	var name *string
	if n := core.PlainName(b.DeviceName, 60); n != "" {
		name = &n
	}
	tok := a.TokenID
	if err := s.store.RegisterPushDevice(a.User, &tok, "FCM", b.Token, nil, name, b.Muted); err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) apiPushDeviceDelete(c *gin.Context) {
	a := s.authenticate(c, "") // juga saat token hampir dicabut (logout)
	if a == nil {
		return
	}
	s.store.UnregisterPushDevice(a.User.ID, c.Query("token"))
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) apiPushTest(c *gin.Context) {
	a := s.appAuth(c)
	if a == nil {
		return
	}
	s.pushTest(c, a)
}

func (s *Server) pushTest(c *gin.Context, a *APIAuth) {
	if ok, retry := s.limit.Hit("push:test:"+a.User.ID, 5, 10*time.Minute); !ok {
		c.Header("Retry-After", itoa(retry))
		apiError(c, 429, "rate_limited", "Tunggu sebentar sebelum mengirim tes lagi.")
		return
	}
	screen := "notifications"
	if a.User.Role == "SUPERADMIN" {
		screen = "/admin"
	}
	n := s.store.PushToUser(a.User.ID, core.PushMsg{Topic: "test", Title: "Tes notifikasi", Body: "Notifikasi sudah aktif di perangkat ini.", Screen: screen, Tag: "tes"})
	if n == 0 {
		apiError(c, 404, "not_found", "Belum ada perangkat yang aktif untuk notifikasi.")
		return
	}
	c.JSON(200, gin.H{"ok": true, "devices": n})
}

// ---------- Browser Super Admin ----------

func (s *Server) adminPushAuth(c *gin.Context) *APIAuth {
	a := s.authenticate(c, core.PermPlatformManage)
	if a == nil {
		return nil
	}
	if a.TokenKind != "SESSION" {
		apiError(c, 403, "forbidden", "Hanya dari halaman Super Admin.")
		return nil
	}
	return a
}

func (s *Server) adminPushGet(c *gin.Context) {
	a := s.adminPushAuth(c)
	if a == nil {
		return
	}
	muted, ok := s.store.PushDevice(a.User.ID, c.Query("endpoint"))
	c.JSON(200, gin.H{"vapidKey": core.VapidPublicKey(), "registered": ok, "muted": muted, "topics": core.PushTopicsFor(a.User.Role)})
}

func (s *Server) adminPushSave(c *gin.Context) {
	a := s.adminPushAuth(c)
	if a == nil {
		return
	}
	if ok, retry := s.limit.Hit("push:reg:"+a.User.ID, 30, time.Hour); !ok {
		c.Header("Retry-After", itoa(retry))
		apiError(c, 429, "rate_limited", "Terlalu banyak permintaan. Coba lagi nanti.")
		return
	}
	var b pushBody
	if !readJSON(c, &b) {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	if c.Request.Method == "PATCH" {
		if !s.store.SetPushMuted(a.User, b.Endpoint, b.Muted) {
			apiError(c, 404, "not_found", "Browser ini belum terdaftar untuk notifikasi.")
			return
		}
		c.JSON(200, gin.H{"ok": true})
		return
	}
	if core.VapidPublicKey() == "" {
		apiError(c, 409, "push_disabled", "Notifikasi browser belum diaktifkan di server (VAPID_PUBLIC_KEY/VAPID_PRIVATE_KEY).")
		return
	}
	if !core.ValidWebSubscription(b.Endpoint, b.Keys.P256dh, b.Keys.Auth) {
		apiError(c, 422, "rejected", "Langganan notifikasi browser tidak valid.")
		return
	}
	keys := `{"p256dh":"` + strings.TrimRight(b.Keys.P256dh, "=") + `","auth":"` + strings.TrimRight(b.Keys.Auth, "=") + `"}`
	name := core.PlainName(c.GetHeader("User-Agent"), 60)
	if err := s.store.RegisterPushDevice(a.User, nil, "WEB", b.Endpoint, &keys, &name, b.Muted); err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) adminPushDelete(c *gin.Context) {
	a := s.adminPushAuth(c)
	if a == nil {
		return
	}
	s.store.UnregisterPushDevice(a.User.ID, c.Query("endpoint"))
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) adminPushTest(c *gin.Context) {
	a := s.adminPushAuth(c)
	if a == nil {
		return
	}
	s.pushTest(c, a)
}
