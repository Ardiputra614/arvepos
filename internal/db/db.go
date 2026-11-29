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
		for _, stmt := range strings.Split(string(body), "--> statement-breakpoint") {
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
