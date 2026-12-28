package server

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan lib/api.ts dan lib/app-version.ts: autentikasi token aplikasi, izin, format error JSON seragam.
// Error: { "error": { "code": "...", "message": "..." } }

const (
	failedPerIP      = 30  // percobaan token salah per IP per menit
	requestsPerToken = 120 // permintaan per token per menit
	MaxJSONBytes     = 2_000_000
	UpdateMessage    = "Aplikasi perlu diperbarui. Unduh versi terbaru lewat menu Unduh di web, lalu buka lagi. Transaksi yang belum terkirim tetap aman."
)

func apiError(c *gin.Context, status int, code, message string) {
	if isAppRequest(c) {
		// Aplikasi HP (Google Play): pesan batas paket tanpa ajakan naik paket. Web tetap memakai pesan lengkap.
		message = core.AppSafeMessage(message)
	}
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

// APIAuth: hasil autentikasi permintaan aplikasi.
type APIAuth struct {
	User           *core.CurrentUser
	TokenID        string
	TokenKind      string
	TokenCreatedAt time.Time
}

func minAppBuild() int {
	n, err := strconv.Atoi(os.Getenv("MIN_APP_BUILD"))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func appBuildOf(c *gin.Context) int {
	n, err := strconv.Atoi(c.GetHeader("X-App-Build"))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// isAppRequest: permintaan dari aplikasi HP, yaitu membawa token perangkat (Authorization: Bearer) atau header
// X-App-Build. Web memakai cookie sesi tanpa keduanya.
func isAppRequest(c *gin.Context) bool {
	return appBuildOf(c) > 0 || bearerRe.MatchString(c.GetHeader("Authorization"))
}

// isPlayStoreApp: aplikasi versi Google Play, yang mengirim header X-App-Store: play. APK unduhan web memakai nomor
// build yang sama tapi tidak mengirim header ini.
func isPlayStoreApp(c *gin.Context) bool {
	return strings.EqualFold(strings.TrimSpace(c.GetHeader("X-App-Store")), "play")
}

func updateRequired(c *gin.Context) bool {
	min := minAppBuild()
	return min > 0 && appBuildOf(c) < min
}

func appVersionInfo(c *gin.Context) gin.H {
	appURL := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_URL")), "/")
	return gin.H{"minBuild": minAppBuild(), "updateRequired": updateRequired(c), "downloadUrl": appURL + "/unduh"}
}

var (
	bearerRe      = regexp.MustCompile(`(?i)^Bearer\s+(\S+)$`)
	alwaysAllowed = regexp.MustCompile(`^/api/v1/(me|auth/)`)
	lockedAllowed = regexp.MustCompile(`^/api/v1/(me|auth/|billing)`)
)

// authenticate memeriksa token Bearer. permission kosong = tanpa cek izin. Mengembalikan nil bila sudah dibalas error.
func (s *Server) authenticate(c *gin.Context, permission string) *APIAuth {
	ip := clientIP(c)
	failedKey := "api:failed:" + ip
	if s.limit.Limited(failedKey, failedPerIP, time.Minute) {
		c.Header("Retry-After", "60")
		apiError(c, 429, "rate_limited", "Terlalu banyak percobaan gagal. Coba lagi nanti.")
		return nil
	}
	unauthorized := func(msg string) *APIAuth {
		s.limit.Hit(failedKey, failedPerIP, time.Minute)
		apiError(c, 401, "unauthorized", msg)
		return nil
	}
	m := bearerRe.FindStringSubmatch(c.GetHeader("Authorization"))
	if m == nil {
		if ck, err := c.Cookie(core.SessionCookie); err == nil && ck != "" {
			return s.authenticateSession(c, ck, permission, unauthorized)
		}
		return unauthorized("Kirim token di header Authorization: Bearer <token>.")
	}
	var id, tenantID, userID, kind string
	var pv sql.NullString
	var expires, created int64
	var revoked, lastUsed sql.NullInt64
	now := core.Now()
	hash := core.HashAPIToken(m[1])
	var x *core.Session
	var err, errSession error
	// Token dan pemiliknya dibaca bersamaan (satu perjalanan ke database, bukan enam berurutan).
	core.Par(func() {
		err = s.db.QueryRow(`SELECT id, tenant_id, user_id, kind, password_version, expires_at, revoked_at, last_used_at, created_at
		FROM api_tokens WHERE token_hash = ?`, hash).Scan(&id, &tenantID, &userID, &kind, &pv, &expires, &revoked, &lastUsed, &created)
	}, func() { x, errSession = s.store.LoadTokenSession(hash, now) })
	if err != nil || revoked.Valid || expires <= now.Unix() {
		return unauthorized("Token tidak valid, sudah dicabut, atau kedaluwarsa.")
	}
	if kind != "DEVICE" {
		return unauthorized("Token ini sudah tidak berlaku. Masuk lewat aplikasi HP.")
	}
	if errSession != nil || x == nil || x.User.ID != userID || x.User.TenantID != tenantID {
		return unauthorized("Akun pemilik token tidak aktif atau toko ditangguhkan.")
	}
	u := x.User
	c.Set(sessionTenants, []*core.Tenant{x.Tenant, x.Company})
	if pv.String != core.PasswordVersion(x.Hash) {
		return unauthorized("Password sudah diganti. Silakan login ulang di aplikasi.")
	}
	if ok, retry := s.limit.Hit("api:token:"+id, requestsPerToken, time.Minute); !ok {
		c.Header("Retry-After", itoa(retry))
		apiError(c, 429, "rate_limited", "Terlalu banyak permintaan. Coba lagi sebentar lagi.")
		return nil
	}
	// Catat pemakaian terakhir paling sering sekali per menit; perpanjang token perangkat ke 30 hari (paling sering sekali sehari).
	ttl := int64(core.DeviceTokenTTL.Seconds())
	extend := expires-now.Unix() < ttl-24*3600
	if extend || !lastUsed.Valid || now.Unix()-lastUsed.Int64 > 60 {
		// Di latar belakang: jawaban ke aplikasi tidak menunggu catatan ini.
		go func() {
			if extend {
				_, _ = s.db.Exec(`UPDATE api_tokens SET last_used_at = ?, expires_at = ? WHERE id = ? AND revoked_at IS NULL`, now.Unix(), now.Unix()+ttl, id)
			} else {
				_, _ = s.db.Exec(`UPDATE api_tokens SET last_used_at = ? WHERE id = ?`, now.Unix(), id)
			}
		}()
	}
	path := c.Request.URL.Path
	salesPost := (path == "/api/v1/sales" || path == "/api/v1/sales/with-units") && c.Request.Method == http.MethodPost
	if updateRequired(c) && !alwaysAllowed.MatchString(path) && !salesPost {
		apiError(c, 426, "update_required", UpdateMessage)
		return nil
	}
	if permission != "" && !core.UserCan(u, permission) {
		apiError(c, 403, "forbidden", "Kamu tidak punya izin untuk aksi ini.")
		return nil
	}
	if u.Locked && !lockedAllowed.MatchString(path) && !salesPost {
		apiError(c, 403, "subscription_locked", core.SeatLockedMessage)
		return nil
	}
	return &APIAuth{User: u, TokenID: id, TokenKind: kind, TokenCreatedAt: time.Unix(created, 0)}
}

// readJSON membaca body JSON (maks. 2 MB). ok=false bila tidak valid atau terlalu besar.
func readJSON(c *gin.Context, dst any) bool {
	if c.Request.ContentLength > MaxJSONBytes {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, MaxJSONBytes+1))
	if err != nil || len(body) > MaxJSONBytes {
		return false
	}
	return json.Unmarshal(body, dst) == nil
}

func parseLimit(raw string, fallback, max int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return fallback
	}
	if n > max {
		return max
	}
	return n
}

func parseOffset(raw string) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0
	}
	if n > 100_000 {
		return 100_000
	}
	return n
}
