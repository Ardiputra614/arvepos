package server

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Sesi browser (web React): cookie pos_session HttpOnly + Secure + SameSite=Lax, JWT HS256 yang sama dengan versi Next.js
// (pengguna tidak perlu login ulang saat pindah). Permintaan yang mengubah data wajib dari situs ini sendiri (cek Origin)
// dan membawa header X-Requested-With, jadi form dari situs lain tidak bisa memakai cookie (CSRF).

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// sameOrigin: Origin (atau Referer) harus sama dengan host permintaan / APP_URL.
func sameOrigin(c *gin.Context) bool {
	src := c.GetHeader("Origin")
	if src == "" || src == "null" {
		src = c.GetHeader("Referer")
	}
	if src == "" {
		return c.GetHeader("Sec-Fetch-Site") == "same-origin"
	}
	u, err := url.Parse(src)
	if err != nil || u.Host == "" {
		return false
	}
	host := forwardedHeader(c, "X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	if strings.EqualFold(u.Host, host) {
		return true
	}
	if app, err := url.Parse(core.AppURL()); err == nil && app.Host != "" && strings.EqualFold(u.Host, app.Host) {
		return true
	}
	return false
}

func (s *Server) authenticateSession(c *gin.Context, token, permission string, unauthorized func(string) *APIAuth) *APIAuth {
	now := core.Now()
	p, err := core.VerifySession(s.secret, token, now)
	if err != nil {
		s.clearSessionCookie(c)
		return unauthorized("Sesi berakhir, silakan login kembali.")
	}
	if !safeMethod(c.Request.Method) && (!sameOrigin(c) || c.GetHeader("X-Requested-With") == "") {
		apiError(c, 403, "forbidden", "Asal permintaan tidak dikenal.")
		return nil
	}
	x, err := s.store.LoadSession(p.UserID, p.TenantID, p.Jti, now)
	if err != nil || x == nil || x.Revoked || p.PV != core.PasswordVersion(x.Hash) {
		s.clearSessionCookie(c)
		return unauthorized("Sesi berakhir, silakan login kembali.")
	}
	u := x.User
	c.Set(sessionTenants, []*core.Tenant{x.Tenant, x.Company})
	if ok, retry := s.limit.Hit("web:session:"+p.Jti, 300, time.Minute); !ok {
		c.Header("Retry-After", itoa(retry))
		apiError(c, 429, "rate_limited", "Terlalu banyak permintaan. Coba lagi sebentar lagi.")
		return nil
	}
	if permission != "" && !core.UserCan(u, permission) {
		apiError(c, 403, "forbidden", "Kamu tidak punya izin untuk aksi ini.")
		return nil
	}
	path := c.Request.URL.Path
	if u.Locked && !lockedAllowed.MatchString(path) {
		apiError(c, 403, "subscription_locked", core.SeatLockedMessage)
		return nil
	}
	return &APIAuth{User: u, TokenID: p.Jti, TokenKind: "SESSION", TokenCreatedAt: time.Unix(p.Iat, 0)}
}

func secureCookie(c *gin.Context) bool {
	if strings.HasPrefix(core.AppURL(), "https://") || forwardedHeader(c, "X-Forwarded-Proto") == "https" || c.Request.TLS != nil {
		return true
	}
	return false
}

func (s *Server) setSessionCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{Name: core.SessionCookie, Value: token, Path: "/", MaxAge: int(core.SessionMaxAge.Seconds()),
		HttpOnly: true, Secure: secureCookie(c), SameSite: http.SameSiteLaxMode})
}

func (s *Server) clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{Name: core.SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secureCookie(c), SameSite: http.SameSiteLaxMode})
}
