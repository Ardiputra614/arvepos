package core

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pembayaran langganan dan isi saldo lewat Tripay (closed payment). Tripay tidak punya satu halaman yang memuat
// semua metode, jadi pembeli memilih metode di /bayar/{id} milik kita. Nomor VA/kode bayar dan QRIS ditampilkan di
// halaman itu juga; metode tanpa keduanya (mis. e-wallet) diteruskan ke checkout_url Tripay.

const (
	GatewayIpaymu = "ipaymu"
	GatewayTripay = "tripay"
)

type TripayConfig struct {
	APIKey, PrivateKey, MerchantCode, BaseURL, AppURL string
}

// Tripay: nil bila kunci atau APP_URL belum lengkap.
func Tripay() *TripayConfig {
	key, priv := strings.TrimSpace(os.Getenv("TRIPAY_API_KEY")), strings.TrimSpace(os.Getenv("TRIPAY_PRIVATE_KEY"))
	code, app := strings.TrimSpace(os.Getenv("TRIPAY_MERCHANT_CODE")), AppURL()
	if key == "" || priv == "" || code == "" || app == "" {
		return nil
	}
	base := "https://tripay.co.id/api-sandbox"
	if os.Getenv("TRIPAY_MODE") == "production" {
		base = "https://tripay.co.id/api"
	}
	return &TripayConfig{key, priv, code, base, app}
}

// ActiveGateway: gateway untuk tagihan BARU. PAYMENT_GATEWAY=ipaymu memaksa iPaymu; selain itu Tripay dipakai
// bila kuncinya lengkap, kalau belum tetap iPaymu. Kosong = pembayaran online belum dikonfigurasi.
// Tagihan lama selalu diselesaikan lewat gateway yang membuatnya (kolom gateway).
func ActiveGateway() string {
	if strings.ToLower(strings.TrimSpace(os.Getenv("PAYMENT_GATEWAY"))) != GatewayIpaymu && Tripay() != nil {
		return GatewayTripay
	}
	if Ipaymu() != nil {
		return GatewayIpaymu
	}
	return ""
}

func PaymentConfigured() bool { return ActiveGateway() != "" }

// PaymentTestEnv: isian .env yang masih kurang bila gateway aktif masih mode uji (pembayaran tidak sungguhan),
// kosong bila sudah produksi atau belum dikonfigurasi.
func PaymentTestEnv() string {
	switch ActiveGateway() {
	case GatewayTripay:
		if os.Getenv("TRIPAY_MODE") != "production" {
			return "TRIPAY_MODE=production"
		}
	case GatewayIpaymu:
		if IpaymuSandbox() {
			return "IPAYMU_ENV=production"
		}
	}
	return ""
}

// GatewayLabel: nama gateway untuk pesan dan catatan.
func GatewayLabel(gateway string) string {
	if gateway == GatewayTripay {
		return "Tripay"
	}
	return "iPaymu"
}

type TripayError string

func (e TripayError) Error() string { return string(e) }

func hmacHex(key, message []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write(message)
	return hex.EncodeToString(m.Sum(nil))
}

// SignTripay: tanda tangan pembuatan transaksi, HMAC-SHA256(merchant_code + merchant_ref + amount, private key).
func SignTripay(cfg *TripayConfig, merchantRef string, amount int64) string {
	return hmacHex([]byte(cfg.PrivateKey), []byte(cfg.MerchantCode+merchantRef+strconv.FormatInt(amount, 10)))
}

// ValidTripayCallback: X-Callback-Signature = HMAC-SHA256(body mentah, private key).
func ValidTripayCallback(cfg *TripayConfig, raw []byte, signature string) bool {
	got := strings.ToLower(strings.TrimSpace(signature))
	return got != "" && hmac.Equal([]byte(got), []byte(hmacHex([]byte(cfg.PrivateKey), raw)))
}

