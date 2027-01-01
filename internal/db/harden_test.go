package db

import (
	"database/sql"
	"net/url"
	"os"
	"testing"
)

// Meniru Supabase: peran anon diberi hak ke semua tabel baru di schema public, dan aplikasi masuk sebagai pemilik
// biasa (bukan superuser). Butuh ARVEPOS_TEST_PG_ADMIN_URL: PostgreSQL sementara dengan hak superuser.
func TestHardenPublicAPI(t *testing.T) {
	adminURL := os.Getenv("ARVEPOS_TEST_PG_ADMIN_URL")
	if adminURL == "" {
		t.Skip("set ARVEPOS_TEST_PG_ADMIN_URL to a disposable PostgreSQL superuser URL")
	}
	run := func(d *sql.DB, queries ...string) {
		t.Helper()
		for _, q := range queries {
			if _, err := d.Exec(q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	}
	open := func(raw string) *sql.DB {
		t.Helper()
		d, err := sql.Open("pgx", raw)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	}
	admin := open(adminURL)
	run(admin, `DROP DATABASE IF EXISTS harden_test`, `DROP ROLE IF EXISTS harden_owner`,
		`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'anon') THEN CREATE ROLE anon; END IF; END $$`,
		`CREATE ROLE harden_owner LOGIN PASSWORD 'uji'`, `CREATE DATABASE harden_test OWNER harden_owner`)

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/harden_test"
	inside := open(u.String())
	run(inside, `ALTER SCHEMA public OWNER TO harden_owner`, `GRANT USAGE ON SCHEMA public TO anon`,
		`ALTER DEFAULT PRIVILEGES FOR ROLE harden_owner IN SCHEMA public GRANT ALL ON TABLES TO anon`)

	u.User = url.UserPassword("harden_owner", "uji")
	app, err := Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	var tables, open_ int
	if err := inside.QueryRow(`SELECT count(*), count(*) FILTER (WHERE NOT relrowsecurity OR has_table_privilege('anon', oid, 'select, insert, update, delete'))
		FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r'`).Scan(&tables, &open_); err != nil {
		t.Fatal(err)
	}
	if tables < 50 || open_ != 0 {
		t.Fatalf("tabel %d, masih terbuka %d", tables, open_)
	}
	// Server (pemilik tabel) tetap bisa menulis dan membaca walau RLS menyala.
	if _, err := app.Exec(`INSERT INTO tenants (id, name, slug, business_type) VALUES ('t1', 'Toko', 't1', 'RETAIL')`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := app.QueryRow(`SELECT count(*) FROM tenants WHERE id = ?`, "t1").Scan(&n); err != nil || n != 1 {
		t.Fatalf("pemilik harus tetap bisa membaca: %d %v", n, err)
	}
}
