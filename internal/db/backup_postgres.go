package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// BackupPostgres saves a consistent custom-format archive and checks its table of contents.
func BackupPostgres(ctx context.Context, dsn, output string) error {
	u, err := postgresURL(dsn)
	if err != nil {
		return err
	}
	config, err := pgx.ParseConfig(u.String())
	if err != nil {
		return errors.New("format DATABASE_URL PostgreSQL tidak valid")
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o750); err != nil {
		return err
	}
	pass, err := os.CreateTemp("", "arvepos-pgpass-*")
	if err != nil {
		return err
	}
	defer os.Remove(pass.Name())
	escape := strings.NewReplacer(`\`, `\\`, ":", `\:`)
	if strings.ContainsAny(config.Password, "\r\n") {
		pass.Close()
		return errors.New("kata sandi PostgreSQL berisi karakter baris baru")
	}
	_, err = fmt.Fprintln(pass, "*:*:*:*:"+escape.Replace(config.Password))
	if closeErr := pass.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	dump, err := os.CreateTemp(filepath.Dir(output), ".pos-dump-*")
	if err != nil {
		return err
	}
	defer os.Remove(dump.Name())
	if err := dump.Close(); err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, "pg_dump", "--no-password", "--format=custom", "--no-owner", "--no-acl",
		"--file", dump.Name(), "--host", config.Host, "--port", strconv.Itoa(int(config.Port)),
		"--username", config.User)
	cmd.Env = append(os.Environ(), "PGDATABASE="+config.Database, "PGPASSWORD=", "PGPASSFILE="+pass.Name(),
		"PGCONNECT_TIMEOUT=15")
	for param, key := range map[string]string{
		"sslmode": "PGSSLMODE", "sslrootcert": "PGSSLROOTCERT", "channel_binding": "PGCHANNELBINDING",
	} {
		if value := u.Query().Get(param); value != "" {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("pg_dump: %w %s", err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.CommandContext(ctx, "pg_restore", "--list", dump.Name()).CombinedOutput(); err != nil {
		return fmt.Errorf("pg_restore --list: %w %s", err, strings.TrimSpace(string(out)))
	}
	return os.Rename(dump.Name(), output)
}
