package core

import (
	"crypto"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Web Push: isi terenkripsi aes128gcm dan JWT VAPID diperiksa pustaka lain (http_ece di Node) bila tersedia
// (PUSHCHECK_JS=path/check.js), dan selalu diperiksa bentuknya di sini.
func TestWebPushEncryptAndVapid(t *testing.T) {
	pub, priv, err := NewVapidKeys()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VAPID_PUBLIC_KEY", pub)
	t.Setenv("VAPID_PRIVATE_KEY", priv)
	t.Setenv("VAPID_SUBJECT", "mailto:admin@contoh.test")
	ResetPushConfig()
	defer ResetPushConfig()
	if !webPushConfigured() || VapidPublicKey() != pub {
		t.Fatal("kunci VAPID tidak terbaca")
	}
	// Browser tiruan.
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	var got struct {
		body []byte
		h    http.Header
	}
	status := 201
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.body, _ = io.ReadAll(r.Body)
		got.h = r.Header.Clone()
		w.WriteHeader(status)
	}))
	defer srv.Close()
	if webPushHostAllowed("169.254.169.254") || webPushHostAllowed("10.0.0.5") || webPushHostAllowed("fcm.googleapis.com.jahat.example") ||
		webPushHostAllowed("jahatpush.apple.com") || !webPushHostAllowed("fcm.googleapis.com") || !webPushHostAllowed("updates.push.services.mozilla.com") {
		t.Fatal("daftar layanan push resmi salah")
	}
	old := pushHTTP
	pushHTTP = srv.Client()
	webPushAllowAny = true
	defer func() { pushHTTP = old; webPushAllowAny = false }()
	keys := `{"p256dh":"` + b64url(ua.PublicKey().Bytes()) + `","auth":"` + b64url(auth) + `"}`
	endpoint := srv.URL + "/push/abc"
	if !ValidWebSubscription(endpoint, b64url(ua.PublicKey().Bytes()), b64url(auth)) || ValidWebSubscription("http://x/y", b64url(ua.PublicKey().Bytes()), b64url(auth)) {
		t.Fatal("validasi langganan salah")
	}
	gone, err := sendWebPush(pushTarget{ID: "d1", Kind: "WEB", Token: endpoint, Keys: &keys}, PushMsg{Topic: TopicSignup, Title: "Pengguna baru: Toko Ani", Body: "Ani mendaftar.", Screen: "/admin/tenants"})
	if err != nil || gone {
		t.Fatalf("kirim gagal: %v %v", err, gone)
	}
	if got.h.Get("Content-Encoding") != "aes128gcm" || got.h.Get("TTL") == "" || !strings.HasPrefix(got.h.Get("Authorization"), "vapid t=") {
		t.Fatalf("header salah: %v", got.h)
	}
	// Bentuk header aes128gcm: salt(16) rs(4) idlen(1)=65 keyid(65).
	if len(got.body) < 86 || got.body[20] != 65 || got.body[16] != 0 || got.body[18] != 0x10 {
		t.Fatalf("header isi salah: % x", got.body[:22])
	}
	if js := os.Getenv("PUSHCHECK_JS"); js != "" {
		dump := filepath.Join(t.TempDir(), "dump.json")
		b, _ := json.Marshal(map[string]string{"uaPrivate": b64url(ua.Bytes()), "auth": b64url(auth), "body": base64.StdEncoding.EncodeToString(got.body),
			"authorization": got.h.Get("Authorization"), "vapidPublic": pub})
		_ = os.WriteFile(dump, b, 0o600)
		out, err := exec.Command("node", js, dump).CombinedOutput()
		if err != nil {
			t.Fatalf("pemeriksa Node gagal: %v\n%s", err, out)
		}
		var r struct {
			Plain  string         `json:"plain"`
			SigOk  bool           `json:"sigOk"`
			Claims map[string]any `json:"claims"`
			PubOk  bool           `json:"pubMatches"`
		}
		if err := json.Unmarshal(out, &r); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		var msg map[string]string
		_ = json.Unmarshal([]byte(r.Plain), &msg)
		u, _ := url.Parse(srv.URL)
		if msg["title"] != "Pengguna baru: Toko Ani" || msg["url"] != "/admin/tenants" || !r.SigOk || !r.PubOk ||
			r.Claims["aud"] != "https://"+u.Host || r.Claims["sub"] != "mailto:admin@contoh.test" {
			t.Fatalf("hasil pemeriksa: %s", out)
		}
		t.Logf("diperiksa http_ece: %s", r.Plain)
	}
	// Langganan berakhir → perangkat dihapus.
	status = 410
	if gone, _ := sendWebPush(pushTarget{ID: "d1", Kind: "WEB", Token: endpoint, Keys: &keys}, PushMsg{Title: "x"}); !gone {
		t.Fatal("410 harus dianggap langganan berakhir")
	}
	// Kunci salah pasangan ditolak.
	pub2, _, _ := NewVapidKeys()
	t.Setenv("VAPID_PUBLIC_KEY", pub2)
	ResetPushConfig()
	if webPushConfigured() {
		t.Fatal("kunci publik yang tidak cocok harus ditolak")
	}
}

