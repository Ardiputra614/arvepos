package core

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"posgo/internal/db"
)

// Google Play tiruan: token OAuth, subscriptionsv2.get, dan acknowledge.
type fakePlay struct {
	subs  map[string]map[string]any
	acked []string
}

func (f *fakePlay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/token":
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
	case strings.HasSuffix(r.URL.Path, ":acknowledge"):
		parts := strings.Split(strings.TrimSuffix(r.URL.Path, ":acknowledge"), "/")
		f.acked = append(f.acked, parts[len(parts)-1])
		w.WriteHeader(204)
	default:
		parts := strings.Split(r.URL.Path, "/")
		sub, ok := f.subs[parts[len(parts)-1]]
		if !ok {
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(sub)
	}
}

func (f *fakePlay) set(token, product, state string, expiry time.Time, account, linked string) {
	f.subs[token] = map[string]any{"subscriptionState": "SUBSCRIPTION_STATE_" + state, "acknowledgementState": "ACKNOWLEDGEMENT_STATE_PENDING",
		"linkedPurchaseToken": linked, "externalAccountIdentifiers": map[string]any{"obfuscatedExternalAccountId": account},
		"lineItems": []any{map[string]any{"productId": product, "expiryTime": expiry.UTC().Format(time.RFC3339), "autoRenewingPlan": map[string]any{"autoRenewEnabled": state == "ACTIVE"}}}}
}

func TestPlaySubscription(t *testing.T) {
	testPlaySubscription(t, filepath.Join(t.TempDir(), "pos.db"))
}

func TestPlaySubscriptionPostgres(t *testing.T) {
	dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set ARVEPOS_TEST_POSTGRES_URL to a disposable empty database")
	}
	testPlaySubscription(t, dsn)
}

