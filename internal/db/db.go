// Package db membuka database SQLite POS dan menjalankan migrasi.
//
// Database dan migrasinya SAMA PERSIS dengan versi Next.js (folder drizzle/): tabel, kolom, dan catatan
// migrasi di __drizzle_migrations ditulis dengan cara yang sama seperti drizzle-orm. Jadi file database
// yang sedang dipakai server Next.js bisa langsung dibuka program Go ini (dan sebaliknya), tanpa memindahkan data.
//
// Folder drizzle/ di sini adalah salinan dari pos-saas/drizzle (lihat Makefile: make sync-migrations).
package db

import (
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

//go:embed drizzle/*.sql drizzle/meta/_journal.json
var migrations embed.FS

// Open membuka (atau membuat) file database dan menjalankan migrasi yang belum dijalankan.
func Open(path string) (*sql.DB, error) {
	if IsPostgresURL(path) {
		return openPostgres(path)
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, err
		}
	}
	// Pengaturan sama dengan lib/db/index.ts: WAL, foreign key aktif, tunggu kunci tulis sampai 10 detik.
	dsn := "file:" + path + "?_txlock=immediate" +
		"&_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	if path == ":memory:" {
		dsn = "file::memory:?_txlock=immediate&_pragma=foreign_keys(1)"
	}
	d, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		d.SetMaxOpenConns(1) // tiap koneksi :memory: adalah database terpisah
	} else {
		// Banyak koneksi untuk pembaca (laporan, dashboard, halaman); penulis bergiliran di core.Store.tx.
		d.SetMaxOpenConns(24)
		d.SetMaxIdleConns(8)
	}
	d.SetConnMaxIdleTime(5 * time.Minute)
	if err := d.Ping(); err != nil {
		return nil, err
	}
	if err := Migrate(d); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

type journal struct {
	Entries []struct {
		When int64  `json:"when"`
		Tag  string `json:"tag"`
	} `json:"entries"`
}

// Migrate meniru migrate() drizzle-orm untuk SQLite: migrasi dengan waktu (journal "when") lebih baru dari
// catatan terakhir dijalankan berurutan dalam satu transaksi, lalu dicatat (hash sha256 isi file, created_at).
func Migrate(d *sql.DB) error {
	if _, err := d.Exec(`CREATE TABLE IF NOT EXISTS "__drizzle_migrations" (
				id SERIAL PRIMARY KEY,
				hash text NOT NULL,
				created_at numeric
			)`); err != nil {
		return err
	}
	raw, err := migrations.ReadFile("drizzle/meta/_journal.json")
	if err != nil {
		return err
	}
	var j journal
	if err := json.Unmarshal(raw, &j); err != nil {
		return fmt.Errorf("journal migrasi rusak: %w", err)
	}
	var last sql.NullFloat64
	if err := d.QueryRow(`SELECT created_at FROM "__drizzle_migrations" ORDER BY created_at DESC LIMIT 1`).Scan(&last); err != nil && err != sql.ErrNoRows {
		return err
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, e := range j.Entries {
		if last.Valid && int64(last.Float64) >= e.When {
			continue
		}
		body, err := migrations.ReadFile("drizzle/" + e.Tag + ".sql")
		if err != nil {
			return fmt.Errorf("file migrasi %s tidak ada: %w", e.Tag, err)
		}
		stmts := strings.Split(string(body), "--> statement-breakpoint")
		if e.Tag == "0030_product_units" {
			if stmts, err = adaptSellUnits(tx, stmts); err != nil {
				return err
			}
		}
		for _, stmt := range stmts {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("migrasi %s: %w", e.Tag, err)
			}
		}
		sum := sha256.Sum256(body)
		if _, err := tx.Exec(`INSERT INTO "__drizzle_migrations" ("hash", "created_at") VALUES (?, ?)`, hex.EncodeToString(sum[:]), e.When); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// adaptSellUnits: database dari varian 1.5.24 lain (tabel sell_units, kolom sale_items.unit_name/unit_factor sudah ada)
// dipindahkan ke struktur product_packagings. Satuan dengan isi pecahan dibulatkan (minimal 2).
// Database tanpa sell_units menjalankan migrasi 0030 apa adanya.
func adaptSellUnits(tx *sql.Tx, stmts []string) ([]string, error) {
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'sell_units'`).Scan(&n); err != nil || n == 0 {
		return stmts, err
	}
	out := []string{}
	for _, s := range stmts {
		t := strings.TrimSpace(s)
		if strings.HasPrefix(t, "ALTER TABLE sale_items ADD COLUMN unit_") {
			continue // sudah ada
		}
		out = append(out, s)
	}
	out = append(out,
		`INSERT INTO product_packagings (id, tenant_id, product_id, name, factor, barcode, price, member_price, wholesale_price,
			effective_price, effective_member_price, effective_wholesale_price, created_at)
		WITH b AS (
			SELECT su.*, su.rowid AS rid, max(2, CAST(round(su.factor) AS INTEGER)) AS f, p.price AS bp, p.member_price AS bm, p.wholesale_price AS bw
			FROM sell_units su JOIN products p ON p.id = su.product_id AND p.tenant_id = su.tenant_id
		), e AS (
			SELECT *, CASE WHEN price > 0 THEN price ELSE bp * f END AS ep FROM b
		), m AS (
			SELECT *, CASE WHEN member_price > 0 THEN member_price WHEN bm > 0 AND bm <> bp THEN bm * f ELSE ep END AS em FROM e
		)
		SELECT id, tenant_id, product_id, name, f, coalesce(barcode, ''), nullif(price, 0), nullif(member_price, 0), nullif(wholesale_price, 0),
			ep, em, CASE WHEN wholesale_price > 0 THEN wholesale_price WHEN bw > 0 AND bw <> bm THEN bw * f ELSE em END, unixepoch()
		FROM m ORDER BY rid`,
		`UPDATE sale_items SET unit_factor = max(1, CAST(round(unit_factor) AS INTEGER)) WHERE unit_factor IS NOT NULL`,
		`DROP TABLE sell_units`,
	)
	return out, nil
}