// FCM HTTP v1: token OAuth dari JWT RS256 akun layanan, pesan berisi judul/isi/kanal, token mati dihapus.
func TestFCMSend(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	var tokenCalls int
	var lastMsg map[string]any
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			tokenCalls++
			_ = r.ParseForm()
			parts := strings.Split(r.Form.Get("assertion"), ".")
			sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
			sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			cl, _ := base64.RawURLEncoding.DecodeString(parts[1])
			var claims map[string]any
			_ = json.Unmarshal(cl, &claims)
			if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig) != nil || claims["iss"] != "push@proyek-uji.iam.gserviceaccount.com" ||
				claims["scope"] != "https://www.googleapis.com/auth/firebase.messaging" || claims["aud"] != srv.URL+"/token" {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error_description":"jwt salah"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"akses-uji","expires_in":3600}`))
		case r.URL.Path == "/v1/projects/proyek-uji/messages:send":
			if r.Header.Get("Authorization") != "Bearer akses-uji" {
				w.WriteHeader(401)
				return
			}
			_ = json.NewDecoder(r.Body).Decode(&lastMsg)
			tok := lastMsg["message"].(map[string]any)["token"]
			if tok == "token-mati" {
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{"error":{"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"name":"projects/proyek-uji/messages/1"}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	acc, _ := json.Marshal(map[string]string{"project_id": "proyek-uji", "client_email": "push@proyek-uji.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": srv.URL + "/token"})
	t.Setenv("FCM_SERVICE_ACCOUNT_JSON", base64.StdEncoding.EncodeToString(acc)) // base64 juga diterima
	t.Setenv("FIREBASE_API_KEY", "AIza-uji")
	t.Setenv("FIREBASE_APP_ID", "1:123:android:abc")
	t.Setenv("FIREBASE_SENDER_ID", "123")
	t.Setenv("FCM_API_BASE", srv.URL)
	ResetPushConfig()
	defer ResetPushConfig()
	if !fcmConfigured() || FirebaseClientConfig()["projectId"] != "proyek-uji" {
		t.Fatal("konfigurasi FCM tidak terbaca")
	}
	for i := 0; i < 2; i++ {
		gone, err := sendFCM("token-hp", PushMsg{Topic: TopicQueue, Title: "Antrean online A-7", Body: "Budi · Potong", Screen: "queue", Tag: "antrean"})
		if err != nil || gone {
			t.Fatalf("kirim gagal: %v", err)
		}
	}
	if tokenCalls != 1 {
		t.Fatalf("token OAuth harus dipakai ulang, diminta %d kali", tokenCalls)
	}
	msg := lastMsg["message"].(map[string]any)
	note := msg["notification"].(map[string]any)
	android := msg["android"].(map[string]any)
	an := android["notification"].(map[string]any)
	data := msg["data"].(map[string]any)
	if note["title"] != "Antrean online A-7" || note["body"] != "Budi · Potong" || android["priority"] != "HIGH" ||
		an["channel_id"] != "arvepos_queue" || an["tag"] != "antrean" || data["screen"] != "queue" || data["topic"] != "queue" {
		t.Fatalf("pesan FCM salah: %v", lastMsg)
	}
	if gone, _ := sendFCM("token-mati", PushMsg{Title: "x"}); !gone {
		t.Fatal("UNREGISTERED harus dianggap token mati")
	}
}

func TestPushTopicsByRole(t *testing.T) {
	keys := func(role string) string {
		var k []string
		for _, x := range PushTopicsFor(role) {
			k = append(k, x.Key)
		}
		return strings.Join(k, ",")
	}
	for role, want := range map[string]string{
		"OWNER": "queue,payment,info,stock", "ADMIN": "queue,payment,info,stock", "MANAGER": "queue,info,stock",
		"CASHIER": "queue", "WAREHOUSE": "stock", "SUPERADMIN": "signup,subscription,weekly,admin",
	} {
		if got := keys(role); got != want {
			t.Errorf("%s: %s, harus %s", role, got, want)
		}
	}
	if cleanMuted("CASHIER", []string{"queue", "stock", "x"}) != "queue" {
		t.Error("jenis di luar peran tidak boleh tersimpan")
	}
	if !crossedMin(6, 5, 5) || crossedMin(5, 4, 5) || crossedMin(9, 6, 5) || !crossedMin(1, 0, 0) {
		t.Error("crossedMin salah")
	}
	_ = time.Now
}

// google-services.json apa adanya dari konsol Firebase menggantikan tiga nilai FIREBASE_*.
func TestGoogleServicesFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, []byte(s), 0o600)
		return p
	}
	good := write("gs.json", `{"project_info":{"project_number":"123456789","project_id":"proyek-uji","storage_bucket":"x"},
	 "client":[{"client_info":{"mobilesdk_app_id":"1:123456789:android:aaa","android_client_info":{"package_name":"com.lain.app"}},"api_key":[{"current_key":"AIza-lain"}]},
	           {"client_info":{"mobilesdk_app_id":"1:123456789:android:bbb","android_client_info":{"package_name":"com.arvepos.pos"}},"api_key":[{"current_key":"AIza-kasir"}]}],
	 "configuration_version":"1"}`)
	t.Setenv("FIREBASE_GOOGLE_SERVICES_FILE", good)
	g, err := GoogleServicesFile()
	if err != nil || g.APIKey != "AIza-kasir" || g.AppID != "1:123456789:android:bbb" || g.SenderID != "123456789" {
		t.Fatalf("salah baca: %+v %v", g, err)
	}
	t.Setenv("FIREBASE_GOOGLE_SERVICES_FILE", write("lain.json", `{"project_info":{"project_number":"1"},"client":[{"client_info":{"mobilesdk_app_id":"1:1:android:x","android_client_info":{"package_name":"com.lain.app"}},"api_key":[{"current_key":"k"}]}]}`))
	if _, err := GoogleServicesFile(); err == nil || !strings.Contains(err.Error(), "com.arvepos.pos") {
		t.Fatalf("paket salah harus ditolak dengan pesan jelas: %v", err)
	}
}

