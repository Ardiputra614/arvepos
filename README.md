# pos-go-react — PPOB / Topup Web (Go + React)

Backend Go + frontend React (Next.js-like) untuk bisnis PPOB/topup. Digantikan dari versi Next.js murni ke satu binary Go yang meng-embed web.

## Struktur

```
cmd/pos         # entry point binary (server + web embed + tugas berkala)
cmd/dbcheck     # utilitas cek database
internal/       # core logic (auth, billing, catalog, AI, export, dsb.)
web/            # frontend React + Vite
```

## Build

```sh
cd web && npm ci && npm run build   # hasil di web/dist, di-embed ke binary
cd .. && go build -o pos ./cmd/pos  # satu binary siap deploy
```

Cross-compile Linux dari mesin lain:

```sh
GOOS=linux GOARCH=amd64 go build -o pos ./cmd/pos
```

## Konfigurasi

Salin `.env` dari versi Next (jangan ketik ulang). Variabel tambahan:

| Variabel | Keterangan |
|----------|------------|
| `PORT` | Port server (default `3000`) |
| `HOST` | Alamat listen. Pakai `127.0.0.1` kalau di balik nginx |
| `DISABLE_SUBSCRIPTION_JOBS=1` | Matikan tugas berkala (hanya satu proses yang boleh menjalankannya) |
| `TRIPAY_API_KEY`, `TRIPAY_PRIVATE_KEY`, `TRIPAY_MERCHANT_CODE` | Kunci merchant Tripay. Ketiganya plus `APP_URL` terisi = tagihan baru lewat Tripay |
| `TRIPAY_MODE` | `production` untuk uang sungguhan; selain itu sandbox |
| `PAYMENT_GATEWAY` | Opsional: `ipaymu` untuk memaksa tagihan baru tetap lewat iPaymu |
| `IPAYMU_VA`, `IPAYMU_API_KEY`, `IPAYMU_ENV` | iPaymu (dipakai selama Tripay belum diisi, dan untuk tagihan iPaymu lama) |
| `ARVE_AGENT_REPORT_URL` | Alamat penerima laporan ARVE Agent, mis. `https://agent.domainmu/api/v1/reports/ingest` (kosong = tidak kirim) |
| `ARVE_AGENT_REPORT_TOKEN` | Token `arvr_...` dari ARVE Agent (`arve laporan add arvepos "ARVEPoS"`) |
| `ARVE_AGENT_REPORT_TENANT` | Opsional: slug satu toko yang rinciannya ikut dikirim |

### Pembayaran langganan dan isi saldo

Tagihan baru dibuat di Tripay bila kunci Tripay lengkap; kalau belum, tetap iPaymu. Tagihan yang sudah ada
selalu diselesaikan lewat gateway yang membuatnya (kolom `gateway`), jadi tagihan iPaymu yang masih menunggu
tetap bisa lunas setelah pindah. Jangan hapus `IPAYMU_*` sampai tidak ada lagi tagihan iPaymu yang menunggu.

- Tripay: pembeli memilih metode di `APP_URL/bayar/{id}`. Nomor VA/kode bayar gerai dan QRIS tampil di halaman
  itu juga (dengan petunjuk bayar, tombol Salin, dan Cek status); metode tanpa nomor atau QR, mis. e-wallet,
  diteruskan ke halaman Tripay. Metode yang muncul mengikuti channel yang aktif di akun merchant dan batas
  nominalnya. Tampilan halaman ada di `internal/server/bayar_page.go`.
- Logo metode diambil otomatis dari Tripay. Untuk memakai logo sendiri, taruh
  `web/public/metode-bayar/{KODE}.png` (juga `.svg`, `.webp`, `.jpg`), mis. `BCAVA.png` atau `QRIS2.png`, lalu build
  dan deploy ulang. Kode metode sama dengan yang ada di dashboard Tripay. Tanpa logo, tampil tanda singkat (BCA, BNI, dst.).
- Callback Tripay: `APP_URL/api/tripay/notify` (dikirim per transaksi; isi juga di pengaturan merchant).
  Tanda tangan diperiksa, lalu status ditanyakan ulang ke Tripay sebelum dianggap lunas. Selain callback,
  tagihan yang menunggu dicek tiap 2 menit.
- Biaya transaksi (ditanggung toko atau pembeli) diatur di dashboard Tripay.
- Callback iPaymu tetap `APP_URL/api/ipaymu/notify`.
- Kembali ke iPaymu: isi `PAYMENT_GATEWAY=ipaymu` lalu nyalakan ulang server.

### Laporan harian ke ARVE Agent

Bila `ARVE_AGENT_REPORT_URL` dan `ARVE_AGENT_REPORT_TOKEN` diisi, server mengirim ringkasan hari kemarin
dan lusa (WIB) sekali sehari ke ARVE Agent, dengan tanda tangan HMAC. Tugasnya berjalan tiap 30 menit
dan mencoba lagi bila gagal; penerima menimpa laporan bertanggal sama, jadi kiriman ulang aman.