// tripayCall: payload nil = GET. Hasil: isi "data".
func tripayCall(cfg *TripayConfig, path string, payload any) (any, error) {
	method, body := "GET", io.Reader(nil)
	if payload != nil {
		method, body = "POST", strings.NewReader(JSONStringify(payload))
	}
	req, err := http.NewRequestWithContext(context.Background(), method, cfg.BaseURL+path, body)
	if err != nil {
		return nil, TripayError("Tidak dapat terhubung ke Tripay. Coba lagi sebentar lagi.")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	res, err := HTTPClient.Do(req)
	if err != nil {
		slog.Error("Tripay tidak terjangkau", "err", err)
		return nil, TripayError("Tidak dapat terhubung ke Tripay. Coba lagi sebentar lagi.")
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	var out struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    any    `json:"data"`
	}
	if json.Unmarshal(raw, &out) != nil {
		slog.Error("Tripay membalas non-JSON", "status", res.StatusCode)
		return nil, TripayError("Balasan Tripay tidak dikenali.")
	}
	if res.StatusCode >= 300 || !out.Success {
		slog.Error("Tripay menolak permintaan", "path", strings.SplitN(path, "?", 2)[0], "status", res.StatusCode, "message", out.Message)
		if out.Message == "" {
			out.Message = "Tripay menolak permintaan."
		}
		return nil, TripayError(out.Message)
	}
	return out.Data, nil
}

// CheckTripayTransaction: status asli dari Tripay (sumber kebenaran, bukan isi callback). ReferenceID = merchant_ref
// (ID tagihan kita).
func CheckTripayTransaction(cfg *TripayConfig, reference string) (TxStatus, error) {
	data, err := tripayCall(cfg, "/transaction/detail?reference="+url.QueryEscape(reference), nil)
	if err != nil {
		return TxStatus{}, err
	}
	d, _ := data.(map[string]any)
	if d == nil {
		return TxStatus{}, TripayError("Balasan Tripay tidak dikenali.")
	}
	st := "PENDING"
	switch strings.ToUpper(anyString(d["status"])) {
	case "PAID":
		st = "PAID"
	case "EXPIRED":
		st = "EXPIRED"
	case "FAILED", "REFUND":
		st = "FAILED"
	}
	out := TxStatus{Status: st}
	// amount = total dibayar pembeli; bisa sudah termasuk biaya yang dibebankan ke pembeli, jadi cukup >= tagihan.
	if v, ok := d["amount"]; ok {
		if n := anyNumber(v); !math.IsNaN(n) && !math.IsInf(n, 0) {
			out.Amount = &n
		}
	}
	if ref := anyString(d["merchant_ref"]); ref != "" {
		out.ReferenceID = &ref
	}
	return out, nil
}

// TripayChannel: satu metode pembayaran yang aktif di akun merchant.
type TripayChannel struct{ Code, Name, Group, Icon string }

// TripayChannels: metode aktif yang menerima nominal ini.
func TripayChannels(cfg *TripayConfig, amount int64) ([]TripayChannel, error) {
	data, err := tripayCall(cfg, "/merchant/payment-channel", nil)
	if err != nil {
		return nil, err
	}
	list, _ := data.([]any)
	out := []TripayChannel{}
	for _, x := range list {
		c, _ := x.(map[string]any)
		code := anyString(c["code"])
		if code == "" || c["active"] != true {
			continue
		}
		if n := anyNumber(c["minimum_amount"]); n > 0 && float64(amount) < n {
			continue
		}
		if n := anyNumber(c["maximum_amount"]); n > 0 && float64(amount) > n {
			continue
		}
		name := anyString(c["name"])
		if name == "" {
			name = code
		}
		icon := anyString(c["icon_url"])
		if !strings.HasPrefix(icon, "https://") {
			icon = ""
		}
		out = append(out, TripayChannel{code, name, anyString(c["group"]), icon})
	}
	return out, nil
}

// tripayExpiry: batas minimum dan maksimum masa berlaku (menit) per kode metode, dari dokumentasi Tripay.
var tripayExpiry = map[string][2]int{
	"PERMATAVA": {60, 4320}, "BNIVA": {15, 1440}, "MANDIRIVA": {60, 4320}, "BCAVA": {15, 4320}, "MUAMALATVA": {60, 180},
	"CIMBVA": {15, 4320}, "BSIVA": {60, 180}, "OCBCVA": {15, 4320}, "DANAMONVA": {15, 4320}, "OTHERBANKVA": {15, 1440},
	"BCASVA": {15, 4320}, "JATIMVA": {15, 4320}, "ALFAMART": {60, 1440}, "INDOMARET": {15, 4320}, "ALFAMIDI": {60, 1440},
	"OVO": {15, 4320}, "QRIS": {10, 60}, "QRISC": {10, 1440}, "QRIS2": {10, 1440}, "DANA": {15, 60}, "SHOPEEPAY": {15, 60},
	"QRIS_SHOPEEPAY": {10, 60},
}

// tripayExpiredTime: batas bayar tagihan, dipotong/dinaikkan sesuai rentang metodenya.
func tripayExpiredTime(method string, deadline, now time.Time) time.Time {
	r, ok := tripayExpiry[method]
	if !ok {
		return deadline
	}
	if latest := now.Add(time.Duration(r[1]-1) * time.Minute); deadline.After(latest) {
		return latest
	}
	if earliest := now.Add(time.Duration(r[0]+1) * time.Minute); deadline.Before(earliest) {
		return earliest
	}
	return deadline
}

// payMeta: data pembeli yang dipakai saat transaksi Tripay dibuat di halaman pilih metode.
type payMeta struct {
	Product string `json:"product"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone,omitempty"`
	Return  string `json:"return"`
	// Pay: isi transaksi Tripay yang ditampilkan di halaman bayar kita (nil = belum ada, atau diteruskan ke Tripay).
	Pay *PayInfo `json:"pay,omitempty"`
}

// PayInfo: cara membayar transaksi Tripay yang sudah dibuat.
type PayInfo struct {
	Method    string    `json:"method"`
	Name      string    `json:"name"`
	Icon      string    `json:"icon,omitempty"`  // logo metode dari Tripay
	Code      string    `json:"code,omitempty"`  // nomor VA atau kode bayar gerai
	QRURL     string    `json:"qrUrl,omitempty"` // gambar QRIS
	Amount    int64     `json:"amount"`          // yang harus dibayar, termasuk biaya yang dibebankan ke pembeli
	Fee       int64     `json:"fee,omitempty"`
	ExpiresAt int64     `json:"expiresAt"` // detik Unix
	Steps     []PayStep `json:"steps,omitempty"`
}

// PayStep: satu kelompok petunjuk bayar (mis. ATM atau m-banking).
type PayStep struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// plainText: petunjuk dari Tripay berisi HTML; tagnya dibuang dan sisanya ditampilkan sebagai teks biasa.
func plainText(v any) string {
	return strings.TrimSpace(html.UnescapeString(htmlTag.ReplaceAllString(anyString(v), "")))
}

// tripayPayInfo: nil bila transaksinya tidak punya nomor bayar atau QR (dibayar di halaman Tripay).
func tripayPayInfo(d map[string]any, method, name string, amount, expired int64) *PayInfo {
	p := &PayInfo{Method: method, Name: name, Code: strings.TrimSpace(anyString(d["pay_code"])), Amount: amount, ExpiresAt: expired}
	if q := anyString(d["qr_url"]); strings.HasPrefix(q, "https://") {
		p.QRURL = q
	}
	if p.Code == "" && p.QRURL == "" {
		return nil
	}
	if n := anyNumber(d["amount"]); n > 0 {
		p.Amount = int64(n)
	}
	if n := anyNumber(d["fee_customer"]); n > 0 {
		p.Fee = int64(n)
	}
	if n := anyNumber(d["expired_time"]); n > 0 {
		p.ExpiresAt = int64(n)
	}
	list, _ := d["instructions"].([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		step := PayStep{Title: plainText(m["title"])}
		lines, _ := m["steps"].([]any)
		for _, l := range lines {
			if t := plainText(l); t != "" {
				step.Lines = append(step.Lines, t)
			}
		}
		if len(step.Lines) > 0 {
			p.Steps = append(p.Steps, step)
		}
	}
	return p
}

// startPayment: siapkan halaman bayar untuk tagihan baru. iPaymu: transaksi langsung dibuat. Tripay: halaman pilih
// metode milik kita, transaksinya dibuat setelah metode dipilih.
func startPayment(gateway, billID string, amount int64, m payMeta, phone *string) (payURL string, session *string, meta any, err error) {
	if gateway == GatewayTripay {
		cfg := Tripay()
		if cfg == nil {
			return "", nil, nil, TripayError("Pembayaran online belum dikonfigurasi. Hubungi penyedia layanan.")
		}
		if phone != nil {
			m.Phone = *phone
		}
		return cfg.AppURL + "/bayar/" + billID, nil, JSONStringify(m), nil
	}
	cfg := Ipaymu()
	if cfg == nil {
		return "", nil, nil, IpaymuError("Pembayaran online belum dikonfigurasi. Hubungi penyedia layanan.")
	}
	path := m.Return
	payURL, session, err = CreateIpaymuPayment(cfg, billID, amount, m.Product, m.Name, m.Email, phone, path)
	return payURL, session, nil, err
}

// PayBill: tagihan yang ditampilkan di halaman pilih metode.
type PayBill struct {
	ID, Gateway, Status, Product, ReturnPath string
	Amount                                   int64
	Reference, PaymentURL                    string
	CreatedAt                                time.Time
	Pay                                      *PayInfo
	meta                                     payMeta
}

func billTable(id string) string {
	if strings.HasPrefix(id, DepositPrefix) {
		return "deposit_topups"
	}
	return "payments"
}

// Bill: tagihan langganan atau isi saldo menurut ID-nya (nil bila tidak ada). Status PENDING yang lewat batas
// dianggap EXPIRED.
func (s *Store) Bill(id string) *PayBill {
	var b PayBill
	var ref, pay, meta sql.NullString
	var created int64
	if s.DB.QueryRow(`SELECT id, gateway, status, amount, trx_id, payment_url, pay_meta, created_at FROM `+billTable(id)+` WHERE id = ?`, id).
		Scan(&b.ID, &b.Gateway, &b.Status, &b.Amount, &ref, &pay, &meta, &created) != nil {
		return nil
	}
	b.Reference, b.PaymentURL, b.CreatedAt = ref.String, pay.String, time.Unix(created, 0)
	_ = json.Unmarshal([]byte(meta.String), &b.meta)
	b.Product, b.ReturnPath, b.Pay = b.meta.Product, b.meta.Return, b.meta.Pay
	b.Status = EffectivePaymentStatus(b.Status, b.CreatedAt, Now())
	return &b
}

// payLocks: satu pembuatan transaksi Tripay per tagihan pada satu waktu.
var payLocks sync.Map

// StartTripayPayment: buat transaksi Tripay untuk metode yang dipilih dan kembalikan alamat lanjutannya: halaman
// bayar kita bila ada nomor bayar/QR, selain itu checkout_url Tripay. Satu tagihan hanya punya satu transaksi: bila
// sudah ada, tautan yang sama dikembalikan.
func (s *Store) StartTripayPayment(billID, method string) (string, error) {
	if _, busy := payLocks.LoadOrStore(billID, true); busy {
		return "", BusinessError("Tagihan sedang diproses. Coba lagi sebentar.")
	}
	defer payLocks.Delete(billID)

	b := s.Bill(billID)
	if b == nil || b.Gateway != GatewayTripay {
		return "", BusinessError("Tagihan tidak ditemukan.")
	}
	if b.Status != "PENDING" {
		return "", BusinessError("Tagihan sudah tidak bisa dibayar.")
	}
	if b.Reference != "" {
		return b.PaymentURL, nil
	}
	cfg := Tripay()
	if cfg == nil {
		return "", BusinessError("Pembayaran online belum dikonfigurasi. Hubungi penyedia layanan.")
	}
	channels, err := TripayChannels(cfg, b.Amount)
	if err != nil {
		return "", BusinessError(err.Error())
	}
	var channel *TripayChannel
	for i := range channels {
		if channels[i].Code == method {
			channel = &channels[i]
		}
	}
	if channel == nil {
		return "", BusinessError("Metode pembayaran tidak tersedia. Pilih yang lain.")
	}
	name, email := b.meta.Name, b.meta.Email
	if name == "" {
		name = "Pelanggan"
	}
	if email == "" {
		email = "pelanggan@arvepos.com"
	}
	expired := tripayExpiredTime(method, PaymentExpiresAt(b.CreatedAt), Now()).Unix()
	payload := map[string]any{
		"method": method, "merchant_ref": b.ID, "amount": b.Amount, "customer_name": name, "customer_email": email,
		"order_items":  []map[string]any{{"sku": b.ID, "name": b.Product, "price": b.Amount, "quantity": 1}},
		"callback_url": cfg.AppURL + "/api/tripay/notify",
		"return_url":   cfg.AppURL + b.ReturnPath + "?bayar=selesai",
		"expired_time": expired,
		"signature":    SignTripay(cfg, b.ID, b.Amount),
	}
	if b.meta.Phone != "" {
		payload["customer_phone"] = b.meta.Phone
	}
	data, err := tripayCall(cfg, "/transaction/create", payload)
	if err != nil {
		return "", BusinessError(err.Error())
	}
	d, _ := data.(map[string]any)
	ref, checkout := anyString(d["reference"]), anyString(d["checkout_url"])
	if ref == "" || !strings.HasPrefix(checkout, "https://") {
		return "", BusinessError("Tripay tidak mengembalikan alamat pembayaran.")
	}
	// payment_url dipakai tautan "Lanjutkan bayar": arahkan ke halaman kita bila cara bayarnya ditampilkan di sana.
	next, meta := checkout, b.meta
	if meta.Pay = tripayPayInfo(d, method, channel.Name, b.Amount, expired); meta.Pay != nil {
		meta.Pay.Icon = channel.Icon
		next = cfg.AppURL + "/bayar/" + b.ID
	}
	if _, err := s.DB.Exec(`UPDATE `+billTable(b.ID)+` SET trx_id = ?, payment_url = ?, pay_meta = ? WHERE id = ?`, ref, next, JSONStringify(meta), b.ID); err != nil {
		slog.Error("[tripay] simpan referensi gagal", "tagihan", b.ID, "reference", ref, "err", err)
		return "", BusinessError("Pembayaran gagal dibuat. Coba lagi.")
	}
	return next, nil
}

// checkTransaction: status asli dari gateway pembuat tagihan.
func checkTransaction(gateway, trxID string) (TxStatus, error) {
	if gateway == GatewayTripay {
		cfg := Tripay()
		if cfg == nil {
			return TxStatus{}, TripayError("Tripay belum dikonfigurasi di .env.")
		}
		return CheckTripayTransaction(cfg, trxID)
	}
	cfg := Ipaymu()
	if cfg == nil {
		return TxStatus{}, IpaymuError("iPaymu belum dikonfigurasi di .env.")
	}
	return CheckIpaymuTransaction(cfg, trxID)
}

// PayDeadline: batas bayar di halaman bayar, mis. "23 Des, 17.02 WIB".
func PayDeadline(t time.Time) string {
	t = t.In(WIB)
	return fmt.Sprintf("%d %s, %02d.%02d WIB", t.Day(), monthShort[t.Month()-1], t.Hour(), t.Minute())
}
