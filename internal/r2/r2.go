// Package r2 menyimpan file di Cloudflare R2 lewat API yang kompatibel S3 (tanda tangan AWS Signature V4, tanpa SDK).
// Bucket tetap privat: hanya server yang memegang kuncinya, dan gambar tetap disajikan di /media/….
package r2

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// ErrNotFound: objek tidak ada di bucket.
var ErrNotFound = errors.New("r2: file tidak ada")

const region = "auto"

// Bucket adalah satu bucket R2. Endpoint: https://<account>.r2.cloudflarestorage.com.
type Bucket struct {
	Endpoint, Name, Key, Secret string
	Client                      *http.Client
}

var envNames = []string{"R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_BUCKET"}

// FromEnv: nil bila belum diatur. R2_ENDPOINT (opsional) menggantikan alamat dari R2_ACCOUNT_ID, mis. bucket yurisdiksi EU.
func FromEnv() *Bucket {
	v := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	ep := strings.TrimRight(v("R2_ENDPOINT"), "/")
	if ep == "" && v("R2_ACCOUNT_ID") != "" {
		ep = "https://" + v("R2_ACCOUNT_ID") + ".r2.cloudflarestorage.com"
	}
	if ep == "" || v("R2_ACCESS_KEY_ID") == "" || v("R2_SECRET_ACCESS_KEY") == "" || v("R2_BUCKET") == "" {
		return nil
	}
	return &Bucket{Endpoint: ep, Name: v("R2_BUCKET"), Key: v("R2_ACCESS_KEY_ID"), Secret: v("R2_SECRET_ACCESS_KEY")}
}

// Incomplete: nama variabel yang masih kosong bila baru sebagian yang diisi (salah ketik mudah terlewat).
func Incomplete() []string {
	var missing []string
	filled := false
	for _, k := range envNames {
		if strings.TrimSpace(os.Getenv(k)) != "" {
			filled = true
		} else if k != "R2_ACCOUNT_ID" || strings.TrimSpace(os.Getenv("R2_ENDPOINT")) == "" {
			missing = append(missing, k)
		}
	}
	if !filled {
		return nil
	}
	return missing
}

var client = &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Put mengunggah (menimpa) satu objek.
func (b *Bucket) Put(key, contentType string, data []byte) error {
	res, err := b.do(http.MethodPut, key, contentType, data)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return failure("simpan", key, res)
	}
	return nil
}

// Get mengambil isi objek, paling banyak max byte.
func (b *Bucket) Get(key string, max int64) ([]byte, error) {
	res, err := b.do(http.MethodGet, key, "", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, failure("baca", key, res)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("r2: %s lebih besar dari %d byte", key, max)
	}
	return data, nil
}

// Size: ukuran objek, atau ErrNotFound. Jawaban HEAD tanpa isi, jadi pastikan dulu bucket-nya benar (Check).
func (b *Bucket) Size(key string) (int64, error) {
	res, err := b.do(http.MethodHead, key, "", nil)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, failure("cek", key, res)
	}
	return res.ContentLength, nil
}

// Check memastikan alamat, kunci dan nama bucket benar tanpa menulis apa pun.
func (b *Bucket) Check() error {
	if _, err := b.Get("_cek/tidak-ada", 1); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

// Delete menghapus objek; objek yang tidak ada bukan kesalahan.
func (b *Bucket) Delete(key string) error {
	res, err := b.do(http.MethodDelete, key, "", nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 && res.StatusCode != http.StatusNotFound {
		return failure("hapus", key, res)
	}
	return nil
}

func failure(op, key string, res *http.Response) error {
	short, _ := io.ReadAll(io.LimitReader(res.Body, 300))
	// NoSuchBucket juga 404: jangan disamakan dengan objek yang belum ada.
	if res.StatusCode == http.StatusNotFound && !bytes.Contains(short, []byte("NoSuchBucket")) {
		return ErrNotFound
	}
	return fmt.Errorf("r2: %s %s: HTTP %d %s", op, key, res.StatusCode, strings.TrimSpace(string(short)))
}

func (b *Bucket) do(method, key, contentType string, data []byte) (*http.Response, error) {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "..") {
		return nil, fmt.Errorf("r2: nama file tidak sah: %q", key)
	}
	u, err := url.Parse(strings.TrimRight(b.Endpoint, "/"))
	if err != nil {
		return nil, err
	}
	u.Path += "/" + b.Name + "/" + key
	u.RawPath = encodePath(u.Path)
	req, err := http.NewRequest(method, u.String(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	now := time.Now().UTC()
	headers := [][2]string{{"host", u.Host}, {"x-amz-content-sha256", hex.EncodeToString(sum[:])}, {"x-amz-date", now.Format(amzDate)}}
	req.Header.Set("x-amz-content-sha256", headers[1][1])
	req.Header.Set("x-amz-date", headers[2][1])
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Authorization", authorization(b.Key, b.Secret, region, method, u.EscapedPath(), headers, headers[1][1], now))
	c := b.Client
	if c == nil {
		c = client
	}
	return c.Do(req)
}

const amzDate = "20060102T150405Z"

// authorization membuat header Authorization SigV4. headers: nama huruf kecil, sudah urut abjad.
func authorization(key, secret, region, method, path string, headers [][2]string, payload string, t time.Time) string {
	var canonical, signed strings.Builder
	for i, h := range headers {
		canonical.WriteString(h[0] + ":" + h[1] + "\n")
		if i > 0 {
			signed.WriteByte(';')
		}
		signed.WriteString(h[0])
	}
	request := strings.Join([]string{method, path, "", canonical.String(), signed.String(), payload}, "\n")
	day := t.Format("20060102")
	scope := day + "/" + region + "/s3/aws4_request"
	h := sha256.Sum256([]byte(request))
	toSign := "AWS4-HMAC-SHA256\n" + t.Format(amzDate) + "\n" + scope + "\n" + hex.EncodeToString(h[:])
	k := mac(mac(mac(mac([]byte("AWS4"+secret), day), region), "s3"), "aws4_request")
	return "AWS4-HMAC-SHA256 Credential=" + key + "/" + scope + ", SignedHeaders=" + signed.String() + ", Signature=" + hex.EncodeToString(mac(k, toSign))
}

func mac(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

// encodePath: setiap byte selain A-Z a-z 0-9 - _ . ~ / di-escape, seperti diminta SigV4.
func encodePath(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || strings.IndexByte("-_.~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
