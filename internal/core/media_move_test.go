package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"posgo/internal/db"
)

func fakeR2(t *testing.T) map[string][]byte {
	var mu sync.Mutex
	files := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key := strings.TrimPrefix(r.URL.Path, "/gambar/")
		switch r.Method {
		case http.MethodPut:
			files[key], _ = io.ReadAll(r.Body)
		default:
			b, ok := files[key]
			if !ok {
				w.WriteHeader(404)
				return
			}
			_, _ = w.Write(b)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("R2_ENDPOINT", srv.URL)
	t.Setenv("R2_BUCKET", "gambar")
	t.Setenv("R2_ACCESS_KEY_ID", "k")
	t.Setenv("R2_SECRET_ACCESS_KEY", "s")
	return files
}

const testPNG = "\x89PNG\r\n\x1a\nisi"

func TestUploadAndReadGoThroughR2(t *testing.T) {
	files := fakeR2(t)
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	t.Setenv("CLOUDINARY_CLOUD_NAME", "demo")
	t.Setenv("CLOUDINARY_API_KEY", "a")
	t.Setenv("CLOUDINARY_API_SECRET", "b")

	sig, err := UploadSignature("rahasia", "pos/toko", Now())
	if err != nil || sig["mode"] != "local" {
		t.Fatalf("dengan R2 upload harus lewat server: %v %v", sig, err)
	}
	u, err := SaveImage("pos/toko", []byte(testPNG))
	if err != nil || !IsAllowedImageURL(u, "pos/toko") {
		t.Fatalf("SaveImage = %q, %v", u, err)
	}
	key := strings.TrimPrefix(u, MediaPrefix)
	if string(files[key]) != testPNG {
		t.Fatalf("tidak tersimpan di R2: %v", files)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(key))); !os.IsNotExist(err) {
		t.Fatal("dengan R2 file tidak perlu ditulis ke server")
	}
	data, typ, err := ReadMedia(strings.Split(key, "/"))
	if err != nil || typ != "image/png" || string(data) != testPNG {
		t.Fatalf("ReadMedia = %q %q %v", data, typ, err)
	}

	// File lama yang hanya ada di server tetap terbaca.
	old := "pos/toko/00000000-0000-0000-0000-000000000001.png"
	_ = os.MkdirAll(filepath.Join(dir, "pos", "toko"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, filepath.FromSlash(old)), []byte(testPNG), 0o644)
	if data, _, err := ReadMedia(strings.Split(old, "/")); err != nil || string(data) != testPNG {
		t.Fatalf("file lama: %v", err)
	}
	if _, _, err := ReadMedia([]string{"pos", "toko", "00000000-0000-0000-0000-000000000002.png"}); err != ErrMediaNotFound {
		t.Fatalf("harus tidak ditemukan: %v", err)
	}
}

func TestMoveImagesToR2(t *testing.T) {
	files := fakeR2(t)
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	local := "pos/toko/00000000-0000-0000-0000-000000000001.png"
	_ = os.MkdirAll(filepath.Join(dir, "pos", "toko"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, filepath.FromSlash(local)), []byte(testPNG), 0o644)

	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	const first = "https://res.cloudinary.com/demo/image/upload/v1/pos/landing/foto.png"
	const second = first + ".jpg" // berawalan sama dengan first, tidak boleh ikut terganti
	if _, err := d.Exec(`INSERT INTO platform_settings (key, value, updated_at) VALUES ('landing', ?, 1)`, `{"a":"`+first+`","b":"`+second+`"}`); err != nil {
		t.Fatal(err)
	}
	orig := fetchImage
	fetches := 0
	fetchImage = func(string) ([]byte, error) { fetches++; return []byte(testPNG), nil }
	defer func() { fetchImage = orig }()

	var out strings.Builder
	if err := MoveImagesToR2(d, false, &out); err != nil || len(files) != 0 || fetches != 0 {
		t.Fatalf("tanpa --yes tidak boleh mengubah: %v, %v", err, out.String())
	}
	if err := MoveImagesToR2(d, true, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	var v string
	_ = d.QueryRow(`SELECT value FROM platform_settings WHERE key = 'landing'`).Scan(&v)
	if strings.Contains(v, "cloudinary") || strings.Count(v, `"/media/pos/landing/`) != 2 {
		t.Fatalf("alamat belum diganti: %s", v)
	}
	if len(files) != 3 || string(files[local]) != testPNG {
		t.Fatalf("isi R2: %d", len(files))
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(local))); err != nil {
		t.Fatal("file asli tidak boleh dihapus")
	}
	out.Reset()
	if err := MoveImagesToR2(d, true, &out); err != nil || fetches != 2 || !strings.Contains(out.String(), "0 disalin, 1 sudah ada") {
		t.Fatalf("jalan kedua: %v, fetches %d\n%s", err, fetches, out.String())
	}
}
