package server

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

func appCtx(header map[string]string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/v1/billing/checkout", strings.NewReader(`{"plan":"BASIC","months":1}`))
	for k, v := range header {
		c.Request.Header.Set(k, v)
	}
	return c, w
}

func errMessage(t *testing.T, w *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("balasan bukan JSON: %s", w.Body.String())
	}
	return body.Error.Code, body.Error.Message
}

func TestIsAppRequest(t *testing.T) {
	cases := []struct {
		h    map[string]string
		want bool
	}{
		{map[string]string{"X-App-Build": "42"}, true},
		{map[string]string{"Authorization": "Bearer abc123"}, true},
		{map[string]string{"X-App-Build": "x"}, false},
		{map[string]string{"Cookie": "pos_session=abc"}, false},
		{nil, false},
	}
	for _, tc := range cases {
		c, _ := appCtx(tc.h)
		if got := isAppRequest(c); got != tc.want {
			t.Errorf("isAppRequest(%v) = %v, mau %v", tc.h, got, tc.want)
		}
	}
}

// Pesan batas paket ke aplikasi tanpa ajakan naik paket; web tetap lengkap.
func TestAPIErrorPlanLimitMessage(t *testing.T) {
	msg := "Varian produk (ukuran, warna) tidak termasuk paket Basic. Naikkan paket di Pengaturan › Langganan."
	c, w := appCtx(map[string]string{"X-App-Build": "50"})
	apiError(c, 422, "rejected", msg)
	if _, got := errMessage(t, w); got != "Varian produk (ukuran, warna) tidak termasuk paket Basic." {
		t.Errorf("aplikasi: %q", got)
	}
	c, w = appCtx(nil)
	apiError(c, 422, "rejected", msg)
	if _, got := errMessage(t, w); got != msg {
		t.Errorf("web: %q", got)
	}
	c, w = appCtx(map[string]string{"Authorization": "Bearer tok"})
	apiError(c, 403, "subscription_locked", core.SeatLockedMessage)
	if _, got := errMessage(t, w); got != core.SeatLockedMessageApp {
		t.Errorf("kursi terkunci: %q", got)
	}
}

// Checkout paket dari aplikasi versi Google Play ditolak sebelum tagihan iPaymu dibuat.
func TestAppBillingCheckoutRefused(t *testing.T) {
	for _, h := range []map[string]string{{"X-App-Build": "50", "X-App-Store": "play", "Authorization": "Bearer tok"}, {"X-App-Store": "Play"}} {
		c, w := appCtx(h)
		(&Server{}).apiBillingCheckout(c)
		code, msg := errMessage(t, w)
		if w.Code != 403 || code != "not_available_in_app" || msg != core.AppCheckoutMessage {
			t.Errorf("%v: status %d, code %q, pesan %q", h, w.Code, code, msg)
		}
		if strings.Contains(strings.ToLower(msg), "http") || strings.Contains(msg, ".com") {
			t.Errorf("pesan menyebut situs: %q", msg)
		}
	}
}

// APK unduhan web (X-App-Build tanpa X-App-Store: play) tidak ditolak di gerbang Play Store.
func TestWebAPKCheckoutNotRefusedAsPlay(t *testing.T) {
	for _, h := range []map[string]string{{"X-App-Build": "43", "Authorization": "Bearer tok"}, {"X-App-Store": "web"}, nil} {
		c, _ := appCtx(h)
		if isPlayStoreApp(c) {
			t.Errorf("%v dianggap versi Play", h)
		}
	}
}

func TestAppSafeNotifications(t *testing.T) {
	full := "Langganan Toko A berakhir besok, pada 26 Des 2026, 10.00. Perpanjang di Pengaturan › Langganan supaya semua fitur tetap aktif."
	data := map[string]any{"items": []map[string]any{{"id": "1", "message": full}, {"id": "2", "message": "Halo."}}}
	appSafeNotifications(data)
	items := data["items"].([]map[string]any)
	if got := items[0]["message"]; got != "Langganan Toko A berakhir besok, pada 26 Des 2026, 10.00." {
		t.Errorf("pengingat: %q", got)
	}
	if got := items[1]["message"]; got != "Halo." {
		t.Errorf("pesan biasa berubah: %q", got)
	}
}
