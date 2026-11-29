package core

import "time"

// Padanan lib/device-auth.ts: perangkat (token aplikasi) yang sedang login dengan akun ini.

func (s *Store) ListDevices(userID, currentTokenID string) []map[string]any {
	rows := rowsAs(s.DB, []string{"id:s", "deviceName:s", "lastUsedAt:t", "createdAt:t", "expiresAt:t"},
		`SELECT id, device_name, last_used_at, created_at, expires_at FROM api_tokens WHERE user_id = ? AND kind = 'DEVICE' AND revoked_at IS NULL AND expires_at > ?
		ORDER BY created_at ASC`, userID, time.Now().Unix())
	for _, r := range rows {
		r["current"] = r["id"] == currentTokenID
	}
	return rows
}

func (s *Store) RevokeDevice(userID, tokenID string) bool {
	r, err := s.DB.Exec(`UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND kind = 'DEVICE' AND revoked_at IS NULL`, Now().Unix(), tokenID, userID)
	if err != nil {
		return false
	}
	n, _ := r.RowsAffected()
	return n == 1
}

// PaymentTenant: usaha pemilik tagihan (untuk kabar realtime setelah lunas).
func (s *Store) PaymentTenant(paymentID string) string {
	var t string
	s.DB.QueryRow(`SELECT tenant_id FROM payments WHERE id = ?`, paymentID).Scan(&t)
	return t
}
