package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

//go:embed postgres/*.sql
var postgresMigrations embed.FS

func IsPostgresURL(value string) bool {
	return strings.HasPrefix(value, "postgres://") || strings.HasPrefix(value, "postgresql://")
}

func IsPostgres(d *sql.DB) bool {
	_, ok := d.Driver().(postgresDriver)
	return ok
}

func postgresURL(dsn string) (*url.URL, error) {
	u, err := url.Parse(dsn)
	if err != nil || !IsPostgresURL(dsn) || u.Hostname() == "" {
		return nil, errors.New("format DATABASE_URL PostgreSQL tidak valid")
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasSuffix(host, ".neon.tech") || strings.HasSuffix(host, ".neon.com") {
		options := u.Query()
		options.Set("sslmode", "verify-full")
		if options.Get("sslrootcert") == "" {
			options.Set("sslrootcert", "system")
		}
		u.RawQuery = options.Encode()
	}
	return u, nil
}

func connectPostgres(ctx context.Context, dsn string) (*sql.DB, error) {
	u, err := postgresURL(dsn)
	if err != nil {
		return nil, err
	}
	config, err := pgx.ParseConfig(u.String())
	if err != nil {
		return nil, errors.New("format DATABASE_URL PostgreSQL tidak valid")
	}
	config.ConnectTimeout = 15 * time.Second
	config.RuntimeParams["search_path"] = "public"
	// Membuka koneksi baru ke database yang jauh makan sekitar tujuh perjalanan bolak-balik (TCP, TLS, masuk), dan query
	// pertamanya dua kali lipat karena disiapkan dulu. Jadi koneksi yang sudah ada disimpan lebih lama, dan hanya
	// diperiksa (ping) bila menganggur lebih dari 30 detik, bukan tiap 1 detik seperti bawaan pustaka.
	// Batas 8 koneksi sengaja tidak dinaikkan: paket database kecil hanya memberi 15 sampai 20 koneksi.
	d := sql.OpenDB(postgresConnector{stdlib.GetConnector(*config, stdlib.OptionShouldPing(func(_ context.Context, p stdlib.ShouldPingParams) bool {
		return p.IdleDuration > 30*time.Second
	}))})
	d.SetMaxOpenConns(8)
	d.SetMaxIdleConns(8) // sama dengan batasnya, supaya koneksi tidak dibuka-tutup saat satu halaman memakai beberapa
	d.SetConnMaxIdleTime(30 * time.Minute)
	if err := d.PingContext(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func openPostgres(dsn string) (*sql.DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	d, err := connectPostgres(ctx, dsn)
	if err != nil {
		return nil, err
	}
	tx, err := d.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
		_, err = migratePostgres(ctx, tx)
		if err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		d.Close()
		return nil, fmt.Errorf("migrasi PostgreSQL: %w", err)
	}
	// Gagal di sini tidak menghentikan aplikasi; dicoba lagi saat dinyalakan berikutnya.
	if err := hardenPublicAPI(ctx, d); err != nil {
		slog.Warn("akses API publik database (Supabase) belum tertutup", "err", err)
	}
	return d, nil
}

// publicAPIRoles: peran API publik Supabase (PostgREST). Di PostgreSQL biasa peran ini tidak ada.
//
// Supabase membuka tabel schema public lewat REST API kepada peran anon dan authenticated. ARVEPoS tidak memakai API
// itu (server tersambung langsung), jadi untuk setiap tabel milik pengguna aplikasi: Row Level Security dinyalakan
// tanpa kebijakan (semua peran selain pemilik ditolak) dan hak anon/authenticated dicabut, juga untuk tabel baru.
// Pemilik tabel tidak terkena RLS, jadi server tetap berjalan seperti biasa.
const hardenPublicAPISQL = `DO $$
DECLARE t record; r record;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname IN ('anon', 'authenticated')) THEN RETURN; END IF;
  FOR t IN SELECT c.oid::regclass AS name, c.relkind AS kind, c.relrowsecurity AS rls FROM pg_class c
    WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p', 'S') AND pg_get_userbyid(c.relowner) = current_user
  LOOP
    IF t.kind <> 'S' AND NOT t.rls THEN
      EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t.name);
    END IF;
    FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
      EXECUTE format('REVOKE ALL ON %s %s FROM %I', CASE WHEN t.kind = 'S' THEN 'SEQUENCE' ELSE 'TABLE' END, t.name, r.rolname);
    END LOOP;
  END LOOP;
  FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM %I', r.rolname);
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON SEQUENCES FROM %I', r.rolname);
  END LOOP;
END $$`

func hardenPublicAPI(ctx context.Context, d *sql.DB) error {
	tx, err := d.BeginTx(ctx, nil) // memegang kunci tulis global, sama seperti migrasi
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	// Jangan menahan start bila ada pembaca yang lama memegang tabel.
	if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '5s'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, hardenPublicAPISQL); err != nil {
		return err
	}
	return tx.Commit()
}

// migratePostgres is called under the same transaction lock as ordinary writes.
// The returned flag says whether this transaction created the application schema.
func migratePostgres(ctx context.Context, tx *sql.Tx) (bool, error) {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS __arvepos_pg_migrations (version integer PRIMARY KEY)`); err != nil {
		return false, err
	}
	var version int
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(version), 0) FROM __arvepos_pg_migrations`).Scan(&version); err != nil {
		return false, err
	}
	fresh := version == 0
	// postgres/0001.sql = skema awal; 0002.sql dst. = migrasi berikutnya (berurutan, tidak boleh diubah setelah rilis).
	for {
		next := version + 1
		body, err := postgresMigrations.ReadFile(fmt.Sprintf("postgres/%04d.sql", next))
		if err != nil {
			break // tidak ada migrasi berikutnya
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			return false, fmt.Errorf("migrasi PostgreSQL %04d: %w", next, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO __arvepos_pg_migrations (version) VALUES ($1)`, next); err != nil {
			return false, err
		}
		version = next
	}
	if version == 0 {
		return false, errors.New("skema PostgreSQL tidak ditemukan di build ini")
	}
	return fresh, nil
}

type postgresConnector struct {
	driver.Connector
}

func (c postgresConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &postgresConn{conn.(*stdlib.Conn)}, nil
}

func (c postgresConnector) Driver() driver.Driver { return postgresDriver{} }

type postgresDriver struct{}

func (postgresDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("gunakan connector PostgreSQL ARVEPoS")
}

type postgresConn struct {
	*stdlib.Conn
}

func (c *postgresConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *postgresConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.BeginTx(ctx, opts)
	if err != nil || opts.ReadOnly {
		return tx, err
	}
	// SQLite BEGIN IMMEDIATE previously serialized writes across processes.
	// Take a transaction-scoped lock before reading stock or allocating invoice numbers.
	//   - Transaksi biasa: kunci tulis global (eksklusif), bergiliran seperti di SQLite.
	//   - Transaksi satu usaha (WithTenantLock, jalur ramai kasir): kunci global bersama + kunci usaha eksklusif.
	//     Toko yang berbeda berjalan bersamaan, satu toko tetap bergiliran, dan transaksi global tetap menunggu semuanya.
	lockCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if tenant, ok := ctx.Value(tenantLockKey{}).(string); ok && tenant != "" {
		_, err = c.Conn.Conn().Exec(lockCtx, `SELECT pg_advisory_xact_lock_shared($1), pg_advisory_xact_lock($2, hashtext($3))`,
			int64(writeLock), int32(tenantLockSpace), tenant)
	} else {
		_, err = c.Conn.Conn().Exec(lockCtx, `SELECT pg_advisory_xact_lock($1)`, int64(writeLock))
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

const (
	writeLock       = 0x41525645504F53
	tenantLockSpace = 0x4152 // ruang kunci (int4, int4) khusus usaha, terpisah dari kunci global bigint
)

type tenantLockKey struct{}

// WithTenantLock: transaksi tulis yang dibuka dengan konteks ini hanya mengubah data satu usaha, jadi cukup antre
// per usaha (lihat BeginTx). Tidak berpengaruh di SQLite.
func WithTenantLock(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, tenantLockKey{}, tenantID)
}

func (c *postgresConn) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

func (c *postgresConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	return c.Conn.PrepareContext(ctx, postgresParams(query))
}

func (c *postgresConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if len(args) > 0 {
		query = postgresParams(query)
	}
	r, err := c.Conn.ExecContext(ctx, query, args)
	logSQLError(query, err)
	return r, err
}

func (c *postgresConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) > 0 {
		query = postgresParams(query)
	}
	r, err := c.Conn.QueryContext(ctx, query, args)
	logSQLError(query, err)
	return r, err
}

// SQL_LOG_ERRORS=1: catat query yang ditolak PostgreSQL (selain data kembar dan bentrok transaksi) ke log.
// Berguna saat uji: query gaya SQLite yang lolos dari pemeriksaan akan langsung terlihat.
var logSQLErrors = os.Getenv("SQL_LOG_ERRORS") == "1"

func logSQLError(query string, err error) {
	if !logSQLErrors || err == nil || IsRetryable(err) {
		return
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return
	}
	slog.Warn("sql gagal", "err", err.Error(), "sql", strings.Join(strings.Fields(query), " "))
}

func (c *postgresConn) CheckNamedValue(value *driver.NamedValue) error {
	arg, err := driver.DefaultParameterConverter.ConvertValue(value.Value)
	if err != nil {
		return err
	}
	// Existing flag columns are integer-valued on both databases.
	if b, ok := arg.(bool); ok {
		arg = int64(0)
		if b {
			arg = int64(1)
		}
	}
	value.Value = arg
	return nil
}

func postgresParams(query string) string {
	if !strings.Contains(query, "?") {
		return query
	}
	var out strings.Builder
	var quote byte
	next := 1
	for i := 0; i < len(query); i++ {
		ch := query[i]
		switch {
		case quote != 0:
			out.WriteByte(ch)
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"':
			quote = ch
			out.WriteByte(ch)
		case ch == '?':
			out.WriteByte('$')
			out.WriteString(strconv.Itoa(next))
			next++
		default:
			out.WriteByte(ch)
		}
	}
	return out.String()
}

// IsRetryable: transaksi dibatalkan karena bentrok dengan transaksi lain (serialization failure / deadlock) dan aman diulang.
func IsRetryable(err error) bool {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code == "40001" || pe.Code == "40P01"
	}
	return false
}
