package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Langganan lewat Google Play Billing (aplikasi versi Play Store). Aplikasi hanya mengirim purchaseToken; server
// menanyakan isinya ke Google Play Developer API (purchases.subscriptionsv2), baru mengaktifkan paket. Perpanjangan,
// pembatalan, dan pengembalian dana dibaca oleh tugas berkala (ReconcilePlaySubscriptions). Pembayaran web
// (Tripay/iPaymu) tidak berubah.
//
// Masa aktif dihitung dari selisih: setiap kali masa berlaku di Google bergeser, masa aktif usaha digeser sebesar
// selisih yang sama. Jadi sisa trial atau langganan web tidak hilang, dan pembayaran web tidak tertimpa.

// PlayAPIBase diganti saat pengujian.
var PlayAPIBase = "https://androidpublisher.googleapis.com"

const (
	playDefaultPackage = "com.arvepos.pos"
	playScope          = "https://www.googleapis.com/auth/androidpublisher"
	// playRenewSlack: kelonggaran sekali saat aktivasi, supaya paket tidak turun sebentar menunggu perpanjangan terbaca.
	playRenewSlack = time.Hour
)

type playConfig struct {
	account *fcmAccount
	pkg     string
}

var (
	playMu     sync.Mutex
	playRaw    string
	playAcc    *fcmAccount
	playTok    string
	playTokExp time.Time
)

// playConfigGet: nil bila Play Billing belum diatur di server.
func playConfigGet() *playConfig {
	raw := strings.TrimSpace(os.Getenv("GOOGLE_PLAY_SERVICE_ACCOUNT_JSON"))
	if raw == "" {
		if p := strings.TrimSpace(os.Getenv("GOOGLE_PLAY_SERVICE_ACCOUNT_FILE")); p != "" {
			b, err := os.ReadFile(p)
			if err != nil {
				slog.Error("[play] GOOGLE_PLAY_SERVICE_ACCOUNT_FILE tidak bisa dibaca", "err", err)
				return nil
			}
			raw = strings.TrimSpace(string(b))
		}
	}
	if raw == "" {
		return nil
	}
	playMu.Lock()
	defer playMu.Unlock()
	if raw != playRaw {
		a, err := parseServiceAccount(raw, "Google Play")
		if err != nil {
			slog.Error("[play] " + err.Error())
		}
		playRaw, playAcc, playTok = raw, a, ""
	}
	if playAcc == nil {
		return nil
	}
	pkg := strings.TrimSpace(os.Getenv("GOOGLE_PLAY_PACKAGE"))
	if pkg == "" {
		pkg = playDefaultPackage
	}
	return &playConfig{playAcc, pkg}
}

// Sakelar Super Admin untuk penjualan paket di aplikasi Play Store (bawaan mati). Saat mati, aplikasi tidak
// menampilkan apa pun di tempat tombol beli. Pembelian yang sudah ada tetap diverifikasi dan diperpanjang.
func (s *Store) PlayBillingOn() bool { return s.Setting("play_billing") == "1" }

func (s *Store) SetPlayBillingOn(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return s.SetSetting("play_billing", v)
}

// PlayBillingConfigured: akun layanan Google Play sudah diisi dan terbaca.
func PlayBillingConfigured() bool { return playConfigGet() != nil }

func (c *playConfig) token() (string, error) {
	playMu.Lock()
	if playTok != "" && time.Now().Before(playTokExp) {
		t := playTok
		playMu.Unlock()
		return t, nil
	}
	playMu.Unlock()
	t, exp, err := googleAccessToken(c.account, playScope, "Google Play")
	if err != nil {
		return "", err
	}
	playMu.Lock()
	playTok, playTokExp = t, exp
	playMu.Unlock()
	return t, nil
}

func (c *playConfig) call(method, path string) (int, []byte, error) {
	tok, err := c.token()
	if err != nil {
		return 0, nil, err
	}
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader("{}")
	}
	req, err := http.NewRequestWithContext(context.Background(), method,
		PlayAPIBase+"/androidpublisher/v3/applications/"+url.PathEscape(c.pkg)+"/purchases/"+path, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	res, err := HTTPClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, raw, err
}

