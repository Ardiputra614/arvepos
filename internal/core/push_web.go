package core

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Web Push (RFC 8030) dengan enkripsi aes128gcm (RFC 8291) dan identitas server VAPID (RFC 8292), tanpa pustaka luar.
// Dipakai halaman Super Admin di browser (Chrome/Edge/Firefox di HP atau laptop).

var (
	vapidMu     sync.Mutex
	vapidKey    *ecdsa.PrivateKey
	vapidLoaded bool
)

func vapidPrivate() *ecdsa.PrivateKey {
	vapidMu.Lock()
	defer vapidMu.Unlock()
	if !vapidLoaded {
		vapidLoaded = true
		vapidKey = nil
		pub, priv := strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")), strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY"))
		if pub == "" || priv == "" {
			return nil
		}
		k, err := parseVapid(pub, priv)
		if err != nil {
			fmt.Fprintln(os.Stderr, "[push] "+err.Error())
			return nil
		}
		vapidKey = k
	}
	return vapidKey
}

func parseVapid(pub, priv string) (*ecdsa.PrivateKey, error) {
	d, err1 := base64.RawURLEncoding.DecodeString(strings.TrimRight(priv, "="))
	p, err2 := base64.RawURLEncoding.DecodeString(strings.TrimRight(pub, "="))
	if err1 != nil || err2 != nil || len(d) != 32 || len(p) != 65 {
		return nil, errors.New("VAPID_PUBLIC_KEY/VAPID_PRIVATE_KEY tidak valid; buat ulang dengan ./pos vapid-keys")
	}
	ek, err := ecdh.P256().NewPrivateKey(d)
	if err != nil || !bytes.Equal(ek.PublicKey().Bytes(), p) {
		return nil, errors.New("VAPID_PUBLIC_KEY tidak cocok dengan VAPID_PRIVATE_KEY")
	}
	k := &ecdsa.PrivateKey{D: new(big.Int).SetBytes(d)}
	k.Curve = elliptic.P256()
	k.X, k.Y = new(big.Int).SetBytes(p[1:33]), new(big.Int).SetBytes(p[33:])
	return k, nil
}

func webPushConfigured() bool { return vapidPrivate() != nil }

// VapidPublicKey: kunci publik untuk pushManager.subscribe di browser ("" bila belum diatur).
func VapidPublicKey() string {
	if vapidPrivate() == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")), "=")
}

// NewVapidKeys: pasangan kunci baru (base64url) untuk .env.
func NewVapidKeys() (pub, priv string, err error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return b64url(k.PublicKey().Bytes()), b64url(k.Bytes()), nil
}

type webSubKeys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

// ValidWebSubscription: endpoint https dan kunci berbentuk benar (dicek saat browser mendaftar).
func ValidWebSubscription(endpoint string, p256dh, auth string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(endpoint) > 2000 || !webPushHostAllowed(u.Hostname()) {
		return false
	}
	pk, e1 := base64.RawURLEncoding.DecodeString(strings.TrimRight(p256dh, "="))
	as, e2 := base64.RawURLEncoding.DecodeString(strings.TrimRight(auth, "="))
	if e1 != nil || e2 != nil || len(as) != 16 {
		return false
	}
	_, err = ecdh.P256().NewPublicKey(pk)
	return err == nil
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

// encryptWebPush: isi pesan terenkripsi aes128gcm (satu record) untuk langganan browser.
func encryptWebPush(plain, uaPublic, authSecret []byte, asKey *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	ua, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, err
	}
	shared, err := asKey.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPublic := asKey.PublicKey().Bytes()
	// IKM = HKDF(auth_secret, ecdh_secret, "WebPush: info" || 0x00 || ua_public || as_public, 32)
	prkKey := hmacSHA256(authSecret, shared)
	info := append(append(append([]byte("WebPush: info\x00"), uaPublic...), asPublic...), 1)
	ikm := hmacSHA256(prkKey, info)
	prk := hmacSHA256(salt, ikm)
	cek := hmacSHA256(prk, []byte("Content-Encoding: aes128gcm\x00\x01"))[:16]
	nonce := hmacSHA256(prk, []byte("Content-Encoding: nonce\x00\x01"))[:12]
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, append(append([]byte{}, plain...), 2), nil) // 0x02: record terakhir
	head := make([]byte, 21, 21+len(asPublic)+len(ct))
	copy(head, salt)
	binary.BigEndian.PutUint32(head[16:20], 4096)
	head[20] = byte(len(asPublic))
	return append(append(head, asPublic...), ct...), nil
}