Isi laporan (`kind` = `daily_summary`, skema `arvepos.daily.v1`) hanya angka gabungan seluruh platform:
toko baru, total, dan aktif (per paket dan jenis usaha), jumlah transaksi, omzet, diskon, metode bayar,
langganan lunas per paket, serta topup per status dan labanya. Tidak ada nama toko, nama pelanggan,
nomor HP, alamat, atau email. Bila `ARVE_AGENT_REPORT_TENANT` diisi slug toko, ikut dikirim rincian toko
itu saja: penjualan kotor, diskon, bersih, laba kotor, metode bayar, 10 produk terlaris, dan stok menipis.

Alamat harus `https` (http hanya untuk `localhost`). Tugas ini ikut mati bila `DISABLE_SUBSCRIPTION_JOBS=1`.
Panduan lengkap penerima ada di repo arve-agent: `docs/REPORT_INGEST.md`.

## Jalankan

```sh
./pos
```

## Catatan

- File `.env`, `.env.neon`, dan binary (`pos`, `pos.pre-*`) **tidak di-commit** ke repo.
- Database SQLite sama dengan versi Next, migrasi sama sampai `0027`.
- API `/api/v1` sama dengan versi Next, jadi APK lama tidak perlu di-update.
- PIN pengguna (6 angka untuk PIN baru):
  - Kasir dan staf gudang memakainya untuk "Ganti kasir" di aplikasi. Owner, Admin, dan Manager wajib masuk dengan password; PIN mereka hanya untuk menyetujui tindakan kasir.
  - PIN persetujuan diperiksa di HP supaya tetap bisa saat offline, jadi hash-nya dikirim ke aplikasi, tapi hanya ke akun kasir di toko yang mengaktifkan PIN supervisor. Web, token integrasi, dan peran lain tidak menerimanya.
  - Diskon yang disetujui di HP tidak bisa dipastikan server. Setiap kejadian dicatat sebagai `OFFLINE_APPROVAL` di Riwayat perubahan dan jumlah 7 hari terakhir tampil di dashboard Owner/Admin.
- Batas percobaan login disimpan di tabel `login_attempts`, jadi tetap berlaku setelah server dinyalakan ulang. Alamat IP yang pernah berhasil masuk ke suatu akun (30 hari) tidak ikut terkunci bila email itu diserang dari alamat lain.
- Pengguna yang ditambahkan Owner/Admin harus membuka tautan verifikasi di emailnya sebelum bisa masuk, bila `SMTP_*` dan `APP_URL` terisi. Jadi emailnya harus email asli yang bisa dibuka.
- `/api/health` dan `/healthz` hanya menjawab `{"status":"ok"}` (200) atau `{"status":"error"}` (503).
- Build butuh Go 1.26 atau lebih baru (ARVEDEPLOY memasang 1.27.5).
- Pustaka Go diperiksa `govulncheck` di GitHub Actions setiap PR, setiap push ke `main`, dan setiap Senin (`.github/workflows/keamanan.yml`).
- Logo di halaman masuk, daftar, lupa/reset password, dan verifikasi email menuju halaman utama (`/`).
- Aplikasi HP (versi Google Play) tidak diarahkan ke pembayaran di luar Google Play. Permintaan dari aplikasi dikenali dari token perangkat (`Authorization: Bearer`) atau header `X-App-Build`:
  - Pesan batas paket dikirim tanpa ajakan "Naikkan paket di Pengaturan › Langganan" (mis. cukup "Varian produk ... tidak termasuk paket Basic."). Web tetap menampilkan pesan lengkap.
  - Daftar notifikasi untuk aplikasi (`GET /api/v1/data/notifications`) tanpa kalimat ajakan memperpanjang atau memilih paket. Pengingat "Langganan berakhir 3 hari lagi" tetap menyebut tanggal berakhir dan akibatnya, tapi kalimat "Perpanjang di Pengaturan › Langganan …" dibuang; begitu juga "Pilih paket …" dan "Berlangganan kapan saja …" di pengingat trial. Notifikasi push memang hanya berisi kalimat pertama (status dan tanggal). Web dan email tetap memakai teks lengkap.
  - `POST /api/v1/billing/checkout` dari aplikasi versi Google Play ditolak (403 `not_available_in_app`, "Pembelian paket tidak tersedia di aplikasi."), jadi aplikasi Play tidak bisa membuat tagihan pembayaran untuk paket. Versi Play dikenali dari header **`X-App-Store: play`**, yang wajib dikirim build Play Store (`PLAY_STORE=true`) mulai rilis berikutnya. APK unduhan web memakai nomor `X-App-Build` yang sama tapi tidak mengirim header ini, jadi tombol Bayar di APK web tetap jalan. Checkout paket lewat web dan callback gateway tidak terpengaruh.
- Program bantu cetak Windows (`cmd/cetak-windows`, `arvepos-cetak.exe`) tidak ditawarkan di halaman nota, karena file `.exe` tanpa tanda tangan digital sering diperingatkan Windows/antivirus. Toko memakai cetak lewat browser atau USB. Bila ada toko yang butuh, kirim file-nya langsung (masih bisa diunduh dari `/unduh/cetak-windows` bila file ada di `DOWNLOAD_DIR`); bagian "Windows: ARVEPoS Cetak" di halaman nota muncul sendiri begitu programnya berjalan.

## Repo

`https://github.com/Ardiputra614/arvepos` (branch `main`)
