package server

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/mail"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan lib/credentials.ts, lib/device-auth.ts, app/api/v1/auth/*, app/api/v1/me.

type credUser struct {
	ID, TenantID, Role, PasswordHash string
	Active                           bool
	EmailVerified                    bool
}

func mailConfigured() bool {
	return os.Getenv("SMTP_HOST") != "" && os.Getenv("SMTP_USER") != "" && os.Getenv("SMTP_PASS") != "" && os.Getenv("SMTP_FROM") != ""
}

// emailFlowsEnabled: verifikasi email dan reset password lewat email hanya aktif bila SMTP dan APP_URL terisi.
func emailFlowsEnabled() bool { return mailConfigured() && os.Getenv("APP_URL") != "" }

// verifyCredentials: aturan login yang sama untuk web dan aplikasi. Hanya percobaan GAGAL yang dihitung.
func (s *Server) verifyCredentials(emailRaw, password, ip string) (*credUser, int, string) {
	email := strings.ToLower(strings.TrimSpace(emailRaw))
	if ok, retry := s.limit.Hit("login:ip:"+ip, 30, core.LoginWindow); !ok {
		return nil, 429, waitMessage(retry)
	}
	if s.store.LoginBlocked(email, ip) {
		return nil, 429, waitMessage(int(core.LoginWindow.Seconds()))
	}
	var u credUser
	var verified sql.NullInt64
	err := s.db.QueryRow(`SELECT id, tenant_id, role, password_hash, active, email_verified_at FROM users WHERE email = ?`, email).
		Scan(&u.ID, &u.TenantID, &u.Role, &u.PasswordHash, &u.Active, &verified)
	hash := u.PasswordHash
	if err != nil {
		hash = ""
	}
	if !core.CheckPassword(hash, password) {
		s.store.LoginFailed(email, ip)
		return nil, 401, "Email atau password salah"
	}
	if !u.Active {
		return nil, 403, "Akun ini dinonaktifkan. Hubungi owner/admin toko."
	}
	var status string
	_ = s.db.QueryRow(`SELECT status FROM tenants WHERE id = ?`, u.TenantID).Scan(&status)
	if status != "active" {
		return nil, 403, "Toko ini sedang ditangguhkan. Hubungi penyedia layanan."
	}
	u.EmailVerified = verified.Valid
	if emailFlowsEnabled() && !u.EmailVerified {
		return nil, 403, "Email belum diverifikasi. Cek kotak masuk, atau kirim ulang dari halaman verifikasi."
	}
	s.store.LoginSucceeded(email, ip)
	return &u, 0, ""
}

// issueDeviceToken: token perangkat (30 hari, diperpanjang saat dipakai). Maks. 5 perangkat aktif per akun:
// login baru mencabut perangkat yang paling lama.
func (s *Server) issueDeviceToken(u *credUser, tenantID, deviceName string) (token, id string, expires time.Time, err error) {
	now := core.Now()
	tok, prefix, hash := core.GenerateAPIToken()
	expires = now.Add(core.DeviceTokenTTL)
	id = core.NewUUID()
	tx, err := s.db.Begin()
	if err != nil {
		return "", "", expires, err
	}
	defer tx.Rollback() //nolint:errcheck
	rows, err := tx.Query(`SELECT id FROM api_tokens WHERE user_id = ? AND kind = 'DEVICE' AND revoked_at IS NULL AND expires_at > ? ORDER BY created_at ASC`, u.ID, now.Unix())
	if err != nil {
		return "", "", expires, err
	}
	var active []string
	for rows.Next() {
		var x string
		if rows.Scan(&x) == nil {
			active = append(active, x)
		}
	}
	rows.Close()
	for i := 0; i < len(active)-(core.DeviceMaxActive-1); i++ {
		if _, err := tx.Exec(`UPDATE api_tokens SET revoked_at = ? WHERE id = ?`, now.Unix(), active[i]); err != nil {
			return "", "", expires, err
		}
	}
	_, err = tx.Exec(`INSERT INTO api_tokens (id, tenant_id, user_id, name, prefix, token_hash, expires_at, kind, device_name, password_version, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'DEVICE', ?, ?, ?)`,
		id, tenantID, u.ID, "Aplikasi: "+deviceName, prefix, hash, expires.Unix(), deviceName, core.PasswordVersion(u.PasswordHash), now.Unix())
	if err != nil {
		return "", "", expires, err
	}
	return tok, id, expires, tx.Commit()
}

