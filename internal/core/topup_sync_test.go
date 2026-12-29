package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Katalog dikirim per kelompok: semua produk harus tersimpan, perubahan harus terbaca, dan produk yang hilang dari
// provider harus ditandai, juga ketika jumlahnya melewati satu kelompok.
func TestSyncTopupProductsBatches(t *testing.T) {
	s, _ := userSecurityStore(t)
	n, price := 450, 10000
	vip := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := []map[string]any{}
		if strings.HasSuffix(r.URL.Path, "/prepaid") {
			for i := range n {
				data = append(data, map[string]any{"code": fmt.Sprintf("P%d", i), "name": fmt.Sprintf("Pulsa %d", i), "brand": "TELKOMSEL", "category": "Pulsa Reguler",
					"type": "Umum", "status": "available", "note": "<b>cepat</b>", "price": map[string]any{"basic": price + i, "premium": price + i, "special": price + i}})
			}
		} else {
			data = append(data, map[string]any{"code": "G1", "name": "86 Diamonds", "game": "Mobile Legends", "status": "empty", "price": map[string]any{"basic": 20000, "premium": 20000, "special": 20000}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": true, "data": data, "message": "ok"})
	}))
	defer vip.Close()
	t.Setenv("VIP_RESELLER_API_ID", "a")
	t.Setenv("VIP_RESELLER_API_KEY", "b")
	t.Setenv("VIP_RESELLER_BASE_URL", vip.URL)

	check := func(wantRows, wantActive, wantLast int) {
		t.Helper()
		var rows, active int
		if err := s.DB.QueryRow(`SELECT count(*), sum(CASE WHEN removed = 0 THEN 1 ELSE 0 END) FROM topup_products`).Scan(&rows, &active); err != nil {
			t.Fatal(err)
		}
		var base, available int
		var name, kind, note string
		if err := s.DB.QueryRow(`SELECT base_price, available, name, kind, note FROM topup_products WHERE sku = ?`, "P399").Scan(&base, &available, &name, &kind, &note); err != nil {
			t.Fatal(err)
		}
		if rows != wantRows || active != wantActive || base != wantLast || available != 1 || name != "Pulsa 399" || kind != "prepaid" || note != "cepat" {
			t.Fatalf("baris %d aktif %d, P399: %d %d %q %q %q", rows, active, base, available, name, kind, note)
		}
	}
	if r, err := s.SyncTopupProducts(); err != nil || len(r.Errors) > 0 {
		t.Fatal(r, err)
	}
	check(451, 451, 10399)
	n, price = 400, 12000 // harga berubah dan 50 produk ditarik provider
	r, err := s.SyncTopupProducts()
	if err != nil || len(r.Errors) > 0 || r.Removed != 50 {
		t.Fatal(r, err)
	}
	check(451, 401, 12399)
}
