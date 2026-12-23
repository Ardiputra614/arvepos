# Mengaktifkan push notifikasi

Cukup dua file dari Firebase ditaruh di server, plus dua baris kunci untuk browser Super Admin.
Push notifikasi hanya ada di versi Go (`./pos`), bukan versi Next.

Server di **ARVEDEPLOY**: ikuti [bagian ARVEDEPLOY](#di-arvedeploy). Langkah "Ringkas" dan "Taruh file di server"
di bawahnya untuk VPS sendiri.

## Di ARVEDEPLOY

Aplikasi di ARVEDEPLOY berjalan terkurung: file di `/var/www/projects/pos-go-react/rahasia/` tidak terlihat olehnya,
sehingga `./app push-check` menjawab `no such file or directory`. Jadi isinya dimasukkan sebagai variabel Environment.

**1. Siapkan dua file** dari [Project Firebase](#1-project-firebase-sekali-saja): `google-services.json` dan
`firebase-akun-layanan.json`.

**2. Ubah akun layanan menjadi base64 satu baris** (hasilnya masuk clipboard). Jalankan di folder file itu.

Windows (PowerShell):

```powershell
[Convert]::ToBase64String([IO.File]::ReadAllBytes((Resolve-Path .\firebase-akun-layanan.json))) | Set-Clipboard
```

macOS:

```sh
base64 -i firebase-akun-layanan.json | tr -d '\n' | pbcopy
```

Linux (tampil di terminal, atau tambahkan `| xclip -selection clipboard`):

```sh
base64 -w0 firebase-akun-layanan.json
```

Jangan tempel hasilnya ke chat, email, atau git: ini kunci rahasia, hanya untuk kolom Environment.

**3. Ambil tiga nilai dari `google-services.json`** (buka dengan editor teks), dari bagian `client` yang
`package_name`-nya `com.arvepos.pos`:

| Variabel | Nilai di google-services.json |
|---|---|
| `FIREBASE_API_KEY` | `api_key` › `current_key` |
| `FIREBASE_APP_ID` | `client_info` › `mobilesdk_app_id` |
| `FIREBASE_SENDER_ID` | `project_info` › `project_number` |

Atau tampilkan sekaligus. Windows (PowerShell):

```powershell
$g = Get-Content .\google-services.json -Raw | ConvertFrom-Json
$c = $g.client | Where-Object { $_.client_info.android_client_info.package_name -eq "com.arvepos.pos" }
"FIREBASE_API_KEY=$($c.api_key[0].current_key)"
"FIREBASE_APP_ID=$($c.client_info.mobilesdk_app_id)"
"FIREBASE_SENDER_ID=$($g.project_info.project_number)"
```

macOS / Linux (butuh `python3`):

```sh
python3 -c '
import json
g = json.load(open("google-services.json"))
c = [x for x in g["client"] if x["client_info"]["android_client_info"]["package_name"] == "com.arvepos.pos"][0]
print("FIREBASE_API_KEY=" + c["api_key"][0]["current_key"])
print("FIREBASE_APP_ID=" + c["client_info"]["mobilesdk_app_id"])
print("FIREBASE_SENDER_ID=" + g["project_info"]["project_number"])
'
```

**4. Di ARVEDEPLOY, tab Environment** proyek ARVEPoS:

```
FCM_SERVICE_ACCOUNT_JSON=<tempel base64 dari langkah 2>
FIREBASE_API_KEY=<current_key>
FIREBASE_APP_ID=<mobilesdk_app_id>
FIREBASE_SENDER_ID=<project_number>
```

**Hapus** `FCM_SERVICE_ACCOUNT_FILE` dan `FIREBASE_GOOGLE_SERVICES_FILE` bila sudah terlanjur diisi: selama ada,
`push-check` tetap mencoba membaca file yang tidak bisa dibuka.

**5. Restart**, lalu di tab **Terminal** (buka baru):

```sh
./app push-check
```

Semua baris harus `OK`, termasuk `Notifikasi aplikasi HP: SIAP`. Baris konfigurasi aplikasi berbunyi
`FIREBASE_API_KEY, FIREBASE_APP_ID, FIREBASE_SENDER_ID terisi`.

**6. Coba di HP:** tutup aplikasi ARVEPoS sepenuhnya, buka lagi, izinkan notifikasi, menu samping ›
**Notifikasi HP** › **Kirim tes**.

Notifikasi browser Super Admin: `./app vapid-keys` di Terminal, salin `VAPID_PUBLIC_KEY` dan `VAPID_PRIVATE_KEY`
ke Environment, Restart. Bila `push-check` sudah menulis `OK` untuk VAPID, jangan buat kunci baru.

## Ringkas (VPS sendiri)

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
