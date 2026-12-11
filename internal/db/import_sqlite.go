package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ImportSQLite copies a consistent, read-only SQLite snapshot to a fresh PostgreSQL database.
func ImportSQLite(ctx context.Context, source, destination string) (int, int64, error) {
	if !IsPostgresURL(destination) {
		return 0, 0, errors.New("DATABASE_URL harus berisi URL PostgreSQL untuk impor")
	}
	path, err := filepath.Abs(source)
	if err != nil {
		return 0, 0, err
	}
	if info, err := os.Stat(path); err != nil {
		return 0, 0, err
	} else if !info.Mode().IsRegular() {
		return 0, 0, errors.New("sumber impor harus berupa file SQLite")
	}
	// File asli tidak diubah: dibuat salinan konsisten (VACUUM INTO, termasuk isi WAL), lalu salinan itu dimigrasi
	// sampai versi terbaru. Jadi pos.db dari versi lama (1.5.23, atau 1.5.24 varian lain) bisa langsung diimpor.
	snapshot, cleanup, err := migratedSnapshot(path)
	if err != nil {
		return 0, 0, err
	}
	defer cleanup()
	path = snapshot
	dsn := (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(10000)"}).String()
	sqlite, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return 0, 0, err
	}
	defer sqlite.Close()
	read, err := sqlite.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, 0, err
	}
	defer read.Rollback()

	postgres, err := connectPostgres(ctx, destination)
	if err != nil {
		return 0, 0, err
	}
	defer postgres.Close()
	write, err := postgres.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer write.Rollback()

	fresh, err := migratePostgres(ctx, write)
	if err != nil {
		return 0, 0, err
	}
	if !fresh {
		return 0, 0, errors.New("database tujuan sudah diinisialisasi. Pakai database PostgreSQL baru dan impor sebelum menyalakan server")
	}
	tables, err := importTables(ctx, read, write)
	if err != nil {
		return 0, 0, err
	}
	if _, err := write.ExecContext(ctx, `SET CONSTRAINTS ALL DEFERRED; DELETE FROM plans`); err != nil {
		return 0, 0, err
	}
	var total int64
	for _, table := range tables {
		count, err := importTableRows(ctx, read, write, table)
		if err != nil {
			return 0, 0, fmt.Errorf("impor tabel %s: %w", table.name, err)
		}
		total += count
	}
	if _, err := write.ExecContext(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
		return 0, 0, fmt.Errorf("validasi relasi data: %w", err)
	}
	if err := write.Commit(); err != nil {
		return 0, 0, err
	}
	return len(tables), total, nil
}

type importTable struct {
	name    string
	columns []string
}

func importTables(ctx context.Context, read, write *sql.Tx) ([]importTable, error) {
	rows, err := write.QueryContext(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name <> '__arvepos_pg_migrations'
		ORDER BY table_name, ordinal_position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []importTable
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return nil, err
		}
		if len(tables) == 0 || tables[len(tables)-1].name != table {
			tables = append(tables, importTable{name: table})
		}
		if column != "rowid" {
			last := &tables[len(tables)-1]
			last.columns = append(last.columns, column)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var sourceCount int
	if err := read.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table'
		AND substr(name, 1, 7) <> 'sqlite_' AND name <> '__drizzle_migrations'`).Scan(&sourceCount); err != nil {
		return nil, err
	}
	if sourceCount != len(tables) {
		return nil, fmt.Errorf("jumlah tabel berbeda (SQLite %d, PostgreSQL %d). Buat backup SQLite dari ARVEPoS 1.5.24 terlebih dahulu", sourceCount, len(tables))
	}
	for _, table := range tables {
		var count int
		if err := read.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info(?)`, table.name).Scan(&count); err != nil {
			return nil, err
		}
		if count != len(table.columns) {
			return nil, fmt.Errorf("kolom tabel %s berbeda. Buat backup SQLite dari ARVEPoS 1.5.24 terlebih dahulu", table.name)
		}
	}
	return tables, nil
}

func importTableRows(ctx context.Context, read, write *sql.Tx, table importTable) (int64, error) {
	name := pgx.Identifier{table.name}.Sanitize()
	columns := []string{"rowid"}
	for _, col := range table.columns {
		// Qualify the SQLite columns to fail on missing names even if double-quoted strings are enabled.
		columns = append(columns, pgx.Identifier{col}.Sanitize())
	}
	selectCols := "src." + strings.Join(columns, ", src.")
	rows, err := read.QueryContext(ctx, "SELECT "+selectCols+" FROM "+name+" AS src ORDER BY src.rowid")
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	const batchSize = 100
	n := len(columns)
	args := make([]any, 0, batchSize*n)
	dest := make([]any, n)
	values := make([]any, n)
	for i := range dest {
		dest[i] = &values[i]
	}
	params := make([]string, n)
	for i := range params {
		params[i] = "?"
	}
	valueList := "(" + strings.Join(params, ",") + ")"
	prefix := "INSERT INTO " + name + " (" + strings.Join(columns, ", ") + ") VALUES "
	var copied int64
	flush := func() error {
		count := len(args) / n
		stmt := prefix + strings.Repeat(valueList+",", count-1) + valueList
		result, err := write.ExecContext(ctx, stmt, args...)
		if err != nil {
			return err
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if inserted != int64(count) {
			return fmt.Errorf("jumlah baris hasil salinan berbeda: %d dari %d", inserted, count)
		}
		copied += inserted
		args = args[:0]
		return nil
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return 0, err
		}
		args = append(args, values...)
		if len(args) == cap(args) {
			if err := flush(); err != nil {
				return 0, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(args) != 0 {
		if err := flush(); err != nil {
			return 0, err
		}
	}
	// Future writes must use rowids after the last imported record.
	_, err = write.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence(?, 'rowid'),
		greatest(coalesce(max(rowid), 0), 1), coalesce(max(rowid), 0) > 0) FROM `+name, name)
	return copied, err
}

// migratedSnapshot: salinan sementara file SQLite yang sudah dimigrasi ke versi terbaru.
func migratedSnapshot(path string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "arvepos-impor-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	out := filepath.Join(dir, "salinan.db")
	src, err := sql.Open("sqlite3", (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(10000)"}).String())
	if err != nil {
		cleanup()
		return "", nil, err
	}
	_, err = src.Exec(`VACUUM INTO ?`, out)
	src.Close()
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("membuat salinan SQLite: %w", err)
	}
	d, err := Open(out) // menjalankan migrasi SQLite yang belum ada
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("migrasi salinan SQLite: %w", err)
	}
	if _, err := d.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		d.Close()
		cleanup()
		return "", nil, err
	}
	d.Close()
	return out, cleanup, nil
}
