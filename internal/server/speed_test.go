package server

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"posgo/internal/core"
)

// Halaman dua toko yang dibuka bergantian tidak boleh tercampur, stok yang baru berubah harus langsung terlihat, dan
// sesi yang keluar langsung ditolak walau baris toko dipakai ulang selama satu permintaan.
func TestPagesStayPerTenantAndFresh(t *testing.T) {
	s, _ := securityServer(t)
	h := s.Handler()
	if _, err := s.db.Exec(`INSERT INTO products (id, tenant_id, sku, name, price, stock) VALUES ('p1', 't1', 'A', 'Barang Satu', 1000, 10), ('p2', 't2', 'A', 'Barang Dua', 2000, 20)`); err != nil {
		t.Fatal(err)
	}
	session := func(user, tenant, jti string) string {
		var hash string
		if err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, user).Scan(&hash); err != nil {
			t.Fatal(err)
		}
		tok, err := core.SignSession(s.secret, core.SessionPayload{UserID: user, TenantID: tenant, PV: core.PasswordVersion(hash), Jti: jti}, core.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	owner := session("owner", "t1", "j1")
	other := session("rangkap", "t2", "j2")
	get := func(path, cookie string) string {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: core.SessionCookie, Value: cookie})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Body.String()
	}
	for range 3 {
		for _, page := range []string{"pos", "products", "stock"} {
			a, b := get("/api/web/page/"+page, owner), get("/api/web/page/"+page, other)
			if !strings.Contains(a, "Barang Satu") || strings.Contains(a, "Barang Dua") {
				t.Fatalf("%s toko satu: %s", page, a)
			}
			if !strings.Contains(b, "Barang Dua") || strings.Contains(b, "Barang Satu") {
				t.Fatalf("%s toko dua: %s", page, b)
			}
		}
	}
	if a, b := get("/api/web/page/shell", owner), get("/api/web/page/shell", other); !strings.Contains(a, `"tenantName":"Toko Satu"`) || !strings.Contains(b, `"tenantName":"Toko Dua"`) {
		t.Fatalf("kerangka: %s / %s", a, b)
	}
	if _, err := s.db.Exec(`UPDATE products SET stock = 3 WHERE id = 'p1'`); err != nil {
		t.Fatal(err)
	}
	if a := get("/api/web/page/pos", owner); !strings.Contains(a, `"stock":3,`) {
		t.Fatalf("stok baru belum terlihat di kasir: %s", a)
	}
	if _, err := s.db.Exec(`UPDATE tenants SET status = 'suspended' WHERE id = 't2'`); err != nil {
		t.Fatal(err)
	}
	if b := get("/api/web/page/pos", other); !strings.Contains(b, `"redirect":"/login"`) {
		t.Fatalf("toko yang ditangguhkan masih bisa dibuka: %s", b)
	}
	s.store.Revoke(&core.SessionPayload{Jti: "j1"}, core.Now())
	if a := get("/api/web/page/pos", owner); !strings.Contains(a, `"redirect":"/login"`) {
		t.Fatalf("sesi yang keluar masih diterima: %s", a)
	}
}

func TestCompressJSON(t *testing.T) {
	s, _ := securityServer(t)
	h := s.Handler()
	get := func(path, enc string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if enc != "" {
			r.Header.Set("Accept-Encoding", enc)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	plain, zipped := get("/api/regions", ""), get("/api/regions", "gzip, br")
	if plain.Header().Get("Content-Encoding") != "" || zipped.Header().Get("Content-Encoding") != "gzip" || zipped.Body.Len() >= plain.Body.Len() {
		t.Fatalf("kompresi: %v %v, %d dan %d byte", plain.Header(), zipped.Header(), plain.Body.Len(), zipped.Body.Len())
	}
	z, err := gzip.NewReader(zipped.Body)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(z)
	if string(b) != plain.Body.String() || !json.Valid(b) {
		t.Fatal("isi sesudah dikompres berbeda")
	}
	// Jawaban kecil dan status error tidak berubah.
	if w := get("/api/v1/me", "gzip"); w.Code != 401 || w.Header().Get("Content-Encoding") != "" || !strings.Contains(w.Body.String(), "unauthorized") {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body.String())
	}
	if w := get("/healthz", "gzip"); w.Code != 200 {
		t.Fatal(w.Code)
	}
}
