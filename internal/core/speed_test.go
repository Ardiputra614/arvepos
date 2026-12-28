package core

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func speedStore(t *testing.T) *Store {
	t.Helper()
	s, _ := userSecurityStore(t)
	for _, q := range []string{
		// Perusahaan berlangganan dengan satu cabang, toko lain yang tidak berhubungan, dan toko yang ditangguhkan.
		`UPDATE tenants SET plan = 'pro', plan_code = 'basic', receipt_logo = 'LOGO-T' WHERE id = 't'`,
		`INSERT INTO tenants (id, name, slug, business_type, parent_tenant_id) VALUES ('cab', 'Cabang', 'cab', 'RETAIL', 't')`,
		`INSERT INTO tenants (id, name, slug, business_type) VALUES ('lain', 'Toko Lain', 'lain', 'CAFE')`,
		`INSERT INTO tenants (id, name, slug, business_type, status) VALUES ('stop', 'Ditangguhkan', 'stop', 'RETAIL', 'suspended')`,
		`INSERT INTO users (id, tenant_id, name, email, password_hash, role, created_at) VALUES ('o', 't', 'O', 'o@x.test', 'h', 'OWNER', 1), ('a', 't', 'A', 'a@x.test', 'h', 'ADMIN', 2),
			('k1', 't', 'K1', 'k1@x.test', 'h', 'CASHIER', 3), ('k2', 't', 'K2', 'k2@x.test', 'h', 'CASHIER', 3), ('k3', 't', 'K3', 'k3@x.test', 'h', 'CASHIER', 4),
			('z', 'lain', 'Z', 'z@x.test', 'h', 'OWNER', 1), ('s', 'stop', 'S', 's@x.test', 'h', 'OWNER', 1)`,
		`INSERT INTO users (id, tenant_id, name, email, password_hash, role, active) VALUES ('mati', 't', 'M', 'm@x.test', 'h', 'CASHIER', 0)`,
		`INSERT INTO memberships (id, user_id, tenant_id, role, active, created_at) VALUES ('1', 'o', 'cab', 'OWNER', 1, 1), ('2', 'k1', 'cab', 'MANAGER', 1, 1), ('3', 'k2', 'cab', 'MANAGER', 0, 1)`,
		`INSERT INTO revoked_sessions (jti, expires_at) VALUES ('dicabut', 9999999999)`,
	} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// Pemeriksaan login dalam satu query harus memberi keputusan yang sama dengan aturan aslinya.
func TestLoadSessionRules(t *testing.T) {
	s := speedStore(t)
	var maxUsers int
	if err := s.DB.QueryRow(`SELECT max_users FROM plans WHERE code = 'basic'`).Scan(&maxUsers); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`UPDATE plans SET max_users = 3 WHERE code = 'basic'`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		user, tenant, role string // role kosong = harus ditolak
		locked             bool
	}{
		{"o", "t", "OWNER", false}, {"a", "t", "ADMIN", false}, {"k1", "t", "CASHIER", false},
		{"k2", "t", "CASHIER", true}, {"k3", "t", "CASHIER", true}, // kuota 3 = Owner + dua pengguna pertama
		{"o", "cab", "OWNER", false}, {"k1", "cab", "MANAGER", false}, // lewat keanggotaan
		{"k2", "cab", "", false},                                                 // keanggotaan dimatikan
		{"a", "cab", "", false}, {"o", "lain", "", false}, {"z", "t", "", false}, // bukan anggota
		{"mati", "t", "", false}, {"s", "stop", "", false}, {"tidakada", "t", "", false}, {"o", "tidakada", "", false},
	} {
		x, err := s.LoadSession(c.user, c.tenant, "", Now())
		if err != nil {
			t.Fatal(err)
		}
		if c.role == "" {
			if x != nil {
				t.Errorf("%s di %s seharusnya ditolak, dapat %+v", c.user, c.tenant, x.User)
			}
			continue
		}
		if x == nil {
			t.Errorf("%s di %s seharusnya boleh masuk", c.user, c.tenant)
			continue
		}
		if x.User.ID != c.user || x.User.TenantID != c.tenant || x.User.Role != c.role || x.User.Locked != c.locked || x.Tenant.ID != c.tenant || x.Company.ID != "t" {
			t.Errorf("%s di %s: peran %s terkunci %v perusahaan %s", c.user, c.tenant, x.User.Role, x.User.Locked, x.Company.ID)
		}
		if x.Hash != "h" || x.User.PlanCode != "basic" {
			t.Errorf("%s di %s: hash %q paket %q", c.user, c.tenant, x.Hash, x.User.PlanCode)
		}
	}
	if x, _ := s.LoadSession("o", "t", "dicabut", Now()); x == nil || !x.Revoked {
		t.Error("sesi yang dicabut harus dikenali")
	}
	if x, _ := s.LoadSession("o", "t", "lain", Now()); x == nil || x.Revoked {
		t.Error("sesi lain tidak boleh dianggap dicabut")
	}
}

