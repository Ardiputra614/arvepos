package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"posgo/internal/core"
	"posgo/internal/db"
)

// fakeGateway: tiruan API Tripay dan iPaymu lewat core.HTTPClient.
type fakeGateway struct {
	status  string // status transaksi Tripay
	created []map[string]any
	ipaymu  map[string]any // data /api/v2/transaction
	extra   map[string]any // tambahan balasan transaction/create (pay_code, qr_url, instructions)
}

func (f *fakeGateway) RoundTrip(r *http.Request) (*http.Response, error) {
	reply := func(v any) (*http.Response, error) {
		b, _ := json.Marshal(v)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b))), Header: http.Header{}}, nil
	}
	ok := func(data any) (*http.Response, error) { return reply(map[string]any{"success": true, "data": data}) }
	switch {
	case strings.HasSuffix(r.URL.Path, "/merchant/payment-channel"):
		return ok([]map[string]any{
			{"code": "QRIS2", "name": "QRIS", "group": "E-Wallet", "active": true, "minimum_amount": 1000, "maximum_amount": 5000000},
			{"code": "BCAVA", "name": "BCA Virtual Account", "group": "Virtual Account", "active": true, "minimum_amount": 10000, "maximum_amount": 10000000,
				"icon_url": "https://tripay.co.id/images/bca.png"},
			{"code": "OFF", "name": "Mati", "group": "Virtual Account", "active": false},
		})
	case strings.HasSuffix(r.URL.Path, "/transaction/create"):
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		f.created = append(f.created, m)
		data := map[string]any{"reference": "T-REF-1", "checkout_url": "https://tripay.co.id/checkout/T-REF-1"}
		for k, v := range f.extra {
			data[k] = v
		}
		return ok(data)
	case strings.HasSuffix(r.URL.Path, "/transaction/detail"):
		m := f.created[len(f.created)-1]
		return ok(map[string]any{"status": f.status, "amount": m["amount"], "merchant_ref": m["merchant_ref"], "reference": "T-REF-1"})
	case r.URL.Path == "/api/v2/transaction":
		return reply(map[string]any{"Success": true, "Data": f.ipaymu})
	}
	return reply(map[string]any{"success": false, "message": "tak dikenal " + r.URL.Path})
}

func tripaySetup(t *testing.T) (*Server, http.Handler, *fakeGateway, *core.CurrentUser) {
	t.Helper()
	t.Setenv("APP_URL", "https://kasir.test")
	t.Setenv("TRIPAY_API_KEY", "key")
	t.Setenv("TRIPAY_PRIVATE_KEY", "priv")
	t.Setenv("TRIPAY_MERCHANT_CODE", "T123")
	t.Setenv("TRIPAY_MODE", "")
	t.Setenv("PAYMENT_GATEWAY", "")
	t.Setenv("IPAYMU_VA", "va")
	t.Setenv("IPAYMU_API_KEY", "secret")
	fake := &fakeGateway{status: "UNPAID"}
	old := core.HTTPClient
	core.HTTPClient = &http.Client{Transport: fake}
	t.Cleanup(func() { core.HTTPClient = old })
	path := filepath.Join(t.TempDir(), "pos.db")
	if dsn := os.Getenv("ARVEPOS_TEST_POSTGRES_URL"); dsn != "" {
		path = dsn // database kosong, satu pengujian per database
	}
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Exec(`INSERT INTO tenants (id, name, slug) VALUES ('t', 'Toko', 'toko')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES ('u', 't', 'Budi', 'budi@example.com', 'x', 'OWNER')`); err != nil {
		t.Fatal(err)
	}
	s := New(d, "")
	u := &core.CurrentUser{ID: "u", TenantID: "t", TenantName: "Toko", Name: "Budi", Email: "budi@example.com", Role: "OWNER"}
	return s, s.Handler(), fake, u
}

