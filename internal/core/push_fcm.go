package core

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Firebase Cloud Messaging HTTP v1 tanpa SDK: token OAuth dibuat dari akun layanan (JWT RS256), lalu
// POST /v1/projects/<id>/messages:send. Kunci akun layanan hanya dibaca dari .env/file di server.

type fcmAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
	key         *rsa.PrivateKey
}

var (
	fcmMu       sync.Mutex
	fcmAcc      *fcmAccount
	fcmAccErr   error
	fcmLoaded   bool
	fcmTok      string
	fcmTokExp   time.Time
	fcmEndpoint = "https://fcm.googleapis.com" // diganti di tes
	pushHTTP    = &http.Client{Timeout: 15 * time.Second}
)

func loadFCMAccount() (*fcmAccount, error) {
	raw := strings.TrimSpace(os.Getenv("FCM_SERVICE_ACCOUNT_JSON"))
	if raw == "" {
		if p := strings.TrimSpace(os.Getenv("FCM_SERVICE_ACCOUNT_FILE")); p != "" {
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, fmt.Errorf("FCM_SERVICE_ACCOUNT_FILE tidak bisa dibaca: %w", err)
			}
			raw = string(b)
		}
	}
	if raw == "" {
		return nil, nil
	}
	return parseServiceAccount(raw, "Firebase")
}

// parseServiceAccount: file akun layanan Google (JSON, boleh base64 supaya muat satu baris di .env).
func parseServiceAccount(raw, label string) (*fcmAccount, error) {
	if !strings.HasPrefix(raw, "{") { // boleh base64 supaya muat satu baris di .env
		if b, err := base64.StdEncoding.DecodeString(raw); err == nil {
			raw = string(b)
		}
	}
	var a fcmAccount
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return nil, errors.New("akun layanan " + label + " bukan JSON yang valid")
	}
	if a.ProjectID == "" || a.ClientEmail == "" || a.PrivateKey == "" {
		return nil, errors.New("akun layanan " + label + " tidak lengkap (project_id, client_email, private_key)")
	}
	if a.TokenURI == "" {
		a.TokenURI = "https://oauth2.googleapis.com/token"
	}
	blk, _ := pem.Decode([]byte(a.PrivateKey))
	if blk == nil {
		return nil, errors.New("private_key akun layanan " + label + " tidak terbaca")
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		if k2, e2 := x509.ParsePKCS1PrivateKey(blk.Bytes); e2 == nil {
			k = k2
		} else {
			return nil, errors.New("private_key akun layanan " + label + " tidak terbaca")
		}
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private_key akun layanan " + label + " harus RSA")
	}
	a.key = rk
	return &a, nil
}

func fcmAccountGet() (*fcmAccount, error) {
	fcmMu.Lock()
	defer fcmMu.Unlock()
	if !fcmLoaded {
		fcmAcc, fcmAccErr = loadFCMAccount()
		fcmLoaded = true
		if fcmAccErr != nil {
			fmt.Fprintln(os.Stderr, "[push] "+fcmAccErr.Error())
		}
	}
	return fcmAcc, fcmAccErr
}

// ResetPushConfig: baca ulang pengaturan push (untuk tes).
func ResetPushConfig() {
	fcmMu.Lock()
	fcmLoaded, fcmAcc, fcmAccErr, fcmTok = false, nil, nil, ""
	fcmMu.Unlock()
	vapidMu.Lock()
	vapidLoaded, vapidKey = false, nil
	vapidMu.Unlock()
}

func fcmConfigured() bool {
	a, _ := fcmAccountGet()
	return a != nil && FirebaseClientConfig() != nil
}

// FirebaseClientConfig: nilai yang dibutuhkan aplikasi untuk menyambung ke Firebase (bukan rahasia; sama dengan
// isi google-services.json). nil bila belum diatur.
func FirebaseClientConfig() map[string]string {
	a, _ := fcmAccountGet()
	key, app, sender := strings.TrimSpace(os.Getenv("FIREBASE_API_KEY")), strings.TrimSpace(os.Getenv("FIREBASE_APP_ID")), strings.TrimSpace(os.Getenv("FIREBASE_SENDER_ID"))
	if key == "" || app == "" || sender == "" {
		if g, err := GoogleServicesFile(); err == nil && g != nil {
			key, app, sender = g.APIKey, g.AppID, g.SenderID
		}
	}
	if a == nil || key == "" || app == "" || sender == "" {
		return nil
	}
	return map[string]string{"apiKey": key, "appId": app, "messagingSenderId": sender, "projectId": a.ProjectID}
}

