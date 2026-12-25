package core

import (
	"regexp"
	"strings"
)

// Panduan untuk aplikasi versi Google Play. Aturan Google Play: tanpa petunjuk atau ajakan membeli paket di luar
// Play. Web dan APK unduhan langsung tetap memakai panduan lengkap (termasuk yang diedit Super Admin).

// Artikel langganan diganti seluruhnya: isinya soal harga dan cara bayar di web, dan bisa diubah Super Admin.
const (
	playSubscriptionSlug    = "langganan"
	playSubscriptionSummary = "Trial, paket Gratis, pengingat jatuh tempo, dan pemakaian offline di HP."
	playSubscriptionBody    = `## Trial {trialDays} hari
Setiap usaha baru mendapat **trial {trialDays} hari** dengan semua fitur paket tertinggi untuk 1 usaha.

## Paket Gratis
Setelah trial atau masa aktif paket berakhir, usaha **otomatis memakai paket Gratis**. Kasir tetap bisa dipakai dengan batas, antara lain jumlah transaksi per hari, 1 pengguna (Owner), jumlah produk, laporan beberapa hari terakhir, dan tanpa fitur seperti varian, bahan baku, harga member/grosir, atau antrean.

- **Data tidak dihapus.** Data fitur paket (cabang, pengguna tambahan, varian, resep) tetap tersimpan.

## Masa aktif
Status paket dan masa aktifnya ada di menu **Langganan**. Pemilik diingatkan sebelum masa aktif berakhir, dan aplikasi HP menampilkan pita peringatan.

## Aplikasi HP saat offline
- Aplikasi tetap bisa berjualan offline, tetapi perlu tersambung ke internet **setidaknya sekali dalam 7 hari**. Lewat dari itu ada peringatan, lalu kasir dikunci sampai online.
- Lewat tanggal berakhir, aplikasi langsung memakai aturan paket Gratis walau sedang offline. Sambungkan internet supaya status paket terbaru terbaca.
- Mengubah jam HP tidak mengakali batas ini; aplikasi akan meminta online.
- Transaksi offline tidak pernah hilang.`
)

var (
	// playBuyCTA: kalimat di artikel lain yang mengajak atau menjelaskan pembelian paket.
	playBuyCTA = regexp.MustCompile(`(?i)\b(berlangganan|perpanjang|(naikkan|menaikkan) paket|paket dinaikkan|(bayar|beli) (paket|langganan)|tagihan( yang)? tertunda|halaman harga)\b`)
	// linePrefix: penanda daftar, kutipan, atau subjudul di awal baris, supaya titik pada "1. " tidak dianggap akhir kalimat.
	linePrefix = regexp.MustCompile(`^\s*([-*•>]|\d+[.)]|#{2,3})\s+`)
)

// PlaySafeArticle mengembalikan ringkasan dan isi satu artikel panduan untuk aplikasi versi Play Store.
func (s *Store) PlaySafeArticle(slug, summary, body string) (string, string) {
	if slug == playSubscriptionSlug {
		return playSubscriptionSummary, s.FillTrial(playSubscriptionBody)
	}
	return dropBuyCTA(summary), dropBuyCTA(body)
}

// dropBuyCTA membuang kalimat ajakan membeli paket; baris yang jadi kosong ikut dibuang.
func dropBuyCTA(text string) string {
	if !playBuyCTA.MatchString(text) {
		return text
	}
	out := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if !playBuyCTA.MatchString(line) {
			out = append(out, line)
			continue
		}
		prefix := linePrefix.FindString(line)
		rest := line[len(prefix):]
		kept, from := "", 0
		ends := append(sentenceSplit.FindAllStringIndex(rest, -1), []int{len(rest), len(rest)})
		for _, e := range ends {
			if sentence := rest[from:e[1]]; !playBuyCTA.MatchString(sentence) {
				kept += sentence
			}
			from = e[1]
		}
		if kept = strings.TrimSpace(kept); kept != "" {
			out = append(out, prefix+kept)
		}
	}
	return strings.Join(out, "\n")
}
