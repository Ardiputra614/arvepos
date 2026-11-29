package core

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Padanan app/actions/sosmed.ts: Super Admin mengunggah gambar/video promosi langsung dari browser ke Cloudinary,
// lalu server memverifikasi file lewat Admin API Cloudinary dan membuat DRAFT Buffer lewat CLI buffer-publisher.

const socialMaxBytes = 100_000_000

var (
	socialFolderRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	socialIDRe      = regexp.MustCompile(`^[A-Za-z0-9_-]{36}$`)
	socialPublicRe  = regexp.MustCompile(`^[\w/-]+$`)
	channelIDRe     = regexp.MustCompile(`^[\w-]+$`)
	versionSegRe    = regexp.MustCompile(`^v\d+$`)
	verifiedDraftRe = regexp.MustCompile(`Verified draft: post_id=(\S+) channel_id=(\S+)`)
	SocialFormats   = map[string]string{"image": "jpg,jpeg,png,webp,gif", "video": "mp4,mov,webm,m4v"}
)

func SocialMediaFolder() string {
	if f := strings.TrimSpace(os.Getenv("SOCIAL_MEDIA_FOLDER")); socialFolderRe.MatchString(f) {
		return f
	}
	return "arvepos-social"
}

// SignSocialUpload: tanda tangan satu kali upload ke <folder>/<uuid>; public_id dan jenis file ikut ditandatangani.
func SignSocialUpload(mediaType, publicID, folderMode string, now time.Time) map[string]any {
	c := Cloudinary()
	folder := SocialMediaFolder()
	formats, ok := SocialFormats[mediaType]
	if c == nil || !ok || !strings.HasPrefix(publicID, folder+"/") || !socialIDRe.MatchString(publicID[len(folder)+1:]) {
		return nil
	}
	ts := now.Unix()
	params := map[string]string{"allowed_formats": formats, "public_id": publicID, "timestamp": strconv.FormatInt(ts, 10)}
	if folderMode == "dynamic" {
		params["asset_folder"] = folder
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + params[k]
	}
	h := sha1.Sum([]byte(strings.Join(parts, "&") + c.APISecret))
	out := map[string]any{"cloud": c.CloudName, "apiKey": c.APIKey, "timestamp": ts, "publicId": publicID, "allowedFormats": formats, "signature": hex.EncodeToString(h[:])}
	if folderMode == "dynamic" {
		out["assetFolder"] = folder
	}
	return out
}

type bufferConf struct{ CLI, Credentials string }

func bufferCLI() *bufferConf {
	cli, cred := strings.TrimSpace(os.Getenv("BUFFER_PUBLISHER_CLI")), strings.TrimSpace(os.Getenv("BUFFER_CREDENTIALS"))
	if cli == "" || cred == "" {
		return nil
	}
	if _, err := os.Stat(cli); err != nil {
		return nil
	}
	if _, err := os.Stat(cred); err != nil {
		return nil
	}
	return &bufferConf{cli, cred}
}

func SocialStatus() map[string]bool {
	return map[string]bool{"cloudinary": Cloudinary() != nil, "buffer": bufferCLI() != nil}
}

const errBufferMissing = BusinessError("Buffer belum diatur. Isi BUFFER_PUBLISHER_CLI dan BUFFER_CREDENTIALS di .env server.")

func runBuffer(timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", args...)
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1")
	out, err := cmd.Output()
	if len(out) > 256_000 {
		return nil, errors.New("keluaran terlalu besar")
	}
	return out, err
}

type SocialChannel struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Service      string `json:"service"`
	Organization string `json:"organization"`
}

func ListSocialChannels() ([]SocialChannel, error) {
	b := bufferCLI()
	if b == nil {
		return nil, errBufferMissing
	}
	out, err := runBuffer(20*time.Second, b.CLI, "--credentials", b.Credentials, "channels", "--json")
	if err != nil {
		return nil, BusinessError("Daftar channel Buffer tidak dapat dimuat. Pastikan CLI Buffer terhubung.")
	}
	var raw []map[string]any
	if json.Unmarshal(out, &raw) != nil {
		return nil, BusinessError("Daftar channel Buffer tidak dapat dimuat. Pastikan CLI Buffer terhubung.")
	}
	chs := []SocialChannel{}
	for _, c := range raw {
		id, ok1 := c["id"].(string)
		name, ok2 := c["name"].(string)
		svc, ok3 := c["service"].(string)
		org, ok4 := c["organization"].(string)
		if ok1 && ok2 && ok3 && ok4 {
			chs = append(chs, SocialChannel{id, name, svc, org})
		}
	}
	return chs, nil
}

var cloudClient = &http.Client{Timeout: 10 * time.Second}

func cloudGet(c *CloudinaryConfig, u string) (map[string]any, error) {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.APIKey+":"+c.APISecret)))
	res, err := cloudClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return nil, errors.New("HTTP " + strconv.Itoa(res.StatusCode))
	}
	var out map[string]any
	if json.NewDecoder(res.Body).Decode(&out) != nil {
		return nil, errors.New("JSON tidak valid")
	}
	return out, nil
}

var folderMode struct {
	sync.Mutex
	mode string
	exp  time.Time
}

