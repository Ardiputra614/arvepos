package core

import (
	"regexp"
	"testing"

	"posgo/internal/content"
)

func TestDropBuyCTA(t *testing.T) {
	cases := [][2]string{
		{"> Selama trial hanya 1 usaha. Untuk menambah cabang, berlangganan Pro dengan jumlah cabang yang dibutuhkan. Cabang di luar kuota ditandai **Di luar kuota**.",
			"> Selama trial hanya 1 usaha. Cabang di luar kuota ditandai **Di luar kuota**."},
		{"- **Kasir**: jual.\n- **Langganan** (Owner/Admin): bayar paket, lanjutkan tagihan yang tertunda, dan lihat masa aktif.",
			"- **Kasir**: jual."},
		{"1. Naikkan paket di web.\n2. Harga Rp10.000 tetap.", "2. Harga Rp10.000 tetap."},
		{"Pesan dari pengelola, mis. info perpanjangan paket. Tekan **Tandai dibaca**.", "Pesan dari pengelola, mis. info perpanjangan paket. Tekan **Tandai dibaca**."},
		{"Pelanggan bayar tunai atau QRIS.", "Pelanggan bayar tunai atau QRIS."},
	}
	for _, c := range cases {
		if got := dropBuyCTA(c[0]); got != c[1] {
			t.Errorf("dropBuyCTA(%q) = %q, mau %q", c[0], got, c[1])
		}
	}
}

// Panduan bawaan yang dilihat pengguna toko di versi Play tidak boleh menyisakan ajakan atau cara bayar paket.
func TestPlayGuideDefaults(t *testing.T) {
	banned := regexp.MustCompile(`(?i)berlangganan|naikkan paket|bayar (paket|langganan)|halaman harga|cara membayar|transfer/VA|lanjutkan pembayaran`)
	for _, a := range content.DefaultGuide.Articles {
		if content.IsAdminOnly(a) {
			continue
		}
		summary, body := dropBuyCTA(a.Summary), dropBuyCTA(a.Body)
		if a.Slug == playSubscriptionSlug {
			summary, body = playSubscriptionSummary, playSubscriptionBody
		}
		if m := banned.FindString(a.Title + "\n" + summary + "\n" + body); m != "" {
			t.Errorf("artikel %s masih memuat %q", a.Slug, m)
		}
	}
}
