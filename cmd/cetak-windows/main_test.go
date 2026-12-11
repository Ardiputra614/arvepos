package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeSpool struct {
	printer string
	data    []byte
}

func (f *fakeSpool) Printers() ([]string, string, error) { return []string{"LX-310", "POS-58"}, "POS-58", nil }
func (f *fakeSpool) PrintRaw(p, _ string, d []byte) error {
	f.printer, f.data = p, d
	return nil
}

func do(h http.Handler, method, path, origin string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestOnlyAllowedOriginsMayPrint(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "arvepos-cetak.txt")
	os.WriteFile(cfg, []byte("\xef\xbb\xbf# toko sendiri\nhttps://kasir.tokoku.id/\nhttp://jahat.example\n"), 0o600) //nolint:errcheck
	f := &fakeSpool{}
	s := &server{spool: f, origins: loadOrigins(cfg)}
	h := s.handler()
	for _, o := range []string{"", "https://jahat.example", "http://jahat.example", "https://arvepos.com.jahat.example", "null"} {
		if w := do(h, "POST", "/print", o, []byte("x")); w.Code != 403 || f.data != nil {
			t.Fatalf("origin %q harus ditolak, dapat %d", o, w.Code)
		}
		if w := do(h, "GET", "/status", o, nil); w.Code != 403 {
			t.Fatalf("status untuk origin %q harus ditolak, dapat %d", o, w.Code)
		}
	}
	if w := do(h, "OPTIONS", "/print", "https://arvepos.com", nil); w.Code != 204 || w.Header().Get("Access-Control-Allow-Private-Network") != "true" || w.Header().Get("Access-Control-Allow-Origin") != "https://arvepos.com" {
		t.Fatalf("preflight: %d %v", w.Code, w.Header())
	}
	if w := do(h, "GET", "/status", "https://kasir.tokoku.id", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"default":"POS-58"`) {
		t.Fatalf("status: %d %s", w.Code, w.Body)
	}
	if w := do(h, "POST", "/print?printer=Tidak+Ada", "https://arvepos.com", []byte("x")); w.Code != 404 || f.data != nil {
		t.Fatalf("printer tak dikenal harus 404, dapat %d", w.Code)
	}
	if w := do(h, "POST", "/print", "https://arvepos.com", nil); w.Code != 400 {
		t.Fatalf("data kosong harus 400, dapat %d", w.Code)
	}
	if w := do(h, "POST", "/print", "https://arvepos.com", make([]byte, maxBytes+1)); w.Code != 400 {
		t.Fatalf("data terlalu besar harus 400, dapat %d", w.Code)
	}
	if w := do(h, "POST", "/print?printer=LX-310&title=INV-1", "https://arvepos.com", []byte{0x1b, '@', 'A'}); w.Code != 200 || f.printer != "LX-310" || !bytes.Equal(f.data, []byte{0x1b, '@', 'A'}) {
		t.Fatalf("cetak: %d %s %q", w.Code, w.Body, f.printer)
	}
	if w := do(h, "POST", "/print", "https://arvepos.com", []byte("y")); w.Code != 200 || f.printer != "POS-58" {
		t.Fatalf("tanpa nama printer memakai printer bawaan, dapat %q", f.printer)
	}
}
