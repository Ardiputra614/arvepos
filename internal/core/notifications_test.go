package core

import (
	"path/filepath"
	"testing"

	"posgo/internal/db"
)

// Hapus notifikasi: hanya Owner/Admin, hanya toko sendiri; "hapus yang sudah dibaca" menyisakan yang belum dibaca.
func TestDeleteNotifications(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Store{DB: d}
	for _, q := range []string{
		`INSERT INTO tenants (id, name, slug, business_type) VALUES ('na', 'Toko A', 'na', 'RETAIL'), ('nb', 'Toko B', 'nb', 'RETAIL')`,
		`INSERT INTO notifications (id, tenant_id, title, message, created_at, read_at) VALUES
			('a1', 'na', 'x', 'x', 1, 2), ('a2', 'na', 'x', 'x', 1, NULL), ('a3', 'na', 'x', 'x', 1, 3), ('b1', 'nb', 'x', 'x', 1, 2)`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	count := func(tenant string) (n int) {
		_ = d.QueryRow(`SELECT count(*) FROM notifications WHERE tenant_id = ?`, tenant).Scan(&n)
		return
	}
	owner := &CurrentUser{ID: "o", TenantID: "na", Role: "OWNER"}
	manager := &CurrentUser{ID: "m", TenantID: "na", Role: "MANAGER"}
	if _, err := actNotificationDelete(ActionCtx{Store: s, User: manager}, Form{"id": "a1"}); err == nil {
		t.Fatal("manager tidak boleh menghapus notifikasi toko")
	}
	if _, err := actNotificationDelete(ActionCtx{Store: s, User: owner}, Form{"id": "b1"}); err != nil || count("nb") != 1 {
		t.Fatalf("notifikasi toko lain tidak boleh terhapus: %v", err)
	}
	if _, err := actNotificationDelete(ActionCtx{Store: s, User: owner}, Form{"id": "a1"}); err != nil || count("na") != 2 {
		t.Fatalf("hapus satu: %v sisa=%d", err, count("na"))
	}
	if n, err := s.DeleteReadNotifications(owner); err != nil || n != 1 || count("na") != 1 {
		t.Fatalf("hapus yang sudah dibaca: n=%d %v sisa=%d", n, err, count("na"))
	}
}
