package core

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Padanan lib/auth.ts, lib/session.ts, lib/api-tokens.ts, lib/credentials.ts.

// CurrentUser: pengguna yang sedang login di satu toko (bentuk JSON sama dengan versi Next.js).
type CurrentUser struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	TenantName   string    `json:"tenantName"`
	TaxRate      float64   `json:"taxRate"`
	ServiceRate  float64   `json:"serviceRate"`
	ServiceLabel string    `json:"serviceLabel"`
	Plan         string    `json:"plan"`
	PlanCode     string    `json:"planCode"`
	PlanName     string    `json:"planName"`
	BusinessType string    `json:"businessType"`
	Features     *Features `json:"features,omitempty"`
	Locked       bool      `json:"locked,omitempty"`
	// Pos: pengaturan kasir toko (pembulatan tunai, stok minus, PIN supervisor).
	Pos PosSettings `json:"pos"`
}

// PasswordVersion: sidik jari hash password; berubah bila password diganti sehingga sesi/token lama mati.
func PasswordVersion(passwordHash string) string {
	sum := sha256.Sum256([]byte(passwordHash))
	return hex.EncodeToString(sum[:])[:32]
}

// LoadActiveUser: muat pengguna dan pastikan akun aktif dan toko tidak ditangguhkan.
// Toko asal memakai peran dari tabel users; toko lain hanya lewat keanggotaan aktif.
func (s *Store) LoadActiveUser(userID, tenantID string, now time.Time) (*CurrentUser, string, error) {
	var homeTenant, name, email, role, hash string
	var active bool
	err := s.DB.QueryRow(`SELECT tenant_id, name, email, role, active, password_hash FROM users WHERE id = ?`, userID).
		Scan(&homeTenant, &name, &email, &role, &active, &hash)
	if err == sql.ErrNoRows || (err == nil && !active) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if homeTenant != tenantID {
		err := s.DB.QueryRow(`SELECT role FROM memberships WHERE user_id = ? AND tenant_id = ? AND active = 1`, userID, tenantID).Scan(&role)
		if err == sql.ErrNoRows {
			return nil, "", nil
		}
		if err != nil {
			return nil, "", err
		}
	}
	t, err := s.Tenant(tenantID)
	if err != nil || t == nil || t.Status != "active" {
		return nil, "", err
	}
	company, _ := s.CompanyOf(t.ID)
	if company == nil {
		company = t
	}
	ent := s.EntitlementOf(company, now)
	f := MaskFeatures(ParseFeatures(t.FeatureSettings, t.BusinessType), ent)
	u := &CurrentUser{
		ID: userID, TenantID: t.ID, Name: name, Email: email, Role: role, TenantName: t.Name, TaxRate: t.TaxRate, ServiceRate: t.ServiceRate, ServiceLabel: t.ServiceName(),
		Plan: CompanyPlan(company, now), PlanCode: ent.Code, PlanName: ent.Name, BusinessType: t.BusinessType, Features: &f,
		Pos: ParsePosSettings(t.PosSettings),
	}
	u.Locked = role != "SUPERADMIN" && role != "OWNER" && !s.seatAllowed(t.ID, userID, ent.MaxUsers)
	return u, hash, nil
}

// seatAllowed: kuota pengguna paket per toko. Owner selalu boleh, lalu pengguna aktif lain menurut urutan dibuat.
func (s *Store) seatAllowed(tenantID, userID string, maxUsers int) bool {
	if maxUsers < 0 {
		return true
	}
	rows, err := s.DB.Query(`SELECT id FROM users WHERE tenant_id = ? AND active = 1 AND role != 'OWNER' ORDER BY created_at ASC, id ASC`, tenantID)
	if err != nil {
		return true
	}
	defer rows.Close()
	rank := -1
	for i := 0; rows.Next(); i++ {
		var id string
		if rows.Scan(&id) == nil && id == userID {
			rank = i
		}
	}
	if rank < 0 {
		return true // anggota dari toko lain tidak memakai kuota toko ini
	}
	var owners int
	_ = s.DB.QueryRow(`SELECT count(*) FROM users WHERE tenant_id = ? AND active = 1 AND role = 'OWNER'`, tenantID).Scan(&owners)
	if owners > 1 {
		owners = 1
	}
	return rank < maxUsers-owners
}