func checkout(t *testing.T, s *Server, u *core.CurrentUser) (string, string, int64) {
	t.Helper()
	plans, err := s.store.ListPlans(true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range plans {
		if !p.IsFree && p.PriceMonthly > 0 {
			id, payURL, amount, err := s.store.CreateCheckout(u, core.CheckoutReq{Plan: p.Code, Months: 1}, s.limitFn())
			if err != nil {
				t.Fatal(err)
			}
			return id, payURL, amount
		}
	}
	t.Fatal("tidak ada paket berbayar")
	return "", "", 0
}

func do(h http.Handler, method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

var form = map[string]string{"Content-Type": "application/x-www-form-urlencoded"}

func callback(h http.Handler, ref, key string) *httptest.ResponseRecorder {
	body := `{"reference":"T-REF-1","merchant_ref":"` + ref + `","status":"PAID"}`
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(body))
	return do(h, "POST", "/api/tripay/notify", body, map[string]string{"X-Callback-Signature": hex.EncodeToString(m.Sum(nil)),
		"X-Callback-Event": "payment_status", "Content-Type": "application/json"})
}

func status(s *Server, table, id string) (st, gateway string) {
	s.db.QueryRow(`SELECT status, gateway FROM `+table+` WHERE id = ?`, id).Scan(&st, &gateway)
	return
}

func TestTripayCheckoutAndCallback(t *testing.T) {
	s, h, fake, u := tripaySetup(t)
	id, payURL, amount := checkout(t, s, u)
	if payURL != "https://kasir.test/bayar/"+id {
		t.Fatalf("alamat bayar = %q", payURL)
	}
	w := do(h, "GET", "/bayar/"+id, "", nil)
	if page := w.Body.String(); w.Code != 200 || !strings.Contains(page, `value="BCAVA"`) || !strings.Contains(page, `value="QRIS2"`) || strings.Contains(page, `value="OFF"`) {
		t.Fatalf("halaman bayar %d: %s", w.Code, page)
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self' https://tripay.co.id") {
		t.Fatalf("CSP = %q", csp)
	}
	if w = do(h, "POST", "/bayar/"+id, url.Values{"method": {"OFF"}}.Encode(), form); w.Code != 200 || len(fake.created) != 0 {
		t.Fatalf("metode mati diterima: %d", w.Code)
	}
	w = do(h, "POST", "/bayar/"+id, url.Values{"method": {"QRIS2"}}.Encode(), form)
	if w.Code != 303 || w.Header().Get("Location") != "https://tripay.co.id/checkout/T-REF-1" {
		t.Fatalf("pilih metode: %d %s", w.Code, w.Body.String())
	}
	req := fake.created[0]
	cfg := core.Tripay()
	if req["signature"] != core.SignTripay(cfg, id, amount) || req["callback_url"] != "https://kasir.test/api/tripay/notify" ||
		req["return_url"] != "https://kasir.test/langganan?bayar=selesai" || req["customer_email"] != "budi@example.com" {
		t.Fatalf("isi transaksi: %v", req)
	}
	// Dibuka lagi: diteruskan ke transaksi yang sama, tidak membuat yang baru.
	if w = do(h, "GET", "/bayar/"+id, "", nil); w.Code != 303 || len(fake.created) != 1 {
		t.Fatalf("buka lagi: %d, %d transaksi", w.Code, len(fake.created))
	}
	if w = callback(h, id, "salah"); w.Code != 403 {
		t.Fatalf("tanda tangan salah: %d", w.Code)
	}
	// Callback bilang PAID tapi Tripay masih UNPAID: tidak dilunasi.
	if w = callback(h, id, "priv"); w.Code != 200 {
		t.Fatalf("callback: %d %s", w.Code, w.Body.String())
	}
	if st, g := status(s, "payments", id); st != "PENDING" || g != "tripay" {
		t.Fatalf("status %s gateway %s", st, g)
	}
	// Callback iPaymu tidak boleh menyentuh tagihan Tripay.
	do(h, "POST", "/api/ipaymu/notify", `{"reference_id":"`+id+`","trx_id":"9"}`, map[string]string{"Content-Type": "application/json"})
	if st, _ := status(s, "payments", id); st != "PENDING" {
		t.Fatalf("diubah callback iPaymu: %s", st)
	}
	fake.status = "PAID"
	if w = callback(h, id, "priv"); w.Code != 200 || !strings.Contains(w.Body.String(), `"success":true`) {
		t.Fatalf("callback lunas: %d %s", w.Code, w.Body.String())
	}
	if st, _ := status(s, "payments", id); st != "PAID" {
		t.Fatalf("status %s", st)
	}
	var plan string
	s.db.QueryRow(`SELECT plan FROM tenants WHERE id = 't'`).Scan(&plan)
	if plan != "pro" {
		t.Fatalf("paket tidak aktif: %s", plan)
	}
}

func TestTripayDepositAndReconcile(t *testing.T) {
	s, h, fake, u := tripaySetup(t)
	if _, err := s.db.Exec(`UPDATE tenants SET deposit_balance = 0 WHERE id = 't'`); err != nil {
		t.Fatal(err)
	}
	// Menu topup harus aktif.
	t.Setenv("VIP_RESELLER_API_ID", "a")
	t.Setenv("VIP_RESELLER_API_KEY", "b")
	cfg := s.store.PlatformTopup()
	cfg.Enabled = true
	raw, _ := json.Marshal(cfg)
	if err := s.store.SetSetting("topup", string(raw)); err != nil || !s.store.TopupOn() {
		t.Fatalf("menu topup tidak aktif: %v", err)
	}
	id, payURL, err := s.store.CreateDepositTopup(u, float64(s.store.PlatformTopup().MinDeposit))
	if err != nil {
		t.Fatal(err)
	}
	if payURL != "https://kasir.test/bayar/"+id {
		t.Fatalf("alamat bayar = %q", payURL)
	}
	if w := do(h, "POST", "/bayar/"+id, "method=BCAVA", form); w.Code != 303 {
		t.Fatalf("pilih metode: %d %s", w.Code, w.Body.String())
	}
	if ret := fake.created[0]["return_url"]; ret != "https://kasir.test/topup/saldo?bayar=selesai" {
		t.Fatalf("return_url = %v", ret)
	}
	fake.status = "PAID"
	if _, paid := s.store.ReconcileDepositTopups("", time.Now()); paid != 1 {
		t.Fatalf("lunas = %d", paid)
	}
	if st, _ := status(s, "deposit_topups", id); st != "PAID" {
		t.Fatalf("status %s", st)
	}
}

// Tagihan iPaymu yang masih menunggu tetap lunas lewat iPaymu setelah pindah ke Tripay.
func TestPendingIpaymuStillSettles(t *testing.T) {
	s, _, fake, _ := tripaySetup(t)
	if _, err := s.db.Exec(`INSERT INTO payments (id, tenant_id, plan, months, branches, amount, status, trx_id, created_at) VALUES ('lama', 't', 'pro', 1, 1, 50000, 'PENDING', '77', ?)`, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if core.ActiveGateway() != core.GatewayTripay {
		t.Fatal("gateway aktif harus tripay")
	}
	fake.ipaymu = map[string]any{"Status": 1, "Amount": 50000, "ReferenceId": "lama"}
	if _, paid := s.store.ReconcilePayments("", time.Now()); paid != 1 {
		t.Fatalf("lunas = %d", paid)
	}
	if st, g := status(s, "payments", "lama"); st != "PAID" || g != "ipaymu" {
		t.Fatalf("status %s gateway %s", st, g)
	}
}

func TestActiveGateway(t *testing.T) {
	tripaySetup(t)
	if core.PaymentTestEnv() != "TRIPAY_MODE=production" {
		t.Fatalf("mode uji = %q", core.PaymentTestEnv())
	}
	t.Setenv("PAYMENT_GATEWAY", "ipaymu")
	if core.ActiveGateway() != core.GatewayIpaymu {
		t.Fatal("harus ipaymu")
	}
	t.Setenv("PAYMENT_GATEWAY", "tripay")
	t.Setenv("TRIPAY_PRIVATE_KEY", "")
	if core.ActiveGateway() != core.GatewayIpaymu {
		t.Fatal("kunci Tripay kosong: harus tetap ipaymu")
	}
}

// Nomor VA dan petunjuk bayar tampil di halaman kita; HTML dari Tripay dibuang, "Cek status" melunasi.
func TestTripayPayPageVirtualAccount(t *testing.T) {
	s, h, fake, u := tripaySetup(t)
	fake.extra = map[string]any{"pay_code": "880801234567890", "expired_time": core.Now().Add(time.Hour).Unix(),
		"instructions": []map[string]any{{"title": "m-BCA", "steps": []string{"Pilih <b>m-Transfer</b>", "<script>alert(1)</script>Masukkan nomor"}}}}
	id, _, _ := checkout(t, s, u)
	if page := do(h, "GET", "/bayar/"+id, "", nil).Body.String(); !strings.Contains(page, `src="https://tripay.co.id/images/bca.png"`) {
		t.Fatalf("logo Tripay tidak tampil: %s", page)
	}
	w := do(h, "POST", "/bayar/"+id, url.Values{"method": {"BCAVA"}}.Encode(), form)
	if w.Code != 303 || w.Header().Get("Location") != "/bayar/"+id {
		t.Fatalf("pilih VA: %d %s", w.Code, w.Header().Get("Location"))
	}
	w = do(h, "GET", "/bayar/"+id, "", nil)
	page := w.Body.String()
	for _, want := range []string{"8808 0123 4567 890", `data-copy="880801234567890"`, "BCA Virtual Account", "Pilih m-Transfer", "Sudah bayar? Cek status"} {
		if !strings.Contains(page, want) {
			t.Fatalf("tidak ada %q: %s", want, page)
		}
	}
	if strings.Contains(page, "<script>alert") || strings.Contains(page, "&lt;b&gt;") {
		t.Fatalf("HTML petunjuk tidak dibersihkan: %s", page)
	}
	nonce := strings.Split(strings.Split(w.Header().Get("Content-Security-Policy"), "'nonce-")[1], "'")[0]
	if !strings.Contains(page, `<script nonce="`+nonce+`">`) {
		t.Fatalf("nonce skrip tidak cocok: %s", nonce)
	}
	var payURL string
	s.db.QueryRow(`SELECT payment_url FROM payments WHERE id = ?`, id).Scan(&payURL)
	if payURL != "https://kasir.test/bayar/"+id {
		t.Fatalf("tautan lanjutkan bayar = %q", payURL)
	}
	check := url.Values{"check": {"1"}}.Encode()
	if w = do(h, "POST", "/bayar/"+id, check, form); w.Code != 200 || !strings.Contains(w.Body.String(), "Pembayaran belum masuk") {
		t.Fatalf("cek status belum bayar: %d %s", w.Code, w.Body.String())
	}
	fake.status = "PAID"
	if w = do(h, "POST", "/bayar/"+id, check, form); w.Code != 200 || !strings.Contains(w.Body.String(), "sudah lunas") {
		t.Fatalf("cek status lunas: %d %s", w.Code, w.Body.String())
	}
	if st, _ := status(s, "payments", id); st != "PAID" || len(fake.created) != 1 {
		t.Fatalf("status %s, %d transaksi", st, len(fake.created))
	}
}

// QRIS tampil di halaman kita; biaya yang dibebankan ke pembeli ikut di jumlah bayar.
func TestTripayPayPageQRIS(t *testing.T) {
	s, h, fake, u := tripaySetup(t)
	id, _, amount := checkout(t, s, u)
	fake.extra = map[string]any{"qr_url": "https://tripay.co.id/qr/T-REF-1", "amount": amount + 750, "fee_customer": 750,
		"expired_time": core.Now().Add(time.Hour).Unix()}
	do(h, "POST", "/bayar/"+id, url.Values{"method": {"QRIS2"}}.Encode(), form)
	page := do(h, "GET", "/bayar/"+id, "", nil).Body.String()
	for _, want := range []string{`src="https://tripay.co.id/qr/T-REF-1"`, core.FormatRupiah(float64(amount + 750)), "Sudah termasuk biaya pembayaran"} {
		if !strings.Contains(page, want) {
			t.Fatalf("tidak ada %q: %s", want, page)
		}
	}
	// Batas bayar metode lewat: QR disembunyikan, cek status tetap ada.
	s.db.Exec(`UPDATE payments SET pay_meta = replace(pay_meta, '"expiresAt":', '"expiresAt":1,"x":') WHERE id = ?`, id)
	page = do(h, "GET", "/bayar/"+id, "", nil).Body.String()
	if strings.Contains(page, "/qr/T-REF-1") || !strings.Contains(page, "Batas bayar sudah lewat") || !strings.Contains(page, "Cek status") {
		t.Fatalf("lewat batas: %s", page)
	}
}

func TestOwnPayLogo(t *testing.T) {
	files := fstest.MapFS{"metode-bayar/BCAVA.png": {Data: []byte("x")}}
	if got := ownLogo(files, "BCAVA"); got != "/metode-bayar/BCAVA.png" {
		t.Fatalf("logo sendiri = %q", got)
	}
	if ownLogo(files, "BNIVA") != "" || ownLogo(files, "../BCAVA") != "" {
		t.Fatal("logo yang tidak ada tidak boleh dipakai")
	}
}
