package core

import (
	"path/filepath"
	"testing"
	"time"

	"posgo/internal/db"
)

func userSecurityStore(t *testing.T) (*Store, ActionCtx) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Exec(`INSERT INTO tenants (id, name, slug, business_type) VALUES ('t', 'Toko', 't', 'RETAIL')`); err != nil {
		t.Fatal(err)
	}
	s := &Store{DB: d}
	return s, ActionCtx{Store: s, User: &CurrentUser{ID: "o", TenantID: "t", Role: "OWNER", Name: "Owner"},
		Limit: func(string, int, time.Duration) (bool, int) { return true, 0 }}
}

// Email pengguna baru harus dibuktikan pemiliknya bila pengiriman email aktif.
func TestAddUserNeedsVerifiedEmail(t *testing.T) {
	for _, on := range []bool{false, true} {
		for k, v := range map[string]string{"SMTP_HOST": "127.0.0.1", "SMTP_PORT": "1", "SMTP_USER": "u", "SMTP_PASS": "p", "SMTP_FROM": "a@b.test", "APP_URL": "https://kasir.test"} {
			if !on {
				v = ""
			}
			t.Setenv(k, v)
		}
		s, c := userSecurityStore(t)
		if _, err := actAddUser(c, Form{"name": "Budi", "email": "budi@toko.test", "password": "rahasia123", "role": "CASHIER"}); err != nil {
			t.Fatal(err)
		}
		var unverified int
		_ = s.DB.QueryRow(`SELECT count(*) FROM users WHERE email = 'budi@toko.test' AND email_verified_at IS NULL`).Scan(&unverified)
		if (unverified == 1) != on {
			t.Errorf("email aktif %v: belum terverifikasi = %d", on, unverified)
		}
		time.Sleep(100 * time.Millisecond) // pengiriman email di latar belakang selesai sebelum database ditutup
	}
}

// PIN supervisor pernah dikirim ke HP kasir, jadi tidak boleh tersisa saat perannya turun menjadi kasir.
func TestDemotedSupervisorLosesPin(t *testing.T) {
	s, c := userSecurityStore(t)
	for _, id := range []string{"m1", "m2"} {
		if _, err := s.DB.Exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role, pin_hash) VALUES (?, 't', ?, ?, 'x', 'MANAGER', ?)`, id, id, id+"@toko.test", HashPin("482915")); err != nil {
			t.Fatal(err)
		}
	}
	for id, role := range map[string]string{"m1": "CASHIER", "m2": "ADMIN"} {
		if _, err := actUpdateUser(c, Form{"userId": id, "role": role, "active": "on"}); err != nil {
			t.Fatal(err)
		}
	}
	if s.HasPin("m1") || !s.HasPin("m2") {
		t.Fatalf("PIN sesudah ganti peran: kasir %v, admin %v", s.HasPin("m1"), s.HasPin("m2"))
	}
}
