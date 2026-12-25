// Program POS: satu file berisi server API, aplikasi web, tugas berkala, dan perintah pemeliharaan.
//
//	pos                                   jalankan server (bawaan), alamat HOST:PORT (bawaan semua alamat, port 3000)
//	pos jobs                              jalankan tugas langganan sekali (untuk cron atau pengecekan)
//	pos backup                            backup database (+ salin ke luar server bila BACKUP_COPY_CMD diisi)
//	pos backup-decrypt <file.enc> <hasil.db>  buka backup terenkripsi (perlu BACKUP_ENCRYPT_KEY)
//	pos superadmin <email> ["Nama"]       buat akun Super Admin (password dari SUPERADMIN_PASSWORD atau ditanya)
//	pos reset-password <email>            ganti password satu akun (dari RESET_PASSWORD atau ditanya)
//
//	pos import-sqlite <file.db>            salin data SQLite ke database PostgreSQL baru
//
// Database: DATABASE_URL (URL PostgreSQL atau jalur file SQLite).
package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"posgo/internal/core"
	"posgo/internal/db"
	"posgo/internal/r2"
	"posgo/internal/server"
)

func main() {
	loadDotEnv(".env")
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "", "serve":
		serve()
	case "jobs":
		runJobs()
	case "backup":
		runBackup()
	case "import-sqlite":
		runImportSQLite(os.Args[2:])
	case "backup-decrypt":
		runBackupDecrypt(os.Args[2:])
	case "pindah-r2":
		// Salin gambar lama (folder server dan Cloudinary) ke Cloudflare R2. Tanpa --yes hanya menghitung.
		d, _ := openDB()
		err := core.MoveImagesToR2(d, len(os.Args) > 2 && os.Args[2] == "--yes", os.Stdout)
		d.Close()
		if err != nil {
			fail(err.Error())
		}
	case "superadmin":
		runSuperadmin(os.Args[2:])
	case "reset-password":
		runResetPassword(os.Args[2:])
	case "weekly-recap":
		// Rekap mingguan Super Admin untuk minggu lalu: ditampilkan, dan dikirim bila diberi --kirim.
		d, _ := openDB()
		st := &core.Store{DB: d}
		wib := core.Now().In(core.WIB)
		end := time.Date(wib.Year(), wib.Month(), wib.Day(), 0, 0, 0, 0, core.WIB)
		for end.Weekday() != time.Monday {
			end = end.AddDate(0, 0, -1)
		}
		body, title := st.WeeklyRecapText(end.AddDate(0, 0, -7), end)
		fmt.Println(title)
		fmt.Println(body)
		if len(os.Args) > 2 && os.Args[2] == "--kirim" {
			core.PushSync = true
			st.PushSuperAdmins(core.PushMsg{Topic: core.TopicWeekly, Title: title, Body: body, Screen: "/admin", Tag: "mingguan"})
			fmt.Println("Dikirim ke browser Super Admin yang mengaktifkan notifikasi.")
		}
		d.Close()
	case "push-check":
		// Periksa pengaturan push notifikasi (file Firebase, token Google, kunci VAPID).
		for _, l := range core.PushCheck() {
			fmt.Println(l)
		}
	case "vapid-keys":
		// Kunci Web Push untuk notifikasi browser Super Admin. Hasilnya disalin sendiri ke .env (tidak ditulis otomatis).
		pub, priv, err := core.NewVapidKeys()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("Salin dua baris ini ke .env server, lalu jalankan ulang ./pos:")
		fmt.Println("VAPID_PUBLIC_KEY=" + pub)
		fmt.Println("VAPID_PRIVATE_KEY=" + priv)
	default:
		fmt.Fprintln(os.Stderr, "Perintah tidak dikenal:", cmd)
		fmt.Fprintln(os.Stderr, "Pakai: pos [serve|jobs|backup|import-sqlite|backup-decrypt|superadmin|reset-password|vapid-keys|push-check|weekly-recap [--kirim]|pindah-r2 [--yes]]")
		os.Exit(1)
	}
}

func databaseURL() string {
	value := env("DATABASE_URL", "")
	if value == "" {
		fail("Isi DATABASE_URL dengan URL PostgreSQL atau jalur file SQLite.")
	}
	return value
}