// ---------- Password ----------

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("password-palsu-untuk-pembanding"), 10)

// CheckPassword membandingkan dengan hash bcrypt (kompatibel dengan bcryptjs di versi Next.js).
// Bila hash kosong (akun tidak ada) tetap menjalankan bcrypt supaya waktu jawab sama (tidak membocorkan email terdaftar).
func CheckPassword(hash, password string) bool {
	h := []byte(hash)
	if hash == "" {
		h = dummyHash
	}
	ok := bcrypt.CompareHashAndPassword(h, []byte(password)) == nil
	return ok && hash != ""
}

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	return string(b), err
}

// ---------- Sesi browser (cookie pos_session, JWT HS256 sama dengan versi Next.js) ----------

const (
	SessionCookie = "pos_session"
	SessionMaxAge = 12 * time.Hour
)

type SessionPayload struct {
	UserID   string `json:"userId"`
	TenantID string `json:"tenantId"`
	Role     string `json:"role"`
	Name     string `json:"name"`
	PV       string `json:"pv"`
	Iat      int64  `json:"iat"`
	Jti      string `json:"jti"`
	Exp      int64  `json:"exp"`
}

var b64 = base64.RawURLEncoding

func SignSession(secret string, p SessionPayload, now time.Time) (string, error) {
	if len(secret) < 32 {
		return "", errors.New("SESSION_SECRET harus diisi minimal 32 karakter di file .env")
	}
	p.Iat = now.Unix()
	p.Exp = now.Add(SessionMaxAge).Unix()
	if p.Jti == "" {
		p.Jti = NewUUID()
	}
	head := b64.EncodeToString([]byte(`{"alg":"HS256"}`))
	body, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	msg := head + "." + b64.EncodeToString(body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg))
	return msg + "." + b64.EncodeToString(mac.Sum(nil)), nil
}

// VerifySession memeriksa tanda tangan HS256 dan masa berlaku. Sesi yang dicabut dicek terpisah (IsRevoked).
func VerifySession(secret, token string, now time.Time) (*SessionPayload, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(secret) < 32 {
		return nil, errors.New("sesi tidak valid")
	}
	var head struct {
		Alg string `json:"alg"`
	}
	hb, err := b64.DecodeString(parts[0])
	if err != nil || json.Unmarshal(hb, &head) != nil || head.Alg != "HS256" {
		return nil, errors.New("sesi tidak valid")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := b64.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, errors.New("sesi tidak valid")
	}
	body, err := b64.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("sesi tidak valid")
	}
	var p SessionPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, errors.New("sesi tidak valid")
	}
	if p.Exp != 0 && now.Unix() >= p.Exp {
		return nil, errors.New("sesi kedaluwarsa")
	}
	return &p, nil
}

func (s *Store) IsRevoked(jti string) bool {
	if jti == "" {
		return false
	}
	var x string
	return s.DB.QueryRow(`SELECT jti FROM revoked_sessions WHERE jti = ?`, jti).Scan(&x) == nil
}

func (s *Store) Revoke(p *SessionPayload, now time.Time) {
	if p == nil || p.Jti == "" {
		return
	}
	exp := p.Exp
	if exp == 0 {
		exp = now.Add(SessionMaxAge).Unix()
	}
	_, _ = s.DB.Exec(`INSERT INTO revoked_sessions (jti, expires_at) VALUES (?, ?) ON CONFLICT DO NOTHING`, p.Jti, exp)
	_, _ = s.DB.Exec(`DELETE FROM revoked_sessions WHERE expires_at < ?`, now.Unix())
}

// ---------- Token API (aplikasi HP) ----------

const (
	APITokenPrefix    = "pos_"
	DeviceTokenTTL    = 30 * 24 * time.Hour
	DeviceMaxActive   = 5
	APITokenTTLDays   = 90
	APITokenMaxActive = 10
)

func HashAPIToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// GenerateAPIToken: pos_<32 byte acak, base64url>. Database hanya menyimpan hash SHA-256.
func GenerateAPIToken() (token, prefix, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token = APITokenPrefix + b64.EncodeToString(b)
	return token, token[:12], HashAPIToken(token)
}

// NewUUID: UUID v4 (sama dengan crypto.randomUUID untuk kolom id).
func NewUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