func (s *Server) apiLogin(c *gin.Context) {
	var body struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		DeviceName string `json:"deviceName"`
	}
	if !readJSON(c, &body) {
		apiError(c, 400, "invalid_request", "Email tidak valid")
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
		apiError(c, 400, "invalid_request", "Email tidak valid")
		return
	}
	if body.Password == "" {
		apiError(c, 400, "invalid_request", "Password wajib diisi")
		return
	}
	if utf8.RuneCountInString(body.Password) > 200 || utf8.RuneCountInString(strings.TrimSpace(body.DeviceName)) > 80 {
		apiError(c, 400, "invalid_request", "Isian terlalu panjang")
		return
	}
	u, status, msg := s.verifyCredentials(email, body.Password, clientIP(c))
	if u == nil {
		code := map[int]string{429: "rate_limited", 401: "unauthorized"}[status]
		if code == "" {
			code = "forbidden"
		}
		apiError(c, status, code, msg)
		return
	}
	if u.Role == "SUPERADMIN" {
		// Kode khusus: aplikasi 1.5.34+ menampilkan tombol "Buka panel admin" (halaman web /admin). Tidak ada token
		// yang diterbitkan, jadi akun Super Admin tetap hanya masuk lewat web.
		apiError(c, 403, "superadmin_web", "Akun Super Admin dikelola lewat panel admin di web, bukan aplikasi kasir.")
		return
	}
	now := core.Now()
	loaded, _, err := s.store.LoadActiveUser(u.ID, u.TenantID, now)
	if err != nil || loaded == nil {
		apiError(c, 403, "forbidden", "Akun atau toko tidak aktif.")
		return
	}
	s.store.TouchLogin(u.TenantID, now)
	device := strings.TrimSpace(body.DeviceName)
	if device == "" {
		device = "Perangkat"
	}
	tok, id, exp, err := s.issueDeviceToken(u, u.TenantID, device)
	if err != nil {
		apiError(c, 500, "internal", "Login gagal. Coba lagi.")
		return
	}
	out := gin.H{"token": tok, "tokenId": id, "expiresAt": core.JSTime(exp)}
	for k, v := range s.store.DeviceProfile(loaded) {
		out[k] = v
	}
	out["app"] = appVersionInfo(c)
	c.Header("Cache-Control", "no-store")
	c.JSON(201, out)
}

func (s *Server) apiMe(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	s = s.reading(c)
	u := a.User
	out := gin.H{"id": u.ID, "name": u.Name, "email": u.Email, "role": u.Role}
	profile := s.store.APIProfile
	if a.TokenKind == "DEVICE" {
		profile = s.store.DeviceProfile
	}
	for k, v := range profile(u) {
		out[k] = v
	}
	if t, ok := out["tenant"].(map[string]any); ok {
		t["taxRate"] = u.TaxRate
		t["serviceRate"], t["serviceLabel"] = u.ServiceRate, u.ServiceLabel
	}
	out["plan"] = u.Plan
	out["token"] = gin.H{"id": a.TokenID, "kind": a.TokenKind}
	out["app"] = appVersionInfo(c)
	c.JSON(200, out)
}

func (s *Server) apiLogout(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if a.TokenKind != "DEVICE" {
		apiError(c, 400, "invalid_request", "Token integrasi dicabut lewat Pengaturan, bukan lewat logout.")
		return
	}
	_, _ = s.db.Exec(`UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND kind = 'DEVICE' AND revoked_at IS NULL`, core.Now().Unix(), a.TokenID, a.User.ID)
	s.store.UnregisterPushForAPIToken(a.TokenID)
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) apiSwitch(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if a.TokenKind != "DEVICE" {
		apiError(c, 400, "invalid_request", "Pindah usaha hanya untuk token dari login aplikasi.")
		return
	}
	var body struct {
		TenantID string `json:"tenantId"`
	}
	if !readJSON(c, &body) || body.TenantID == "" || len(body.TenantID) > 100 {
		apiError(c, 400, "invalid_request", "Kirim tenantId usaha tujuan.")
		return
	}
	loaded, _, err := s.store.LoadActiveUser(a.User.ID, body.TenantID, core.Now())
	if err != nil || loaded == nil {
		apiError(c, 403, "forbidden", "Kamu tidak punya akses ke usaha ini.")
		return
	}
	_, _ = s.db.Exec(`UPDATE api_tokens SET tenant_id = ? WHERE id = ? AND kind = 'DEVICE'`, body.TenantID, a.TokenID)
	c.JSON(200, s.store.DeviceProfile(loaded))
}

