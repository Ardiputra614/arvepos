package r2

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Contoh "GET Object" dari dokumentasi AWS Signature V4 (nilai contoh publik, bukan kunci sungguhan).
func TestAuthorizationMatchesAWSExample(t *testing.T) {
	empty := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	got := authorization("AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "us-east-1", "GET", "/test.txt",
		[][2]string{{"host", "examplebucket.s3.amazonaws.com"}, {"range", "bytes=0-9"}, {"x-amz-content-sha256", empty}, {"x-amz-date", "20130524T000000Z"}},
		empty, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	if !strings.HasSuffix(got, "Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41") {
		t.Fatalf("tanda tangan salah: %s", got)
	}
}

func TestPutGetDelete(t *testing.T) {
	files := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=key/") {
			w.WriteHeader(403)
			return
		}
		switch r.Method {
		case http.MethodPut:
			files[r.URL.Path], _ = io.ReadAll(r.Body)
		case http.MethodGet:
			b, ok := files[r.URL.Path]
			if !ok {
				w.WriteHeader(404)
				_, _ = io.WriteString(w, "<Code>NoSuchKey</Code>")
				return
			}
			_, _ = w.Write(b)
		case http.MethodDelete:
			delete(files, r.URL.Path)
			w.WriteHeader(204)
		}
	}))
	defer srv.Close()
	b := &Bucket{Endpoint: srv.URL, Name: "gambar", Key: "key", Secret: "secret"}
	if err := b.Put("pos/a/b.png", "image/png", []byte("isi")); err != nil {
		t.Fatal(err)
	}
	if _, ok := files["/gambar/pos/a/b.png"]; !ok {
		t.Fatalf("alamat objek salah: %v", files)
	}
	if got, err := b.Get("pos/a/b.png", 10); err != nil || string(got) != "isi" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if _, err := b.Get("pos/a/b.png", 2); err == nil {
		t.Fatal("batas ukuran harus berlaku")
	}
	if err := b.Delete("pos/a/b.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get("pos/a/b.png", 10); !errors.Is(err, ErrNotFound) {
		t.Fatalf("harus ErrNotFound: %v", err)
	}
}

func TestFromEnv(t *testing.T) {
	for _, k := range append(envNames, "R2_ENDPOINT") {
		t.Setenv(k, "")
	}
	if FromEnv() != nil || Incomplete() != nil {
		t.Fatal("kosong berarti mati tanpa peringatan")
	}
	t.Setenv("R2_BUCKET", "gambar")
	if FromEnv() != nil || len(Incomplete()) != 3 {
		t.Fatalf("sebagian terisi: %v", Incomplete())
	}
	t.Setenv("R2_ACCOUNT_ID", "abc")
	t.Setenv("R2_ACCESS_KEY_ID", "k")
	t.Setenv("R2_SECRET_ACCESS_KEY", "s")
	b := FromEnv()
	if b == nil || b.Endpoint != "https://abc.r2.cloudflarestorage.com" || Incomplete() != nil {
		t.Fatalf("FromEnv = %+v", b)
	}
}