func TestFirstSentence(t *testing.T) {
	got := firstSentence("Langganan Toko berakhir besok, pada 7 Nov 2026 10.00. Perpanjang di Pengaturan › Langganan.")
	if got != "Langganan Toko berakhir besok, pada 7 Nov 2026 10.00." {
		t.Fatalf("got %q", got)
	}
	if firstSentence("Tanpa titik") != "Tanpa titik" {
		t.Fatal("tanpa titik")
	}
}

func TestWithDensity(t *testing.T) {
	b := []byte{0x1b, 0x40, 'A'}
	if got := WithDensity(b, 0); string(got) != string(b) {
		t.Fatal("standar berubah")
	}
	got := WithDensity([]byte{0x1b, 0x40, 'A'}, 1)
	want := []byte{0x1b, 0x40, 0x1d, 0x28, 0x4b, 0x02, 0x00, 0x31, 0xfd, 0x1b, 0x37, 7, 60, 2, 0x12, 0x23, 70, 'A'}
	if string(got) != string(want) {
		t.Fatalf("tipis: % x", got)
	}
}

func TestServiceAndTax(t *testing.T) {
	svc, tax := ServiceAndTax(12000, 5, 10)
	if svc != 600 || tax != 1260 {
		t.Fatalf("service %v tax %v", svc, tax)
	}
	if svc, tax := ServiceAndTax(12000, 0, 10); svc != 0 || tax != 1200 {
		t.Fatalf("tanpa service: %v %v", svc, tax)
	}
}

func TestBuildShiftReport(t *testing.T) {
	closing, diff := int64(74000), int64(-1000)
	r := &ShiftReport{StoreName: "Toko", UserName: "Ani", OpenedAt: Now(), OpeningCash: 80000, CashOut: 5000, ExpectedCash: 75000,
		ClosingCash: &closing, Difference: &diff, ByMethod: []ShiftMethod{{Method: "CASH", Label: "Tunai", Count: 1, Total: 1000}},
		Movements: []CashMovement{{Type: "OUT", Amount: 5000, Note: "Es batu", CreatedAt: Now()}}}
	s := string(BuildShiftReport(r, 58))
	for _, want := range []string{"LAPORAN SHIFT", "Kas keluar", "Es batu", "Uang diharapkan", "Selisih", "-1.000"} {
		if !strings.Contains(s, want) {
			t.Fatalf("laporan tanpa %q", want)
		}
	}
}

func TestWilayah(t *testing.T) {
	if n := len(Regions("")); n != 38 {
		t.Fatalf("provinsi %d", n)
	}
	bdg := ""
	for _, r := range Regions("32") {
		if r.Name == "Kota Bandung" {
			bdg = r.Code
		}
	}
	if bdg == "" || len(Regions(bdg)) < 10 {
		t.Fatalf("Kota Bandung %q", bdg)
	}
	d := Regions(bdg)[0].Code
	if err := ValidateRegion("32", bdg, d); err != nil {
		t.Fatal(err)
	}
	if ValidateRegion("31", bdg, d) == nil || ValidateRegion("32", bdg, "32.01.01") == nil || ValidateRegion("", "", "") == nil {
		t.Fatal("wilayah tidak cocok harus ditolak")
	}
	for raw, want := range map[string]string{"0812 3456 7890": "081234567890", "+62-812-3456-7890": "+6281234567890"} {
		if got, err := NormalizeStorePhone(raw); err != nil || got != want {
			t.Fatalf("%q → %q %v", raw, got, err)
		}
	}
	for _, bad := range []string{"", "12345", "0012345678", "08abc"} {
		if _, err := NormalizeStorePhone(bad); err == nil {
			t.Fatalf("%q harus ditolak", bad)
		}
	}
	if !strings.Contains(RegionText(d, bdg, "32"), "Kota Bandung, Jawa Barat") {
		t.Fatal(RegionText(d, bdg, "32"))
	}
}
