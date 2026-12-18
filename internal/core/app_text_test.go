package core

import "testing"

func TestAppSafeMessage(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Varian produk (ukuran, warna) tidak termasuk paket Basic. Naikkan paket di Pengaturan › Langganan.",
			"Varian produk (ukuran, warna) tidak termasuk paket Basic."},
		{"Paket Basic maksimal 1.000 produk. Naikkan paket di Pengaturan › Langganan.", "Paket Basic maksimal 1.000 produk."},
		{"Paket Gratis maksimal 50 transaksi per hari. Naikkan paket di Pengaturan › Langganan untuk tanpa batas.",
			"Paket Gratis maksimal 50 transaksi per hari."},
		{"Logo struk tersedia untuk paket berbayar. Naikkan paket di Pengaturan › Langganan.", "Logo struk tersedia untuk paket berbayar."},
		{"Kuota cabang penuh. Naikkan kuota di Langganan dulu.", "Kuota cabang penuh."},
		{SeatLockedMessage, SeatLockedMessageApp},
		{"Naikkan paket di Pengaturan › Langganan.", AppPlanLimitMessage},
		{"Langganan dikelola di usaha induk: Toko A.", "Langganan dikelola di usaha induk: Toko A."},
		{"Stok tidak cukup.", "Stok tidak cukup."},
	}
	for _, tc := range cases {
		if got := AppSafeMessage(tc.in); got != tc.want {
			t.Errorf("AppSafeMessage(%q) = %q, mau %q", tc.in, got, tc.want)
		}
	}
}

// Semua pesan batas paket yang dikirim ke aplikasi tidak boleh lagi menyebut ajakan naik paket.
func TestAppSafeMessagePlanLimits(t *testing.T) {
	p := Plan{Name: "Basic"}
	msgs := []string{
		UpgradeMessage(p, "produk", 1000),
		UpgradeMessage(p, "pengguna", -1),
		planFeatureLabel["fVariants"] + " tidak termasuk paket Basic. Naikkan paket di Pengaturan › Langganan.",
	}
	for _, m := range msgs {
		got := AppSafeMessage(m)
		if upgradeVerb.MatchString(got) || got == m {
			t.Errorf("pesan aplikasi masih berisi ajakan: %q", got)
		}
	}
}

// Pengingat langganan/trial di daftar notifikasi aplikasi: status dan tanggal tetap, ajakan memperpanjang hilang.
func TestAppSafeMessageReminders(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Langganan Toko A berakhir 3 hari lagi, pada 26 Des 2026, 10.00. Perpanjang di Pengaturan › Langganan supaya semua fitur tetap aktif. Jika tidak diperpanjang, usaha turun ke paket Gratis (maks. 50 transaksi per hari); data tetap aman.",
			"Langganan Toko A berakhir 3 hari lagi, pada 26 Des 2026, 10.00. Jika tidak diperpanjang, usaha turun ke paket Gratis (maks. 50 transaksi per hari); data tetap aman."},
		{"Langganan Toko A berakhir besok, pada 26 Des 2026, 10.00. Perpanjang di Pengaturan › Langganan supaya semua fitur tetap aktif. Jika tidak diperpanjang, usaha turun ke paket Gratis; data tetap aman. Pastikan HP kasir tersambung internet hari ini supaya perpanjangan terbaca.",
			"Langganan Toko A berakhir besok, pada 26 Des 2026, 10.00. Jika tidak diperpanjang, usaha turun ke paket Gratis; data tetap aman. Pastikan HP kasir tersambung internet hari ini supaya perpanjangan terbaca."},
		{"Masa trial Toko A berakhir 26 Des 2026, 10.00. Pilih paket di Pengaturan › Langganan supaya semua fitur tetap aktif. Jika tidak berlangganan, usaha turun ke paket Gratis; data tetap aman.",
			"Masa trial Toko A berakhir 26 Des 2026, 10.00. Jika tidak berlangganan, usaha turun ke paket Gratis; data tetap aman."},
		{"Masa trial Toko A berakhir hari ini pukul 10.00 WIB. Pilih paket supaya semua fitur tetap aktif. Jika tidak berlangganan, usaha turun ke paket Gratis; data tetap aman.",
			"Masa trial Toko A berakhir hari ini pukul 10.00 WIB. Jika tidak berlangganan, usaha turun ke paket Gratis; data tetap aman."},
		{"Masa trial Toko A sudah berakhir. Kasir tetap bisa dipakai dengan paket Gratis. Berlangganan kapan saja untuk membuka semua fitur; data tetap aman.",
			"Masa trial Toko A sudah berakhir. Kasir tetap bisa dipakai dengan paket Gratis."},
		{"Stok tidak cukup", "Stok tidak cukup"},
	}
	for _, tc := range cases {
		if got := AppSafeMessage(tc.in); got != tc.want {
			t.Errorf("AppSafeMessage(%q)\n= %q\nmau %q", tc.in, got, tc.want)
		}
	}
}