func cloudinaryFolderMode(c *CloudinaryConfig) (string, error) {
	folderMode.Lock()
	defer folderMode.Unlock()
	if folderMode.mode != "" && time.Now().Before(folderMode.exp) {
		return folderMode.mode, nil
	}
	data, err := cloudGet(c, "https://api.cloudinary.com/v1_1/"+url.PathEscape(c.CloudName)+"/config?settings=true")
	if err != nil {
		return "", err
	}
	s, _ := data["settings"].(map[string]any)
	m, _ := s["folder_mode"].(string)
	if m != "dynamic" && m != "fixed" {
		return "", errors.New("mode folder tidak dikenali")
	}
	folderMode.mode, folderMode.exp = m, time.Now().Add(6*time.Hour)
	return m, nil
}

// SocialUploadSignature: tanda tangan upload untuk gambar/video media sosial.
func SocialUploadSignature(mediaType string) (map[string]any, error) {
	if mediaType != "image" && mediaType != "video" {
		return nil, BusinessError("Jenis media tidak didukung.")
	}
	c := Cloudinary()
	if c == nil {
		return nil, BusinessError("Cloudinary belum dikonfigurasi.")
	}
	mode, err := cloudinaryFolderMode(c)
	if err != nil {
		return nil, BusinessError("Cloudinary belum bisa diverifikasi. Coba lagi.")
	}
	sig := SignSocialUpload(mediaType, SocialMediaFolder()+"/"+NewUUID(), mode, time.Now())
	if sig == nil {
		return nil, BusinessError("Cloudinary belum dikonfigurasi.")
	}
	return sig, nil
}

// CreateSocialDraft: verifikasi file di Cloudinary (Admin API), lalu buat draft Buffer.
func CreateSocialDraft(mediaURL, channelID, caption string) (string, error) {
	if channelID == "" || len(channelID) > 250 || !channelIDRe.MatchString(channelID) || strings.TrimSpace(caption) == "" || JSLen(caption) > 5000 || mediaURL == "" || len(mediaURL) > 2048 {
		return "", BusinessError("Pilih channel dan isi caption (maksimal 5.000 karakter).")
	}
	b := bufferCLI()
	if b == nil {
		return "", errBufferMissing
	}
	c := Cloudinary()
	if c == nil {
		return "", BusinessError("Cloudinary belum dikonfigurasi.")
	}
	bad := BusinessError("URL media Cloudinary tidak valid.")
	u, err := url.Parse(mediaURL)
	if err != nil || u.Scheme != "https" || u.Host != "res.cloudinary.com" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", bad
	}
	seg := strings.Split(u.EscapedPath(), "/")[1:]
	if len(seg) < 5 || seg[0] != c.CloudName || (seg[1] != "image" && seg[1] != "video") || seg[2] != "upload" {
		return "", bad
	}
	typ := seg[1]
	asset := make([]string, 0, len(seg)-3)
	for _, s := range seg[3:] {
		d, err := url.PathUnescape(s)
		if err != nil {
			return "", bad
		}
		asset = append(asset, d)
	}
	if versionSegRe.MatchString(asset[0]) {
		asset = asset[1:]
	}
	if len(asset) == 0 {
		return "", bad
	}
	last := asset[len(asset)-1]
	dot := strings.LastIndex(last, ".")
	if dot < 1 {
		return "", bad
	}
	asset[len(asset)-1] = last[:dot]
	publicID := strings.Join(asset, "/")
	folder := SocialMediaFolder()
	if len(publicID) > 255 || strings.HasPrefix(publicID, "/") || strings.Contains(publicID, "..") || !socialPublicRe.MatchString(publicID) || !strings.HasPrefix(publicID, folder+"/") {
		return "", BusinessError("Asset Cloudinary tidak valid.")
	}
	esc := make([]string, len(asset))
	for i, a := range asset {
		esc[i] = url.PathEscape(a)
	}
	info, err := cloudGet(c, "https://api.cloudinary.com/v1_1/"+url.PathEscape(c.CloudName)+"/resources/"+typ+"/upload/"+strings.Join(esc, "/"))
	if err != nil {
		return "", BusinessError("Cloudinary tidak dapat memverifikasi file. Unggah ulang media.")
	}
	actualFolder, _ := info["asset_folder"].(string)
	if actualFolder == "" {
		actualFolder, _ = info["folder"].(string)
	}
	format, _ := info["format"].(string)
	bytes, isNum := info["bytes"].(float64)
	if info["public_id"] != publicID || info["resource_type"] != typ || !strings.Contains(","+SocialFormats[typ]+",", ","+strings.ToLower(format)+",") || format == "" ||
		!isNum || bytes < 1 || bytes > socialMaxBytes || info["secure_url"] != mediaURL || actualFolder != folder {
		return "", BusinessError("File tidak sesuai batas atau bukan asset Cloudinary yang diharapkan.")
	}
	out, err := runBuffer(60*time.Second, b.CLI, "--credentials", b.Credentials, "post", "--media-url", mediaURL, "--media-type", typ, "--channel", channelID,
		"--text", strings.TrimSpace(caption), "--confirm")
	if err != nil {
		return "", BusinessError("Draft tidak berhasil dibuat. Periksa koneksi Buffer dan coba lagi.")
	}
	m := verifiedDraftRe.FindStringSubmatch(string(out))
	if m == nil || m[2] != channelID {
		return "", BusinessError("Buffer tidak mengembalikan konfirmasi draft yang terverifikasi.")
	}
	return "Draft Buffer dibuat dan diverifikasi (ID " + m[1] + ").", nil
}
