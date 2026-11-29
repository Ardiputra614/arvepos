package core

import (
	"encoding/json"
	"strings"
)

// Kontak platform (WhatsApp, telepon, email, alamat, jam layanan, media sosial). Disimpan di isi halaman utama
// (bagian "contact"), jadi satu sumber untuk halaman utama, halaman /kontak, aplikasi HP, dan menu Bantuan.

var ContactKeys = []string{"whatsapp", "phone", "email", "address", "mapsUrl", "hours", "instagram", "facebook", "tiktok", "youtube"}

// PlatformContact: isi kontak yang sudah diisi (kunci kosong tidak disertakan).
func (s *Store) PlatformContact() map[string]string {
	ct := mapOf(s.Landing()["contact"])
	out := map[string]string{}
	for _, k := range ContactKeys {
		if v := strings.TrimSpace(strOf(ct[k])); v != "" {
			out[k] = v
		}
	}
	return out
}

// SaveContact: ganti isi kontak lewat Super Admin › Kontak. Aturan sama dengan editor halaman utama.
func (s *Store) SaveContact(f Form) string {
	current := s.Landing()
	// Salinan dalam bentuk JSON mentah (sama dengan kiriman editor halaman utama) supaya validasinya sama persis.
	var next map[string]any
	b, _ := json.Marshal(current)
	if json.Unmarshal(b, &next) != nil || next == nil {
		return "Data halaman utama tidak terbaca. Muat ulang lalu coba lagi."
	}
	ct := mapOf(next["contact"])
	if ct == nil {
		ct = map[string]any{}
	}
	for _, k := range ContactKeys {
		if v, ok := f.Get(k); ok {
			ct[k] = strings.TrimSpace(v)
		}
	}
	next["contact"] = ct
	clean, msg := ValidateLanding(next, current)
	if msg != "" {
		return msg
	}
	if err := s.SetLanding(clean); err != nil {
		return "Kontak gagal disimpan. Coba lagi."
	}
	return ""
}
