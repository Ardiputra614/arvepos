package core

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Ringkasan harian untuk ARVE Agent (lihat docs/REPORT_INGEST.md di repo arve-agent).
//
// Aktif hanya bila ARVE_AGENT_REPORT_URL dan ARVE_AGENT_REPORT_TOKEN diisi. Yang dikirim hanya angka
// gabungan seluruh platform (tanpa nama toko, pelanggan, nomor HP, atau alamat). Bila
// ARVE_AGENT_REPORT_TENANT diisi slug toko, ikut dikirim rincian toko itu: penjualan, metode bayar,
// 10 produk terlaris, dan stok menipis. Penerima menimpa laporan dengan tanggal yang sama, jadi
// pengiriman ulang aman.

type ArveReportConfig struct {
	URL    string
	Token  string
	Tenant string
}

func ArveReportConfigFromEnv() ArveReportConfig {
	return ArveReportConfig{
		URL:    strings.TrimSpace(os.Getenv("ARVE_AGENT_REPORT_URL")),
		Token:  strings.TrimSpace(os.Getenv("ARVE_AGENT_REPORT_TOKEN")),
		Tenant: strings.TrimSpace(os.Getenv("ARVE_AGENT_REPORT_TENANT")),
	}
}

func (c ArveReportConfig) Enabled() bool { return c.URL != "" && c.Token != "" }

// Valid: https wajib, kecuali ke mesin sendiri (localhost / 127.0.0.1 / ::1).
func (c ArveReportConfig) Valid() error {
	u, err := url.Parse(c.URL)
	if err != nil || u.Host == "" {
		return errors.New("ARVE_AGENT_REPORT_URL tidak valid")
	}
	if u.Scheme == "https" {
		return nil
	}
	h := u.Hostname()
	if u.Scheme == "http" && (h == "localhost" || net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback()) {
		return nil
	}
	return errors.New("ARVE_AGENT_REPORT_URL harus https (http hanya untuk localhost)")
}

type countSum struct {
	Count int64 `json:"count"`
	Total int64 `json:"total"`
}

// ArveDailyReport menyusun isi laporan satu hari (tanggal WIB).
func (s *Store) ArveDailyReport(day time.Time, tenantSlug string) (map[string]any, error) {
	d := day.In(WIB)
	start := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, WIB)
	a, b := start.Unix(), start.AddDate(0, 0, 1).Unix()
	q := func(query string, args []any, dest ...any) {
		_ = s.DB.QueryRow(query, args...).Scan(dest...)
	}

	var newStores, totalStores, activeStores, trx, gmv, disc int64
	q(`SELECT count(*) FROM tenants WHERE slug <> ? AND parent_tenant_id IS NULL AND created_at >= ? AND created_at < ?`, []any{PlatformSlug, a, b}, &newStores)
	q(`SELECT count(*) FROM tenants WHERE slug <> ? AND parent_tenant_id IS NULL AND created_at < ?`, []any{PlatformSlug, b}, &totalStores)
	q(`SELECT count(DISTINCT tenant_id), count(*), coalesce(sum(total), 0), coalesce(sum(discount), 0) FROM sales WHERE status = 'PAID' AND created_at >= ? AND created_at < ?`, []any{a, b}, &activeStores, &trx, &gmv, &disc)

	byPlan, err := s.countBy(`SELECT plan_code, count(*), 0 FROM tenants WHERE slug <> ? AND parent_tenant_id IS NULL AND created_at < ? GROUP BY plan_code`, PlatformSlug, b)
	if err != nil {
		return nil, err
	}
	byType, err := s.countBy(`SELECT business_type, count(*), 0 FROM tenants WHERE slug <> ? AND parent_tenant_id IS NULL AND created_at < ? GROUP BY business_type`, PlatformSlug, b)
	if err != nil {
		return nil, err
	}
	byMethod, err := s.countBy(`SELECT payment_method, count(*), coalesce(sum(total), 0) FROM sales WHERE status = 'PAID' AND created_at >= ? AND created_at < ? GROUP BY payment_method`, a, b)
	if err != nil {
		return nil, err
	}
	subs, err := s.countBy(`SELECT plan, count(*), coalesce(sum(amount), 0) FROM payments WHERE status = 'PAID' AND paid_at >= ? AND paid_at < ? GROUP BY plan`, a, b)
	if err != nil {
		return nil, err
	}
	var subCount, subAmount int64
	for _, v := range subs {
		subCount += v.Count
		subAmount += v.Total
	}
	topups, err := s.countBy(`SELECT status, count(*), coalesce(sum(price), 0) FROM topup_orders WHERE created_at >= ? AND created_at < ? GROUP BY status`, a, b)
	if err != nil {
		return nil, err
	}
	var topupProfit int64
	q(`SELECT coalesce(sum(profit), 0) FROM topup_orders WHERE status = 'SUCCESS' AND created_at >= ? AND created_at < ?`, []any{a, b}, &topupProfit)

	data := map[string]any{
		"stores": map[string]any{
			"new": newStores, "total": totalStores, "active": activeStores,
			"by_plan": counts(byPlan), "by_business_type": counts(byType),
		},
		"sales": map[string]any{
			"transactions": trx, "gmv": gmv, "discount": disc, "by_payment_method": byMethod,
		},
		"subscriptions": map[string]any{"paid": subCount, "amount": subAmount, "by_plan": subs},
		"topup":         map[string]any{"by_status": topups, "profit": topupProfit},
	}
	if tenantSlug != "" {
		store, err := s.arveTenantReport(tenantSlug, a, b)
		if err != nil {
			return nil, err
		}
		data["store"] = store
	}
	return map[string]any{
		"kind":         "daily_summary",
		"schema":       "arvepos.daily.v1",
		"date":         start.Format("2006-01-02"),
		"currency":     "IDR",
		"timezone":     "Asia/Jakarta",
		"generated_at": Now().In(WIB).Format(time.RFC3339),
		"data":         data,
	}, nil
}

