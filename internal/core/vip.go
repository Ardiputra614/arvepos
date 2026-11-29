package core

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Padanan lib/vipreseller.ts: klien API VIP-Reseller (pulsa, data, PLN, e-money, voucher game).

type VipConfig struct{ BaseURL, APIID, APIKey, Sign string }

var localHTTP = regexp.MustCompile(`^http://(127\.0\.0\.1|localhost)(:\d+)?(/|$)`)

func Vip() *VipConfig {
	id, key := strings.TrimSpace(os.Getenv("VIP_RESELLER_API_ID")), strings.TrimSpace(os.Getenv("VIP_RESELLER_API_KEY"))
	if id == "" || key == "" {
		return nil
	}
	base := strings.TrimSpace(os.Getenv("VIP_RESELLER_BASE_URL"))
	if base == "" {
		base = "https://vip-reseller.co.id/api"
	}
	base = strings.TrimRight(base, "/")
	if !strings.HasPrefix(base, "https://") && !localHTTP.MatchString(base) {
		return nil
	}
	sign := strings.TrimSpace(os.Getenv("VIP_RESELLER_SIGN"))
	if sign == "" {
		h := md5.Sum([]byte(id + key))
		sign = hex.EncodeToString(h[:])
	}
	return &VipConfig{base, id, key, sign}
}

// VipError: Kind "rejected" = ditolak provider dengan pasti; "unknown" = hasil tidak diketahui; "not_configured".
type VipError struct{ Msg, Kind string }

func (e *VipError) Error() string  { return e.Msg }
func (e *VipError) Definite() bool { return e.Kind == "rejected" }

type VipProduct map[string]any

type VipTrx struct {
	TrxID   string
	Data    string
	Zone    string
	Service string
	Status  string
	Note    string
	Price   *float64
	Balance *float64
}

func trxFrom(m map[string]any) VipTrx {
	t := VipTrx{TrxID: anyStr(m["trxid"]), Data: anyStr(m["data"]), Zone: anyStr(m["zone"]), Service: anyStr(m["service"]), Status: anyStr(m["status"]), Note: anyStr(m["note"])}
	if v, ok := m["price"]; ok && v != nil {
		n := anyNumber(v)
		t.Price = &n
	}
	if v, ok := m["balance"]; ok && v != nil {
		n := anyNumber(v)
		t.Balance = &n
	}
	return t
}

func anyStr(v any) string {
	if v == nil {
		return ""
	}
	return anyString(v)
}

var vipClient = &http.Client{Timeout: 25 * time.Second}

func vipPost(cfg *VipConfig, endpoint string, payload map[string]string) (result bool, data any, message string, err error) {
	form := url.Values{"key": {cfg.APIKey}, "sign": {cfg.Sign}}
	for k, v := range payload {
		form.Set(k, v)
	}
	req, _ := http.NewRequest("POST", cfg.BaseURL+"/"+endpoint, strings.NewReader(form.Encode()))
	req.Header.Set("content-type", "application/x-www-form-urlencoded")
	req.Header.Set("accept", "application/json")
	res, e := vipClient.Do(req)
	if e != nil {
		return false, nil, "", &VipError{"VIP-Reseller tidak terjangkau: " + e.Error(), "unknown"}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return false, nil, "", &VipError{"Jawaban VIP-Reseller tidak valid (HTTP " + strconv.Itoa(res.StatusCode) + ")", "unknown"}
	}
	msg := ""
	if out["message"] != nil {
		msg = anyString(out["message"])
	}
	if res.StatusCode >= 500 {
		if msg == "" {
			msg = "HTTP " + strconv.Itoa(res.StatusCode)
		}
		return false, nil, "", &VipError{msg, "unknown"}
	}
	return out["result"] == true, out["data"], msg, nil
}

func vipNeed() (*VipConfig, error) {
	cfg := Vip()
	if cfg == nil {
		return nil, &VipError{"Topup belum dihubungkan ke VIP-Reseller (VIP_RESELLER_* di .env).", "not_configured"}
	}
	return cfg, nil
}

