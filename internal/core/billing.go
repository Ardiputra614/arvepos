package core

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Padanan lib/ipaymu.ts, lib/billing.ts, lib/services/billing.ts: langganan lewat iPaymu atau Tripay (tripay.go).

var MonthOptions = []int{1, 3, 12}

type IpaymuConfig struct{ VA, APIKey, BaseURL, AppURL string }

func Ipaymu() *IpaymuConfig {
	va, key := strings.TrimSpace(os.Getenv("IPAYMU_VA")), strings.TrimSpace(os.Getenv("IPAYMU_API_KEY"))
	app := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_URL")), "/")
	if va == "" || key == "" || app == "" {
		return nil
	}
	base := "https://sandbox.ipaymu.com"
	if os.Getenv("IPAYMU_ENV") == "production" {
		base = "https://my.ipaymu.com"
	}
	return &IpaymuConfig{va, key, base, app}
}

// IpaymuSandbox: iPaymu diatur tapi masih mode uji (IPAYMU_ENV bukan "production"): tautan bayar ke sandbox
// dan pembayaran tidak sungguhan. Ditampilkan sebagai peringatan supaya tidak terlewat saat rilis.
func IpaymuSandbox() bool { return Ipaymu() != nil && os.Getenv("IPAYMU_ENV") != "production" }

type IpaymuError string

func (e IpaymuError) Error() string { return string(e) }

// SignIpaymu: HMAC-SHA256("METHOD:VA:sha256(body):APIKEY", kunci APIKEY).
func SignIpaymu(method, va, apiKey, body string) string {
	h := sha256.Sum256([]byte(body))
	m := hmac.New(sha256.New, []byte(apiKey))
	m.Write([]byte(method + ":" + va + ":" + hex.EncodeToString(h[:]) + ":" + apiKey))
	return hex.EncodeToString(m.Sum(nil))
}

func timestampWib(now time.Time) string { return now.In(WIB).Format("20060102150405") }

// HTTPClient bisa diganti saat pengujian.
var HTTPClient = &http.Client{Timeout: 15 * time.Second}