func testPlaySubscription(t *testing.T, database string) {
	t.Helper()
	d, err := db.Open(database)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Store{DB: d}

	f := &fakePlay{subs: map[string]map[string]any{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	acc, _ := json.Marshal(map[string]string{"project_id": "p", "client_email": "a@p.iam.gserviceaccount.com", "token_uri": srv.URL + "/token",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	t.Setenv("GOOGLE_PLAY_SERVICE_ACCOUNT_JSON", string(acc))
	old := PlayAPIBase
	PlayAPIBase = srv.URL
	defer func() { PlayAPIBase = old }()

	if _, err := d.Exec(`INSERT INTO tenants (id, name, slug) VALUES ('a', 'Toko A', 'a'), ('b', 'Toko B', 'b')`); err != nil {
		t.Fatal(err)
	}
	plans, _ := s.ListPlans(true)
	var paid []Plan
	for _, p := range plans {
		if !p.IsFree {
			paid = append(paid, p)
		}
	}
	if len(paid) == 0 {
		t.Fatal("tidak ada paket berbayar bawaan")
	}
	if got := s.PlayProductID(paid[0].Code); got != "arvepos_"+strings.ToLower(paid[0].Code) {
		t.Fatal("ID bawaan", got)
	}
	// ID bisa diganti; ID tidak sah atau kembar ditolak.
	if err := s.SetPlayProductIDs(map[string]string{paid[0].Code: "Salah ID"}); err == nil {
		t.Fatal("ID tidak sah diterima")
	}
	if len(paid) > 1 {
		if err := s.SetPlayProductIDs(map[string]string{paid[0].Code: "sama", paid[1].Code: "sama"}); err == nil {
			t.Fatal("ID kembar diterima")
		}
	}
	if err := s.SetPlayProductIDs(map[string]string{paid[0].Code: "toko.khusus"}); err != nil || s.PlayProductID(paid[0].Code) != "toko.khusus" {
		t.Fatal("ganti ID", err)
	}
	product := "toko.khusus"
	owner := &CurrentUser{ID: "o", TenantID: "a", Role: "OWNER"}
	noLimit := func(string, int, time.Duration) (bool, int) { return true, 0 }
	tenant := func(id string) *Tenant {
		c, err := s.CompanyOf(id)
		if err != nil || c == nil {
			t.Fatal("tenant", err)
		}
		return c
	}
	near := func(what string, got *time.Time, want time.Time) {
		t.Helper()
		if got == nil || got.Sub(want).Abs() > time.Minute {
			t.Fatalf("%s: %v, mau %v", what, got, want)
		}
	}
	now := Now()

	// Aktivasi pertama dari trial: sisa trial dibawa, plus kelonggaran 1 jam.
	trialLeft := TrialEndFor(tenant("a")).Sub(now)
	if trialLeft < 0 {
		trialLeft = 0
	}
	month := 30 * 24 * time.Hour
	f.set("t1", product, "ACTIVE", now.Add(month), PlayAccountID("a"), "")
	res, err := s.VerifyPlayPurchase(owner, "t1", noLimit)
	if err != nil || res.Status != "PAID" {
		t.Fatal(res, err)
	}
	first := now.Add(trialLeft + month + playRenewSlack)
	a := tenant("a")
	if a.Plan != "pro" || a.PlanCode != paid[0].Code {
		t.Fatal("paket", a.Plan, a.PlanCode)
	}
	near("aktivasi", a.PlanExpiresAt, first)
	if err := s.SetPlayProductIDs(map[string]string{paid[0].Code: ""}); err == nil {
		t.Fatal("ID yang dipakai langganan berjalan boleh diganti")
	}
	if len(f.acked) != 1 || !s.PlayAutoRenews("a") {
		t.Fatal("acknowledge/auto renew", f.acked)
	}
	// Dikirim dua kali: tidak menambah masa aktif.
	if _, err := s.VerifyPlayPurchase(owner, "t1", noLimit); err != nil {
		t.Fatal(err)
	}
	near("kirim ulang", tenant("a").PlanExpiresAt, first)

	// Usaha lain tidak bisa memakai token yang sama.
	if _, err := s.VerifyPlayPurchase(&CurrentUser{ID: "x", TenantID: "b", Role: "OWNER"}, "t1", noLimit); err == nil {
		t.Fatal("usaha lain harus ditolak")
	}

	// Pembayaran web di tengah jalan (+1 bulan) tidak tertimpa perpanjangan Play.
	web := tenant("a").PlanExpiresAt.Add(month)
	if _, err := d.Exec(`UPDATE tenants SET plan_expires_at = ? WHERE id = 'a'`, web.Unix()); err != nil {
		t.Fatal(err)
	}
	f.set("t1", product, "ACTIVE", now.Add(2*month), PlayAccountID("a"), "")
	if _, err := d.Exec(`UPDATE play_subscriptions SET checked_at = 0`); err != nil {
		t.Fatal(err)
	}
	if n := s.ReconcilePlaySubscriptions(now); n != 1 {
		t.Fatal("dicek", n)
	}
	near("perpanjangan", tenant("a").PlanExpiresAt, web.Add(month))

	// Token pengganti (ganti paket/beli ulang) melanjutkan hitungan token lama.
	f.set("t2", product, "ACTIVE", now.Add(3*month), PlayAccountID("a"), "t1")
	if _, err := s.VerifyPlayPurchase(owner, "t2", noLimit); err != nil {
		t.Fatal(err)
	}
	near("ganti token", tenant("a").PlanExpiresAt, web.Add(2*month))
	// Token lama sudah diganti: statusnya tidak lagi berpengaruh.
	f.set("t1", product, "EXPIRED", now, PlayAccountID("a"), "")
	if _, err := s.VerifyPlayPurchase(owner, "t1", noLimit); err != nil {
		t.Fatal(err)
	}
	near("token lama", tenant("a").PlanExpiresAt, web.Add(2*month))

	// Dicabut/dikembalikan: sisa waktu dari Play ditarik, waktu dari web tetap.
	f.set("t2", product, "EXPIRED", now, PlayAccountID("a"), "t1")
	if _, err := s.VerifyPlayPurchase(owner, "t2", noLimit); err != nil {
		t.Fatal(err)
	}
	near("dicabut", tenant("a").PlanExpiresAt, web.Add(-month))
	if s.PlayAutoRenews("a") {
		t.Fatal("sudah tidak diperpanjang otomatis")
	}

	// Sakelar Super Admin: bawaan mati (tanpa produk); nyala menampilkan produk.
	view := s.PlayBillingView(&CurrentUser{ID: "x", TenantID: "b", Role: "OWNER"})
	if view["off"] != true || view["enabled"] != false || len(view["products"].([]map[string]any)) != 0 {
		t.Fatal("bawaan harus mati", view)
	}
	if err := s.SetPlayBillingOn(true); err != nil {
		t.Fatal(err)
	}
	view = s.PlayBillingView(&CurrentUser{ID: "x", TenantID: "b", Role: "OWNER"})
	if view["off"] != false || view["enabled"] != true || len(view["products"].([]map[string]any)) == 0 {
		t.Fatal("nyala harus menampilkan produk", view)
	}

	// Sambil berlangganan Play, bayar web untuk 2 cabang: perpanjangan seharga satu usaha hanya memberi setengah waktu.
	if _, err := d.Exec(`INSERT INTO tenants (id, name, slug) VALUES ('c', 'Toko C', 'c')`); err != nil {
		t.Fatal(err)
	}
	ownerC := &CurrentUser{ID: "y", TenantID: "c", Role: "OWNER"}
	f.set("c1", product, "ACTIVE", now.Add(month), PlayAccountID("c"), "")
	if _, err := s.VerifyPlayPurchase(ownerC, "c1", noLimit); err != nil {
		t.Fatal(err)
	}
	twoBranches := now.Add(4 * month)
	if _, err := d.Exec(`UPDATE tenants SET branch_quota = 2, plan_expires_at = ? WHERE id = 'c'`, twoBranches.Unix()); err != nil {
		t.Fatal(err)
	}
	f.set("c1", product, "ACTIVE", now.Add(2*month), PlayAccountID("c"), "")
	if _, err := s.VerifyPlayPurchase(ownerC, "c1", noLimit); err != nil {
		t.Fatal(err)
	}
	near("2 cabang", tenant("c").PlanExpiresAt, twoBranches.Add(month/2))
	if tenant("c").BranchQuota != 2 {
		t.Fatal("jatah cabang web harus tetap", tenant("c").BranchQuota)
	}
	// Dicabut: yang ditarik juga hanya senilai yang dikreditkan untuk 2 cabang.
	f.set("c1", product, "EXPIRED", now, PlayAccountID("c"), "")
	if _, err := s.VerifyPlayPurchase(ownerC, "c1", noLimit); err != nil {
		t.Fatal(err)
	}
	near("dicabut 2 cabang", tenant("c").PlanExpiresAt, twoBranches.Add(month/2-month))

	// Paket lebih mahal dari web: perpanjangan paket Play yang lebih murah disetarakan menurut harga.
	if len(paid) > 1 && paid[1].PriceMonthly > paid[0].PriceMonthly {
		if _, err := d.Exec(`INSERT INTO tenants (id, name, slug) VALUES ('e', 'Toko E', 'e')`); err != nil {
			t.Fatal(err)
		}
		ownerE := &CurrentUser{ID: "z", TenantID: "e", Role: "OWNER"}
		f.set("e1", product, "ACTIVE", now.Add(month), PlayAccountID("e"), "")
		if _, err := s.VerifyPlayPurchase(ownerE, "e1", noLimit); err != nil {
			t.Fatal(err)
		}
		upgraded := now.Add(4 * month)
		if _, err := d.Exec(`UPDATE tenants SET plan_code = ?, plan_expires_at = ? WHERE id = 'e'`, paid[1].Code, upgraded.Unix()); err != nil {
			t.Fatal(err)
		}
		f.set("e1", product, "ACTIVE", now.Add(2*month), PlayAccountID("e"), "")
		if _, err := s.VerifyPlayPurchase(ownerE, "e1", noLimit); err != nil {
			t.Fatal(err)
		}
		near("paket lebih mahal", tenant("e").PlanExpiresAt, upgraded.Add(time.Duration(float64(month)*float64(paid[0].PriceMonthly)/float64(paid[1].PriceMonthly))))
		if tenant("e").PlanCode != paid[1].Code {
			t.Fatal("paket web harus tetap", tenant("e").PlanCode)
		}
	}

	// Pembayaran tertunda tidak mengaktifkan apa pun.
	f.set("t3", product, "PENDING", now, PlayAccountID("b"), "")
	res, err = s.VerifyPlayPurchase(&CurrentUser{ID: "x", TenantID: "b", Role: "OWNER"}, "t3", noLimit)
	if err != nil || res.Status != "PENDING" || tenant("b").Plan == "pro" {
		t.Fatal("tertunda", res, err, tenant("b").Plan)
	}
}

func TestPlayRefused(t *testing.T) {
	gone := newPlayRefused(404, []byte(`{"error":{"message":"The purchase token was not found.","errors":[{"reason":"purchaseTokenNotFound"}]}}`), "tok")
	if !errors.Is(gone, errPlayNotFound) || gone.reason != "purchaseTokenNotFound" {
		t.Fatal(gone)
	}
	setup := newPlayRefused(404, []byte(`{"error":{"message":"No application for tok","errors":[{"reason":"applicationNotFound"}]}}`), "tok")
	if errors.Is(setup, errPlayNotFound) || strings.Contains(setup.message, "tok") && !strings.Contains(setup.message, "<token>") {
		t.Fatal(setup, setup.message)
	}
}
