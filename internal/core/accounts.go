package core

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"log/slog"
	"os"
	"strings"
	"time"
)

// Padanan app/actions/auth.ts (daftar), app/actions/account.ts (lupa/reset password, verifikasi email),
// app/actions/my-account.ts (ganti password sendiri) dan lib/email-auth.ts (token sekali pakai).

const GenericSent = "Jika email itu terdaftar, tautan sudah dikirim. Cek kotak masuk dan folder spam."

func RegistrationOpen() bool { return os.Getenv("ALLOW_REGISTRATION") != "false" }

func tokenHash(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

var tokenTTL = map[string]time.Duration{"RESET": 30 * time.Minute, "VERIFY": 24 * time.Hour}

// IssueToken: token baru (yang lama untuk tujuan sama dicabut). Hanya hash-nya yang disimpan.
func (s *Store) IssueToken(userID, purpose string) (string, error) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	raw := base64.RawURLEncoding.EncodeToString(b)
	now := Now()
	err := s.tx(func(tx *sql.Tx) error {
		if _, e := tx.Exec(`DELETE FROM auth_tokens WHERE user_id = ? AND purpose = ? AND used_at IS NULL`, userID, purpose); e != nil {
			return e
		}
		_, e := tx.Exec(`INSERT INTO auth_tokens (id, user_id, purpose, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			NewUUID(), userID, purpose, tokenHash(raw), now.Add(tokenTTL[purpose]).Unix(), now.Unix())
		return e
	})
	return raw, err
}

// ConsumeToken: userId bila token sah, belum dipakai, dan belum kedaluwarsa (penandaan bersyarat: tidak bisa dipakai dua kali).
func (s *Store) ConsumeToken(raw, purpose string) string {
	if raw == "" || len(raw) > 200 {
		return ""
	}
	now := Now().Unix()
	var id, userID string
	if s.DB.QueryRow(`SELECT id, user_id FROM auth_tokens WHERE token_hash = ? AND purpose = ? AND used_at IS NULL AND expires_at > ?`, tokenHash(raw), purpose, now).Scan(&id, &userID) != nil {
		return ""
	}
	r, err := s.DB.Exec(`UPDATE auth_tokens SET used_at = ? WHERE id = ? AND used_at IS NULL`, now, id)
	if err != nil {
		return ""
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return ""
	}
	return userID
}

func appLink(path string) string { return strings.TrimRight(os.Getenv("APP_URL"), "/") + path }

func (s *Store) SendVerifyEmail(userID, name, email string) bool {
	t, err := s.IssueToken(userID, "VERIFY")
	if err != nil {
		return false
	}
	return SendMail(email, "Verifikasi email POS", "Halo "+name+",\n\nKlik tautan ini untuk memverifikasi email dan mengaktifkan akunmu (berlaku 24 jam):\n"+appLink("/verify-email?token="+t))
}

type RegisterInput struct {
	StoreName, Name, Email, Password, BusinessType string
	Sample                                         bool
	// Alamat toko lengkap, wajib saat daftar (web dan aplikasi HP).
	Location StoreLocation
}

type Registered struct {
	UserID, TenantID, Role, Name, PasswordHash string
	NeedsVerify                                bool
}

// Register: usaha baru dengan trial Pro, Owner, dan (opsional) data contoh.
func (s *Store) Register(in RegisterInput, allowIP func() (bool, int)) (*Registered, error) {
	if !RegistrationOpen() {
		return nil, BusinessError("Pendaftaran toko baru sedang ditutup.")
	}
	store, name := strings.TrimSpace(in.StoreName), strings.TrimSpace(in.Name)
	email := strings.ToLower(strings.TrimSpace(in.Email))
	switch {
	case JSLen(store) < 2:
		return nil, BusinessError("Nama toko minimal 2 karakter")
	case JSLen(store) > 80:
		return nil, BusinessError("Nama toko maksimal 80 karakter")
	case JSLen(name) < 2:
		return nil, BusinessError("Nama minimal 2 karakter")
	case JSLen(name) > 80:
		return nil, BusinessError("Nama maksimal 80 karakter")
	case !ValidEmail(email):
		return nil, BusinessError("Email tidak valid")
	case JSLen(in.Password) < 8:
		return nil, BusinessError("Password minimal 8 karakter")
	case JSLen(in.Password) > 72 || len(in.Password) > 72:
		return nil, BusinessError("Password maksimal 72 karakter")
	}
	loc := in.Location
	if err := loc.Validate(); err != nil {
		return nil, err
	}
	btype := "UMUM"
	if IsBusinessType(in.BusinessType) && in.BusinessType != "ANTREAN" {
		btype = in.BusinessType
	}
	if ok, retry := allowIP(); !ok {
		return nil, BusinessError(waitMsg(retry))
	}
	var x string
	if s.DB.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&x) == nil {
		return nil, BusinessError("Email sudah terdaftar")
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, BusinessError("Pendaftaran gagal. Coba lagi beberapa saat.")
	}
	slug := Slugify(store)
	if slug == "" {
		slug = "toko"
	}
	if IsReservedSlug(slug) || s.DB.QueryRow(`SELECT id FROM tenants WHERE slug = ?`, slug).Scan(&x) == nil {
		slug += "-" + NewUUID()[:4]
	}
	verifyNeeded := EmailFlowsEnabled()
	out := &Registered{TenantID: NewUUID(), UserID: NewUUID(), Role: "OWNER", Name: name, PasswordHash: hash, NeedsVerify: verifyNeeded}
	now := Now()
	err = s.tx(func(tx *sql.Tx) error {
		if _, e := tx.Exec(`INSERT INTO tenants (id, name, slug, business_type, trial_ends_at, created_at, address, phone, province_code, regency_code, district_code)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			out.TenantID, store, slug, btype, now.Add(time.Duration(s.TrialDays())*24*time.Hour).Unix(), now.Unix(), loc.Address, loc.Phone, loc.Province, loc.Regency, loc.District); e != nil {
			return e
		}
		var verified any
		if !verifyNeeded {
			verified = now.Unix()
		}
		if _, e := tx.Exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role, created_at, email_verified_at) VALUES (?, ?, ?, ?, ?, 'OWNER', ?, ?)`,
			out.UserID, out.TenantID, name, email, hash, now.Unix(), verified); e != nil {
			return e
		}
		if in.Sample {
			if _, e := SeedSampleData(tx, out.TenantID, btype, out.UserID); e != nil {
				return e
			}
		}
		return nil
	})
	if isUnique(err) {
		return nil, BusinessError("Email atau nama toko sudah terdaftar, coba lagi.")
	}
	if err != nil {
		slog.Error("registerStore gagal", "err", err)
		return nil, BusinessError("Pendaftaran gagal. Coba lagi beberapa saat.")
	}
	if verifyNeeded {
		s.SendVerifyEmail(out.UserID, name, email)
	}
	s.PushSuperAdmins(PushMsg{Topic: TopicSignup, Title: "Pengguna baru: " + PlainName(in.StoreName, 60),
		Body: PlainName(name, 60) + " mendaftar" + businessLabelFor(in.BusinessType) + ".", Screen: "/admin"})
	return out, nil
}

func waitMsg(retry int) string {
	m := (retry + 59) / 60
	return "Terlalu banyak percobaan. Coba lagi dalam " + itoa(m) + " menit."
}

// RequestPasswordReset: jawaban sama untuk email terdaftar maupun tidak (tidak bisa dipakai menebak akun).
func (s *Store) RequestPasswordReset(emailRaw string, allow func(key string, max int, w time.Duration) (bool, int), ip string) (string, error) {
	if !EmailFlowsEnabled() {
		return "", BusinessError("Reset lewat email belum aktif. Minta Owner atau Admin mengubah password-mu.")
	}
	email := strings.ToLower(strings.TrimSpace(emailRaw))
	if !ValidEmail(email) {
		return "", BusinessError("Email tidak valid")
	}
	if ok, retry := allow("reset:ip:"+ip, 10, time.Hour); !ok {
		return "", BusinessError(waitMsg(retry))
	}
	if ok, _ := allow("reset:email:"+email, 3, time.Hour); !ok {
		return "", BusinessError(GenericSent)
	}
	go func() {
		var id, name string
		var active bool
		if s.DB.QueryRow(`SELECT id, name, active FROM users WHERE email = ?`, email).Scan(&id, &name, &active) != nil || !active {
			return
		}
		t, err := s.IssueToken(id, "RESET")
		if err != nil {
			return
		}
		SendMail(email, "Reset password POS", "Halo "+name+",\n\nKlik tautan ini untuk membuat password baru (berlaku 30 menit):\n"+appLink("/reset-password?token="+t)+
			"\n\nJika kamu tidak meminta ini, abaikan email ini. Password tidak berubah.")
	}()
	return GenericSent, nil
}

func (s *Store) ResetPassword(token, password string, allow func(string, int, time.Duration) (bool, int), ip string) (string, error) {
	if JSLen(password) < 8 {
		return "", BusinessError("Password minimal 8 karakter")
	}
	if JSLen(password) > 72 || len(password) > 72 {
		return "", BusinessError("Password maksimal 72 karakter")
	}
	if ok, retry := allow("reset-try:ip:"+ip, 20, 15*time.Minute); !ok {
		return "", BusinessError(waitMsg(retry))
	}
	bad := BusinessError("Tautan tidak valid atau sudah kedaluwarsa. Minta tautan baru.")
	uid := s.ConsumeToken(token, "RESET")
	if uid == "" {
		return "", bad
	}
	var tenantID, name string
	if s.DB.QueryRow(`SELECT tenant_id, name FROM users WHERE id = ?`, uid).Scan(&tenantID, &name) != nil {
		return "", bad
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", bad
	}
	err = s.tx(func(tx *sql.Tx) error {
		if _, e := tx.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, uid); e != nil {
			return e
		}
		return s.audit(tx, tenantID, &uid, "PASSWORD_RESET", &uid, name+" mereset password lewat email", Now())
	})
	if err != nil {
		return "", asBusiness(err, "Password gagal diganti.", "reset password gagal")
	}
	return "Password sudah diganti. Silakan masuk dengan password baru.", nil
}

func (s *Store) ResendVerification(emailRaw string, allow func(string, int, time.Duration) (bool, int), ip string) (string, error) {
	if !EmailFlowsEnabled() {
		return "", BusinessError("Verifikasi lewat email belum aktif.")
	}
	email := strings.ToLower(strings.TrimSpace(emailRaw))
	if !ValidEmail(email) {
		return "", BusinessError("Email tidak valid")
	}
	if ok, retry := allow("verify:ip:"+ip, 10, time.Hour); !ok {
		return "", BusinessError(waitMsg(retry))
	}
	if ok, _ := allow("verify:email:"+email, 3, time.Hour); !ok {
		return "", BusinessError(GenericSent)
	}
	var id, name string
	var active bool
	var verified sql.NullInt64
	if s.DB.QueryRow(`SELECT id, name, active, email_verified_at FROM users WHERE email = ?`, email).Scan(&id, &name, &active, &verified) == nil && !verified.Valid && active {
		go s.SendVerifyEmail(id, name, email)
	}
	return GenericSent, nil
}

func (s *Store) VerifyEmailToken(raw string) (bool, string) {
	uid := s.ConsumeToken(raw, "VERIFY")
	if uid == "" {
		return false, "Tautan tidak valid atau sudah kedaluwarsa. Minta kirim ulang dari halaman masuk."
	}
	_, _ = s.DB.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, Now().Unix(), uid)
	return true, "Email sudah diverifikasi. Silakan masuk."
}

// ChangeOwnPassword: semua peran; wajib password lama. Mengembalikan hash baru (sesi browser ini dibuat ulang).
func (s *Store) ChangeOwnPassword(u *CurrentUser, current, next, confirm string, allow func(string, int, time.Duration) (bool, int)) (string, string, error) {
	min := 8
	if u.Role == "SUPERADMIN" {
		min = 12
	}
	if ok, retry := allow("own-password:"+u.ID, 5, 15*time.Minute); !ok {
		return "", "", BusinessError(waitMsg(retry))
	}
	if JSLen(next) < min {
		return "", "", BusinessError("Password baru minimal " + itoa(min) + " karakter.")
	}
	if JSLen(next) > 72 || len(next) > 72 {
		return "", "", BusinessError("Password baru maksimal 72 karakter.")
	}
	if next != confirm {
		return "", "", BusinessError("Konfirmasi password baru tidak sama.")
	}
	var hash, tenantID, name, email string
	if s.DB.QueryRow(`SELECT password_hash, tenant_id, name, email FROM users WHERE id = ?`, u.ID).Scan(&hash, &tenantID, &name, &email) != nil || !CheckPassword(hash, current) {
		return "", "", BusinessError("Password lama salah.")
	}
	if CheckPassword(hash, next) {
		return "", "", BusinessError("Password baru harus berbeda dari password lama.")
	}
	nh, err := HashPassword(next)
	if err != nil {
		return "", "", BusinessError("Password gagal diganti.")
	}
	err = s.tx(func(tx *sql.Tx) error {
		if _, e := tx.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, nh, u.ID); e != nil {
			return e
		}
		uid := u.ID
		return s.audit(tx, tenantID, &uid, "PASSWORD_CHANGE", &uid, name+" mengganti password sendiri", Now())
	})
	if err != nil {
		return "", "", asBusiness(err, "Password gagal diganti.", "ganti password gagal")
	}
	if EmailFlowsEnabled() {
		go SendMail(email, "Password akunmu diganti", "Halo "+name+",\n\nPassword akunmu baru saja diganti ("+FormatDateTime(time.Now())+
			"). Semua HP dan browser lain sudah dikeluarkan.\n\nJika bukan kamu yang menggantinya, segera pakai \"Lupa password\" di halaman masuk dan hubungi admin.")
	}
	return "Password diganti. HP dan browser lain yang memakai akun ini sudah dikeluarkan.", nh, nil
}