func openDB() (*sql.DB, string) {
	dbPath := databaseURL()
	d, err := db.Open(dbPath)
	if err != nil {
		fail("buka database: " + err.Error())
	}
	if db.IsPostgres(d) {
		return d, "postgresql"
	}
	return d, dbPath
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func serve() {
	if len(os.Getenv("SESSION_SECRET")) < 32 {
		slog.Error("SESSION_SECRET harus diisi minimal 32 karakter di .env")
		os.Exit(1)
	}
	if missing := r2.Incomplete(); missing != nil {
		slog.Warn("R2 belum dipakai karena variabelnya belum lengkap", "kurang", strings.Join(missing, ", "))
	}
	d, dbPath := openDB()
	defer d.Close()

	// HOST=127.0.0.1 (atau ::1) supaya hanya bisa diakses lewat reverse proxy di server yang sama.
	// Kosong = semua alamat (perilaku lama).
	addr := net.JoinHostPort(env("HOST", ""), env("PORT", "3000"))
	app := server.New(d, dbPath)
	app.StartJobs()
	// Tanpa WriteTimeout: /events (SSE) dan unduhan APK memang lama. ReadTimeout hanya untuk membaca permintaan.
	srv := &http.Server{Addr: addr, Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 2 * time.Minute,
		IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
	go func() {
		slog.Info("POS berjalan", "alamat", addr, "database", dbPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server berhenti", "err", err)
			os.Exit(1)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func runImportSQLite(args []string) {
	if len(args) != 1 {
		fail("Pemakaian: pos import-sqlite <file.db>")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	tables, rows, err := db.ImportSQLite(ctx, args[0], env("DATABASE_URL", ""))
	if err != nil {
		fail("Impor gagal: " + err.Error())
	}
	fmt.Printf("Impor selesai. %d baris disalin dari %d tabel.\n", rows, tables)
}

func runJobs() {
	d, _ := openDB()
	defer d.Close()
	r := (&core.Store{DB: d}).RunSubscriptionJobs(core.Now())
	del := strings.Join(r.Deleted, ", ")
	if del == "" {
		del = "-"
	}
	fmt.Printf("Dicek: %d usaha. Pemberitahuan: %d. Dihapus: %s\n", r.Checked, r.Notices, del)
}

func runBackup() {
	dir := env("BACKUP_DIR", "./backups")
	keep := 14
	if v := strings.TrimSpace(os.Getenv("BACKUP_KEEP_DAYS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			fail("BACKUP_KEEP_DAYS harus angka minimal 1.")
		}
		keep = n
	}
	var file string
	var removed int
	dsn := databaseURL()
	if db.IsPostgresURL(dsn) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		_, noDump := exec.LookPath("pg_dump")
		if format := strings.ToLower(strings.TrimSpace(os.Getenv("BACKUP_FORMAT"))); format == "sqlite" || (format == "" && noDump != nil) {
			// Tanpa pg_dump: salinan lengkap berformat SQLite (bisa dibuka versi SQLite, dipulihkan dengan import-sqlite).
			if noDump != nil && format == "" {
				fmt.Fprintln(os.Stderr, "pg_dump tidak terpasang: backup dibuat sebagai file SQLite (pulihkan dengan pos import-sqlite).")
			}
			file = core.BackupPath(dir, ".db")
			d, _ := openDB()
			_, err := db.ExportSQLite(ctx, d, file)
			d.Close()
			cancel()
			if err != nil {
				os.Remove(file)
				fail("Backup PostgreSQL gagal: " + err.Error())
			}
			_ = os.Chmod(file, 0o600)
		} else {
			file = core.BackupPath(dir, ".dump")
			err := db.BackupPostgres(ctx, dsn, file)
			cancel()
			if err != nil {
				fail("Backup PostgreSQL gagal: " + err.Error())
			}
		}
		removed = core.PruneBackups(dir, file, keep)
	} else {
		d, _ := openDB()
		defer d.Close()
		var err error
		file, removed, err = (&core.Store{DB: d}).RunBackup(dir, keep)
		if err != nil {
			fail("Backup SQLite gagal: " + err.Error())
		}
	}
	fmt.Printf("Backup dibuat: %s. Backup lama yang dihapus: %d.\n", file, removed)
	st := core.ShipBackup(dir, file, 30*time.Minute)
	switch {
	case !st.OffsiteConfigured:
		fmt.Fprintln(os.Stderr, "Peringatan: BACKUP_COPY_CMD kosong, backup hanya ada di server ini.")
	case st.LastOffsiteOk != nil && *st.LastOffsiteOk:
		if st.Encrypted {
			fmt.Println("Tersalin ke luar server (terenkripsi).")
		} else {
			fmt.Println("Tersalin ke luar server (TIDAK terenkripsi, isi BACKUP_ENCRYPT_KEY).")
		}
	default:
		msg := "tidak diketahui"
		if st.LastError != nil {
			msg = *st.LastError
		}
		fmt.Fprintln(os.Stderr, "Salin ke luar server GAGAL: "+msg)
		os.Exit(2)
	}
}

func runBackupDecrypt(args []string) {
	if len(args) < 2 {
		fail("Pakai: pos backup-decrypt <file.enc> <hasil.db>")
	}
	key, err := core.BackupEncryptionKey()
	if err != nil {
		fail(err.Error())
	}
	if key == nil {
		fail("Isi BACKUP_ENCRYPT_KEY dengan kata sandi yang sama saat backup dibuat.")
	}
	if err := core.DecryptBackup(args[0], args[1], *key); err != nil {
		fail(err.Error())
	}
	fmt.Printf("Backup berhasil dibuka: %s. Ikuti panduan pemulihan sesuai jenis database.\n", args[1])
}

var emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// askSecret: baca kata sandi dari terminal tanpa ditampilkan (bila stdin terminal).
func askSecret(prompt string) string {
	fmt.Print(prompt)
	hide := exec.Command("stty", "-echo")
	hide.Stdin = os.Stdin
	hidden := hide.Run() == nil
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if hidden {
		show := exec.Command("stty", "echo")
		show.Stdin = os.Stdin
		_ = show.Run()
		fmt.Println()
	}
	return strings.TrimRight(line, "\r\n")
}

func runSuperadmin(args []string) {
	email, name := "", "Super Admin"
	if len(args) > 0 {
		email = strings.ToLower(strings.TrimSpace(args[0]))
	}
	if len(args) > 1 && strings.TrimSpace(args[1]) != "" {
		name = strings.TrimSpace(args[1])
	}
	if !emailRe.MatchString(email) {
		fail(`Pemakaian: pos superadmin email@anda.com "Nama Anda"`)
	}
	password, ok := os.LookupEnv("SUPERADMIN_PASSWORD")
	if !ok {
		password = askSecret("Kata sandi (min. 12 karakter): ")
	}
	if n := len([]rune(password)); n < 12 || len(password) > 72 {
		fail("Kata sandi harus 12 sampai 72 karakter.")
	}
	d, _ := openDB()
	defer d.Close()
	var x string
	if d.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&x) == nil {
		fail("Email itu sudah terdaftar.")
	}
	var platformID string
	if err := d.QueryRow(`SELECT id FROM tenants WHERE slug = ?`, core.PlatformSlug).Scan(&platformID); err == sql.ErrNoRows {
		platformID = core.NewUUID()
		if _, err := d.Exec(`INSERT INTO tenants (id, name, slug, plan, created_at) VALUES (?, 'Platform', ?, 'pro', ?)`, platformID, core.PlatformSlug, time.Now().Unix()); err != nil {
			fail("Gagal membuat toko platform: " + err.Error())
		}
	} else if err != nil {
		fail(err.Error())
	}
	// Toko platform hanya boleh berisi akun Super Admin. Ada akun lain = toko itu bukan buatan perintah ini.
	rows, err := d.Query(`SELECT email FROM users WHERE tenant_id = ? AND role != 'SUPERADMIN'`, platformID)
	if err != nil {
		fail(err.Error())
	}
	var others []string
	for rows.Next() {
		var e string
		if rows.Scan(&e) == nil {
			others = append(others, e)
		}
	}
	rows.Close()
	if len(others) > 0 {
		fail(fmt.Sprintf(`Toko "%s" berisi akun bukan Super Admin (%s). Periksa database sebelum melanjutkan.`, core.PlatformSlug, strings.Join(others, ", ")))
	}
	hash, err := core.HashPassword(password)
	if err != nil {
		fail(err.Error())
	}
	now := time.Now().Unix()
	if _, err := d.Exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role, email_verified_at, created_at) VALUES (?, ?, ?, ?, ?, 'SUPERADMIN', ?, ?)`,
		core.NewUUID(), platformID, name, email, hash, now, now); err != nil {
		fail("Gagal membuat akun: " + err.Error())
	}
	fmt.Printf("Super Admin dibuat: %s. Masuk lewat /login.\n", email)
}

func runResetPassword(args []string) {
	email := ""
	if len(args) > 0 {
		email = strings.ToLower(strings.TrimSpace(args[0]))
	}
	if !emailRe.MatchString(email) {
		fail("Pemakaian: pos reset-password email@anda.com")
	}
	d, _ := openDB()
	defer d.Close()
	var id string
	if err := d.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		fail("Akun dengan email itu tidak ditemukan.")
	}
	password, ok := os.LookupEnv("RESET_PASSWORD")
	if !ok {
		password = askSecret("Password baru untuk " + email + " (min. 8 karakter): ")
	}
	if n := len([]rune(password)); n < 8 || len(password) > 72 {
		fail("Password harus 8 sampai 72 karakter.")
	}
	hash, err := core.HashPassword(password)
	if err != nil {
		fail(err.Error())
	}
	if _, err := d.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, id); err != nil {
		fail(err.Error())
	}
	fmt.Printf("Password %s sudah diganti. Sesi lama akun itu tidak berlaku lagi.\n", email)
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv: baca KEY=VALUE dari .env (nilai yang sudah ada di environment tidak ditimpa).
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v)
		}
	}
}