func ipaymuCall(cfg *IpaymuConfig, path string, body any) (map[string]any, error) {
	payload := JSONStringify(body)
	req, err := http.NewRequestWithContext(context.Background(), "POST", cfg.BaseURL+path, strings.NewReader(payload))
	if err != nil {
		return nil, IpaymuError("Tidak dapat terhubung ke iPaymu. Coba lagi sebentar lagi.")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("va", cfg.VA)
	req.Header.Set("signature", SignIpaymu("POST", cfg.VA, cfg.APIKey, payload))
	req.Header.Set("timestamp", timestampWib(time.Now()))
	res, err := HTTPClient.Do(req)
	if err != nil {
		slog.Error("iPaymu tidak terjangkau", "err", err)
		return nil, IpaymuError("Tidak dapat terhubung ke iPaymu. Coba lagi sebentar lagi.")
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		slog.Error("iPaymu membalas non-JSON", "status", res.StatusCode)
		return nil, IpaymuError("Balasan iPaymu tidak dikenali.")
	}
	if res.StatusCode >= 300 || out["Success"] == false {
		msg, _ := out["Message"].(string)
		slog.Error("iPaymu menolak permintaan", "path", path, "status", res.StatusCode, "message", msg)
		if msg == "" {
			msg = "iPaymu menolak permintaan."
		}
		return nil, IpaymuError(msg)
	}
	return out, nil
}

type orderedPayment struct {
	Product     []string `json:"product"`
	Qty         []int    `json:"qty"`
	Price       []int64  `json:"price"`
	ReturnURL   string   `json:"returnUrl"`
	CancelURL   string   `json:"cancelUrl"`
	NotifyURL   string   `json:"notifyUrl"`
	ReferenceID string   `json:"referenceId"`
	BuyerName   string   `json:"buyerName"`
	BuyerEmail  string   `json:"buyerEmail"`
	BuyerPhone  string   `json:"buyerPhone,omitempty"`
	Expired     int      `json:"expired"`
	ExpiredType string   `json:"expiredType"`
}

// CreateIpaymuPayment: halaman bayar iPaymu, mengembalikan URL dan session ID.
func CreateIpaymuPayment(cfg *IpaymuConfig, ref string, amount int64, product, buyerName, buyerEmail string, buyerPhone *string, returnPath string) (url string, session *string, err error) {
	if returnPath == "" {
		returnPath = "/langganan"
	}
	body := orderedPayment{Product: []string{product}, Qty: []int{1}, Price: []int64{amount},
		ReturnURL: cfg.AppURL + returnPath + "?bayar=selesai", CancelURL: cfg.AppURL + returnPath + "?bayar=batal", NotifyURL: cfg.AppURL + "/api/ipaymu/notify",
		ReferenceID: ref, BuyerName: buyerName, BuyerEmail: buyerEmail, Expired: 24, ExpiredType: "hours"}
	if buyerPhone != nil {
		body.BuyerPhone = *buyerPhone
	}
	out, err := ipaymuCall(cfg, "/api/v2/payment", body)
	if err != nil {
		return "", nil, err
	}
	data, _ := out["Data"].(map[string]any)
	u, _ := data["Url"].(string)
	if !strings.HasPrefix(u, "https://") {
		return "", nil, IpaymuError("iPaymu tidak mengembalikan alamat pembayaran.")
	}
	sid := data["SessionID"]
	if sid == nil {
		sid = data["SessionId"]
	}
	if sid != nil {
		v := anyString(sid)
		session = &v
	}
	return u, session, nil
}

func anyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return JSNum(x)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// anyNumber: Number(x) di JavaScript untuk nilai JSON.
func anyNumber(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		return JSNumberString(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case nil:
		return 0
	}
	return math.NaN()
}

type TxStatus struct {
	Status      string
	Amount      *float64
	ReferenceID *string
}

// CheckIpaymuTransaction: status asli dari iPaymu (sumber kebenaran, bukan isi callback).
func CheckIpaymuTransaction(cfg *IpaymuConfig, trxID string) (TxStatus, error) {
	out, err := ipaymuCall(cfg, "/api/v2/transaction", map[string]any{"transactionId": trxID})
	if err != nil {
		return TxStatus{}, err
	}
	d, _ := out["Data"].(map[string]any)
	code := anyNumber(d["Status"])
	if d["Status"] == nil {
		code = math.NaN()
	}
	desc := strings.ToLower(anyString(d["StatusDesc"]))
	txRaw := d["TransactionStatusCode"]
	if txRaw == nil {
		txRaw = d["transaction_status_code"]
	}
	txCode := math.NaN()
	if txRaw != nil {
		txCode = anyNumber(txRaw)
	}
	st := "PENDING"
	switch {
	case code == 1 || code == 6 || code == 7 || txCode == 7 || desc == "berhasil" || desc == "escrow":
		st = "PAID"
	case code == -2 || desc == "expired" || desc == "kadaluarsa":
		st = "EXPIRED"
	case code == -1 || code == 2 || code == 3 || code == 4 || code == 5 || desc == "gagal" || desc == "dibatalkan":
		st = "FAILED"
	}
	var amount *float64
	for _, k := range []string{"Amount", "SubTotal", "Total"} {
		if v, ok := d[k]; ok {
			n := anyNumber(v)
			if !math.IsNaN(n) && !math.IsInf(n, 0) {
				amount = &n
				break
			}
		} else {
			// Number(undefined) = NaN: lanjut ke kunci berikutnya
		}
	}
	ref := d["ReferenceId"]
	if ref == nil {
		ref = d["ReferenceID"]
	}
	var refp *string
	if ref != nil && ref != "" {
		v := anyString(ref)
		refp = &v
	}
	return TxStatus{st, amount, refp}, nil
}

type historyItem struct {
	TransactionID string
	ReferenceID   *string
}

func ipaymuHistory(cfg *IpaymuConfig, start, end string, page int) ([]historyItem, int, error) {
	out, err := ipaymuCall(cfg, "/api/v2/history", map[string]any{"date": "created_at", "startdate": start, "enddate": end, "page": page, "limit": 20, "orderBy": "created_at", "order": "DESC"})
	if err != nil {
		return nil, 1, err
	}
	d, _ := out["Data"].(map[string]any)
	var list []any
	for _, k := range []string{"Transaction", "Transactions", "Data"} {
		if l, ok := d[k].([]any); ok {
			list = l
			break
		}
	}
	if list == nil {
		list, _ = out["Data"].([]any)
	}
	var items []historyItem
	for _, x := range list {
		t, _ := x.(map[string]any)
		id := t["TransactionId"]
		if id == nil {
			id = t["Id"]
		}
		tid := anyString(id)
		if tid == "" {
			continue
		}
		it := historyItem{TransactionID: tid}
		if r := t["ReferenceId"]; r != nil && r != "" {
			v := anyString(r)
			it.ReferenceID = &v
		}
		items = append(items, it)
	}
	pages := 1
	pv := d["Total_Page"]
	if pv == nil {
		pv = d["TotalPage"]
	}
	if pv != nil {
		if n := anyNumber(pv); !math.IsNaN(n) && n > 0 {
			pages = int(n)
		}
	}
	return items, pages, nil
}

// RenewedExpiry: sisa masa aktif dikonversi prorata ke nilai langganan baru, lalu ditambah bulan yang dibayar.
func RenewedExpiry(c *Tenant, fromPrice *int64, toPrice int64, months, branches int, now time.Time, trialEndsAt *time.Time) time.Time {
	base := now.UnixMilli()
	if c.Plan != "pro" && trialEndsAt != nil && trialEndsAt.UnixMilli() > base {
		base = trialEndsAt.UnixMilli()
	}
	if c.Plan == "pro" && c.PlanExpiresAt != nil && c.PlanExpiresAt.UnixMilli() > base {
		remaining := c.PlanExpiresAt.UnixMilli() - base
		fp := toPrice
		if fromPrice != nil {
			fp = *fromPrice
		}
		oldV := float64(fp) * float64(max(1, c.BranchQuota))
		newV := float64(toPrice) * float64(max(1, branches))
		if oldV > 0 && newV > 0 && oldV != newV {
			remaining = int64(JSRound(float64(remaining) * oldV / newV))
		}
		base += remaining
	}
	return time.UnixMilli(base).UTC().AddDate(0, months, 0)
}

type paymentRow struct {
	ID, TenantID, Plan, Status string
	Months, Branches           int
	Amount                     int64
	TrxID, PaymentURL          *string
	CreatedAt                  time.Time
	PaidAt                     *time.Time
	Gateway                    string
}

const paymentCols = `id, tenant_id, plan, status, months, branches, amount, trx_id, payment_url, created_at, paid_at, gateway`

func scanPayment(sc scanner) (*paymentRow, error) {
	var p paymentRow
	var c int64
	var paid sql.NullInt64
	if err := sc.Scan(&p.ID, &p.TenantID, &p.Plan, &p.Status, &p.Months, &p.Branches, &p.Amount, &p.TrxID, &p.PaymentURL, &c, &paid, &p.Gateway); err != nil {
		return nil, err
	}
	p.CreatedAt, p.PaidAt = time.Unix(c, 0), toTime(paid)
	return &p, nil
}

func (s *Store) payment(id string) *paymentRow {
	p, err := scanPayment(s.DB.QueryRow(`SELECT `+paymentCols+` FROM payments WHERE id = ?`, id))
	if err != nil {
		return nil
	}
	return p
}

// ApplyPaidPayment: tandai lunas dan aktifkan/perpanjang paket (sekali per tagihan). trxID nil = dilunasi manual.
func (s *Store) ApplyPaidPayment(paymentID string, trxID *string) bool {
	p := s.payment(paymentID)
	if p == nil {
		return false
	}
	ok, applied := true, false
	err := s.tx(func(tx *sql.Tx) error {
		if trxID != nil {
			var x string
			if tx.QueryRow(`SELECT id FROM payments WHERE trx_id = ? AND status = 'PAID' AND id <> ?`, *trxID, p.ID).Scan(&x) == nil {
				ok = false
				return nil
			}
		}
		now := Now()
		q, args := `UPDATE payments SET status = 'PAID', paid_at = ?`, []any{now.Unix()}
		if trxID != nil {
			q += `, trx_id = ?`
			args = append(args, *trxID)
		}
		r, e := tx.Exec(q+` WHERE id = ? AND status <> 'PAID'`, append(args, p.ID)...)
		if e != nil {
			return e
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return nil
		}
		applied = true
		t, e := scanTenant(tx.QueryRow(`SELECT `+tenantCols+` FROM tenants WHERE id = ?`, p.TenantID))
		if e != nil {
			return nil
		}
		to, _ := s.PlanByCode(p.Plan)
		if to == nil {
			to, _ = s.PlanByCode("pro")
		}
		planCode := t.PlanCode
		if to != nil {
			planCode = to.Code
		}
		branches := max(1, p.Branches)
		var trialEnds *time.Time
		if t.Plan != "pro" {
			trialEnds = AccessOf(t, now).TrialEndsAt
		}
		var expires *int64
		if !(t.Plan == "pro" && t.PlanExpiresAt == nil) {
			var exp time.Time
			if to != nil {
				var fromPrice *int64
				if fp, _ := s.PlanByCode(t.PlanCode); fp != nil {
					fromPrice = &fp.PriceMonthly
				}
				exp = RenewedExpiry(t, fromPrice, to.PriceMonthly, p.Months, branches, now, trialEnds)
			} else {
				exp = RenewedExpiry(t, nil, 1, p.Months, t.BranchQuota, now, trialEnds)
			}
			v := exp.Unix()
			expires = &v
		}
		_, e = tx.Exec(`UPDATE tenants SET plan = 'pro', plan_code = ?, plan_expires_at = ?, branch_quota = ? WHERE id = ?`, planCode, expires, branches, t.ID)
		return e
	})
	if err != nil {
		slog.Error("lunasi tagihan gagal", "err", err)
		return false
	}
	if applied {
		s.pushPaymentPaid(p)
	}
	return ok
}

// SettlePayment: selesaikan tagihan menurut status asli gateway-nya. Hasil: PAID, PENDING, EXPIRED, FAILED, IGNORED, ERROR.
func (s *Store) SettlePayment(paymentID, trxID string) string {
	p := s.payment(paymentID)
	if p == nil {
		return "IGNORED"
	}
	if p.Status == "PAID" {
		return "PAID"
	}
	tx, err := checkTransaction(p.Gateway, trxID)
	if err != nil {
		return "ERROR"
	}
	refMatch := tx.ReferenceID != nil && *tx.ReferenceID == p.ID
	if !refMatch {
		if tx.Status == "PAID" && tx.ReferenceID == nil {
			slog.Warn("["+p.Gateway+"] transaksi lunas tanpa ReferenceId, tagihan tidak dilunasi otomatis", "trx", trxID, "payment", p.ID)
		}
		if tx.ReferenceID != nil || tx.Status == "PAID" {
			return "IGNORED"
		}
	}
	if tx.Status == "PAID" && (tx.Amount == nil || *tx.Amount < float64(p.Amount)) {
		slog.Warn("["+p.Gateway+"] nominal kurang dari tagihan, tidak dilunasi otomatis", "trx", trxID, "amount", tx.Amount, "tagihan", p.Amount)
		return "IGNORED"
	}
	if tx.Status == "PAID" {
		id := trxID
		if s.ApplyPaidPayment(p.ID, &id) {
			return "PAID"
		}
		return "IGNORED"
	}
	q, args := `UPDATE payments SET trx_id = ?`, []any{trxID}
	if tx.Status != "PENDING" {
		q += `, status = ?`
		args = append(args, tx.Status)
	}
	_, _ = s.DB.Exec(q+` WHERE id = ? AND status = 'PENDING'`, append(args, p.ID)...)
	return tx.Status
}

// PaymentExpire: masa berlaku halaman bayar (24 jam sejak tagihan dibuat; sebagian metode Tripay lebih singkat). Tagihan yang lewat
// batas ini ditampilkan sebagai kedaluwarsa walau job belum menandainya, supaya tautan mati tidak ditawarkan.
const PaymentExpire = 24 * time.Hour

// PaymentExpiresAt: batas bayar tagihan langganan atau isi saldo.
func PaymentExpiresAt(created time.Time) time.Time { return created.Add(PaymentExpire) }

// EffectivePaymentStatus: PENDING yang sudah lewat batas bayar dianggap EXPIRED.
func EffectivePaymentStatus(status string, created, now time.Time) string {
	if status == "PENDING" && !now.Before(PaymentExpiresAt(created)) {
		return "EXPIRED"
	}
	return status
}

// ReconcileWindow: tagihan sampai 48 jam ke belakang tetap dicek ke gateway (termasuk yang sudah ditandai
// kedaluwarsa), supaya pembayaran yang dilakukan sebelum batas tapi terkonfirmasi terlambat tetap tercatat lunas.
const ReconcileWindow = 48 * time.Hour

func (s *Store) ExpireStalePayments(now time.Time) int64 {
	r, err := s.DB.Exec(`UPDATE payments SET status = 'EXPIRED' WHERE status = 'PENDING' AND created_at <= ?`, now.Add(-PaymentExpire).Unix())
	if err != nil {
		return 0
	}
	n, _ := r.RowsAffected()
	return n
}

// ReconcilePayments: cocokkan tagihan PENDING dengan gateway-nya tanpa menunggu callback (Tripay lewat referensi
// transaksi, iPaymu juga lewat riwayat).
func (s *Store) ReconcilePayments(paymentID string, now time.Time) (checked, paid int) {
	cfg := Ipaymu()
	since := now.Add(-ReconcileWindow)
	q, args := `SELECT `+paymentCols+` FROM payments WHERE status IN ('PENDING', 'EXPIRED') AND created_at >= ?`, []any{since.Unix()}
	if paymentID != "" {
		q += ` AND id = ?`
		args = append(args, paymentID)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return 0, 0
	}
	var pending []*paymentRow
	for rows.Next() {
		if p, err := scanPayment(rows); err == nil {
			pending = append(pending, p)
		}
	}
	rows.Close()
	if len(pending) == 0 {
		if paymentID == "" {
			s.ExpireStalePayments(now)
		}
		return 0, 0
	}
	left := map[string]*paymentRow{}
	for _, p := range pending {
		if p.Gateway != GatewayTripay && cfg != nil {
			left[p.ID] = p // boleh dicari di riwayat iPaymu
		}
	}
	for _, p := range pending {
		if p.TrxID == nil || *p.TrxID == "" {
			continue
		}
		if s.SettlePayment(p.ID, *p.TrxID) == "PAID" {
			paid++
		}
		delete(left, p.ID)
	}
	for page := 1; len(left) > 0 && page <= 5; page++ {
		items, total, err := ipaymuHistory(cfg, DayKey(since), DayKey(now), page)
		if err != nil {
			slog.Error("[ipaymu] cek riwayat transaksi gagal", "err", err)
			break
		}
		for _, it := range items {
			if it.ReferenceID == nil {
				continue
			}
			p := left[*it.ReferenceID]
			if p == nil {
				continue
			}
			delete(left, p.ID)
			if s.SettlePayment(p.ID, it.TransactionID) == "PAID" {
				paid++
			}
		}
		if page >= total {
			break
		}
	}
	if paymentID == "" {
		s.ExpireStalePayments(now)
	}
	return len(pending), paid
}

// ---------- Layar Langganan dan pembuatan tagihan ----------

func (s *Store) PlanView(p Plan) map[string]any {
	features := []string{}
	for _, k := range []string{"fPriceTiers", "fVariants", "fOptions", "fMaterials", "fQueue", "fGroupReport"} {
		if planHas(p, k) {
			features = append(features, planFeatureLabel[k])
		}
	}
	return map[string]any{"code": p.Code, "name": p.Name, "tagline": p.Tagline, "priceMonthly": p.PriceMonthly, "yearlyDiscount": p.YearlyDiscount,
		"maxUsers": p.MaxUsers, "maxProducts": p.MaxProducts, "maxBranches": p.MaxBranches, "highlight": p.Highlight,
		"maxSalesPerDay": p.MaxSalesPerDay, "reportDays": p.ReportDays, "isFree": p.IsFree, "features": features}
}

func (s *Store) BillingOverview(u *CurrentUser) map[string]any {
	now := Now()
	company, _ := s.CompanyOf(u.TenantID)
	var bought *Plan
	if company != nil {
		bought, _ = s.PlanByCode(company.PlanCode)
	}
	all, _ := s.ListPlans(true)
	plans := []Plan{}
	for _, p := range all {
		if !p.IsFree {
			plans = append(plans, p)
		}
	}
	if bought != nil && !bought.IsFree {
		found := false
		for _, p := range plans {
			found = found || p.Code == bought.Code
		}
		if !found {
			plans = append(plans, *bought)
		}
	}
	isCompany := company != nil && company.ID == u.TenantID
	canPay := Can(u.Role, PermSettingsManage) && isCompany
	payments := []map[string]any{}
	if company != nil {
		rows, err := s.DB.Query(`SELECT `+paymentCols+` FROM payments WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 5`, company.ID)
		if err == nil {
			for rows.Next() {
				p, err := scanPayment(rows)
				if err != nil {
					continue
				}
				name := p.Plan
				if pl, _ := s.PlanByCode(p.Plan); pl != nil {
					name = pl.Name
				}
				var url, expiresAt any
				status := EffectivePaymentStatus(p.Status, p.CreatedAt, Now())
				if status == "PENDING" {
					expiresAt = JSTime(PaymentExpiresAt(p.CreatedAt))
					if canPay {
						url = p.PaymentURL
					}
				}
				payments = append(payments, map[string]any{"id": p.ID, "plan": p.Plan, "planName": name, "months": p.Months, "branches": p.Branches, "amount": p.Amount,
					"status": status, "createdAt": JSTime(p.CreatedAt), "paidAt": jsTime(p.PaidAt), "paymentUrl": url, "expiresAt": expiresAt})
			}
			rows.Close()
		}
	}
	var current any
	if company != nil && AccessOf(company, now).State == "paid" && bought != nil && !bought.IsFree {
		current = bought.Code
	}
	views := make([]map[string]any, 0, len(plans))
	for _, p := range plans {
		views = append(views, s.PlanView(p))
	}
	name := u.TenantName
	minB := 1
	if company != nil {
		name, minB = company.Name, s.UsedQuota(company.ID)
	}
	return map[string]any{"configured": PaymentConfigured(), "sandbox": canPay && PaymentTestEnv() != "", "canPay": canPay, "companyName": name, "currentPlan": current, "plans": views,
		"months": MonthOptions, "minBranches": minB, "maxBranches": MaxStoresPerOwner, "payments": payments}
}

func (s *Store) overLimit(companyID string, p Plan) string {
	ids := []string{companyID}
	if br, err := s.ActiveBranches(companyID); err == nil {
		for _, b := range br {
			ids = append(ids, b.ID)
		}
	}
	for _, id := range ids {
		var users, products int
		s.DB.QueryRow(`SELECT count(*) FROM users WHERE tenant_id = ? AND active = 1`, id).Scan(&users)
		if !Within(p.MaxUsers, users) {
			return fmt.Sprintf("ada usaha dengan %d pengguna aktif (maks. %s). Nonaktifkan sebagian dulu", users, LimitLabel(p.MaxUsers))
		}
		s.DB.QueryRow(`SELECT count(*) FROM products WHERE tenant_id = ? AND parent_id IS NULL AND deleted_at IS NULL`, id).Scan(&products)
		if !Within(p.MaxProducts, products) {
			return fmt.Sprintf("ada usaha dengan %d produk (maks. %s)", products, LimitLabel(p.MaxProducts))
		}
	}
	return ""
}

type CheckoutReq struct {
	Plan     string
	Months   int
	Branches *int
}

// CreateCheckout: buat tagihan (beli, perpanjang, atau ganti paket) di gateway aktif.
func (s *Store) CreateCheckout(u *CurrentUser, in CheckoutReq, limit func(string, int, time.Duration) (bool, int)) (id, url string, amount int64, err error) {
	if !Can(u.Role, PermSettingsManage) {
		return "", "", 0, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	gateway := ActiveGateway()
	if gateway == "" {
		return "", "", 0, BusinessError("Pembayaran online belum dikonfigurasi. Hubungi penyedia layanan.")
	}
	okMonth := false
	for _, m := range MonthOptions {
		okMonth = okMonth || m == in.Months
	}
	if !okMonth {
		return "", "", 0, BusinessError("Pilihan durasi tidak valid")
	}
	company, _ := s.CompanyOf(u.TenantID)
	if company == nil || company.ID != u.TenantID {
		msg := "Langganan dikelola di usaha induk."
		if company != nil {
			msg = "Langganan dikelola di usaha induk: " + company.Name + "."
		}
		return "", "", 0, BusinessError(msg)
	}
	used := s.UsedQuota(company.ID)
	branches := used
	if in.Branches != nil {
		branches = *in.Branches
	}
	if branches < 1 || branches > MaxStoresPerOwner {
		return "", "", 0, BusinessError("Jumlah cabang 1 sampai " + itoa(MaxStoresPerOwner) + ".")
	}
	if branches < used {
		return "", "", 0, BusinessError("Jumlah cabang tidak boleh kurang dari cabang aktif (" + itoa(used) + ").")
	}
	code := in.Plan
	if code == "" {
		code = company.PlanCode
	}
	plan, _ := s.PlanByCode(code)
	if plan == nil || (!plan.Active && plan.Code != company.PlanCode) {
		return "", "", 0, BusinessError("Paket tidak tersedia")
	}
	if plan.IsFree {
		return "", "", 0, BusinessError("Paket " + plan.Name + " tidak perlu dibayar. Pilih paket berbayar.")
	}
	if plan.PriceMonthly <= 0 {
		return "", "", 0, BusinessError("Harga paket belum diatur. Hubungi penyedia layanan.")
	}
	if plan.MaxBranches >= 0 && branches > plan.MaxBranches {
		return "", "", 0, BusinessError("Paket " + plan.Name + " maksimal " + LimitLabel(plan.MaxBranches) + " usaha/cabang.")
	}
	if over := s.overLimit(company.ID, *plan); over != "" {
		return "", "", 0, BusinessError("Belum bisa pindah ke paket " + plan.Name + ": " + over + ".")
	}
	if ok, _ := limit("checkout:"+u.TenantID, 10, time.Hour); !ok {
		return "", "", 0, BusinessError("Terlalu banyak percobaan pembayaran. Coba lagi nanti.")
	}
	amount = AmountFor(*plan, in.Months, branches)
	id = NewUUID()
	if _, e := s.DB.Exec(`INSERT INTO payments (id, tenant_id, plan, months, branches, amount, status, created_at, gateway) VALUES (?, ?, ?, ?, ?, ?, 'PENDING', ?, ?)`,
		id, u.TenantID, plan.Code, in.Months, branches, amount, Now().Unix(), gateway); e != nil {
		return "", "", 0, asBusiness(e, "Pembayaran gagal dibuat. Coba lagi.", "buat tagihan gagal")
	}
	url, session, meta, e := startPayment(gateway, id, amount, payMeta{Product: fmt.Sprintf("Langganan %s %d bulan, %d usaha", plan.Name, in.Months, branches),
		Name: u.Name, Email: u.Email, Return: "/langganan"}, company.Phone)
	if e != nil {
		_, _ = s.DB.Exec(`UPDATE payments SET status = 'FAILED' WHERE id = ?`, id)
		if ie, ok := e.(IpaymuError); ok {
			return "", "", 0, BusinessError(string(ie))
		}
		return "", "", 0, BusinessError("Pembayaran gagal dibuat. Coba lagi.")
	}
	_, _ = s.DB.Exec(`UPDATE payments SET session_id = ?, payment_url = ?, pay_meta = ? WHERE id = ?`, session, url, meta, id)
	return id, url, amount, nil
}

// PaymentStatus: status satu tagihan milik perusahaan pengguna (aplikasi memantau setelah membuka halaman bayar).
func (s *Store) PaymentStatus(u *CurrentUser, paymentID string, limit func(string, int, time.Duration) (bool, int)) map[string]any {
	company, _ := s.CompanyOf(u.TenantID)
	if company == nil {
		return nil
	}
	read := func() *paymentRow {
		p, err := scanPayment(s.DB.QueryRow(`SELECT `+paymentCols+` FROM payments WHERE id = ? AND tenant_id = ?`, paymentID, company.ID))
		if err != nil {
			return nil
		}
		return p
	}
	p := read()
	if p == nil {
		return nil
	}
	if p.Status == "PENDING" {
		if ok, _ := limit("pay-check:"+p.ID, 1, 15*time.Second); ok {
			s.ReconcilePayments(p.ID, Now())
			p = read()
		}
	}
	return map[string]any{"id": p.ID, "status": p.Status, "amount": p.Amount, "plan": p.Plan, "paidAt": jsTime(p.PaidAt)}
}
