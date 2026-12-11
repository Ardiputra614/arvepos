package core

import (
	"path/filepath"
	"testing"
	"time"

	"posgo/internal/db"
)

// Pengingat trial: H-2 dan hari H (sekali saja), lalu pemberitahuan trial berakhir.
func TestTrialNotices(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	t.Setenv("APP_URL", "")
	s := &Store{DB: d}
	end := time.Date(2026, 11, 20, 18, 0, 0, 0, WIB)
	if _, err := d.Exec(`INSERT INTO tenants (id, name, slug, business_type, trial_ends_at) VALUES ('tt', 'Toko Trial', 'tt', 'RETAIL', ?)`, end.Unix()); err != nil {
		t.Fatal(err)
	}
	count := func(title string) (n int) {
		t.Helper()
		_ = d.QueryRow(`SELECT count(*) FROM notifications WHERE tenant_id = 'tt' AND title = ?`, title).Scan(&n)
		return
	}
	s.RunSubscriptionJobs(end.Add(-3 * 24 * time.Hour)) // H-3: belum ada pengingat
	if count("Trial akan berakhir") != 0 {
		t.Fatal("H-3 belum perlu pengingat")
	}
	s.RunSubscriptionJobs(end.Add(-47 * time.Hour)) // H-2
	if count("Trial akan berakhir") != 1 {
		t.Fatal("pengingat H-2 belum terkirim")
	}
	s.RunSubscriptionJobs(time.Date(2026, 11, 20, 6, 0, 0, 0, WIB)) // hari H, terlalu pagi
	if count(trialTodayTitle) != 0 {
		t.Fatal("pengingat hari H jangan sebelum pukul 08.00")
	}
	for _, h := range []int{9, 10, 15} {
		s.RunSubscriptionJobs(time.Date(2026, 11, 20, h, 0, 0, 0, WIB))
	}
	if count(trialTodayTitle) != 1 || count("Trial akan berakhir") != 1 {
		t.Fatalf("hari H harus sekali: hari-H=%d H-2=%d", count(trialTodayTitle), count("Trial akan berakhir"))
	}
	s.RunSubscriptionJobs(end.Add(time.Hour))
	if count("Trial berakhir, sekarang paket "+s.FreePlan().Name) != 1 {
		t.Fatal("pemberitahuan trial berakhir belum terkirim")
	}
}
