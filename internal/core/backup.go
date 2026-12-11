package core

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"
)

// Backup database (sama dengan lib/backup.ts dan lib/backup-offsite.ts):
//   - salinan konsisten lewat VACUUM INTO (aman walau aplikasi sedang menulis), diperiksa integrity_check;
//   - backup lebih tua dari BACKUP_KEEP_DAYS dihapus (hanya backup dari jenis database yang sama);
//   - BACKUP_COPY_CMD menyalin ke luar server, dienkripsi dulu bila BACKUP_ENCRYPT_KEY diisi;
//   - status terakhir di <BACKUP_DIR>/status.json (tampil di halaman admin).
//
// Format file terenkripsi sama persis dengan versi Next: "POSBAK1" | salt(16) | iv(12) | ciphertext | tag(16),
// kunci scrypt(N=2^15, r=8, p=1, 32 byte), AES-256-GCM. Backup lama dari versi Next tetap bisa dibuka.

var backupMagic = []byte("POSBAK1")

const (
	bakSaltLen = 16
	bakIVLen   = 12
	bakTagLen  = 16
)

type BackupStatus struct {
	LastLocalAt       *string `json:"lastLocalAt"`
	LastFile          *string `json:"lastFile"`
	LastSizeBytes     *int64  `json:"lastSizeBytes"`
	OffsiteConfigured bool    `json:"offsiteConfigured"`
	Encrypted         bool    `json:"encrypted"`
	LastOffsiteAt     *string `json:"lastOffsiteAt"`
	LastOffsiteOk     *bool   `json:"lastOffsiteOk"`
	LastError         *string `json:"lastError"`
}

func isoNow() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func sp(s string) *string { return &s }

// BackupEncryptionKey: nil bila tidak diisi; error bila terlalu pendek.
func BackupEncryptionKey() (*string, error) {
	k := strings.TrimSpace(os.Getenv("BACKUP_ENCRYPT_KEY"))
	if k == "" {
		return nil, nil
	}
	if len([]rune(k)) < 16 {
		return nil, errors.New("BACKUP_ENCRYPT_KEY minimal 16 karakter.")
	}
	return &k, nil
}

func deriveBackupKey(pass string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(pass), salt, 1<<15, 8, 1, 32)
}

// EncryptBackup: enkripsi file utuh di memori (GCM standar Go tidak berupa stream).
func EncryptBackup(src, dest, pass string) error {
	plain, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	salt, iv := make([]byte, bakSaltLen), make([]byte, bakIVLen)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	if _, err := rand.Read(iv); err != nil {
		return err
	}
	key, err := deriveBackupKey(pass, salt)
	if err != nil {
		return err
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	sealed := gcm.Seal(nil, iv, plain, nil) // ciphertext | tag
	var buf bytes.Buffer
	buf.Write(backupMagic)
	buf.Write(salt)
	buf.Write(iv)
	buf.Write(sealed)
	return os.WriteFile(dest, buf.Bytes(), 0o600)
}

// DecryptBackup: buka file hasil EncryptBackup (atau versi Next). File tujuan tidak dibuat bila gagal.
func DecryptBackup(src, dest, pass string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	head := len(backupMagic) + bakSaltLen + bakIVLen
	if len(b) < head+bakTagLen {
		return errors.New("File backup terlalu kecil atau rusak.")
	}
	if !bytes.Equal(b[:len(backupMagic)], backupMagic) {
		return errors.New("Bukan file backup terenkripsi.")
	}
	salt := b[len(backupMagic) : len(backupMagic)+bakSaltLen]
	iv := b[len(backupMagic)+bakSaltLen : head]
	key, err := deriveBackupKey(pass, salt)
	if err != nil {
		return err
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, iv, b[head:], nil)
	if err != nil {
		return errors.New("Kata sandi salah atau file backup rusak.")
	}
	return os.WriteFile(dest, plain, 0o600)
}

var backupName = regexp.MustCompile(`^pos-.*\.(db|dump)$`)

// RunBackup: buat backup lokal, periksa, dan hapus backup lama.
func (s *Store) RunBackup(dir string, keepDays int) (file string, removed int, err error) {
	if err = os.MkdirAll(dir, 0o750); err != nil {
		return
	}
	file = BackupPath(dir, ".db")
	if _, err = s.DB.Exec(`VACUUM INTO ?`, file); err != nil {
		return "", 0, fmt.Errorf("membuat salinan: %w", err)
	}
	// Periksa salinan di satu koneksi (ATTACH berlaku per koneksi), dan pastikan bukan mode WAL.
	ctx := context.Background()
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, `ATTACH DATABASE ? AS bak`, file); err != nil {
		return
	}
	var res string
	err = conn.QueryRowContext(ctx, `PRAGMA bak.integrity_check`).Scan(&res)
	if err == nil && res != "ok" {
		err = errors.New("Backup tidak valid: " + res)
	}
	_ = conn.QueryRowContext(ctx, `PRAGMA bak.journal_mode = DELETE`).Scan(new(string))
	_, _ = conn.ExecContext(ctx, `DETACH DATABASE bak`)
	if err != nil {
		os.Remove(file)
		return "", 0, err
	}
	for _, side := range []string{file + "-wal", file + "-shm"} {
		os.Remove(side)
	}
	return file, PruneBackups(dir, file, keepDays), nil
}

