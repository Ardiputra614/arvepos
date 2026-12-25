package core

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"posgo/internal/db"
	"posgo/internal/r2"
)

// Padanan lib/media.ts dan lib/cloudinary.ts: gambar disimpan di Cloudflare R2 (bila diatur), Cloudinary, atau di server
// sendiri. Gambar di R2 dan di server memakai alamat yang sama, /media/pos/….

const (
	MediaPrefix    = "/media/"
	MaxUploadBytes = 5 * 1024 * 1024
	ticketTTL      = 10 * time.Minute
	uploadFormats  = "jpg,jpeg,png,webp,gif"
)

var (
	folderRe   = regexp.MustCompile(`^pos/[A-Za-z0-9_-]{1,64}$`)
	fileRe     = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|png|webp|gif)$`)
	localURLRe = regexp.MustCompile(`^/media/(pos/[A-Za-z0-9_-]{1,64})/([0-9a-f-]{36}\.(?:jpg|png|webp|gif))$`)
	cloudRe    = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	badURLRe   = regexp.MustCompile(`[\s"'<>\\]`)
	versionRe  = regexp.MustCompile(`^v\d+/`)
	MediaTypes = map[string]string{"jpg": "image/jpeg", "png": "image/png", "webp": "image/webp", "gif": "image/gif"}
)

// UploadDir memakai UPLOAD_DIR atau direktori data server.
func UploadDir() string {
	if c := strings.TrimSpace(os.Getenv("UPLOAD_DIR")); c != "" {
		p, _ := filepath.Abs(c)
		return p
	}
	p, _ := filepath.Abs(filepath.Join(serverDataDir(), "uploads"))
	return p
}

func serverDataDir() string {
	source := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if source == "" || db.IsPostgresURL(source) {
		return "data"
	}
	return filepath.Dir(source)
}

func LocalUploadsEnabled() bool { return os.Getenv("DISABLE_LOCAL_UPLOADS") != "1" }

type CloudinaryConfig struct{ CloudName, APIKey, APISecret string }

func Cloudinary() *CloudinaryConfig {
	c := CloudinaryConfig{strings.TrimSpace(os.Getenv("CLOUDINARY_CLOUD_NAME")), strings.TrimSpace(os.Getenv("CLOUDINARY_API_KEY")), strings.TrimSpace(os.Getenv("CLOUDINARY_API_SECRET"))}
	if c.CloudName == "" || c.APIKey == "" || c.APISecret == "" || !cloudRe.MatchString(c.CloudName) {
		return nil
	}
	return &c
}

func ImageUploadEnabled() bool {
	return r2.FromEnv() != nil || Cloudinary() != nil || LocalUploadsEnabled()
}

func uploadMac(secret, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("upload:" + body))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// UploadTicket: tiket 10 menit yang mengunci folder tujuan (dibuat setelah izin dicek).
func UploadTicket(secret, folder string, now time.Time) (string, error) {
	if !folderRe.MatchString(folder) {
		return "", errors.New("Folder upload tidak valid.")
	}
	body := folder + "|" + strconv.FormatInt(now.Add(ticketTTL).UnixMilli(), 10)
	return base64.RawURLEncoding.EncodeToString([]byte(body)) + "." + uploadMac(secret, body), nil
}

func VerifyTicket(secret, ticket string, now time.Time) string {
	b64, mac, ok := strings.Cut(ticket, ".")
	if !ok || b64 == "" || mac == "" || strings.Contains(mac, ".") {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(b64, "="))
	if err != nil {
		return ""
	}
	body := string(raw)
	if !hmac.Equal([]byte(mac), []byte(uploadMac(secret, body))) {
		return ""
	}
	folder, exp, _ := strings.Cut(body, "|")
	n, err := strconv.ParseFloat(exp, 64)
	if !folderRe.MatchString(folder) || err != nil || !(n > float64(now.UnixMilli())) {
		return ""
	}
	return folder
}

// SniffImage: jenis gambar dari isi file, bukan dari nama atau header.
func SniffImage(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return "jpg"
	case len(b) >= 8 && b[0] == 0x89 && b[1] == 0x50 && b[2] == 0x4e && b[3] == 0x47:
		return "png"
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	case len(b) >= 6 && string(b[0:4]) == "GIF8":
		return "gif"
	}
	return ""
}

// SaveImage: simpan gambar, kembalikan alamat relatif /media/…
func SaveImage(folder string, b []byte) (string, error) {
	if !folderRe.MatchString(folder) {
		return "", BusinessError("Folder upload tidak valid.")
	}
	if len(b) == 0 {
		return "", BusinessError("File kosong.")
	}
	if len(b) > MaxUploadBytes {
		return "", BusinessError("Ukuran gambar maksimal 5 MB.")
	}
	ext := SniffImage(b)
	if ext == "" {
		return "", BusinessError("File harus berupa gambar JPG, PNG, WebP, atau GIF.")
	}
	name := NewUUID() + "." + ext
	if b2 := r2.FromEnv(); b2 != nil {
		if err := b2.Put(folder+"/"+name, MediaTypes[ext], b); err != nil {
			slog.Error("upload ke R2 gagal", "err", err)
			return "", BusinessError("Gambar gagal disimpan. Coba lagi sebentar lagi.")
		}
		return MediaPrefix + folder + "/" + name, nil
	}
	dir := filepath.Join(UploadDir(), filepath.FromSlash(folder))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(b); err != nil {
		return "", err
	}
	return MediaPrefix + folder + "/" + name, nil
}

