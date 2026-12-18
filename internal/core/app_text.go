package core

import (
	"regexp"
	"strings"
)

// Teks untuk aplikasi HP (versi Google Play). Aplikasi tidak boleh mengajak pengguna membeli atau menaikkan paket
// di luar Google Play, jadi pesan batas paket untuk aplikasi tidak memuat ajakan "Naikkan paket di Pengaturan ›
// Langganan". Web tetap memakai pesan lengkap.

const (
	// SeatLockedMessageApp: padanan SeatLockedMessage untuk aplikasi, tanpa ajakan menaikkan paket.
	SeatLockedMessageApp = "Akun ini di luar batas pengguna paket usaha. Hubungi Owner usaha ini."
	// AppPlanLimitMessage: dipakai bila seluruh pesan hanya berisi ajakan naik paket.
	AppPlanLimitMessage = "Fitur ini tidak termasuk paket usaha ini."
	// AppCheckoutMessage: jawaban bila aplikasi memanggil checkout paket.
	AppCheckoutMessage = "Pembelian paket tidak tersedia di aplikasi."
)

var (
	sentenceSplit = regexp.MustCompile(`\.\s+`)
	upgradeVerb   = regexp.MustCompile(`(?i)\b(naikkan|menaikkan|perpanjang|pilih paket|berlangganan|membayar|bayar)\b`)
	// ctaStart: kalimat yang dibuka dengan ajakan membeli/memperpanjang paket (mis. pengingat trial "Pilih paket
	// supaya semua fitur tetap aktif"), walau tidak menyebut menu Langganan.
	ctaStart = regexp.MustCompile(`(?i)^(pilih paket|perpanjang|berlangganan|naikkan)\b`)
)

// AppSafeMessage membuang kalimat ajakan naik paket/berlangganan (kalimat yang menyebut menu "Langganan" dan
// berisi ajakan, atau kalimat yang dibuka dengan "Pilih paket", "Perpanjang", "Berlangganan", "Naikkan") dari pesan
// untuk aplikasi HP. Dipakai untuk pesan error API dan isi notifikasi (mis. pengingat langganan hampir berakhir).
// Pesan lain dikembalikan apa adanya.
func AppSafeMessage(msg string) string {
	if msg == SeatLockedMessage {
		return SeatLockedMessageApp
	}
	parts := sentenceSplit.Split(strings.TrimSpace(msg), -1)
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p), "."))
		if p == "" || (strings.Contains(p, "Langganan") && upgradeVerb.MatchString(p)) || ctaStart.MatchString(p) {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == len(parts) {
		return msg
	}
	if len(kept) == 0 {
		return AppPlanLimitMessage
	}
	return strings.Join(kept, ". ") + "."
}
