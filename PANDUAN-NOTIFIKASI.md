# Mengaktifkan push notifikasi

Cukup dua file dari Firebase ditaruh di server, plus dua baris kunci untuk browser Super Admin.
Push notifikasi hanya ada di versi Go (`./pos`), bukan versi Next.

## Ringkas

```
/var/www/projects/pos-go-react/
├── pos
├── .env
└── rahasia/                          (folder baru, izin 700)
    ├── google-services.json          (unduhan Firebase: aplikasi Android)
    └── firebase-akun-layanan.json    (unduhan Firebase: akun layanan — RAHASIA)
```

Isi `.env` (tambahkan):

```
FIREBASE_GOOGLE_SERVICES_FILE=/var/www/projects/pos-go-react/rahasia/google-services.json
FCM_SERVICE_ACCOUNT_FILE=/var/www/projects/pos-go-react/rahasia/firebase-akun-layanan.json
VAPID_PUBLIC_KEY=<dari ./pos vapid-keys>
VAPID_PRIVATE_KEY=<dari ./pos vapid-keys>
VAPID_SUBJECT=mailto:email-kamu@contoh.com
```

Cek: `./pos push-check` → semua baris harus `OK`. Lalu `pm2 restart pos-go --update-env`.

## Langkah lengkap

### 1. Project Firebase (sekali saja)

1. Buka https://console.firebase.google.com → **Create a project** → nama mis. `ArvePOS` → Google Analytics boleh
   dimatikan → Create.
2. Ikon ⚙ **Project settings** → tab **General** → bagian *Your apps* → **Add app** → ikon **Android**.
3. **Android package name: `com.arvepos.pos`** (harus persis) → Register app.
4. **Download google-services.json** → simpan. Langkah berikutnya di layar Firebase (menambah SDK) lewati saja:
   aplikasi kasir mengambil pengaturannya dari server, APK tidak perlu dibuild ulang.
5. ⚙ **Project settings** → tab **Service accounts** → **Generate new private key** → Generate key → file JSON
   terunduh. Ganti namanya menjadi `firebase-akun-layanan.json`.
   **File ini rahasia** (bisa dipakai mengirim notifikasi atas nama project-mu): jangan dikirim lewat chat/email,
   jangan dimasukkan ke git atau APK.
6. ⚙ **Project settings** → tab **Cloud Messaging** → pastikan *Firebase Cloud Messaging API (V1)* = **Enabled**
   (project baru biasanya sudah).

### 2. Taruh file di server

Dari laptop (folder tempat file terunduh):

```
ssh user@vps "mkdir -p /var/www/projects/pos-go-react/rahasia && chmod 700 /var/www/projects/pos-go-react/rahasia"
scp google-services.json firebase-akun-layanan.json user@vps:/var/www/projects/pos-go-react/rahasia/
ssh user@vps "chmod 600 /var/www/projects/pos-go-react/rahasia/*.json"
```

Tambahkan dua baris `FIREBASE_GOOGLE_SERVICES_FILE` dan `FCM_SERVICE_ACCOUNT_FILE` di `.env` (lihat Ringkas).

> Alternatif tanpa google-services.json: isi `FIREBASE_API_KEY`, `FIREBASE_APP_ID`, `FIREBASE_SENDER_ID` dari
> Project settings › General. Yang diisi di `.env` dipakai lebih dulu.

### 3. Notifikasi browser Super Admin

```
cd /var/www/projects/pos-go-react
./pos vapid-keys
```

Salin dua baris yang keluar ke `.env`. Kunci ini jangan diganti-ganti: browser yang sudah aktif harus diaktifkan ulang
bila kuncinya berubah.

### 4. Cek dan jalankan ulang

```
./pos push-check
pm2 restart pos-go --update-env
```

Contoh hasil yang benar:

