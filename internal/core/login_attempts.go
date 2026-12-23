package core

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// Percobaan login di database (tabel login_attempts), jadi hitungannya tidak hilang saat server dinyalakan ulang.
// Email dan alamat IP hanya disimpan sebagai sidik SHA-256.
const (
	LoginWindow       = 15 * time.Minute
	loginMaxPair      = 8  // salah per email + IP
	loginMaxIP        = 30 // salah per IP, semua email
	loginMaxEmail     = 40 // salah per email, semua IP
	loginKnownIPValid = 30 * 24 * time.Hour
)

func loginKey(kind, email, ip string) string {
	h := sha256.Sum256([]byte(kind + "\x00" + email + "\x00" + ip))
	return hex.EncodeToString(h[:])
}

func (s *Store) loginCount(key string) int {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM login_attempts WHERE attempt_key = ? AND expires_at > ?`, key, Now().Unix()).Scan(&n)
	return n
}

// LoginBlocked: apakah percobaan login harus ditolak sementara. Batas per email berlaku untuk semua alamat IP kecuali
// alamat yang pernah berhasil masuk ke akun itu, supaya orang lain tidak bisa mengunci pemilik akun dari jauh.
func (s *Store) LoginBlocked(email, ip string) bool {
	if s.loginCount(loginKey("pair", email, ip)) >= loginMaxPair || s.loginCount(loginKey("ip", "", ip)) >= loginMaxIP {
		return true
	}
	return s.loginCount(loginKey("email", email, "")) >= loginMaxEmail && s.loginCount(loginKey("known", email, ip)) == 0
}

// LoginFailed mencatat satu percobaan salah dan membuang catatan yang sudah kedaluwarsa.
func (s *Store) LoginFailed(email, ip string) {
	now := Now()
	_, _ = s.DB.Exec(`DELETE FROM login_attempts WHERE expires_at <= ?`, now.Unix())
	for _, key := range []string{loginKey("pair", email, ip), loginKey("ip", "", ip), loginKey("email", email, "")} {
		_, _ = s.DB.Exec(`INSERT INTO login_attempts (id, attempt_key, expires_at) VALUES (?, ?, ?)`, NewUUID(), key, now.Add(LoginWindow).Unix())
	}
}

// LoginSucceeded menghapus hitungan salah untuk email + IP ini dan mengingat alamatnya selama 30 hari.
func (s *Store) LoginSucceeded(email, ip string) {
	known := loginKey("known", email, ip)
	_, _ = s.DB.Exec(`DELETE FROM login_attempts WHERE attempt_key IN (?, ?)`, loginKey("pair", email, ip), known)
	_, _ = s.DB.Exec(`INSERT INTO login_attempts (id, attempt_key, expires_at) VALUES (?, ?, ?)`, NewUUID(), known, Now().Add(loginKnownIPValid).Unix())
}