func BackupPath(dir, extension string) string {
	stamp := strings.NewReplacer(":", "-", ".", "-").Replace(isoNow())
	return filepath.Join(dir, "pos-"+stamp+extension)
}

func PruneBackups(dir, file string, keepDays int) int {
	var removed int
	cutoff := time.Now().Add(-time.Duration(keepDays) * 24 * time.Hour)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !backupName.MatchString(e.Name()) || filepath.Ext(e.Name()) != filepath.Ext(file) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		if info, e2 := e.Info(); e2 == nil && full != file && info.ModTime().Before(cutoff) {
			if os.Remove(full) == nil {
				removed++
			}
		}
	}
	return removed
}

func ReadBackupStatusFile(dir string) *BackupStatus {
	b, err := os.ReadFile(filepath.Join(dir, "status.json"))
	if err != nil {
		return nil
	}
	var st BackupStatus
	if json.Unmarshal(b, &st) != nil {
		return nil
	}
	return &st
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// ShipBackup: kirim satu file backup ke luar server (dienkripsi dulu bila ada kunci) dan catat statusnya.
func ShipBackup(dir, file string, timeout time.Duration) BackupStatus {
	cmdTpl := strings.TrimSpace(os.Getenv("BACKUP_COPY_CMD"))
	prev := ReadBackupStatusFile(dir)
	st := BackupStatus{LastLocalAt: sp(isoNow()), LastFile: sp(filepath.Base(file)), OffsiteConfigured: cmdTpl != ""}
	if info, err := os.Stat(file); err == nil {
		n := info.Size()
		st.LastSizeBytes = &n
	}
	if prev != nil {
		st.LastOffsiteAt = prev.LastOffsiteAt
	}
	write := func() {
		if b, err := json.MarshalIndent(st, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "status.json"), b, 0o640)
		}
	}
	if cmdTpl == "" {
		write()
		return st
	}
	fail := func(err error) {
		f := false
		st.LastOffsiteOk = &f
		st.LastError = sp(err.Error())
	}
	toSend := file
	key, err := BackupEncryptionKey()
	if err != nil {
		fail(err)
		write()
		return st
	}
	if key != nil {
		tmp := file + ".enc"
		defer os.Remove(tmp)
		if err := EncryptBackup(file, tmp, *key); err != nil {
			fail(err)
			write()
			return st
		}
		toSend, st.Encrypted = tmp, true
	}
	cmd := cmdTpl + " " + shellQuote(toSend)
	if strings.Contains(cmdTpl, "{file}") {
		cmd = strings.ReplaceAll(cmdTpl, "{file}", shellQuote(toSend))
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var stderr bytes.Buffer
	c := exec.CommandContext(ctx, "/bin/sh", "-c", cmd)
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		msg := strings.SplitN(err.Error(), "\n", 2)[0]
		if e := strings.TrimSpace(stderr.String()); e != "" {
			if len(e) > 300 {
				e = e[:300]
			}
			msg += ": " + e
		}
		fail(errors.New(msg))
	} else {
		ok := true
		st.LastOffsiteAt, st.LastOffsiteOk = sp(isoNow()), &ok
	}
	write()
	return st
}