```
OK    Akun layanan Firebase terbaca (project arvepos-xxxx, firebase-adminsdk-…@arvepos-xxxx.iam.gserviceaccount.com)
OK    google-services.json terbaca (aplikasi com.arvepos.pos, 1:…:android:…)
OK    Google menerima akun layanan (token kirim notifikasi didapat)
OK    Notifikasi aplikasi HP: SIAP
OK    Notifikasi browser Super Admin (VAPID): SIAP
```

### 5. Coba

- **HP:** pasang APK 1.5.17 → login → izinkan notifikasi → menu samping › **Notifikasi HP** → status
  "Notifikasi aktif" → **Kirim tes**. Coba juga dengan aplikasi ditutup.
- **Super Admin:** buka `/admin` di Chrome (HP/laptop) → kartu **Notifikasi di HP/laptop** → **Aktifkan
  notifikasi** → izinkan → **Kirim tes**. Ulangi di tiap perangkat.

## Kalau bermasalah

| Gejala | Penyebab & perbaikan |
| --- | --- |
| `push-check`: "tidak berisi aplikasi com.arvepos.pos" | google-services.json dari aplikasi lain. Tambahkan aplikasi Android dengan nama paket itu, unduh ulang. |
| `push-check`: "dari project Firebase yang berbeda" | Dua file dari project berbeda. Unduh keduanya dari project yang sama. |
| `push-check`: "Token Google … ditolak" | Kunci akun layanan dihapus/dicabut, atau jam server salah. Buat kunci baru; cek `timedatectl`. |
| `push-check`: "permission denied" | Folder `rahasia` milik root, server/pm2 jalan sebagai user lain. `sudo chown -R USER:USER rahasia` (USER = pemilik proses pm2, lihat `ps -o user= -p $(pgrep -f pos-go-react/pos)`), lalu jalankan ulang. |
| `sudo ./pos push-check` OK, tanpa sudo gagal | Sama seperti di atas: yang dipakai server adalah hasil tanpa sudo (bila pm2 bukan root). |
| HP: "belum diaktifkan di server" | `.env` belum terbaca atau file tidak bisa dibaca user server: periksa path dan izin file, lalu `pm2 restart pos-go --update-env`. Tutup aplikasi sepenuhnya, buka lagi. |
| HP: "Izin notifikasi ditolak" | Pengaturan HP › Aplikasi › ARVEPoS › Notifikasi → nyalakan → Aktifkan lagi di aplikasi. |
| Tes terkirim tapi tidak muncul di HP | Mode hemat baterai/Jangan Ganggu. Cek `pm2 logs pos-go | grep push` untuk pesan dari Google. |
| Masuk panel, tidak muncul di atas layar | HP mematikan pop-up untuk aplikasi baru (Xiaomi, Oppo, Vivo, Samsung). Aplikasi › Notifikasi HP › kartu "Supaya muncul di atas layar". |
| Super Admin di iPhone | Belum didukung (Safari butuh situs dipasang ke Layar Utama sebagai aplikasi web). Pakai Chrome di Android/laptop. |

## Yang dikirim

| Jenis | Penerima | Kapan |
| --- | --- | --- |
| Antrean | Owner, Admin, Manager, Kasir | Pelanggan ambil nomor online |
| Pembayaran & saldo | Owner, Admin (hasil topup juga Kasir) | Langganan/isi saldo lunas, penarikan, topup berhasil/gagal, saldo topup < Rp 50.000 |
| Info toko | Owner, Admin, Manager | Ringkasan harian 21.00 WIB, pengingat langganan, pengumuman Super Admin |
| Stok menipis | Owner, Admin, Manager, Gudang | Produk/bahan baru mencapai stok minimum |
| Pengguna baru, Langganan, Rekap mingguan, Operasional | Super Admin (browser) | Pendaftaran baru; tagihan lunas; Senin 08.00 WIB; penarikan saldo & saldo VIP |

Tiap HP/browser bisa mematikan jenis tertentu. Logout, token dicabut, ganti password, atau aplikasi dihapus → HP itu
berhenti menerima.
