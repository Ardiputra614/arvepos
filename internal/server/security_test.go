package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"posgo/internal/core"
	"posgo/internal/db"
)

func securityServer(t *testing.T) (*Server, func(method, path, token string, body any) (int, map[string]any, string)) {
	t.Helper()
	for _, k := range []string{"SMTP_HOST", "SMTP_USER", "SMTP_PASS", "SMTP_FROM", "APP_URL"} {
		t.Setenv(k, "")
	}
	t.Setenv("SESSION_SECRET", strings.Repeat("s", 40))
	path := filepath.Join(t.TempDir(), "pos.db")
	if dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL"); dsn != "" {
		path = dsn // database kosong, satu pengujian per database
	}
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	pw, _ := core.HashPassword("rahasia123")
	pin := core.HashPin("482915")
	for _, q := range []string{
		`INSERT INTO tenants (id, name, slug, business_type, pos_settings) VALUES ('t1', 'Toko Satu', 't1', 'RETAIL', '{"pinDiscount":true,"pinVoid":true}'), ('t2', 'Toko Dua', 't2', 'RETAIL', NULL)`,
		`INSERT INTO memberships (id, user_id, tenant_id, role, created_at) VALUES ('m1', 'rangkap', 't2', 'OWNER', 1)`,
	} {
		if strings.Contains(q, "memberships") {
			for _, u := range [][2]string{{"owner", "OWNER"}, {"admin", "ADMIN"}, {"manager", "MANAGER"}, {"kasir", "CASHIER"}, {"kasir2", "CASHIER"}, {"gudang", "WAREHOUSE"}, {"rangkap", "CASHIER"}} {
				if _, err := d.Exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role, pin_hash) VALUES (?, 't1', ?, ?, ?, ?, ?)`, u[0], u[0], u[0]+"@toko.test", pw, u[1], pin); err != nil {
					t.Fatal(err)
				}
			}
		}
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s := New(d, path)
	h := s.Handler()
	return s, func(method, path, token string, body any) (int, map[string]any, string) {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out, w.Body.String()
	}
}

func TestPinHashOnlyForCashierDevice(t *testing.T) {
	_, call := securityServer(t)
	for _, u := range []string{"owner", "admin", "manager", "gudang", "kasir"} {
		code, out, raw := call("POST", "/api/v1/auth/login", "", map[string]string{"email": u + "@toko.test", "password": "rahasia123", "deviceName": "HP"})
		if code != 201 {
			t.Fatalf("login %s: %d %s", u, code, raw)
		}
		_, _, me := call("GET", "/api/v1/me", out["token"].(string), nil)
		for from, body := range map[string]string{"login": raw, "me": me} {
			if got, want := strings.Contains(body, "pbkdf2$"), u == "kasir"; got != want {
				t.Errorf("%s %s: hash PIN terkirim = %v, mau %v", u, from, got, want)
			}
		}
	}
}

func TestPinSwitchNeverBecomesSupervisor(t *testing.T) {
	s, call := securityServer(t)
	_, out, _ := call("POST", "/api/v1/auth/login", "", map[string]string{"email": "kasir@toko.test", "password": "rahasia123"})
	tok := out["token"].(string)
	// "rangkap" kasir di sini tapi Owner di toko lain: sesudah masuk ia bisa pindah toko, jadi juga ditolak.
	for _, u := range []string{"owner", "admin", "manager", "rangkap"} {
		if code, o, raw := call("POST", "/api/v1/auth/pin-switch", tok, map[string]string{"userId": u, "pin": "482915"}); code != 403 || o["token"] != nil {
			t.Errorf("masuk sebagai %s dengan PIN: %d %s", u, code, raw)
		}
	}
	_, users, raw := call("GET", "/api/v1/auth/pin-users", tok, nil)
	if n := len(users["users"].([]any)); n != 3 {
		t.Errorf("daftar ganti kasir = %d, mau 3 (kasir, kasir2, gudang): %s", n, raw)
	}
	if code, _, raw := call("POST", "/api/v1/auth/pin-switch", tok, map[string]string{"userId": "kasir2", "pin": "482915"}); code != 201 {
		t.Errorf("ganti ke kasir lain: %d %s", code, raw)
	}
	// PIN Owner tetap berlaku untuk persetujuan.
	if name, err := s.store.CheckApproval("t1", &core.Approval{By: "owner", Pin: "482915"}, false); err != nil || name != "owner" {
		t.Errorf("persetujuan Owner: %q %v", name, err)
	}
}

func TestLoginLimitSurvivesRestart(t *testing.T) {
	s, _ := securityServer(t)
	try := func(s *Server, email, pw, ip string) int {
		if u, code, _ := s.verifyCredentials(email, pw, ip); u == nil {
			return code
		}
		return 200
	}
	for i := 0; i < 8; i++ {
		try(s, "kasir@toko.test", "salah", "1.1.1.1")
	}
	s = New(s.db, s.dbPath) // server dinyalakan ulang: memori kosong
	if c := try(s, "kasir@toko.test", "rahasia123", "1.1.1.1"); c != 429 {
		t.Fatalf("batas hilang setelah restart: %d", c)
	}
	// Orang lain mengunci email dari banyak alamat: alamat yang pernah dipakai pemilik tetap bisa masuk.
	if c := try(s, "owner@toko.test", "rahasia123", "2.2.2.2"); c != 200 {
		t.Fatalf("login owner: %d", c)
	}
	for i := 0; i < 40; i++ {
		s.store.LoginFailed("owner@toko.test", "9.9.9."+itoa(i))
	}
	if c := try(s, "owner@toko.test", "rahasia123", "3.3.3.3"); c != 429 {
		t.Fatalf("alamat baru saat email diserang: %d", c)
	}
	if c := try(s, "owner@toko.test", "rahasia123", "2.2.2.2"); c != 200 {
		t.Fatalf("pemilik terkunci dari alamat yang dikenal: %d", c)
	}
}

func TestHealthOnlyStatus(t *testing.T) {
	_, call := securityServer(t)
	if code, _, raw := call("GET", "/api/health", "", nil); code != 200 || strings.TrimSpace(raw) != `{"status":"ok"}` {
		t.Fatalf("health: %d %s", code, raw)
	}
}
