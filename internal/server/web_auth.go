package server

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Akun lewat web (React): masuk, keluar, daftar, lupa/reset password, verifikasi email, pindah usaha, ganti password.
// Semua POST di sini wajib dari situs sendiri (Origin) dan membawa X-Requested-With (mencegah CSRF, termasuk login CSRF).

func (s *Server) webGuard(c *gin.Context) bool {
	if !sameOrigin(c) || c.GetHeader("X-Requested-With") == "" {
		apiError(c, 403, "forbidden", "Asal permintaan tidak dikenal.")
		return false
	}
	return true
}

func (s *Server) webBody(c *gin.Context) map[string]string {
	var m map[string]json.RawMessage
	out := map[string]string{}
	if readJSON(c, &m) {
		for k, v := range core.FormFromJSON(m) {
			out[k] = v
		}
	}
	return out
}

func (s *Server) startSession(c *gin.Context, userID, tenantID, role, name, hash string) bool {
	tok, err := core.SignSession(s.secret, core.SessionPayload{UserID: userID, TenantID: tenantID, Role: role, Name: name, PV: core.PasswordVersion(hash)}, core.Now())
	if err != nil {
		apiError(c, 500, "internal", "Sesi gagal dibuat.")
		return false
	}
	s.setSessionCookie(c, tok)
	return true
}

func (s *Server) webLogin(c *gin.Context) {
	if !s.webGuard(c) {
		return
	}
	f := s.webBody(c)
	if !core.ValidEmail(f["email"]) && !core.ValidEmail(lower(f["email"])) {
		apiError(c, 422, "rejected", "Email tidak valid")
		return
	}
	if f["password"] == "" {
		apiError(c, 422, "rejected", "Password wajib diisi")
		return
	}
	u, code, msg := s.verifyCredentials(f["email"], f["password"], clientIP(c))
	if u == nil {
		apiError(c, code, "rejected", msg)
		return
	}
	s.store.TouchLogin(u.TenantID, core.Now())
	var name string
	s.db.QueryRow(`SELECT name FROM users WHERE id = ?`, u.ID).Scan(&name)
	if !s.startSession(c, u.ID, u.TenantID, u.Role, name, u.PasswordHash) {
		return
	}
	c.JSON(200, gin.H{"ok": true, "home": core.HomeFor(u.Role)})
}

func (s *Server) webLogout(c *gin.Context) {
	if !s.webGuard(c) {
		return
	}
	if ck, err := c.Cookie(core.SessionCookie); err == nil {
		if p, err := core.VerifySession(s.secret, ck, core.Now()); err == nil {
			s.store.Revoke(p, core.Now())
		}
	}
	s.clearSessionCookie(c)
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) webRegister(c *gin.Context) {
	if !s.webGuard(c) {
		return
	}
	f := s.webBody(c)
	ip := clientIP(c)
	r, err := s.store.Register(core.RegisterInput{StoreName: f["storeName"], Name: f["name"], Email: f["email"], Password: f["password"],
		BusinessType: f["businessType"], Sample: f["sample"] == "on",
		Location: core.StoreLocation{Address: f["address"], Phone: f["phone"], Province: f["provinceCode"], Regency: f["regencyCode"], District: f["districtCode"]}}, func() (bool, int) { return s.limit.Hit("register:ip:"+ip, 5, time.Hour) })
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	// Email Google untuk uji coba aplikasi Android (opsional). Gagal mendaftar penguji tidak menggagalkan pendaftaran toko.
	if te := strings.TrimSpace(f["testerEmail"]); te != "" && f["testerConsent"] == "on" {
		_ = s.store.JoinBeta(&core.CurrentUser{ID: r.UserID, TenantID: r.TenantID, Role: r.Role}, te)
	}
	if r.NeedsVerify {
		c.JSON(201, gin.H{"ok": true, "verify": true})
		return
	}
	if !s.startSession(c, r.UserID, r.TenantID, r.Role, r.Name, r.PasswordHash) {
		return
	}
	c.JSON(201, gin.H{"ok": true, "home": core.HomeFor(r.Role)})
}

func (s *Server) webSimple(c *gin.Context, fn func(f map[string]string, ip string) (string, error)) {
	if !s.webGuard(c) {
		return
	}
	msg, err := fn(s.webBody(c), clientIP(c))
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(200, gin.H{"ok": msg})
}

func (s *Server) webForgot(c *gin.Context) {
	s.webSimple(c, func(f map[string]string, ip string) (string, error) {
		return s.store.RequestPasswordReset(f["email"], s.limitFn(), ip)
	})
}

func (s *Server) webReset(c *gin.Context) {
	s.webSimple(c, func(f map[string]string, ip string) (string, error) {
		return s.store.ResetPassword(f["token"], f["password"], s.limitFn(), ip)
	})
}

func (s *Server) webResendVerify(c *gin.Context) {
	s.webSimple(c, func(f map[string]string, ip string) (string, error) {
		return s.store.ResendVerification(f["email"], s.limitFn(), ip)
	})
}

func (s *Server) webVerifyEmail(c *gin.Context) {
	s.webSimple(c, func(f map[string]string, ip string) (string, error) {
		if ok, retry := s.limit.Hit("verify-try:ip:"+ip, 20, 15*time.Minute); !ok {
			return "", core.BusinessError(waitMessage(retry))
		}
		ok, msg := s.store.VerifyEmailToken(f["token"])
		if !ok {
			return "", core.BusinessError(msg)
		}
		return msg, nil
	})
}

// webSwitch: pindah usaha. Keanggotaan diperiksa ulang lewat LoadActiveUser (tenantId dari browser tidak dipercaya).
func (s *Server) webSwitch(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	f := s.webBody(c)
	u, hash, err := s.store.LoadActiveUser(a.User.ID, f["tenantId"], core.Now())
	if err != nil || u == nil {
		apiError(c, 403, "forbidden", "Kamu tidak punya akses ke usaha itu.")
		return
	}
	if ck, err := c.Cookie(core.SessionCookie); err == nil {
		if p, err := core.VerifySession(s.secret, ck, core.Now()); err == nil {
			s.store.Revoke(p, core.Now())
		}
	}
	if !s.startSession(c, u.ID, u.TenantID, u.Role, u.Name, hash) {
		return
	}
	c.JSON(200, gin.H{"ok": true, "home": core.HomeFor(u.Role)})
}

func (s *Server) webChangePassword(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	f := s.webBody(c)
	msg, hash, err := s.store.ChangeOwnPassword(a.User, f["current"], f["password"], f["confirm"], s.limitFn())
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	if a.TokenKind == "SESSION" {
		s.startSession(c, a.User.ID, a.User.TenantID, a.User.Role, a.User.Name, hash)
	}
	c.JSON(200, gin.H{"ok": msg})
}

// webSession: profil untuk aplikasi web (sama dengan /api/v1/me), 401 bila belum masuk.
func (s *Server) webSession(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	p := s.store.APIProfile(a.User)
	p["home"] = core.HomeFor(a.User.Role)
	c.JSON(200, p)
}

func lower(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if ch >= 'A' && ch <= 'Z' {
			b[i] = ch + 32
		}
	}
	return string(b)
}