func VipServices(kind string) ([]VipProduct, error) {
	cfg, err := vipNeed()
	if err != nil {
		return nil, err
	}
	endpoint := "prepaid"
	if kind == "game" {
		endpoint = "game-feature"
	}
	ok, data, msg, err := vipPost(cfg, endpoint, map[string]string{"type": "services"})
	if err != nil {
		return nil, err
	}
	if !ok {
		if msg == "" {
			msg = "Katalog VIP-Reseller tidak bisa dimuat"
		}
		return nil, &VipError{msg, "rejected"}
	}
	var out []VipProduct
	if arr, isArr := data.([]any); isArr {
		for _, x := range arr {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

// SplitCustomerNo: "id|zone" → (id, zone).
func SplitCustomerNo(no string) (string, string) {
	if i := strings.Index(no, "|"); i >= 0 {
		return no[:i], no[i+1:]
	}
	return no, ""
}

// VipOrder: kirim pesanan. Ditolak = VipError rejected; koneksi putus = unknown (bisa saja sudah diproses).
func VipOrder(kind, sku, customerNo string) (VipTrx, error) {
	cfg, err := vipNeed()
	if err != nil {
		return VipTrx{}, err
	}
	no, zone := SplitCustomerNo(customerNo)
	payload := map[string]string{"type": "order", "service": sku, "data_no": no}
	endpoint := "prepaid"
	if kind == "game" {
		endpoint = "game-feature"
		if zone != "" {
			payload["data_zone"] = zone
		}
	}
	ok, data, msg, err := vipPost(cfg, endpoint, payload)
	if err != nil {
		return VipTrx{}, err
	}
	m, _ := data.(map[string]any)
	t := trxFrom(m)
	if !ok || t.TrxID == "" {
		if ok {
			return VipTrx{}, &VipError{"VIP-Reseller tidak mengirim nomor transaksi", "unknown"}
		}
		if msg == "" {
			msg = "Pesanan ditolak provider"
		}
		return VipTrx{}, &VipError{msg, "rejected"}
	}
	return t, nil
}

var notFoundRe = regexp.MustCompile(`(?i)tidak ditemukan|not found`)

// VipStatus: status satu transaksi, atau (tanpa trxid) daftar transaksi terakhir.
func VipStatus(kind, trxid string, limit int) ([]VipTrx, error) {
	cfg, err := vipNeed()
	if err != nil {
		return nil, err
	}
	payload := map[string]string{"type": "status"}
	if trxid != "" {
		payload["trxid"] = trxid
	}
	if limit > 0 {
		payload["limit"] = strconv.Itoa(limit)
	}
	endpoint := "prepaid"
	if kind == "game" {
		endpoint = "game-feature"
	}
	ok, data, msg, err := vipPost(cfg, endpoint, payload)
	if err != nil {
		return nil, err
	}
	if !ok {
		if trxid != "" && notFoundRe.MatchString(msg) {
			return []VipTrx{}, nil
		}
		if msg == "" {
			msg = "Status tidak bisa dicek"
		}
		return nil, &VipError{msg, "unknown"}
	}
	var out []VipTrx
	switch d := data.(type) {
	case []any:
		for _, x := range d {
			if m, ok := x.(map[string]any); ok {
				out = append(out, trxFrom(m))
			}
		}
	case map[string]any:
		out = append(out, trxFrom(d))
	}
	return out, nil
}

func VipBalance() (int64, error) {
	cfg, err := vipNeed()
	if err != nil {
		return 0, err
	}
	bal := func(data any) int64 {
		m, _ := data.(map[string]any)
		n := anyNumber(m["balance"])
		if math.IsNaN(n) || m["balance"] == nil {
			n = 0
		}
		return int64(JSRound(n))
	}
	ok, data, msg, err := vipPost(cfg, "profile", map[string]string{})
	if err != nil {
		return 0, err
	}
	if ok {
		return bal(data), nil
	}
	ok2, data2, _, err := vipPost(cfg, "prepaid", map[string]string{"type": "deposit"})
	if err == nil && ok2 {
		return bal(data2), nil
	}
	if msg == "" {
		msg = "Saldo VIP-Reseller tidak bisa dicek"
	}
	return 0, &VipError{msg, "rejected"}
}

func MapVipStatus(s string) string {
	switch strings.ToLower(s) {
	case "success":
		return "SUCCESS"
	case "error", "failed", "gagal":
		return "FAILED"
	}
	return "PENDING"
}

var snRe = regexp.MustCompile(`(?i)\b(?:SN|S/N|Token|Ref)\b\s*[:=]?\s*([A-Za-z0-9][A-Za-z0-9/\-. ]{1,})`)

// ExtractSn: nomor seri/token dari catatan VIP (mis. "Sukses SN: 1234-5678").
func ExtractSn(t VipTrx) *string {
	note := strings.TrimSpace(t.Note)
	cut := func(s string) string {
		if r := []rune(s); len(r) > 120 {
			return string(r[:120])
		}
		return s
	}
	if m := snRe.FindStringSubmatch(note); m != nil {
		v := cut(strings.TrimSpace(m[1]))
		return &v
	}
	if note != "" {
		v := cut(note)
		return &v
	}
	return nil
}
