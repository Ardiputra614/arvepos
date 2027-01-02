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

Semua variabel yang dibaca program ada di [`.env.example`](.env.example), dikelompokkan per fitur dengan
keterangannya. Program membaca file `.env` di folder tempat ia dijalankan; nilai yang sudah ada di environment
tidak ditimpa. Pindahan dari versi Next: salin `.env` lama (jangan ketik ulang).

Yang wajib diisi hanya tiga:

| Variabel | Keterangan |
|----------|------------|
| `DATABASE_URL` | URL PostgreSQL atau jalur file SQLite |
| `SESSION_SECRET` | Minimal 32 karakter acak; server menolak jalan tanpa ini. Jangan diganti setelah dipakai |
| `APP_URL` | Alamat publik (`https://…`). Dibutuhkan email, pembayaran, dan tautan |

Fitur lain mati sendiri selama variabelnya kosong:

| Fitur | Variabel | Keterangan lengkap |
|-------|----------|--------------------|
| Email reset password & verifikasi | `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` | semuanya wajib kecuali port |
| Bayar langganan & isi saldo | `TRIPAY_*` atau `IPAYMU_*` | [di bawah](#pembayaran-langganan-dan-isi-saldo) |
| Langganan di aplikasi Play Store | `GOOGLE_PLAY_SERVICE_ACCOUNT_*` | [di bawah](#langganan-lewat-google-play) |
| Topup / PPOB | `VIP_RESELLER_API_ID`, `VIP_RESELLER_API_KEY` | callback `APP_URL/api/topup/vip-callback` |
| Gambar di Cloudflare R2 | `R2_*` | [di bawah](#simpan-gambar-di-cloudflare-r2) |
| Upload gambar ke Cloudinary | `CLOUDINARY_*` | dipakai bila R2 kosong; tanpa keduanya gambar disimpan di `UPLOAD_DIR` |
| Notifikasi HP & browser | `FCM_*`, `FIREBASE_*`, `VAPID_*` | [PANDUAN-NOTIFIKASI.md](PANDUAN-NOTIFIKASI.md) |
| WhatsApp | `WA_GATEWAY_URL`, `WA_GATEWAY_TOKEN` | alamat dan token gateway WhatsApp |
| Asisten AI | `AI_BASE_URL`, `AI_MODEL`, `AI_API_KEY` | endpoint gaya OpenAI |
| Laporan ke ARVE Agent | `ARVE_AGENT_REPORT_*` | [di bawah](#laporan-harian-ke-arve-agent) |
| Salinan backup ke luar server | `BACKUP_COPY_CMD`, `BACKUP_ENCRYPT_KEY` | |

## Tata cara setup

### A. Di ARVEDEPLOY

1. **Project baru** → repo `arvepos`, branch `main`. Jenisnya terdeteksi "Go + frontend (web/)": web dibangun
   dulu, lalu program Go `cmd/pos`. Health check bawaan (`/healthz`) sudah dijawab server.
2. Tab **Environment** → **Ambil dari .env.example**. Isi dan centang yang dipakai saja. Minimal
   `DATABASE_URL`, `SESSION_SECRET`, `APP_URL`. Server yang sudah jalan: **jangan ganti `SESSION_SECRET`**.
   Jangan isi `PORT`.
   - Nilai tidak boleh berisi tanda kutip, `\`, atau baris baru. Jadi `SMTP_FROM=ARVEPoS <no-reply@domain>`
     tanpa kutip, dan file JSON Firebase diisi sebagai base64.
   - Database PostgreSQL luar (mis. Aiven atau Supabase): tempel URL-nya di `DATABASE_URL`.
3. Tab **Domain** → tambahkan domain (HTTPS otomatis). Samakan `APP_URL` dengan domain itu.
4. **Deploy ulang**.
5. **Folder data permanen.** Folder release hanya bisa dibaca dan diganti tiap deploy. Buka tab **Terminal**,
   jalankan `echo $HOME` (hasilnya `/var/lib/arvedeploy/apps/…`), lalu isi di Environment dengan jalur penuh itu
   (tulis hasilnya, bukan `$HOME`):

   ```
   UPLOAD_DIR=/var/lib/arvedeploy/apps/NAMA/uploads
   DOWNLOAD_DIR=/var/lib/arvedeploy/apps/NAMA/downloads
   BACKUP_DIR=/var/lib/arvedeploy/apps/NAMA/backups
   ```

   Tanpa R2, Cloudinary dan `UPLOAD_DIR`, upload gambar gagal. Setelah disimpan, klik **Restart**.
6. **Akun Super Admin** (server baru saja), di tab Terminal; password ditanyakan:

   ```sh
   ./app superadmin email@domain-kamu.com "Nama Kamu"
   ```

7. **Fitur opsional.** Isi variabelnya, **Restart**, lalu cek:
   - Pembayaran: [Tripay/iPaymu](#pembayaran-langganan-dan-isi-saldo). Coba dulu dengan kunci sandbox.
   - Notifikasi HP: [PANDUAN-NOTIFIKASI.md, bagian ARVEDEPLOY](PANDUAN-NOTIFIKASI.md#di-arvedeploy), lalu
     `./app push-check`.
   - Topup: di dashboard VIP-Reseller, whitelist IP server dan isi URL callback. Lalu Super Admin ›
     **Topup & saldo** › **Atur produk & harga** › **Sinkron sekarang**, baru nyalakan menu Topup.
8. **Backup** tidak jalan otomatis: jalankan `./app backup` di Terminal. `arvedeploy backup` mencadangkan folder data
   aplikasi (termasuk `BACKUP_DIR` di atas) dan database lokal server, **bukan** database luar seperti Aiven.
   Bila `pg_dump` menolak karena versi server database lebih baru, isi `BACKUP_FORMAT=sqlite`.

### B. Di VPS sendiri (tanpa ARVEDEPLOY)

1. Build (lihat [Build](#build)), salin binary `pos` ke server.
2. `cp .env.example .env`, isi, lalu `chmod 600 .env`. Di balik nginx, isi `HOST=127.0.0.1`.
3. `./pos superadmin email@domain-kamu.com "Nama Kamu"`, lalu `./pos` (pakai systemd atau pm2; contoh unit
   systemd dan konfigurasi nginx ada di [CUTOVER.md](CUTOVER.md)).
4. Jadwalkan `./pos backup` di cron.

### Pindah database ke Supabase

`scripts/pindah-ke-supabase.sh` menyalin database PostgreSQL ARVEPoS (atau ARVEMART) ke projek Supabase di Singapura. Database lama hanya dibaca.

1. Di Supabase buat projek baru dengan region **Southeast Asia (Singapore) ap-southeast-1**, lalu matikan **Data API** (Integrations, Data API, **Enable Data API**). Aplikasi tidak memakainya, dan tanpa itu tabel tidak bisa dibuka dari internet lewat API publik.
2. Di **Connect**, pilih **Session pooler** (port 5432) dan salin URI-nya. Jangan memakai Direct connection (hanya IPv6) atau Transaction pooler (6543, tidak mendukung prepared statement).
3. Di ARVEDEPLOY tekan **Stop** pada aplikasi. Mode Maintenance saja tidak cukup, karena tugas latar dan callback pembayaran tetap menulis.
4. Di server jalankan `sudo bash pindah-ke-supabase.sh arvepos`. Alamat dan password diketik tersembunyi. Skrip membuat cadangan, menutup akses peran `anon`, `authenticated`, dan `service_role` ke semua tabel, menyalin dalam satu transaksi, lalu mencocokkan jumlah dan isi baris tiap tabel.
5. Ganti `DATABASE_URL` dengan alamat baru, lalu **Deploy ulang**.

**Pengaman otomatis:** setiap kali menyala di PostgreSQL yang punya peran `anon`/`authenticated` (Supabase), server
menyalakan Row Level Security di semua tabel miliknya dan mencabut akses kedua peran itu, termasuk untuk tabel baru.
Aplikasi tetap jalan karena tersambung sebagai pemilik tabel. Data API tetap sebaiknya dimatikan. Untuk memeriksa,
jalankan di **SQL Editor**; hasilnya harus kosong:

```sql
select c.relname, c.relrowsecurity
from pg_class c join pg_namespace n on n.oid = c.relnamespace
where n.nspname = 'public' and c.relkind in ('r','p')
  and (not c.relrowsecurity
       or has_table_privilege('anon', c.oid, 'select,insert,update,delete')
       or has_table_privilege('authenticated', c.oid, 'select,insert,update,delete'));
```

Batas paket gratis per 28 Desember 2026: 500 MB database dan 5 GB transfer keluar per bulan untuk semua projek di satu
organisasi, tanpa cadangan otomatis.

**Cadangan harian:** `sudo bash cadangan-supabase.sh pasang arvepos` menyimpan cadangan ke `/var/backups/arve` di server tiap
hari 02:30, terkompresi, dan hanya 7 terakhir. Cadangan berhenti (tanpa menghapus yang lama) bila sisa penyimpanan server
di bawah 1 GB. Cek catatannya di `/var/log/cadangan-supabase.log`. Untuk memulihkan ke database kosong:
`pg_restore --no-owner --no-acl -d "$ALAMAT" berkas.dump` (pesan `schema "public" already exists` boleh diabaikan).

### Simpan gambar di Cloudflare R2

Gambar produk, logo dan halaman utama disimpan di bucket R2. Bucket tetap **privat**: gambar tetap dibuka lewat
`https://domain-kamu/media/…`, jadi tidak perlu domain publik R2, CORS, atau pembaruan aplikasi Android.

1. Di [dashboard Cloudflare](https://dash.cloudflare.com): **Storage & databases › R2 › Overview › Create bucket**.
   Nama mis. `arvepos-gambar`, lokasi Asia-Pacific. R2 gratis sampai batas tertentu, tetapi Cloudflare bisa meminta
   metode pembayaran untuk mengaktifkannya.
2. Di halaman R2 yang sama, **API Tokens › Manage › Create Account API token**. Izin **Object Read & Write**, batasi
   ke bucket tadi saja.
3. Salin **Access Key ID**, **Secret Access Key** (hanya tampil sekali) dan **Account ID** ke `.env` server
   (ARVEDEPLOY: tab Environment). Jangan commit atau kirim lewat chat.

   ```
   R2_ACCOUNT_ID=
   R2_ACCESS_KEY_ID=
   R2_SECRET_ACCESS_KEY=
   R2_BUCKET=arvepos-gambar
   ```

4. **Restart**. Sejak itu gambar baru masuk ke R2.
5. Pindahkan gambar lama, di Terminal server (di ARVEDEPLOY pakai `./app`):

   ```sh
   ./pos pindah-r2          # hanya menghitung, tidak mengubah apa pun
   ./pos pindah-r2 --yes    # salin ke R2
   ```

   - File di `UPLOAD_DIR` disalin ke R2. Gambar Cloudinary yang dipakai produk, logo dan halaman utama diunduh ke R2,
     lalu alamatnya di database diganti menjadi `/media/…`. Backup database dulu (`./pos backup`).
   - Aslinya tidak dihapus, di server maupun di Cloudinary. Perintah aman diulang; simpan keluarannya, di situ ada
     daftar alamat lama dan baru.
   - Gambar yang belum dipindahkan tetap terbaca dari folder server.

Upload media sosial (Super Admin) tetap lewat Cloudinary. Backup ARVEPoS dan `arvedeploy backup` tidak mencakup isi
bucket R2.

### Kecepatan muat data

Setiap query ke database adalah satu perjalanan bolak-balik. Kalau database ada di luar Indonesia sementara server di
Indonesia, jarak inilah yang membuat pindah halaman terasa lama, bukan ukuran datanya. Yang dilakukan server
(`internal/core/speed.go`):

- Login diperiksa dengan satu query (`LoadSession`), tidak lagi enam berurutan di tiap halaman.
- Bagian halaman yang tidak saling bergantung dibaca bersamaan (`core.Par`, paling banyak 4 sekaligus).
- Pengaturan platform dan daftar paket (isian Super Admin) disimpan di memori dan langsung dibuang saat disimpan lewat
  menu Super Admin. Bila diubah langsung di database (mis. `psql`), perubahannya terbaca paling lama 1 menit kemudian.
- **Data toko tidak disimpan di memori server**: stok, transaksi, pembayaran, dan pengguna selalu dibaca dari database.
  Satu-satunya pengecualian adalah urutan produk terlaris di kasir (hanya daftar id, 10 menit).
- Jawaban JSON dikompres gzip (`internal/server/compress.go`).
- Koneksi database yang menganggur disimpan 30 menit, paling banyak 8 (batasnya tidak berubah).
- Sinkron katalog topup (tiap 10 menit) mengirim 200 produk per perintah. Dulu satu perintah per produk sambil memegang
  kunci tulis semua toko: dengan 3.000 produk dan jarak 40 ms, transaksi kasir gagal setelah menunggu 15 detik.

Hasil ukur di komputer uji dengan jarak ke database 60 ms, 400 produk dan 3.000 transaksi (median, milidetik):

| Halaman | Sebelum | Sesudah |
|---------|--------:|--------:|
| Kerangka menu (tiap kali web dibuka) | 1.104 | 124 |
| Dashboard | 1.297 | 256 |
| Kasir | 932 | 312 |
| Penjualan | 370 | 125 |
| Detail transaksi | 1.290 | 369 |
| Produk | 434 | 129 |
| Stok | 555 | 186 |
| Laporan | 1.057 | 313 |
| Pelanggan | 371 | 126 |
| Pengaturan | 736 | 185 |
| Langganan | 1.042 | 185 |
| Rata-rata 27 halaman | 625 | 191 |

Aplikasi HP memakai server yang sama, jadi ikut lebih cepat tanpa memasang APK baru.

Aturan saat menambah halaman: hindari query di dalam perulangan, jalankan query yang mandiri lewat `core.Par`, dan
jangan pakai `s.reading(c)` untuk aksi yang mengubah data. Setelah mengubah `platform_settings` atau `plans`, panggil
`forgetGlobals`.

**Paling cepat: database di server yang sama.** Di ARVEDEPLOY buka project › tab **Environment** › **Kelola PostgreSQL** ›
**Pindahkan ke server ini** (butuh ARVEDEPLOY terbaru dan PostgreSQL client versi yang sama dengan database asal). Backup
dulu, pindahkan saat toko tutup, dan pastikan backup ke luar server menyala, karena sesudah itu data hanya ada di VPS.

### Setelah memasang pembaruan keamanan PIN dan login (PR #12)

- Migrasi database berjalan otomatis saat server mulai.
- Minta Owner, Admin, dan Manager mengganti PIN persetujuan: **Akun saya** › **PIN saya**.
- Bila `SMTP_*` dan `APP_URL` terisi, pengguna baru yang ditambahkan Owner/Admin harus membuka tautan verifikasi di
  emailnya sebelum bisa masuk.

### Pembayaran langganan dan isi saldo

Owner/Admin mengelola paket di menu **Langganan** (`APP_URL/langganan`): status paket, beli atau perpanjang, dan
riwayat pembayaran. Tautan lama ke `/settings` yang membawa `?bayar=` atau `?langganan=` diteruskan ke sana.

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

### Langganan lewat Google Play

Aplikasi versi Play Store menjual paket lewat Google Play Billing. Pembayaran web (Tripay/iPaymu) tidak berubah,
dan APK unduhan web tetap membayar lewat web. Fitur ini mati selama akun layanan belum diisi.

**Sakelar:** Super Admin › **Paket & harga** › **Jual paket di aplikasi Play Store** (bawaan **mati**). Saat mati,
tempat tombol beli di aplikasi kosong, tanpa teks atau petunjuk bayar lewat web. Pembelian yang sudah ada tetap
diproses, dan pelanggannya tetap punya tautan kelola di Google Play. Tidak perlu APK baru untuk menyalakan atau
mematikan.

Cara kerjanya: aplikasi mengirim `purchaseToken` ke `POST /api/v1/billing/play`, server menanyakannya ke Google
Play Developer API, mengaktifkan paket, lalu meng-acknowledge. Perpanjangan, pembatalan, dan pengembalian dana
dibaca tugas berkala (tiap langganan dicek tiap 6 jam, dan tiap 5 menit di sekitar masa berakhirnya).
Sisa trial atau langganan web ikut dibawa saat pertama membeli, dan pembayaran web sesudahnya menambah masa
aktif seperti biasa. Bila sambil berlangganan Play usaha membayar web untuk lebih banyak cabang atau paket yang lebih
mahal, tiap perpanjangan Play disetarakan menurut nilainya (mis. 2 cabang = setengah waktu), karena Play hanya menagih
harga satu usaha untuk paket yang dibeli di sana. Riwayat uang dari Google Play dilihat di Play Console, bukan di Super Admin.

Batasan: hanya untuk **satu usaha tanpa cabang** (Play menagih harga tetap per produk). Menghapus akun ARVEPoS
tidak membatalkan langganan Google Play; pelanggan membatalkannya di Play Store.

Yang disiapkan sekali:

1. **Play Console** › aplikasi ARVEPoS › **Monetisasi** › **Langganan**. Profil pembayaran harus sudah aktif.
   Buat satu langganan untuk tiap paket berbayar, dengan **ID produk** `arvepos_` + kode paket dalam huruf kecil
   (mis. `arvepos_basic`, `arvepos_pro`, `arvepos_bisnis`). ID ini bisa diganti di Super Admin › Paket & harga ›
   Jual paket di aplikasi Play Store; isinya harus sama persis dengan di Play Console. Di tiap langganan buat base plan
   perpanjangan otomatis, mis. `bulanan` (1 bulan) dan `tahunan` (1 tahun), isi harganya, lalu aktifkan.
2. **Google Cloud Console**: aktifkan **Google Play Android Developer API**, buat **akun layanan**, lalu buat
   kunci JSON untuknya.
3. **Play Console** › **Pengguna dan izin** › undang email akun layanan itu, beri izin untuk aplikasi ARVEPoS:
   melihat data keuangan dan mengelola pesanan dan langganan.
4. Di server, ubah file JSON jadi base64 satu baris (`base64 -w0 kunci.json`), isi
   `GOOGLE_PLAY_SERVICE_ACCOUNT_JSON`, lalu deploy ulang / Restart. Jangan commit atau kirim kunci ini lewat chat.
5. Unggah AAB versi baru ke Play, tambahkan akun Gmail penguji di **Setelan** › **Pengujian lisensi**, lalu coba
   beli. Pembelian penguji tidak ditagih dan diperpanjang tiap beberapa menit; paket tetap ikut aktif di server.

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

### Kasir web

- Daftar produk selalu berupa **grid** di semua jenis usaha. Tab **Terlaris** berisi 24 produk paling sering terjual
  30 hari terakhir per toko. Hasilnya disimpan di memori 10 menit supaya membuka kasir tetap ringan.
- Total dan tombol **Bayar** selalu terlihat. Di HP keranjang menjadi bilah di bawah layar.
- Isian tengah mengikuti jenis usaha: meja dan nama (kafe), nomor polisi dan montir (bengkel), waktu selesai dan bayar
  saat ambil (laundry), kapster dan nomor antrean (salon), resep dan kedaluwarsa (apotek), pengiriman dan tempo (grosir).
- QRIS bisa dicatat lewat GoPay, OVO, DANA, atau ShopeePay; kartu dan transfer lewat bank. Semuanya **boleh kosong**, dan
  hanya catatan: tidak ada pemeriksaan ke bank atau dompet digital.
- **Pesanan dari** (WhatsApp, GoFood, GrabFood, ShopeeFood) tampil setelah dinyalakan di Pengaturan › Aturan kasir.
- Laporan merinci metode bayar per dompet/bank dan per asal pesanan.
- Kolom baru di `sales`: `order_source`, `table_no`, `order_name`, `note`, `ready_at` (SQLite `0040_pos_notes.sql`, Postgres
  `0011.sql`). Semuanya boleh kosong, ditambah otomatis saat server dinyalakan, dan data lama tidak diubah.
- API `/api/v1` menerima isian baru secara opsional: `orderSource` (`WHATSAPP`, `GOFOOD`, `GRABFOOD`, `SHOPEEFOOD`), `tableNo`,
  `orderName`, `note`, `readyAt` (`YYYY-MM-DDTHH:MM`, WIB), dan `orderStatus`. APK lama yang tidak mengirimnya tetap diterima.

### Pengiriman barang

- Di kasir (toko grosir/bangunan, atau lewat **+ Kirim** di jenis usaha lain) pilih **Diantar**, lalu isi alamat, ongkir,
  tanggal antar, sopir, penerima, dan HP-nya. Hanya alamat yang wajib.
- **Ongkir** ditambahkan ke total setelah diskon dan pajak, tidak menghasilkan poin, dan tidak ikut dikembalikan saat retur.
  Laba kotor di Laporan tidak menghitung ongkir; jumlahnya tampil di bawah Omzet.
- Menu **Pengiriman** (`/pengiriman`) berisi antaran hari ini (termasuk yang terlambat dan tanpa tanggal), yang nanti, dan yang
  sudah sampai. Status: belum dikirim, di jalan, sampai, dan bisa mundur satu langkah bila salah tekan.
- **Kirim sebagian** memecah kiriman yang belum berangkat menjadi dua, jadi jumlah semua kiriman selalu sama dengan notanya. Tiap
  kiriman punya surat jalan sendiri tanpa harga.
- Kasir dan staf gudang boleh mengurus pengiriman. Gudang tidak melihat nota dan sisa tagihan.
- Nota yang dibatalkan ikut membatalkan kirimannya. Retur memotong kiriman yang belum berangkat.
- Tabel `deliveries` dan `delivery_items` serta kolom `sales.delivery_fee` (SQLite `0041_deliveries.sql`, Postgres `0012.sql`)
  dibuat otomatis saat server dinyalakan. Data lama tidak diubah.
- API `/api/v1/sales` menerima `deliveryFee`, `deliveryDate` (`YYYY-MM-DD`), `deliveryDriver`, `deliveryRecipient`, `deliveryPhone`,
  dan `deliveryNote`, semuanya opsional. APK lama yang hanya mengirim `deliveryAddress` tetap tercatat sebagai kiriman tanpa
  tanggal. Halaman Pengiriman baru ada di web.

Bila aplikasi menampilkan **Pembelian tidak ditemukan di Google Play (kode …)**, cari baris
`[play] Google menolak token pembelian` di log server. `applicationNotFound` atau
`purchaseTokenDoesNotMatchPackageName` berarti `GOOGLE_PLAY_PACKAGE` salah (bawaan `com.arvepos.pos`) atau akun
layanannya dari akun Play Console lain.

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
- GitHub Actions (`.github/workflows/keamanan.yml`) berjalan di setiap PR, setiap push ke `main`, dan setiap Senin: `govulncheck` untuk pustaka Go, `npm audit` untuk pustaka web, build web, dan `go test ./...` (termasuk uji pengaman Supabase di PostgreSQL sementara).
- Unggah gambar dibatasi 1000 per folder toko per hari, selain batas per alamat IP.
- Logo di halaman masuk, daftar, lupa/reset password, dan verifikasi email menuju halaman utama (`/`).
- Aplikasi HP (versi Google Play) tidak diarahkan ke pembayaran di luar Google Play. Permintaan dari aplikasi dikenali dari token perangkat (`Authorization: Bearer`) atau header `X-App-Build`:
  - Pesan batas paket dikirim tanpa ajakan "Naikkan paket di menu Langganan" (mis. cukup "Varian produk ... tidak termasuk paket Basic."). Web tetap menampilkan pesan lengkap.
  - Daftar notifikasi untuk aplikasi (`GET /api/v1/data/notifications`) tanpa kalimat ajakan memperpanjang atau memilih paket. Pengingat "Langganan berakhir 3 hari lagi" tetap menyebut tanggal berakhir dan akibatnya, tapi kalimat "Perpanjang di menu Langganan …" dibuang; begitu juga "Pilih paket …" dan "Berlangganan kapan saja …" di pengingat trial. Notifikasi push memang hanya berisi kalimat pertama (status dan tanggal). Web dan email tetap memakai teks lengkap.
  - Panduan (`GET /api/v1/data/guide`) untuk versi Play Store (`X-App-Store: play`): artikel `langganan` diganti teks tanpa harga dan cara bayar, dan kalimat ajakan membeli paket di artikel lain dibuang (`internal/core/play_guide.go`). Web dan APK unduhan tetap lengkap.
  - Asisten AI (`/api/v1/ai/chat`) untuk versi Play Store: model tidak diberi daftar harga paket, tanya-jawab halaman utama, maupun info tambahan pengelola, memakai panduan versi Play, dan dilarang membahas harga atau cara bayar (bila ditanya harga, jawabannya "harga paket ada di tombol Langganan"). Jawaban lama (dari web) yang menyebut harga paket tidak ditampilkan.
  - `POST /api/v1/billing/checkout` dari aplikasi versi Google Play ditolak (403 `not_available_in_app`, "Pembelian paket tidak tersedia di aplikasi."), jadi aplikasi Play tidak bisa membuat tagihan pembayaran untuk paket. Versi Play dikenali dari header **`X-App-Store: play`**, yang wajib dikirim build Play Store (`PLAY_STORE=true`) mulai rilis berikutnya. APK unduhan web memakai nomor `X-App-Build` yang sama tapi tidak mengirim header ini, jadi tombol Bayar di APK web tetap jalan. Checkout paket lewat web dan callback gateway tidak terpengaruh.
- Program bantu cetak Windows (`cmd/cetak-windows`, `arvepos-cetak.exe`) tidak ditawarkan di halaman nota, karena file `.exe` tanpa tanda tangan digital sering diperingatkan Windows/antivirus. Toko memakai cetak lewat browser atau USB. Bila ada toko yang butuh, kirim file-nya langsung (masih bisa diunduh dari `/unduh/cetak-windows` bila file ada di `DOWNLOAD_DIR`); bagian "Windows: ARVEPoS Cetak" di halaman nota muncul sendiri begitu programnya berjalan.

## Repo

`https://github.com/Ardiputra614/arvepos` (branch `main`)