func (s *Store) countBy(query string, args ...any) (map[string]countSum, error) {
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]countSum{}
	for rows.Next() {
		var k string
		var v countSum
		if err := rows.Scan(&k, &v.Count, &v.Total); err != nil {
			return nil, err
		}
		if k == "" {
			k = "-"
		}
		out[k] = v
	}
	return out, rows.Err()
}

func counts(m map[string]countSum) map[string]int64 {
	out := make(map[string]int64, len(m))
	for k, v := range m {
		out[k] = v.Count
	}
	return out
}

func (s *Store) arveTenantReport(slug string, a, b int64) (map[string]any, error) {
	var id string
	if err := s.DB.QueryRow(`SELECT id FROM tenants WHERE slug = ?`, slug).Scan(&id); err != nil {
		return nil, fmt.Errorf("ARVE_AGENT_REPORT_TENANT %q tidak ditemukan", slug)
	}
	var trx, sub, disc, total, profit int64
	_ = s.DB.QueryRow(`SELECT count(*), coalesce(sum(subtotal), 0), coalesce(sum(discount), 0), coalesce(sum(total), 0), coalesce(sum(gross_profit), 0)
		FROM sales WHERE tenant_id = ? AND status = 'PAID' AND created_at >= ? AND created_at < ?`, id, a, b).Scan(&trx, &sub, &disc, &total, &profit)
	methods, err := s.countBy(`SELECT payment_method, count(*), coalesce(sum(total), 0) FROM sales WHERE tenant_id = ? AND status = 'PAID' AND created_at >= ? AND created_at < ? GROUP BY payment_method`, id, a, b)
	if err != nil {
		return nil, err
	}
	type item struct {
		Name  string  `json:"product"`
		Qty   float64 `json:"qty"`
		Total int64   `json:"total"`
	}
	top := []item{}
	rows, err := s.DB.Query(`SELECT si.name, coalesce(sum(si.qty * coalesce(si.unit_factor, 1)), 0), coalesce(sum(si.subtotal), 0)
		FROM sale_items si JOIN sales sa ON sa.id = si.sale_id
		WHERE sa.tenant_id = ? AND sa.status = 'PAID' AND sa.created_at >= ? AND sa.created_at < ? AND coalesce(si.is_custom, 0) = 0
		GROUP BY si.name ORDER BY 3 DESC LIMIT 10`, id, a, b)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.Name, &it.Qty, &it.Total); err != nil {
			rows.Close()
			return nil, err
		}
		top = append(top, it)
	}
	rows.Close()
	type low struct {
		Name     string  `json:"product"`
		Stock    float64 `json:"stock"`
		MinStock float64 `json:"min_stock"`
	}
	lows := []low{}
	rows, err = s.DB.Query(`SELECT name, stock, min_stock FROM products WHERE tenant_id = ? AND active = 1 AND has_variants = 0
		AND product_type = 'PRODUCT' AND stock <= min_stock ORDER BY stock LIMIT 20`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l low
		if err := rows.Scan(&l.Name, &l.Stock, &l.MinStock); err != nil {
			rows.Close()
			return nil, err
		}
		lows = append(lows, l)
	}
	rows.Close()
	return map[string]any{
		"slug": slug, "transactions": trx, "gross": sub, "discount": disc, "net": total, "gross_profit": profit,
		"by_payment_method": methods, "top_products": top, "low_stock": lows,
	}, nil
}

var arveHTTP = &http.Client{Timeout: 20 * time.Second}

// SendArveReport mengirim satu laporan dengan Bearer token dan tanda tangan HMAC.
func SendArveReport(ctx context.Context, c ArveReportConfig, payload map[string]any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ts := strconv.FormatInt(Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(c.Token))
	mac.Write([]byte(ts + "." + string(body)))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("X-Arve-Timestamp", ts)
	req.Header.Set("X-Arve-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	res, err := arveHTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("ARVE Agent menjawab %d: %s", res.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

var arveReportState struct {
	sync.Mutex
	sent string
}

// SendArveReports: kirim laporan kemarin dan lusa (WIB) sekali sehari. Dipanggil berkala oleh server;
// bila gagal, dicoba lagi di putaran berikutnya.
func (s *Store) SendArveReports(now time.Time) error {
	c := ArveReportConfigFromEnv()
	if !c.Enabled() {
		return nil
	}
	if err := c.Valid(); err != nil {
		return err
	}
	today := now.In(WIB)
	y := today.AddDate(0, 0, -1)
	key := y.Format("2006-01-02")
	arveReportState.Lock()
	defer arveReportState.Unlock()
	if arveReportState.sent == key {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, day := range []time.Time{y.AddDate(0, 0, -1), y} {
		p, err := s.ArveDailyReport(day, c.Tenant)
		if err != nil {
			return err
		}
		if err := SendArveReport(ctx, c, p); err != nil {
			return err
		}
	}
	arveReportState.sent = key
	return nil
}
