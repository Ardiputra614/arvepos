package core

import (
	"encoding/json"
	"strings"
	"time"
)

// Uji coba tertutup (closed testing) aplikasi Android di Play Store.
//
// Akun developer pribadi baru wajib punya minimal 12 penguji yang ikut serta 14 hari berturut-turut sebelum boleh
// rilis publik. Toko mendaftarkan email Google yang dipakai di Play Store HP-nya; admin menyalin daftar itu ke
// Play Console lalu mengisi tautan ikut-serta di sini. Ikut serta tetap dilakukan toko sendiri dari tautan itu.
// Setelah aplikasi rilis publik, admin mematikan program ini dan semua tampilannya hilang.

type BetaConfig struct {
	Enabled bool   `json:"enabled"`
	Link    string `json:"link"`  // tautan ikut-serta dari Play Console
	Group   string `json:"group"` // Google Grup penguji (bila jalur uji memakai grup): toko bergabung sendiri
}

const maxBetaEmailsPerTenant = 5

func (s *Store) BetaConfig() BetaConfig {
	var c BetaConfig
	_ = json.Unmarshal([]byte(s.Setting("beta_test")), &c)
	return c
}

func (s *Store) SaveBetaConfig(enabled bool, linkRaw, groupRaw string) error {
	link := strings.TrimSpace(linkRaw)
	if link != "" && (len(link) > 300 || !strings.HasPrefix(link, "https://play.google.com/")) {
		return BusinessError("Tautan ikut-serta harus berawalan https://play.google.com/")
	}
	group := strings.TrimRight(strings.TrimSpace(groupRaw), "/")
	if group != "" && (len(group) > 200 || !strings.HasPrefix(group, "https://groups.google.com/g/") || strings.ContainsAny(group, " \"<>")) {
		return BusinessError("Tautan Google Grup harus berawalan https://groups.google.com/g/ (contoh: https://groups.google.com/g/arvepos)")
	}
	return s.SetSetting("beta_test", JSONStringify(BetaConfig{Enabled: enabled, Link: link, Group: group}))
}

// BetaPublic: yang ditampilkan di halaman publik /penguji (tanpa data toko). nil = program tidak dibuka.
func (s *Store) BetaPublic() map[string]any {
	c := s.BetaConfig()
	if !c.Enabled {
		return nil
	}
	return map[string]any{"link": c.Link, "group": c.Group}
}

// JoinBeta: daftarkan satu email Google sebagai penguji untuk toko ini.
func (s *Store) JoinBeta(u *CurrentUser, emailRaw string) error {
	if !s.BetaConfig().Enabled {
		return BusinessError("Pendaftaran penguji sedang ditutup.")
	}
	email := strings.ToLower(strings.TrimSpace(emailRaw))
	if len(email) > 100 || !ValidEmail(email) {
		return BusinessError("Email tidak valid. Isi email Google yang dipakai di Play Store HP.")
	}
	var owner string
	if s.DB.QueryRow(`SELECT tenant_id FROM beta_testers WHERE email = ?`, email).Scan(&owner) == nil {
		if owner == u.TenantID {
			return nil // sudah terdaftar untuk toko ini
		}
		return BusinessError("Email ini sudah terdaftar sebagai penguji.")
	}
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM beta_testers WHERE tenant_id = ?`, u.TenantID).Scan(&n)
	if n >= maxBetaEmailsPerTenant {
		return BusinessError("Maksimal 5 email penguji per toko.")
	}
	_, err := s.DB.Exec(`INSERT INTO beta_testers (id, tenant_id, user_id, email, created_at) VALUES (?, ?, ?, ?, ?)`, NewUUID(), u.TenantID, u.ID, email, Now().Unix())
	return err
}

// LeaveBeta: toko menarik emailnya sendiri.
func (s *Store) LeaveBeta(u *CurrentUser, email string) error {
	_, err := s.DB.Exec(`DELETE FROM beta_testers WHERE tenant_id = ? AND email = ?`, u.TenantID, strings.ToLower(strings.TrimSpace(email)))
	return err
}

// BetaStatus: yang ditampilkan ke toko. nil = program tidak aktif (tidak ada yang ditampilkan).
func (s *Store) BetaStatus(tenantID string) map[string]any {
	c := s.BetaConfig()
	if !c.Enabled {
		return nil
	}
	emails := []string{}
	rows, err := s.DB.Query(`SELECT email FROM beta_testers WHERE tenant_id = ? ORDER BY created_at`, tenantID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var e string
			if rows.Scan(&e) == nil {
				emails = append(emails, e)
			}
		}
	}
	return map[string]any{"link": c.Link, "group": c.Group, "emails": emails}
}

type BetaTester struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	StoreName string `json:"storeName"`
	CreatedAt string `json:"createdAt"`
}

// BetaTesters: daftar untuk Super Admin, terbaru di atas.
func (s *Store) BetaTesters() []BetaTester {
	out := []BetaTester{}
	rows, err := s.DB.Query(`SELECT b.id, b.email, t.name, b.created_at FROM beta_testers b JOIN tenants t ON t.id = b.tenant_id ORDER BY b.created_at DESC, b.rowid DESC LIMIT 2000`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var b BetaTester
		var at int64
		if rows.Scan(&b.ID, &b.Email, &b.StoreName, &at) == nil {
			b.CreatedAt = FormatDate(time.Unix(at, 0))
			out = append(out, b)
		}
	}
	return out
}

func (s *Store) RemoveBetaTester(id string) error {
	_, err := s.DB.Exec(`DELETE FROM beta_testers WHERE id = ?`, id)
	return err
}
