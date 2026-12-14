package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"posgo/internal/db"
)

func TestArveReport(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Store{DB: d}
	day := time.Date(2026, 12, 13, 10, 0, 0, 0, WIB)
	ts := day.Unix()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, name, slug, created_at) VALUES ('ta', 'Toko Rahasia', 'toko-a', ?), ('tb', 'Toko B', 'toko-b', ?)`, ts, ts-86400*30)
	exec(`INSERT INTO users (id, tenant_id, name, email, password_hash, role) VALUES ('ua', 'ta', 'Budi', 'budi@contoh.test', '', 'OWNER')`)
	exec(`INSERT INTO sales (id, tenant_id, number, cashier_id, subtotal, discount, total, paid, gross_profit, payment_method, created_at) VALUES
		('s1', 'ta', 'N1', 'ua', 12000, 2000, 10000, 10000, 4000, 'CASH', ?),
		('s2', 'ta', 'N2', 'ua', 5000, 0, 5000, 5000, 1000, 'QRIS', ?),
		('s3', 'ta', 'N3', 'ua', 9000, 0, 9000, 9000, 1000, 'CASH', ?)`, ts, ts, ts-86400)
	exec(`INSERT INTO sale_items (id, sale_id, name, price, qty, subtotal) VALUES ('i1', 's1', 'Kopi', 6000, 2, 12000), ('i2', 's2', 'Teh', 5000, 1, 5000)`)
	exec(`INSERT INTO products (id, tenant_id, sku, name, price, stock, min_stock) VALUES ('p1', 'ta', 'K1', 'Kopi', 6000, 1, 5)`)
	exec(`INSERT INTO payments (id, tenant_id, plan, months, amount, status, paid_at) VALUES ('pay1', 'ta', 'pro', 1, 50000, 'PAID', ?)`, ts)

	p, err := s.ArveDailyReport(day, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), "Rahasia") || strings.Contains(string(raw), "budi") || strings.Contains(string(raw), "store\"") {
		t.Fatalf("laporan platform tidak boleh memuat nama toko/pelanggan: %s", raw)
	}
	sales := p["data"].(map[string]any)["sales"].(map[string]any)
	if sales["transactions"] != int64(2) || sales["gmv"] != int64(15000) || sales["discount"] != int64(2000) {
		t.Fatalf("angka penjualan salah: %v", sales)
	}
	stores := p["data"].(map[string]any)["stores"].(map[string]any)
	if stores["new"] != int64(1) || stores["total"] != int64(2) || stores["active"] != int64(1) {
		t.Fatalf("angka toko salah: %v", stores)
	}
	if p["date"] != "2026-12-13" || p["kind"] != "daily_summary" {
		t.Fatalf("kepala laporan salah: %v", p)
	}

	p, err = s.ArveDailyReport(day, "toko-a")
	if err != nil {
		t.Fatal(err)
	}
	st := p["data"].(map[string]any)["store"].(map[string]any)
	if st["net"] != int64(15000) || st["gross_profit"] != int64(5000) {
		t.Fatalf("rincian toko salah: %v", st)
	}
	raw, _ = json.Marshal(st)
	if !strings.Contains(string(raw), `"Kopi"`) || !strings.Contains(string(raw), `"low_stock":[{"product":"Kopi"`) {
		t.Fatalf("produk terlaris/stok menipis tidak ada: %s", raw)
	}
	if _, err := s.ArveDailyReport(day, "tidak-ada"); err == nil {
		t.Fatal("slug tidak dikenal harus galat")
	}

	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte("arvr_uji"))
		mac.Write([]byte(r.Header.Get("X-Arve-Timestamp") + "." + string(body)))
		if r.Header.Get("Authorization") != "Bearer arvr_uji" || r.Header.Get("X-Arve-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
			w.WriteHeader(401)
			return
		}
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		got = append(got, m)
		w.WriteHeader(202)
	}))
	defer srv.Close()

	t.Setenv("ARVE_AGENT_REPORT_URL", "")
	t.Setenv("ARVE_AGENT_REPORT_TOKEN", "")
	if err := s.SendArveReports(day); err != nil || len(got) != 0 {
		t.Fatalf("tanpa env harus diam: %v %d", err, len(got))
	}
	t.Setenv("ARVE_AGENT_REPORT_URL", "http://contoh.test/api/v1/reports/ingest")
	t.Setenv("ARVE_AGENT_REPORT_TOKEN", "arvr_uji")
	if err := s.SendArveReports(day); err == nil {
		t.Fatal("http ke host luar harus ditolak")
	}
	t.Setenv("ARVE_AGENT_REPORT_URL", srv.URL+"/api/v1/reports/ingest")
	now := day.AddDate(0, 0, 1)
	if err := s.SendArveReports(now); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0]["date"] != "2026-12-12" || got[1]["date"] != "2026-12-13" {
		t.Fatalf("harus kirim lusa dan kemarin: %v", got)
	}
	if err := s.SendArveReports(now.Add(time.Hour)); err != nil || len(got) != 2 {
		t.Fatalf("hari yang sama tidak dikirim ulang: %v %d", err, len(got))
	}
}
