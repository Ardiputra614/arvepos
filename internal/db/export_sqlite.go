package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"
)

// ExportSQLite menyalin seluruh isi PostgreSQL ke satu file SQLite baru dengan skema SQLite asli (semua migrasi dan
// indeks). Dipakai `pos backup` bila pg_dump tidak terpasang, atau bila BACKUP_FORMAT=sqlite.
// File hasil bisa dibuka ARVEPoS versi SQLite (rollback) dan dikembalikan ke PostgreSQL dengan `pos import-sqlite`.
// Isi dibaca dalam satu transaksi REPEATABLE READ, jadi konsisten walau server sedang dipakai.
func ExportSQLite(ctx context.Context, src *sql.DB, file string) (map[string]int64, error) {
	if _, err := os.Stat(file); err == nil {
		return nil, fmt.Errorf("file %s sudah ada", file)
	}
	dst, err := Open(file) // skema SQLite lengkap lewat migrasi biasa
	if err != nil {
		return nil, err
	}
	defer dst.Close()
	stx, err := src.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer stx.Rollback() //nolint:errcheck
	rows, err := stx.QueryContext(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name <> '__arvepos_pg_migrations' ORDER BY table_name, ordinal_position`)
	if err != nil {
		return nil, err
	}
	type table struct {
		name string
		cols []string
	}
	var tables []table
	for rows.Next() {
		var t, c string
		if err := rows.Scan(&t, &c); err != nil {
			rows.Close()
			return nil, err
		}
		if len(tables) == 0 || tables[len(tables)-1].name != t {
			tables = append(tables, table{name: t})
		}
		tables[len(tables)-1].cols = append(tables[len(tables)-1].cols, c)
	}
	rows.Close()

	conn, err := dst.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return nil, err
	}
	dtx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer dtx.Rollback() //nolint:errcheck
	counts := map[string]int64{}
	for _, t := range tables {
		have := map[string]bool{}
		r, err := dtx.QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, t.name)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var n string
			if r.Scan(&n) == nil {
				have[n] = true
			}
		}
		r.Close()
		if len(have) == 0 {
			return nil, fmt.Errorf("tabel %s tidak ada di skema SQLite", t.name)
		}
		if _, err := dtx.ExecContext(ctx, `DELETE FROM "`+t.name+`"`); err != nil { // data bawaan migrasi (paket) diganti isi asli
			return nil, err
		}
		sel, ins := []string{}, []string{}
		for _, c := range t.cols {
			if c != "rowid" && !have[c] {
				return nil, fmt.Errorf("kolom %s.%s tidak ada di skema SQLite", t.name, c)
			}
			sel = append(sel, `"`+c+`"`)
			if c == "rowid" {
				ins = append(ins, "rowid")
			} else {
				ins = append(ins, `"`+c+`"`)
			}
		}
		stmt, err := dtx.PrepareContext(ctx, `INSERT INTO "`+t.name+`" (`+strings.Join(ins, ", ")+`) VALUES (`+strings.TrimSuffix(strings.Repeat("?, ", len(ins)), ", ")+`)`)
		if err != nil {
			return nil, err
		}
		order := ""
		if have["rowid"] || contains(t.cols, "rowid") {
			order = ` ORDER BY "rowid"`
		}
		src, err := stx.QueryContext(ctx, `SELECT `+strings.Join(sel, ", ")+` FROM "`+t.name+`"`+order)
		if err != nil {
			stmt.Close()
			return nil, err
		}
		vals := make([]any, len(sel))
		ptrs := make([]any, len(sel))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		var n int64
		for src.Next() {
			if err := src.Scan(ptrs...); err != nil {
				src.Close()
				stmt.Close()
				return nil, err
			}
			for i, v := range vals {
				switch x := v.(type) {
				case bool:
					if x {
						vals[i] = int64(1)
					} else {
						vals[i] = int64(0)
					}
				case time.Time:
					vals[i] = x.Unix()
				}
			}
			if _, err := stmt.ExecContext(ctx, vals...); err != nil {
				src.Close()
				stmt.Close()
				return nil, fmt.Errorf("tulis %s: %w", t.name, err)
			}
			n++
		}
		src.Close()
		stmt.Close()
		counts[t.name] = n
	}
	if err := dtx.Commit(); err != nil {
		return nil, err
	}
	var res string
	if err := conn.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
		return nil, fmt.Errorf("file backup tidak valid: %v %s", err, res)
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA journal_mode = DELETE`); err != nil { // satu file saja, tanpa -wal
		return nil, err
	}
	return counts, nil
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