type playAccountIDs struct {
	Account string `json:"obfuscatedExternalAccountId"`
}

type playPurchase struct {
	State     string `json:"subscriptionState"`
	Ack       string `json:"acknowledgementState"`
	Linked    string `json:"linkedPurchaseToken"`
	LineItems []struct {
		ProductID  string `json:"productId"`
		ExpiryTime string `json:"expiryTime"`
		AutoRenew  *struct {
			Enabled bool `json:"autoRenewEnabled"`
		} `json:"autoRenewingPlan"`
	} `json:"lineItems"`
	IDs      *playAccountIDs `json:"externalAccountIdentifiers"`
	OutOfApp *struct {
		IDs   *playAccountIDs `json:"expiredExternalAccountIdentifiers"`
		Token string          `json:"expiredPurchaseToken"`
	} `json:"outOfAppPurchaseContext"`
	Test *struct{} `json:"testPurchase"`
}

var errPlayNotFound = errors.New("pembelian tidak ditemukan di Google Play")

// playRefused: Google menjawab 400/404/410 untuk sebuah token. Alasannya disimpan karena penyebabnya bisa bukan
// tokennya, melainkan setelan (nama paket salah, atau akun layanan dari akun Play lain).
type playRefused struct {
	status          int
	reason, message string
}

func (e *playRefused) Error() string {
	return strings.TrimSpace(fmt.Sprintf("%s (%d %s)", errPlayNotFound, e.status, e.reason))
}

// Is: dianggap "token tidak ada" hanya bila masalahnya memang di token. Kalau di setelan, tugas berkala tidak boleh
// menganggap langganan tersimpan sudah hilang.
func (e *playRefused) Is(target error) bool {
	return target == errPlayNotFound && e.reason != "applicationNotFound" && e.reason != "purchaseTokenDoesNotMatchPackageName"
}

var playReasonRe = regexp.MustCompile(`^[A-Za-z]{1,60}$`)

func newPlayRefused(status int, raw []byte, token string) *playRefused {
	var body struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &body)
	e := &playRefused{status: status, message: strings.ReplaceAll(body.Error.Message, token, "<token>")}
	if len(body.Error.Errors) > 0 && playReasonRe.MatchString(body.Error.Errors[0].Reason) {
		e.reason = body.Error.Errors[0].Reason
	}
	return e
}

func (c *playConfig) purchase(token string) (*playPurchase, error) {
	status, raw, err := c.call(http.MethodGet, "subscriptionsv2/tokens/"+url.PathEscape(token))
	if err != nil {
		return nil, err
	}
	if status == 400 || status == 404 || status == 410 {
		return nil, newPlayRefused(status, raw, token)
	}
	if status != 200 {
		return nil, fmt.Errorf("Google Play menolak permintaan (%d)", status)
	}
	var p playPurchase
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("balasan Google Play tidak dikenali: %w", err)
	}
	return &p, nil
}

func (c *playConfig) acknowledge(productID, token string) error {
	status, _, err := c.call(http.MethodPost, "subscriptions/"+url.PathEscape(productID)+"/tokens/"+url.PathEscape(token)+":acknowledge")
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("acknowledge ditolak (%d)", status)
	}
	return nil
}

var playIDChars = regexp.MustCompile(`[^a-z0-9_.]+`)

// Setelan "play_product_ids": JSON {kode paket: ID produk} untuk paket yang ID-nya diubah Super Admin.
const playProductIDsKey = "play_product_ids"

var playProductIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.]{0,39}$`)

// DefaultPlayProductID: ID produk bawaan satu paket, mis. paket BASIC = arvepos_basic.
func DefaultPlayProductID(planCode string) string {
	return "arvepos_" + playIDChars.ReplaceAllString(strings.ToLower(planCode), "_")
}

func (s *Store) playProductOverrides() map[string]string {
	m := map[string]string{}
	_ = json.Unmarshal([]byte(s.Setting(playProductIDsKey)), &m)
	return m
}

// PlayProductID: ID produk langganan di Play Console untuk satu paket (bawaan, atau yang diisi Super Admin).
func (s *Store) PlayProductID(planCode string) string {
	if id := s.playProductOverrides()[planCode]; id != "" {
		return id
	}
	return DefaultPlayProductID(planCode)
}

// SetPlayProductIDs menyimpan ID produk per kode paket. Isian kosong kembali ke bawaan; kode yang tidak disebut
// tidak berubah. ID yang masih dipakai langganan berjalan tidak boleh diganti, supaya perpanjangannya tetap terbaca.
func (s *Store) SetPlayProductIDs(ids map[string]string) error {
	plans, err := s.ListPlans(false)
	if err != nil {
		return err
	}
	next := s.playProductOverrides()
	used := map[string]string{}
	for _, p := range plans {
		if p.IsFree {
			continue
		}
		old := s.PlayProductID(p.Code)
		id := old
		if v, ok := ids[p.Code]; ok {
			if id = strings.TrimSpace(v); id == "" {
				id = DefaultPlayProductID(p.Code)
			}
		}
		if !playProductIDRe.MatchString(id) {
			return fmt.Errorf("ID produk paket %s tidak sah: pakai huruf kecil, angka, garis bawah, atau titik, maksimal 40 karakter", p.Name)
		}
		if other, dup := used[id]; dup {
			return fmt.Errorf("ID produk %s dipakai dua paket (%s dan %s)", id, other, p.Name)
		}
		used[id] = p.Name
		if id != old {
			var n int64
			if err := s.DB.QueryRow(`SELECT COUNT(*) FROM play_subscriptions WHERE product_id = ? AND done = 0`, old).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("ID produk %s masih dipakai langganan berjalan, jadi tidak bisa diganti", old)
			}
		}
		if id == DefaultPlayProductID(p.Code) {
			delete(next, p.Code)
		} else {
			next[p.Code] = id
		}
	}
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return s.SetSetting(playProductIDsKey, string(b))
}

// PlayAccountID: penanda usaha yang dikirim aplikasi ke Google Play (obfuscatedAccountId), bukan data pribadi.
func PlayAccountID(companyID string) string {
	h := sha256.Sum256([]byte("arvepos-play:" + companyID))
	return hex.EncodeToString(h[:])
}

func (s *Store) planForPlayProduct(productID string) *Plan {
	all, _ := s.ListPlans(false)
	for _, p := range all {
		if !p.IsFree && s.PlayProductID(p.Code) == productID {
			return &p
		}
	}
	return nil
}

// playBlocked: alasan usaha ini tidak bisa membeli paket lewat Play, "" bila bisa. Play menagih harga tetap per
// produk, jadi hanya untuk satu usaha tanpa cabang.
func (s *Store) playBlocked(c *Tenant) string {
	if c.Plan == "pro" && c.PlanExpiresAt == nil {
		return "Paket usaha ini aktif tanpa batas waktu."
	}
	if s.UsedQuota(c.ID) > 1 {
		return "Pembelian di aplikasi hanya untuk satu usaha tanpa cabang."
	}
	return ""
}

type playRow struct {
	Token, TenantID, ProductID, ReplacedBy string
	Credited                               int64
	Acked                                  bool
}

func readPlayRow(q rowQuerier, token string) *playRow {
	if token == "" {
		return nil
	}
	r := playRow{Token: token}
	var replaced sql.NullString
	var acked int64
	if q.QueryRow(`SELECT tenant_id, product_id, replaced_by, credited_until, acknowledged FROM play_subscriptions WHERE purchase_token = ?`, token).
		Scan(&r.TenantID, &r.ProductID, &replaced, &r.Credited, &acked) != nil {
		return nil
	}
	r.ReplacedBy, r.Acked = replaced.String, acked == 1
	return &r
}

// PlayResult: status untuk aplikasi. PAID = paket aktif, PENDING = menunggu pembayaran, ON_HOLD = pembayaran
// perpanjangan gagal atau dijeda, EXPIRED = sudah berakhir.
type PlayResult struct {
	Status   string
	Plan     string
	TenantID string
}

// VerifyPlayPurchase: dipanggil aplikasi sesudah membeli (atau memulihkan pembelian).
func (s *Store) VerifyPlayPurchase(u *CurrentUser, token string, limit func(string, int, time.Duration) (bool, int)) (PlayResult, error) {
	var none PlayResult
	if !Can(u.Role, PermSettingsManage) {
		return none, BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	company, _ := s.CompanyOf(u.TenantID)
	if company == nil || company.ID != u.TenantID {
		return none, BusinessError("Paket dikelola di usaha induk.")
	}
	if !PlayBillingConfigured() {
		return none, BusinessError("Pembelian lewat Google Play belum diaktifkan. Hubungi penyedia layanan.")
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 2000 {
		return none, BusinessError("Data pembelian tidak lengkap.")
	}
	if ok, _ := limit("play-verify:"+u.TenantID, 40, time.Hour); !ok {
		return none, BusinessError("Terlalu banyak percobaan. Coba lagi nanti.")
	}
	res, err := s.applyPlayPurchase(token, company)
	if err != nil {
		var be BusinessError
		if errors.As(err, &be) {
			return none, be
		}
		var refused *playRefused
		if errors.As(err, &refused) {
			cfg := playConfigGet()
			slog.Error("[play] Google menolak token pembelian", "status", refused.status, "reason", refused.reason, "message", refused.message, "package", cfg.pkg)
			return none, BusinessError(fmt.Sprintf("Pembelian tidak ditemukan di Google Play (kode %s). Hubungi penyedia layanan.",
				strings.TrimSpace(fmt.Sprintf("%d %s", refused.status, refused.reason))))
		}
		slog.Error("[play] verifikasi pembelian gagal", "err", err)
		return none, BusinessError("Belum bisa memeriksa pembelian ke Google Play. Coba lagi sebentar lagi.")
	}
	return res, nil
}

// applyPlayPurchase: tanyakan status ke Google, geser masa aktif usaha sebesar perubahannya, lalu acknowledge.
// claim = usaha yang mengirim token (nil bila dari tugas berkala, yang hanya memeriksa token tersimpan).
func (s *Store) applyPlayPurchase(token string, claim *Tenant) (PlayResult, error) {
	var res PlayResult
	cfg := playConfigGet()
	if cfg == nil {
		return res, errors.New("Play Billing belum diatur")
	}
	p, err := cfg.purchase(token)
	if err != nil {
		return res, err
	}
	productID, autoRenew, expiry := "", false, int64(0)
	for _, it := range p.LineItems {
		var exp int64
		if t, e := time.Parse(time.RFC3339, it.ExpiryTime); e == nil {
			exp = t.Unix()
		}
		if productID == "" || exp > expiry {
			productID, expiry = it.ProductID, exp
			autoRenew = it.AutoRenew != nil && it.AutoRenew.Enabled
		}
	}
	state := strings.TrimPrefix(p.State, "SUBSCRIPTION_STATE_")
	granting := state == "ACTIVE" || state == "IN_GRACE_PERIOD" || state == "CANCELED"

	linkedToken, account := p.Linked, ""
	if p.IDs != nil {
		account = p.IDs.Account
	}
	if p.OutOfApp != nil { // berlangganan lagi dari aplikasi Play Store, di luar ARVEPoS
		if linkedToken == "" {
			linkedToken = p.OutOfApp.Token
		}
		if account == "" && p.OutOfApp.IDs != nil {
			account = p.OutOfApp.IDs.Account
		}
	}

	row, linked := readPlayRow(s.DB, token), readPlayRow(s.DB, linkedToken)
	tenantID := ""
	switch {
	case row != nil:
		tenantID = row.TenantID
	case claim != nil:
		tenantID = claim.ID
	default:
		return res, errPlayNotFound
	}
	other := BusinessError("Pembelian ini milik usaha lain. Masuk ke usaha yang dipakai saat membeli.")
	if (claim != nil && tenantID != claim.ID) || (account != "" && account != PlayAccountID(tenantID)) ||
		(linked != nil && linked.TenantID != tenantID) {
		return res, other
	}
	plan := s.planForPlayProduct(productID)
	if plan == nil {
		return res, BusinessError("Produk Google Play ini tidak cocok dengan paket mana pun. Hubungi penyedia layanan.")
	}
	company, _ := s.CompanyOf(tenantID)
	if company == nil || company.ID != tenantID {
		return res, BusinessError("Usaha tidak ditemukan.")
	}
	credited, previous := int64(0), ""
	if row != nil {
		credited, previous = row.Credited, row.ProductID
	}
	if credited == 0 && linked != nil { // token pengganti melanjutkan hitungan token lama
		credited, previous = linked.Credited, linked.ProductID
	}
	changed := credited == 0 || previous != productID
	// Pembelian baru atau ganti paket yang tidak memenuhi syarat ditolak tanpa acknowledge: Google mengembalikan
	// dananya otomatis dalam 3 hari.
	if granting && changed {
		reason := s.playBlocked(company)
		if reason == "" {
			if over := s.overLimit(company.ID, *plan); over != "" {
				reason = "Belum bisa pindah ke paket " + plan.Name + ": " + over + "."
			}
		}
		if reason != "" {
			return res, BusinessError(reason + " Pembelian ini dikembalikan otomatis oleh Google Play.")
		}
	}
	prices := map[string]int64{} // dibaca sebelum transaksi
	all, _ := s.ListPlans(false)
	for _, pl := range all {
		prices[pl.Code] = pl.PriceMonthly
	}
	var fromPrice *int64
	if v, ok := prices[company.PlanCode]; ok {
		fromPrice = &v
	}
	used := max(1, s.UsedQuota(company.ID))

	now := Now()
	activated, stale := false, false
	err = s.tx(func(tx *sql.Tx) error {
		cur := readPlayRow(tx, token) // baca ulang di dalam transaksi: tugas berkala dan aplikasi bisa bersamaan
		if cur != nil && cur.ReplacedBy != "" {
			stale = true
			return nil
		}
		own := int64(0) // yang sudah dikreditkan token ini sendiri
		if cur != nil {
			own = cur.Credited
		}
		old := own
		if old == 0 && granting {
			if l := readPlayRow(tx, linkedToken); l != nil {
				old = l.Credited
			}
		}
		next := expiry
		if next == 0 {
			next = old
		}
		credit := own
		delta := int64(0)
		if granting || own > 0 { // token yang belum pernah dikreditkan tidak boleh mengurangi masa aktif
			delta = max(next, now.Unix()) - max(old, now.Unix())
		}
		if granting {
			credit = old
		}
		newPlan := granting && changed
		if delta < 0 || (granting && delta > 0) || newPlan {
			t, e := s.tenantTx(tx, tenantID)
			if e != nil || t == nil {
				return fmt.Errorf("usaha %s tidak terbaca: %v", tenantID, e)
			}
			if !(t.Plan == "pro" && t.PlanExpiresAt == nil) {
				var until int64
				if t.Plan == "pro" {
					until = t.PlanExpiresAt.Unix()
				}
				// Paket dan jatah cabang ikut Play saat aktivasi, ganti paket, atau sesudah masa aktif habis.
				reset := granting && (old == 0 || newPlan || until <= now.Unix())
				quota := int64(max(1, t.BranchQuota))
				// Play menagih harga satu usaha untuk paketnya. Bila usaha sedang memakai lebih banyak cabang atau
				// paket yang lebih mahal (dibayar lewat web), waktu dari Play disetarakan menurut nilainya, sama
				// seperti pembayaran web: mis. 2 cabang = setengah waktu.
				num, den := int64(1), int64(used)
				if !reset {
					den = quota
					if cur := prices[t.PlanCode]; cur > 0 && plan.PriceMonthly > 0 {
						num, den = plan.PriceMonthly, cur*quota
					}
				} else if old != 0 && until > now.Unix() && quota > int64(used) { // ganti paket: sisa cabang web disetarakan
					until = now.Unix() + (until-now.Unix())*quota/int64(used)
				}
				share := delta * num / den
				exp := max(until, now.Unix()) + share
				if delta < 0 { // ganti paket, dikembalikan, atau dicabut: sisa waktu dari pembelian ini ditarik
					exp = until + share
				}
				if old == 0 { // aktivasi pertama: sisa trial/langganan sebelumnya ikut dibawa
					var trialEnds *time.Time
					if t.Plan != "pro" {
						trialEnds = AccessOf(t, now).TrialEndsAt
					}
					base := RenewedExpiry(t, fromPrice, plan.PriceMonthly, 0, used, now, trialEnds)
					exp = base.Unix() + share + int64(playRenewSlack.Seconds())
					activated = true
				}
				if granting && num == den { // nilai setara: akses minimal sampai masa berlaku di Google
					exp = max(exp, next)
				}
				switch {
				case reset:
					_, e = tx.Exec(`UPDATE tenants SET plan = 'pro', plan_code = ?, plan_expires_at = ?, branch_quota = ? WHERE id = ?`, plan.Code, exp, used, t.ID)
				case until > 0:
					_, e = tx.Exec(`UPDATE tenants SET plan_expires_at = ? WHERE id = ?`, exp, t.ID)
				}
				if e != nil {
					return e
				}
			}
			credit = next
		}
		done := 0
		if state == "EXPIRED" || state == "PENDING_PURCHASE_CANCELED" {
			done = 1
		}
		if cur == nil {
			if _, e := tx.Exec(`INSERT INTO play_subscriptions (purchase_token, tenant_id, product_id, state, checked_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
				token, tenantID, productID, state, now.Unix(), now.Unix()); e != nil {
				return e
			}
		}
		if _, e := tx.Exec(`UPDATE play_subscriptions SET product_id = ?, state = ?, auto_renew = ?, test = ?, expires_at = ?, credited_until = ?, done = ?, checked_at = ? WHERE purchase_token = ?`,
			productID, state, boolInt(autoRenew), boolInt(p.Test != nil), expiry, credit, done, now.Unix(), token); e != nil {
			return e
		}
		if granting && linkedToken != "" && linkedToken != token { // diganti paket/pembelian baru
			if _, e := tx.Exec(`UPDATE play_subscriptions SET replaced_by = ?, done = 1 WHERE purchase_token = ?`, token, linkedToken); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	res = PlayResult{Plan: plan.Code, TenantID: tenantID, Status: "EXPIRED"}
	switch {
	case stale:
		return res, nil
	case granting && expiry > now.Unix():
		res.Status = "PAID"
	case state == "PENDING":
		res.Status = "PENDING"
	case state == "ON_HOLD" || state == "PAUSED":
		res.Status = "ON_HOLD"
	}
	if granting && p.Ack == "ACKNOWLEDGEMENT_STATE_PENDING" {
		if e := cfg.acknowledge(productID, token); e != nil {
			slog.Error("[play] acknowledge gagal, dicoba lagi oleh tugas berkala", "err", e)
		} else {
			_, _ = s.DB.Exec(`UPDATE play_subscriptions SET acknowledged = 1 WHERE purchase_token = ?`, token)
		}
	} else if p.Ack == "ACKNOWLEDGEMENT_STATE_ACKNOWLEDGED" {
		_, _ = s.DB.Exec(`UPDATE play_subscriptions SET acknowledged = 1 WHERE purchase_token = ?`, token)
	}
	if activated {
		s.PushTenant(tenantID, PushMsg{Topic: TopicPayment, Title: "Langganan aktif", Body: "Paket " + plan.Name + " sudah aktif lewat Google Play.", Screen: "subscription"})
		s.PushSuperAdmins(PushMsg{Topic: TopicSubscription, Title: "Langganan Google Play: " + s.pushTenantName(tenantID), Body: "Paket " + plan.Name + ".", Screen: "/admin"})
	}
	return res, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ReconcilePlaySubscriptions: baca perpanjangan, pembatalan, dan pengembalian dana dari Google Play. Tiap langganan
// dicek tiap 6 jam, dan tiap 5 menit bila mendekati/melewati masa berlakunya atau masih menunggu pembayaran.
func (s *Store) ReconcilePlaySubscriptions(now time.Time) (checked int) {
	if !PlayBillingConfigured() {
		return 0
	}
	rows, err := s.DB.Query(`SELECT purchase_token FROM play_subscriptions WHERE done = 0 AND (checked_at <= ? OR (checked_at <= ? AND (expires_at <= ? OR acknowledged = 0)))
		ORDER BY checked_at ASC LIMIT 100`, now.Add(-6*time.Hour).Unix(), now.Add(-5*time.Minute).Unix(), now.Add(time.Hour).Unix())
	if err != nil {
		return 0
	}
	var tokens []string
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			tokens = append(tokens, t)
		}
	}
	rows.Close()
	for _, token := range tokens {
		res, err := s.applyPlayPurchase(token, nil)
		checked++
		if err == nil {
			if res.Status == "PAID" && s.Publish != nil {
				s.Publish(res.TenantID, "payment")
			}
			continue
		}
		done := 0
		if errors.Is(err, errPlayNotFound) { // Google menghapus token lama (kedaluwarsa lebih dari 60 hari)
			done = 1
		} else {
			slog.Error("[play] cek langganan gagal", "err", err)
		}
		_, _ = s.DB.Exec(`UPDATE play_subscriptions SET checked_at = ?, done = ? WHERE purchase_token = ?`, now.Unix(), done, token)
	}
	return checked
}