// vapidAuth: header Authorization VAPID (JWT ES256) untuk asal endpoint push.
func vapidAuth(endpoint string, k *ecdsa.PrivateKey, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	sub := strings.TrimSpace(os.Getenv("VAPID_SUBJECT"))
	if sub == "" {
		if app := strings.TrimRight(os.Getenv("APP_URL"), "/"); strings.HasPrefix(app, "https://") {
			sub = app
		} else {
			sub = "mailto:admin@localhost"
		}
	}
	hdr, _ := json.Marshal(map[string]string{"typ": "JWT", "alg": "ES256"})
	cl, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": sub})
	unsigned := b64url(hdr) + "." + b64url(cl)
	sum := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	pub := elliptic.Marshal(elliptic.P256(), k.X, k.Y) //nolint:staticcheck // format titik tak-terkompresi yang diminta VAPID
	return "vapid t=" + unsigned + "." + b64url(sig) + ", k=" + b64url(pub), nil
}

func sendWebPush(t pushTarget, m PushMsg) (gone bool, err error) {
	k := vapidPrivate()
	if k == nil || t.Keys == nil {
		return false, errors.New("Web Push belum diatur")
	}
	var keys webSubKeys
	if json.Unmarshal([]byte(*t.Keys), &keys) != nil {
		return true, nil
	}
	// Langganan lama dengan alamat di luar layanan push resmi dibuang, tidak dikirimi (lihat webPushHosts).
	if u, err := url.Parse(t.Token); err != nil || u.Scheme != "https" || !webPushHostAllowed(u.Hostname()) {
		return true, nil
	}
	ua, e1 := base64.RawURLEncoding.DecodeString(strings.TrimRight(keys.P256dh, "="))
	auth, e2 := base64.RawURLEncoding.DecodeString(strings.TrimRight(keys.Auth, "="))
	if e1 != nil || e2 != nil {
		return true, nil
	}
	payload, _ := json.Marshal(map[string]string{"title": m.Title, "body": m.Body, "url": m.Screen, "tag": m.Tag, "topic": m.Topic})
	as, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return false, err
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	body, err := encryptWebPush(payload, ua, auth, as, salt)
	if err != nil {
		return true, nil
	}
	authz, err := vapidAuth(t.Token, k, time.Now())
	if err != nil {
		return false, err
	}
	req, err := http.NewRequest("POST", t.Token, bytes.NewReader(body))
	if err != nil {
		return true, nil
	}
	req.Header.Set("Authorization", authz)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "high")
	res, err := pushHTTP.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return false, nil
	case res.StatusCode == 404 || res.StatusCode == 410:
		return true, nil // langganan browser sudah berakhir
	}
	return false, fmt.Errorf("web push %d: %s", res.StatusCode, truncateRunes(string(b), 200))
}

// webPushHosts: layanan push resmi browser (Chrome/Edge/Opera/Samsung: FCM, Firefox: Mozilla, Edge lama: WNS, Safari: Apple).
// Endpoint dikirim oleh browser pengguna; tanpa daftar ini pengguna yang login bisa membuat server mengirim
// permintaan ke alamat mana pun, termasuk layanan internal (SSRF). WEB_PUSH_HOSTS menambah host (dipisah koma).
var webPushHosts = []string{"fcm.googleapis.com", "android.googleapis.com", ".push.services.mozilla.com", ".notify.windows.com", ".push.apple.com"}

var webPushAllowAny = false // hanya untuk tes

func webPushHostAllowed(host string) bool {
	if webPushAllowAny {
		return true
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	list := webPushHosts
	for _, h := range strings.Split(os.Getenv("WEB_PUSH_HOSTS"), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			list = append(list[:len(list):len(list)], h)
		}
	}
	for _, h := range list {
		if host == strings.TrimPrefix(h, ".") || (strings.HasPrefix(h, ".") && strings.HasSuffix(host, h)) {
			return true
		}
	}
	return false
}
