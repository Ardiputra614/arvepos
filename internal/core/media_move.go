package core

import (
	"crypto/sha1"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"posgo/internal/r2"
)

// Memindahkan gambar lama ke R2 (perintah: pos pindah-r2). Aslinya tidak dihapus: file di server tetap ada dan
// gambar di Cloudinary tetap ada. Aman dijalankan berulang.

var cloudURLRe = regexp.MustCompile(`https://res\.cloudinary\.com/[A-Za-z0-9_-]+/image/upload/(?:v\d+/)?(pos/[A-Za-z0-9_-]{1,64})/[^"'<>\\\s?#/]+`)

// fetchImage diganti di tes.
var fetchImage = func(u string) ([]byte, error) {
	client := &http.Client{Timeout: time.Minute}
	res, err := client.Get(u)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxStoredBytes+1))
	if err == nil && len(data) > maxStoredBytes {
		err = errors.New("gambar terlalu besar")
	}
	return data, err
}

// MoveImagesToR2 menyalin file /media ke R2, lalu memindahkan gambar Cloudinary (products.image_url dan
// platform_settings) dan mengganti alamatnya di database. apply=false hanya menghitung.
func MoveImagesToR2(db *sql.DB, apply bool, out io.Writer) error {
	b := r2.FromEnv()
	if b == nil {
		return errors.New("R2 belum diatur: isi R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY dan R2_BUCKET di .env")
	}
	if err := b.Check(); err != nil {
		return fmt.Errorf("R2 tidak bisa diakses, periksa kunci dan nama bucket: %w", err)
	}
	failed := 0

	// 1. File di server.
	var copied, present int
	root := UploadDir()
	err := filepath.WalkDir(filepath.Join(root, "pos"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, _ := filepath.Rel(root, p)
		key := filepath.ToSlash(rel)
		file, typ := MediaFile(strings.Split(key, "/"))
		if d.IsDir() || file == "" || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		size, err := b.Size(key)
		if err == nil && size == info.Size() {
			present++
			return nil
		}
		if err != nil && !errors.Is(err, r2.ErrNotFound) {
			return err
		}
		copied++
		if !apply {
			return nil
		}
		data, err := os.ReadFile(file)
		if err == nil {
			err = b.Put(key, typ, data)
		}
		if err != nil {
			copied--
			failed++
			fmt.Fprintf(out, "GAGAL %s: %v\n", key, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "File di server (%s): %d %s, %d sudah ada di R2.\n", root, copied, verb(apply, "disalin", "akan disalin"), present)

	// 2. Gambar Cloudinary yang dipakai di database.
	urls, err := cloudinaryInUse(db)
	if err != nil {
		return err
	}
	moved := 0
	for _, u := range urls {
		if !apply {
			moved++
			continue
		}
		newURL, err := moveCloudinary(db, b, u)
		if err != nil {
			failed++
			fmt.Fprintf(out, "GAGAL %s: %v\n", u, err)
			continue
		}
		moved++
		fmt.Fprintf(out, "%s -> %s\n", u, newURL)
	}
	fmt.Fprintf(out, "Gambar Cloudinary: %d %s.\n", moved, verb(apply, "dipindahkan", "akan dipindahkan"))

	if failed > 0 {
		return fmt.Errorf("%d gambar gagal; jalankan lagi untuk mencoba ulang", failed)
	}
	if !apply {
		fmt.Fprintln(out, "Belum ada yang diubah. Jalankan lagi dengan --yes untuk memindahkan.")
	}
	return nil
}

func verb(apply bool, done, plan string) string {
	if apply {
		return done
	}
	return plan
}

// cloudinaryInUse: semua alamat gambar Cloudinary (folder pos/) di produk dan pengaturan platform.
func cloudinaryInUse(db *sql.DB) ([]string, error) {
	seen := map[string]bool{}
	for _, q := range []string{
		`SELECT image_url FROM products WHERE image_url LIKE 'https://res.cloudinary.com/%'`,
		`SELECT value FROM platform_settings WHERE value LIKE '%res.cloudinary.com/%'`,
	} {
		rows, err := db.Query(q)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return nil, err
			}
			for _, u := range cloudURLRe.FindAllString(v, -1) {
				seen[u] = true
			}
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	urls := make([]string, 0, len(seen))
	for u := range seen {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	return urls, nil
}

// moveCloudinary mengunduh satu gambar, menyimpannya di R2, lalu mengganti alamatnya di database. Nama file
// diturunkan dari alamat lama, jadi mengulang tidak membuat salinan baru.
func moveCloudinary(db *sql.DB, b *r2.Bucket, u string) (string, error) {
	m := cloudURLRe.FindStringSubmatch(u)
	data, err := fetchImage(u)
	if err != nil {
		return "", err
	}
	ext := SniffImage(data)
	if ext == "" {
		return "", errors.New("bukan gambar JPG, PNG, WebP atau GIF")
	}
	h := fmt.Sprintf("%x", sha1.Sum([]byte(u)))
	key := path.Join(m[1], h[:8]+"-"+h[8:12]+"-"+h[12:16]+"-"+h[16:20]+"-"+h[20:32]+"."+ext)
	if err := b.Put(key, MediaTypes[ext], data); err != nil {
		return "", err
	}
	newURL := MediaPrefix + key

	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE products SET image_url = ? WHERE image_url = ?`, newURL, u); err != nil {
		return "", err
	}
	rows, err := tx.Query(`SELECT key, value FROM platform_settings WHERE value LIKE '%res.cloudinary.com/%'`)
	if err != nil {
		return "", err
	}
	changed := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return "", err
		}
		// Hanya alamat yang persis sama, bukan yang sekadar berawalan sama.
		next := cloudURLRe.ReplaceAllStringFunc(v, func(found string) string {
			if found == u {
				return newURL
			}
			return found
		})
		if next != v {
			changed[k] = next
		}
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	for k, v := range changed {
		if _, err := tx.Exec(`UPDATE platform_settings SET value = ? WHERE key = ?`, v, k); err != nil {
			return "", err
		}
	}
	return newURL, tx.Commit()
}