// apiRegisterInfo: pilihan untuk layar Daftar toko di aplikasi (tanpa login).
func (s *Server) apiRegisterInfo(c *gin.Context) {
	types := []gin.H{}
	// "Lainnya / Umum" paling bawah supaya jenis yang spesifik dipilih lebih dulu.
	ordered := append(append([]string{}, core.BusinessTypes[1:]...), core.BusinessTypes[0])
	for _, code := range ordered {
		if core.IsQueueOnly(code) {
			continue // jenis lama "Layanan antrean saja" tidak dibuka untuk pendaftaran baru (usaha lama tetap jalan)
		}
		p := core.BusinessTypeInfo[code]
		types = append(types, gin.H{"code": code, "label": p.Label, "description": p.Description})
	}
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(200, gin.H{"open": core.RegistrationOpen(), "businessTypes": types, "termsPath": "/syarat", "privacyPath": "/privasi",
		"requiresLocation": true, "regionsPath": "/api/v1/regions"})
}

// apiRegister: daftar toko dari aplikasi HP. Aturan sama dengan web (validasi, trial, batas 5 pendaftaran per jam per
// alamat IP bersama web). Tanpa verifikasi email langsung masuk (token perangkat seperti login); dengan verifikasi
// email, aplikasi menampilkan pesan cek email lalu kembali ke layar masuk.
func (s *Server) apiRegister(c *gin.Context) {
	var body struct {
		StoreName    string `json:"storeName"`
		Name         string `json:"name"`
		Email        string `json:"email"`
		Password     string `json:"password"`
		BusinessType string `json:"businessType"`
		Sample       *bool  `json:"sample"`
		DeviceName   string `json:"deviceName"`
		Address      string `json:"address"`
		Phone        string `json:"phone"`
		ProvinceCode string `json:"provinceCode"`
		RegencyCode  string `json:"regencyCode"`
		DistrictCode string `json:"districtCode"`
	}
	if !readJSON(c, &body) {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	if utf8.RuneCountInString(body.Password) > 200 || utf8.RuneCountInString(strings.TrimSpace(body.DeviceName)) > 80 {
		apiError(c, 400, "invalid_request", "Isian terlalu panjang")
		return
	}
	ip := clientIP(c)
	sample := body.Sample == nil || *body.Sample
	r, err := s.store.Register(core.RegisterInput{StoreName: body.StoreName, Name: body.Name, Email: body.Email, Password: body.Password,
		BusinessType: body.BusinessType, Sample: sample,
		Location: core.StoreLocation{Address: body.Address, Phone: body.Phone, Province: body.ProvinceCode, Regency: body.RegencyCode, District: body.DistrictCode}}, func() (bool, int) { return s.limit.Hit("register:ip:"+ip, 5, time.Hour) })
	if err != nil {
		var be core.BusinessError
		if errors.As(err, &be) {
			status, code := 422, "rejected"
			if strings.Contains(string(be), "Terlalu banyak") {
				status, code = 429, "rate_limited"
			}
			apiError(c, status, code, string(be))
			return
		}
		slog.Error("[app] daftar gagal", "err", err)
		apiError(c, 500, "internal", "Pendaftaran gagal. Coba lagi.")
		return
	}
	if r.NeedsVerify {
		c.JSON(201, gin.H{"ok": true, "verify": true, "message": "Toko dibuat. Buka email " + strings.ToLower(strings.TrimSpace(body.Email)) + " dan tekan tautan verifikasi, lalu masuk di aplikasi."})
		return
	}
	now := core.Now()
	loaded, _, err := s.store.LoadActiveUser(r.UserID, r.TenantID, now)
	if err != nil || loaded == nil {
		apiError(c, 500, "internal", "Toko dibuat, tapi gagal masuk otomatis. Silakan masuk dengan email dan password tadi.")
		return
	}
	device := strings.TrimSpace(body.DeviceName)
	if device == "" {
		device = "Perangkat"
	}
	tok, id, exp, err := s.issueDeviceToken(&credUser{ID: r.UserID, TenantID: r.TenantID, Role: r.Role, PasswordHash: r.PasswordHash, Active: true, EmailVerified: true}, r.TenantID, device)
	if err != nil {
		apiError(c, 500, "internal", "Toko dibuat, tapi gagal masuk otomatis. Silakan masuk dengan email dan password tadi.")
		return
	}
	out := gin.H{"token": tok, "tokenId": id, "expiresAt": core.JSTime(exp), "registered": true}
	for k, v := range s.store.DeviceProfile(loaded) {
		out[k] = v
	}
	out["app"] = appVersionInfo(c)
	c.Header("Cache-Control", "no-store")
	c.JSON(201, out)
}

// apiPinUsers: kasir dan staf gudang toko ini yang sudah mengatur PIN (layar "Ganti kasir" di aplikasi). Tanpa hash.
func (s *Server) apiPinUsers(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	s = s.reading(c)
	c.JSON(200, gin.H{"users": s.store.PinUsers(a.User.TenantID)})
}

// apiPinSwitch: ganti kasir di perangkat ini dengan PIN (tanpa email/password). Token lama di perangkat ini dicabut
// dan token baru diterbitkan untuk pengguna tujuan di toko yang sama. Hanya online, dan hanya ke kasir atau staf gudang:
// Owner, Admin, dan Manager wajib masuk dengan password.
func (s *Server) apiPinSwitch(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if a.TokenKind != "DEVICE" {
		apiError(c, 400, "invalid_request", "Ganti kasir hanya untuk aplikasi yang login.")
		return
	}
	var body struct {
		UserID     string `json:"userId"`
		Pin        string `json:"pin"`
		DeviceName string `json:"deviceName"`
	}
	if !readJSON(c, &body) || body.UserID == "" || len(body.UserID) > 100 || len(body.DeviceName) > 80 {
		apiError(c, 400, "invalid_request", "Pilih pengguna dan isi PIN.")
		return
	}
	if ok, retry := s.limit.Hit("pin:switch:"+a.User.TenantID, 30, time.Minute); !ok {
		c.Header("Retry-After", itoa(retry))
		apiError(c, 429, "rate_limited", "Terlalu banyak percobaan. Tunggu sebentar.")
		return
	}
	if s.store.IsSupervisorAnywhere(body.UserID) {
		apiError(c, 403, "password_required", "Owner, Admin, dan Manager masuk dengan email dan password. Keluar dulu dari akun ini, lalu masuk.")
		return
	}
	member := false
	for _, u := range s.store.PinUsers(a.User.TenantID) {
		member = member || u.ID == body.UserID
	}
	if !member {
		apiError(c, 403, "forbidden", "Pengguna ini tidak bisa masuk dengan PIN di toko ini.")
		return
	}
	if err := s.store.VerifyUserPin(body.UserID, body.Pin); err != nil {
		apiError(c, 401, "pin_invalid", err.Error())
		return
	}
	now := core.Now()
	loaded, _, err := s.store.LoadActiveUser(body.UserID, a.User.TenantID, now)
	if err != nil || loaded == nil || loaded.Role == "SUPERADMIN" {
		apiError(c, 403, "forbidden", "Akun atau toko tidak aktif.")
		return
	}
	var u credUser
	if s.db.QueryRow(`SELECT id, tenant_id, role, password_hash FROM users WHERE id = ?`, body.UserID).Scan(&u.ID, &u.TenantID, &u.Role, &u.PasswordHash) != nil {
		apiError(c, 403, "forbidden", "Akun tidak ditemukan.")
		return
	}
	device := strings.TrimSpace(body.DeviceName)
	if device == "" {
		device = "Perangkat"
	}
	tok, id, exp, err := s.issueDeviceToken(&u, a.User.TenantID, device)
	if err != nil {
		apiError(c, 500, "internal", "Ganti kasir gagal. Coba lagi.")
		return
	}
	_, _ = s.db.Exec(`UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND kind = 'DEVICE'`, now.Unix(), a.TokenID)
	s.store.LogSupervisorApproval(loaded, "", "Masuk dengan PIN di perangkat "+device+" (sebelumnya "+a.User.Name+")")
	out := gin.H{"token": tok, "tokenId": id, "expiresAt": core.JSTime(exp)}
	for k, v := range s.store.DeviceProfile(loaded) {
		out[k] = v
	}
	out["app"] = appVersionInfo(c)
	c.Header("Cache-Control", "no-store")
	c.JSON(201, out)
}