// Baris toko yang dipakai ulang hanya berlaku untuk toko dari login itu, dan logo tetap terbaca.
func TestWithTenantsOnlyOwnRows(t *testing.T) {
	s := speedStore(t)
	x, err := s.LoadSession("o", "t", "", Now())
	if err != nil || x == nil {
		t.Fatal(err)
	}
	r := s.WithTenants(x.Tenant, x.Company)
	if o, _ := r.Tenant("lain"); o == nil || o.Name != "Toko Lain" {
		t.Fatalf("toko lain: %+v", o)
	}
	own, _ := r.Tenant("t")
	if raw := r.LogoOf(own); raw == nil || *raw != "LOGO-T" {
		t.Fatal("logo struk harus tetap terbaca")
	}
	own.Name = "diubah pemanggil"
	if again, _ := r.Tenant("t"); again.Name != "Toko" {
		t.Fatal("perubahan pemanggil tidak boleh ikut terpakai ulang")
	}
	// Store utama selalu membaca database.
	if _, err := s.DB.Exec(`UPDATE tenants SET name = 'Nama Baru' WHERE id = 't'`); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Tenant("t"); n.Name != "Nama Baru" {
		t.Fatalf("Store utama membaca salinan lama: %s", n.Name)
	}
}

// Pengaturan platform dan harga paket yang diubah harus langsung berlaku walau disimpan di memori.
func TestGlobalCacheInvalidation(t *testing.T) {
	s := speedStore(t)
	s.EnableGlobalCache()
	r := s.WithTenants() // salinan per permintaan memakai cache yang sama
	if s.TrialDays() != TrialDays || r.Setting("trial_days") != "" {
		t.Fatal("nilai awal")
	}
	if err := s.SetSetting("trial_days", "30"); err != nil {
		t.Fatal(err)
	}
	if s.TrialDays() != 30 || r.TrialDays() != 30 {
		t.Fatal("pengaturan baru belum terpakai")
	}
	if b := s.Brand(); b.Name != DefaultBrandName {
		t.Fatal(b.Name)
	}
	if _, err := s.SaveBrand("Merek Baru", ""); err != nil {
		t.Fatal(err)
	}
	if r.Brand().Name != "Merek Baru" {
		t.Fatal("merek baru belum terpakai")
	}
	before, _ := s.PlanByCode("basic")
	if before == nil {
		t.Fatal("paket basic tidak ada")
	}
	if _, err := s.DB.Exec(`UPDATE plans SET price_monthly = 12345 WHERE code = 'basic'`); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.PlanByCode("basic"); p.PriceMonthly != before.PriceMonthly {
		t.Fatal("seharusnya masih dari memori")
	}
	s.forgetGlobals()
	if p, _ := r.PlanByCode("basic"); p.PriceMonthly != 12345 {
		t.Fatal("harga baru belum terpakai")
	}
	// Setelah umurnya lewat, perubahan dari luar proses ikut terbaca.
	if _, err := s.DB.Exec(`UPDATE plans SET price_monthly = 777 WHERE code = 'basic'`); err != nil {
		t.Fatal(err)
	}
	s.global.plansAt = time.Now().Add(-2 * globalTTL)
	if p, _ := s.PlanByCode("basic"); p.PriceMonthly != 777 {
		t.Fatal("salinan kedaluwarsa masih dipakai")
	}
}

func TestPar(t *testing.T) {
	var n atomic.Int32
	fns := make([]func(), 20)
	for i := range fns {
		fns[i] = func() { n.Add(1) }
	}
	Par(fns...)
	Par()
	if n.Load() != 20 {
		t.Fatalf("berjalan %d dari 20", n.Load())
	}
	defer func() {
		if r, _ := recover().(string); !strings.Contains(r, "rusak") {
			t.Fatalf("panic harus sampai ke pemanggil, dapat %q", r)
		}
	}()
	Par(func() {}, func() { panic("rusak") })
}