// MediaFile: path di disk untuk /media/pos/<folder>/<file>, atau "" bila tidak sah.
func MediaFile(segments []string) (file, contentType string) {
	if len(segments) != 3 {
		return "", ""
	}
	folder, name := segments[0]+"/"+segments[1], segments[2]
	if !folderRe.MatchString(folder) || !fileRe.MatchString(name) {
		return "", ""
	}
	base := UploadDir()
	p := filepath.Join(base, segments[0], segments[1], name)
	if !strings.HasPrefix(p, base+string(filepath.Separator)) {
		return "", ""
	}
	return p, MediaTypes[name[strings.LastIndex(name, ".")+1:]]
}

// maxStoredBytes: batas baca dari R2; file pindahan dari Cloudinary bisa lebih besar dari batas upload.
const maxStoredBytes = 25 * 1024 * 1024

// ErrMediaNotFound: gambar tidak ada di R2 maupun di server.
var ErrMediaNotFound = errors.New("gambar tidak ditemukan")

// ReadMedia: isi gambar /media/pos/<folder>/<file>. Dengan R2 diatur, R2 dibaca dulu; file lama yang belum
// dipindahkan tetap dibaca dari folder server.
func ReadMedia(segments []string) (data []byte, contentType string, err error) {
	file, typ := MediaFile(segments)
	if file == "" {
		return nil, "", ErrMediaNotFound
	}
	var remote error
	if b := r2.FromEnv(); b != nil {
		data, remote = b.Get(strings.Join(segments, "/"), maxStoredBytes)
		if remote == nil {
			return data, typ, nil
		}
	}
	if data, err = os.ReadFile(file); err == nil {
		return data, typ, nil
	}
	if remote != nil && !errors.Is(remote, r2.ErrNotFound) {
		return nil, "", remote
	}
	return nil, "", ErrMediaNotFound
}

func IsLocalMediaURL(u, folder string) bool {
	m := localURLRe.FindStringSubmatch(u)
	if m == nil {
		return false
	}
	if folder != "" {
		return m[1] == folder
	}
	return strings.HasPrefix(m[1], "pos/")
}

// IsAllowedImageURL: hanya gambar dari Cloudinary sendiri (folder pos/) atau dari server sendiri (/media/pos/).
func IsAllowedImageURL(u, folder string) bool {
	if IsLocalMediaURL(u, folder) {
		return true
	}
	c := Cloudinary()
	if c == nil || JSLen(u) > 500 || badURLRe.MatchString(u) {
		return false
	}
	prefix := "https://res.cloudinary.com/" + c.CloudName + "/image/upload/"
	if !strings.HasPrefix(u, prefix) {
		return false
	}
	rest := versionRe.ReplaceAllString(u[len(prefix):], "")
	if folder != "" {
		return strings.HasPrefix(rest, folder+"/")
	}
	return strings.HasPrefix(rest, "pos/")
}

// NormalizeImageURL: alamat lengkap https://domain/media/… disimpan lagi sebagai alamat relatif.
func NormalizeImageURL(raw string) string {
	l := strings.ToLower(raw)
	if !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if strings.HasPrefix(u.Path, MediaPrefix) && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && !strings.Contains(raw, "#") {
		return u.Path
	}
	return raw
}

// UploadSignature: tiket upload lewat server (R2 atau folder server), atau tanda tangan Cloudinary.
func UploadSignature(secret, folder string, now time.Time) (map[string]any, error) {
	useR2 := r2.FromEnv() != nil
	if c := Cloudinary(); c != nil && !useR2 {
		ts := now.Unix()
		h := sha1.Sum([]byte("allowed_formats=" + uploadFormats + "&folder=" + folder + "&timestamp=" + strconv.FormatInt(ts, 10) + c.APISecret))
		return map[string]any{"ok": true, "mode": "cloudinary", "cloudName": c.CloudName, "apiKey": c.APIKey, "folder": folder, "timestamp": ts,
			"signature": hex.EncodeToString(h[:]), "allowedFormats": uploadFormats}, nil
	}
	if useR2 || LocalUploadsEnabled() {
		t, err := UploadTicket(secret, folder, now)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "mode": "local", "uploadUrl": "/api/uploads/image", "ticket": t, "folder": folder}, nil
	}
	return nil, BusinessError("Upload gambar belum diaktifkan oleh pengelola.")
}