// AndroidPackage: nama paket aplikasi kasir (harus sama dengan yang didaftarkan di Firebase).
const AndroidPackage = "com.arvepos.pos"

// GoogleServices: nilai dari google-services.json (unduhan Firebase untuk aplikasi Android).
type GoogleServices struct{ APIKey, AppID, SenderID, ProjectID string }

// GoogleServicesFile: baca FIREBASE_GOOGLE_SERVICES_FILE (google-services.json apa adanya dari konsol Firebase),
// supaya tiga nilai FIREBASE_* tidak perlu disalin satu per satu. nil bila tidak diatur.
func GoogleServicesFile() (*GoogleServices, error) {
	p := strings.TrimSpace(os.Getenv("FIREBASE_GOOGLE_SERVICES_FILE"))
	if p == "" {
		return nil, nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("FIREBASE_GOOGLE_SERVICES_FILE tidak bisa dibaca: %w", err)
	}
	var f struct {
		ProjectInfo struct {
			ProjectNumber string `json:"project_number"`
			ProjectID     string `json:"project_id"`
		} `json:"project_info"`
		Client []struct {
			ClientInfo struct {
				AppID   string `json:"mobilesdk_app_id"`
				Android struct {
					Package string `json:"package_name"`
				} `json:"android_client_info"`
			} `json:"client_info"`
			APIKey []struct {
				Key string `json:"current_key"`
			} `json:"api_key"`
		} `json:"client"`
	}
	if json.Unmarshal(b, &f) != nil {
		return nil, errors.New("google-services.json bukan JSON yang valid")
	}
	var pkgs []string
	for _, c := range f.Client {
		pkgs = append(pkgs, c.ClientInfo.Android.Package)
		if c.ClientInfo.Android.Package != AndroidPackage {
			continue
		}
		g := &GoogleServices{AppID: c.ClientInfo.AppID, SenderID: f.ProjectInfo.ProjectNumber, ProjectID: f.ProjectInfo.ProjectID}
		if len(c.APIKey) > 0 {
			g.APIKey = c.APIKey[0].Key
		}
		if g.APIKey == "" || g.AppID == "" || g.SenderID == "" {
			return nil, errors.New("google-services.json tidak lengkap (api_key, mobilesdk_app_id, project_number)")
		}
		return g, nil
	}
	return nil, fmt.Errorf("google-services.json tidak berisi aplikasi %s (yang ada: %s). Tambahkan aplikasi Android dengan nama paket itu di Firebase", AndroidPackage, strings.Join(pkgs, ", "))
}

