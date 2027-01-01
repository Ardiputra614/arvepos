package server

import (
	"strings"
	"testing"

	"posgo/internal/core"
)

// Kunci JSON tidak membedakan huruf besar di Go: "Offline" harus ikut aturan offline yang sama dengan "offline".
func TestCheckoutOfflineKeyCase(t *testing.T) {
	s, call := securityServer(t)
	tok, _, hash := core.GenerateAPIToken()
	now := core.Now().Unix()
	var pwHash string
	if err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id = 'kasir'`).Scan(&pwHash); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO api_tokens (id, tenant_id, user_id, name, prefix, token_hash, expires_at, kind, password_version, created_at)
		VALUES ('tok1', 't1', 'kasir', 'uji', 'pos_', ?, ?, 'DEVICE', ?, ?)`, hash, now+3600, core.PasswordVersion(pwHash), now); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"offline", "Offline", "OFFLINE"} {
		// Tanpa Idempotency-Key, penjualan offline harus ditolak apa pun huruf kuncinya.
		code, _, body := call("POST", "/api/v1/sales", tok, map[string]any{
			"paymentMethod": "CASH", "paid": 1000, "customItems": []any{map[string]any{"name": "Barang", "price": 1000, "qty": 1}},
			key: map[string]any{"createdAt": core.Now().UTC().Format("2006-01-02T15:04:05Z"), "total": 1000},
		})
		if code != 400 || !strings.Contains(body, "Idempotency-Key") {
			t.Fatalf("%s: %d %s", key, code, body)
		}
	}
}