// PlayAutoRenews: usaha punya langganan Google Play yang diperpanjang otomatis (pengingat jatuh tempo tidak perlu).
func (s *Store) PlayAutoRenews(companyID string) bool {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM play_subscriptions WHERE tenant_id = ? AND done = 0 AND auto_renew = 1 AND state = 'ACTIVE'`, companyID).Scan(&n)
	return n > 0
}

// PlayBillingView: data layar Langganan untuk aplikasi versi Play Store (harga diambil aplikasi dari Google Play).
func (s *Store) PlayBillingView(u *CurrentUser) map[string]any {
	products := []map[string]any{}
	off := !s.PlayBillingOn()
	out := map[string]any{"enabled": false, "off": off, "products": products, "reason": "", "accountId": "", "subscription": nil}
	company, _ := s.CompanyOf(u.TenantID)
	if company == nil || company.ID != u.TenantID || !Can(u.Role, PermSettingsManage) {
		return out
	}
	var productID, state string
	var autoRenew int64
	if s.DB.QueryRow(`SELECT product_id, state, auto_renew FROM play_subscriptions WHERE tenant_id = ? AND done = 0 AND replaced_by IS NULL ORDER BY created_at DESC LIMIT 1`, company.ID).
		Scan(&productID, &state, &autoRenew) == nil {
		out["subscription"] = map[string]any{"productId": productID, "state": state, "autoRenewing": autoRenew == 1}
	}
	if off || !PlayBillingConfigured() { // pelanggan yang sudah berlangganan tetap dapat tautan kelola
		return out
	}
	out["enabled"], out["accountId"] = true, PlayAccountID(company.ID)
	if reason := s.playBlocked(company); reason != "" {
		out["reason"] = reason
		return out
	}
	all, _ := s.ListPlans(true)
	for _, p := range all {
		if p.IsFree || s.overLimit(company.ID, p) != "" {
			continue
		}
		v := s.PlanView(p)
		v["productId"] = s.PlayProductID(p.Code)
		products = append(products, v)
	}
	out["products"] = products
	return out
}