// PushCheck: periksa pengaturan push dan coba minta token ke Google (untuk ./pos push-check). Tidak mengirim notifikasi.
func PushCheck() []string {
	var out []string
	add := func(ok bool, msg string) {
		if ok {
			out = append(out, "OK    "+msg)
		} else {
			out = append(out, "BELUM "+msg)
		}
	}
	ResetPushConfig()
	a, err := fcmAccountGet()
	switch {
	case err != nil:
		add(false, "Akun layanan Firebase: "+err.Error())
	case a == nil:
		add(false, "Akun layanan Firebase: isi FCM_SERVICE_ACCOUNT_FILE (file JSON dari Project settings > Service accounts)")
	default:
		add(true, "Akun layanan Firebase terbaca (project "+a.ProjectID+", "+a.ClientEmail+")")
	}
	g, gerr := GoogleServicesFile()
	envSet := os.Getenv("FIREBASE_API_KEY") != "" && os.Getenv("FIREBASE_APP_ID") != "" && os.Getenv("FIREBASE_SENDER_ID") != ""
	switch {
	case gerr != nil:
		add(false, "google-services.json: "+gerr.Error())
	case g != nil:
		add(true, "google-services.json terbaca (aplikasi "+AndroidPackage+", "+g.AppID+")")
		if a != nil && g.ProjectID != "" && g.ProjectID != a.ProjectID {
			add(false, "google-services.json (project "+g.ProjectID+") dan akun layanan (project "+a.ProjectID+") dari project Firebase yang berbeda")
		}
	case envSet:
		add(true, "FIREBASE_API_KEY, FIREBASE_APP_ID, FIREBASE_SENDER_ID terisi")
	default:
		add(false, "Konfigurasi aplikasi: isi FIREBASE_GOOGLE_SERVICES_FILE (google-services.json)")
	}
	tokenOK := false
	if a != nil {
		if _, err := fcmAccessToken(a); err != nil {
			add(false, "Token Google untuk mengirim notifikasi: "+err.Error())
		} else {
			tokenOK = true
			add(true, "Google menerima akun layanan (token kirim notifikasi didapat)")
		}
	}
	if FirebaseClientConfig() != nil && tokenOK {
		add(true, "Notifikasi aplikasi HP: SIAP")
	} else {
		add(false, "Notifikasi aplikasi HP: belum aktif")
	}
	if vapidPrivate() != nil {
		add(true, "Notifikasi browser Super Admin (VAPID): SIAP")
	} else {
		add(false, "Notifikasi browser Super Admin: jalankan ./pos vapid-keys lalu salin ke .env")
	}
	return out
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func fcmAccessToken(a *fcmAccount) (string, error) {
	fcmMu.Lock()
	if fcmTok != "" && time.Now().Before(fcmTokExp) {
		t := fcmTok
		fcmMu.Unlock()
		return t, nil
	}
	fcmMu.Unlock()
	tok, exp, err := googleAccessToken(a, "https://www.googleapis.com/auth/firebase.messaging", "Firebase")
	if err != nil {
		return "", err
	}
	fcmMu.Lock()
	fcmTok, fcmTokExp = tok, exp
	fcmMu.Unlock()
	return tok, nil
}

// googleAccessToken: token OAuth akun layanan Google (JWT RS256) untuk satu scope; dipakai FCM dan Play.
func googleAccessToken(a *fcmAccount, scope, label string) (string, time.Time, error) {
	now := time.Now()
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	cl, _ := json.Marshal(map[string]any{
		"iss": a.ClientEmail, "scope": scope,
		"aud": a.TokenURI, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	unsigned := b64url(hdr) + "." + b64url(cl)
	sum := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", time.Time{}, err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {unsigned + "." + b64url(sig)}}
	res, err := pushHTTP.PostForm(a.TokenURI, form)
	if err != nil {
		return "", time.Time{}, err
	}
	defer res.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		Error       string `json:"error_description"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out)
	if res.StatusCode != 200 || out.AccessToken == "" {
		return "", time.Time{}, fmt.Errorf("token OAuth %s ditolak (%d): %s", label, res.StatusCode, out.Error)
	}
	if out.ExpiresIn <= 0 {
		out.ExpiresIn = 3600
	}
	return out.AccessToken, now.Add(time.Duration(out.ExpiresIn-120) * time.Second), nil
}

// sendFCM: gone = token tidak berlaku lagi (aplikasi dihapus, data dibersihkan) dan perlu dihapus.
func sendFCM(token string, m PushMsg) (gone bool, err error) {
	a, err := fcmAccountGet()
	if a == nil {
		return false, err
	}
	at, err := fcmAccessToken(a)
	if err != nil {
		return false, err
	}
	data := map[string]string{"topic": m.Topic, "title": m.Title, "body": m.Body}
	if m.Screen != "" {
		data["screen"] = m.Screen
	}
	note := map[string]any{"channel_id": "arvepos_" + m.Topic, "icon": "ic_stat_notify", "color": "#0B223D"}
	if m.Tag != "" {
		note["tag"] = m.Tag
	}
	body, _ := json.Marshal(map[string]any{"message": map[string]any{
		"token":        token,
		"notification": map[string]string{"title": m.Title, "body": m.Body},
		"data":         data,
		"android":      map[string]any{"priority": "HIGH", "ttl": "86400s", "notification": note},
	}})
	base := fcmEndpoint
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("FCM_API_BASE")), "/"); v != "" {
		base = v // hanya untuk uji dengan server FCM tiruan
	}
	req, _ := http.NewRequest("POST", base+"/v1/projects/"+url.PathEscape(a.ProjectID)+"/messages:send", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+at)
	req.Header.Set("Content-Type", "application/json")
	res, err := pushHTTP.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode == 200 {
		return false, nil
	}
	if res.StatusCode == 401 {
		fcmMu.Lock()
		fcmTok = ""
		fcmMu.Unlock()
	}
	msg := string(b)
	// Token mati: 404 UNREGISTERED, atau 400 INVALID_ARGUMENT yang menyebut token registrasi.
	if res.StatusCode == 404 || strings.Contains(msg, "UNREGISTERED") ||
		(res.StatusCode == 400 && strings.Contains(msg, "registration token")) {
		return true, nil
	}
	return false, fmt.Errorf("FCM %d: %s", res.StatusCode, truncateRunes(msg, 200))
}
