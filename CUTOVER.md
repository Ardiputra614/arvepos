# Pindah dari Next.js ke Go + React (cutover) dan cara kembali (rollback)

Versi Go memakai **database SQLite yang sama**, **migrasi yang sama** (sampai `0025_ai_chat`, ditambah `0026_product_deleted` dan `0027_push_devices`),
dan **`/api/v1` yang sama**, jadi APK 1.5.14 yang sudah terpasang tidak perlu diperbarui. Karena itu pindah dan kembali
cukup dengan mengganti proses yang membuka file database — data tidak perlu dikonversi.

## 1. Yang sudah diuji sebelum rilis

| Area | Cara uji | Hasil |
|---|---|---|
| API aplikasi HP (`/api/v1`) | 10 suite paritas: login, penjualan online/offline, retur, void, struk 58/80 mm (byte per byte), antrean, topup, laporan, catatan, aksi, data | 0 beda dengan Next |
| Halaman web | Tangkapan layar Next vs Go, semua halaman aplikasi, admin, publik, login/daftar | 0% beda piksel (beranda hanya beda frame animasi) |
| Aksi web, AI, export CSV, antrean publik | Suite paritas + isi database setelah tiap aksi | 0 beda (kecuali angka latensi "x ms" di tes AI) |
| SEO halaman publik | title, description, canonical, OG/Twitter, JSON-LD harga | 0 beda |
| Keamanan lintas-tenant | Owner usaha lain mencoba membaca/mengubah transaksi, produk, catatan, perangkat, antrean, struk, export | 0 bocor, data korban tidak berubah |
| Tugas berkala | Job langganan (pengingat, turun paket, hapus usaha tak aktif) pada salinan DB yang sama | Notifikasi, status, log hapus identik |
| Backup | Backup Go dibuka oleh Next dan sebaliknya; kunci salah ditolak | Kompatibel |

Belum diuji di sini (perlu perangkat sungguhan, lihat langkah 4): APK 1.5.14 di HP fisik terhubung ke server Go,
printer Bluetooth, dan callback iPaymu/VIP-Reseller dari internet.

## 2. Build

```sh
cd web && npm ci && npm run build      # hasil di web/dist, ditanam ke binary
cd .. && go build -o pos ./cmd/pos     # satu file: server + web + tugas berkala + perintah
```

Untuk server Linux dari mesin lain: `GOOS=linux GOARCH=amd64 go build -o pos ./cmd/pos`.

## 3. Konfigurasi

Pakai **`.env` yang sama** dengan versi Next (disalin, jangan diketik ulang). Semua variabel yang dibaca Next juga
dibaca Go. Daftar lengkap ada di `.env.example`, tata cara setup (termasuk ARVEDEPLOY) di `README.md`.
Tambahan opsional:

- `PORT` — port server (bawaan `3000`).
- `HOST` — alamat yang didengarkan. **Isi `127.0.0.1`** bila server ada di belakang nginx di mesin yang sama, supaya
  port 3000 tidak bisa diakses langsung dari internet (melewati nginx berarti batas percobaan login bisa diakali
  lewat header X-Forwarded-For palsu). Kosong = semua alamat.
- `DISABLE_SUBSCRIPTION_JOBS=1` — matikan tugas berkala di proses ini. **Hanya satu proses** yang boleh menjalankan
  tugas berkala; jangan jalankan Next dan Go bersamaan pada database yang sama.

Ganti jadwal cron:

| Sebelumnya | Sekarang |
|---|---|
| `npm run backup` | `./pos backup` |
| `npm run backup:decrypt -- a.enc b.db` | `./pos backup-decrypt a.enc b.db` |
| `npm run jobs` | `./pos jobs` (biasanya tidak perlu: server menjalankannya tiap jam) |
| `npm run superadmin -- email "Nama"` | `./pos superadmin email "Nama"` |
| `npm run reset-password -- email` | `./pos reset-password email` |

Password untuk `superadmin`/`reset-password` dibaca dari `SUPERADMIN_PASSWORD`/`RESET_PASSWORD` atau ditanyakan
tanpa ditampilkan — jangan ketik password di argumen perintah.

## 4. Uji di staging dulu (wajib)

1. Salin backup terbaru produksi ke server staging; jalankan `./pos` dengan `.env` staging
   (`APP_URL` staging, kunci iPaymu/VIP **sandbox**).
2. Cek di browser: login owner & kasir, transaksi kasir (tunai + QRIS), cetak struk, laporan, antrean + layar TV
   (nomor berubah tanpa refresh), halaman `/`, `/harga`, `/panduan`.
3. Pasang APK 1.5.14 di HP, arahkan ke server staging: login, transaksi online, **matikan internet → transaksi
   offline → nyalakan → tersinkron**, cetak struk Bluetooth, ambil/panggil antrean.
4. Bayar langganan sandbox → paket aktif (callback iPaymu sampai ke server Go).

## 5. Cutover di produksi (± 5 menit henti)

1. Umumkan jam pemeliharaan (pilih jam sepi).
2. `npm run backup` di versi Next (atau salin file DB saat aplikasi berhenti). Simpan juga `data/downloads/` dan
   folder upload bila memakai upload lokal.
3. Hentikan proses Next (pm2/systemd).
4. Jalankan `./pos` dengan `.env` dan `DATABASE_URL` yang sama, di port yang dipakai reverse proxy
   (atau ubah port di nginx/Caddy). Contoh systemd:
   ```ini
   [Service]
   WorkingDirectory=/opt/pos
   ExecStart=/opt/pos/pos
   Restart=always
   ```
5. Cek cepat: `curl -s https://arvepos.com/api/health`, buka `/login`, login owner, satu transaksi uji lalu void,
   buka aplikasi HP (sesi lama tetap berlaku — token tidak berubah).
6. Pantau log 30 menit pertama: galat 5xx, `[langganan]`, `[ipaymu]`, `[topup]`.

Sesi web dan token aplikasi tetap berlaku karena `SESSION_SECRET` dan tabel token sama.

## 5a. Perubahan setelah migrasi (November 2026)

- Migrasi `0026_product_deleted` menambah kolom `products.deleted_at` (dan indeks). Berjalan otomatis saat `./pos` pertama
  kali dibuka; file SQL yang sama juga ada di folder `drizzle/` versi Next.
- Produk bisa dihapus (lunak): hilang dari daftar, kasir, dan katalog HP; riwayat penjualan tetap; SKU bisa dipakai lagi.
- Kategori bisa diubah dan dihapus (produknya menjadi tanpa kategori).
- Daftar produk diurutkan dari yang terbaru dan diberi nomor.
- Kasir: pembayaran kartu/transfer wajib diisi bank dan referensi (web dan API). Transaksi **offline** dari HP tetap
  diterima walau kosong. APK 1.5.14 masih menampilkan isian itu sebagai opsional; bila dikosongkan saat online, server
  menolak dengan pesan yang jelas dan kasir cukup mengisinya.
- Upload gambar: memperbaiki tombol upload di web yang diam tanpa hasil, gambar diperkecil sebelum ke Cloudinary,
  dan thumbnail memakai versi kecil Cloudinary.

- Laporan dan dashboard: laba kotor = omzet bersih (setelah retur) − HPP bersih (HPP barang retur dikembalikan).
  Kolom Retur ada di tabel laporan dan CSV; kartu dashboard menjadi "Omzet bersih hari ini"; produk terlaris dikurangi
  barang yang diretur. Laporan periode lama yang berisi retur ikut terkoreksi (angkanya bisa sedikit lebih kecil dari Next).
- Tagihan iPaymu (langganan dan isi saldo) dianggap kedaluwarsa tepat 24 jam setelah dibuat: peringatan hilang sendiri,
  tautan bayar tidak ditawarkan lagi, dan pembayaran yang telat terkonfirmasi tetap dicek sampai 48 jam.
- Peringatan merah untuk Owner/Admin selama `IPAYMU_ENV` belum `production` (tautan bayar masih sandbox).
- Asisten AI: tombol ikon saja. Semua peran bisa bertanya, tapi data laporan hanya diberikan ke peran yang boleh melihat
  laporan (Owner, Admin, Manager); kasir dan gudang mendapat jawaban bahwa data itu bukan untuk perannya.
- Form: isian tidak hilang saat simpan gagal; pesan error berbahasa Indonesia tampil di dekat tombol Simpan; harga jual
  kosong ditolak (sebelumnya tersimpan sebagai Rp 0).
- Halaman tidak lagi bisa macet di "Memuat…": gangguan koneksi dicoba ulang otomatis, lalu tampil pesan + tombol Coba lagi.
- Endpoint baru untuk aplikasi HP (tambahan, tidak mengubah endpoint lama): `GET /api/v1/app/page/:nama` dan
  `POST /api/v1/app/action/:nama` memanggil halaman/aksi web yang sama (daftar putih: pengaturan fitur, logo struk,
  hapus data contoh, saldo topup isi/tarik/batal/untung, pengaturan antrean, data pelanggan), serta
  `POST /api/v1/me/password` untuk ganti password (HP yang dipakai tetap masuk, perangkat lain dikeluarkan).
  Izin peran sama dengan web. Next tidak punya endpoint ini: APK 1.5.15 ke server Next hanya kehilangan layar-layar baru itu.
- APK 1.5.15: menu samping punya Keluar dan Ganti password; layar Fitur & struk, Saldo topup, Pengaturan antrean;
  pelanggan menampilkan kunjungan dan total belanja; kartu/transfer wajib bank + referensi; omzet bersih setelah retur.

- Realtime antrean (layar TV ↔ halaman antrean kasir ↔ aplikasi HP): server mengirim padding 2 KB di awal aliran,
  ping sebagai event tiap 15 detik, dan `Content-Encoding: identity` supaya proxy tidak menahan/mengompres sinyal.
  Bila sinyal tetap tertahan, layar TV dan halaman antrean memuat ulang sendiri tiap 3–4 detik sampai realtime pulih.
  APK 1.5.16 ikut mendengarkan sinyal yang sama (sebelumnya hanya memuat ulang tiap 6 detik).

## 5b. Perubahan 6 November 2026

- **Stabilitas server:** pustaka SQLite (wazero) dinaikkan dari v1.8.2 ke v1.9.0. Versi lama sesekali membuat server
  berhenti mendadak di Go 1.24 ("split stack overflow") saat banyak permintaan bersamaan. Di uji beban, versi lama crash
  1 dari 3 kali; versi baru 0 dari 6. Bila server produksi pernah "mati sendiri lalu hidup lagi", ini penyebabnya.
- **Banyak kasir membayar bersamaan:** sebelumnya, saat ±30 transaksi masuk di detik yang sama, transaksi bisa
  macet sampai 10 detik lalu gagal ("Transaksi gagal disimpan"), karena semua koneksi database habis dipakai
  menunggu kunci tulis. Sekarang transaksi tulis bergiliran di server (tanpa memegang koneksi) dan koneksi baca
  ditambah. Uji di mesin 2 vCPU: 200 kasir bersamaan 0 gagal; ±200–340 transaksi/detik tanpa beban baca,
  ±50–70 transaksi/detik saat dashboard dibuka terus-menerus bersamaan.
- **Migrasi `0027_push_devices`:** tabel `push_devices` (HP/browser penerima notifikasi) dan `push_sent` (catatan
  kiriman terjadwal). Berjalan otomatis; file SQL yang sama ada di `drizzle/` versi Next (Next mengabaikannya).
- **Push notifikasi** (aplikasi HP lewat Firebase, browser Super Admin lewat Web Push). Lihat 5c untuk cara mengaktifkan.
- **Kontak:** Super Admin › Kontak (WhatsApp, telepon, email, alamat, Google Maps, jam layanan, Instagram, TikTok,
  YouTube, Facebook). Isinya sama dengan bagian Kontak halaman utama. Tampil di halaman baru `/kontak` (masuk sitemap,
  dengan JSON-LD Organization), tautan Kontak di footer halaman publik, menu "Hubungi kami" di aplikasi web dan HP.
  API tanpa login untuk aplikasi: `GET /api/v1/contact`.
- **Web lebih cepat saat pindah halaman:** data halaman disimpan sementara di browser dan langsung tampil saat dibuka
  lagi (lalu diperbarui diam-diam); tautan menu memuat kode + data saat disorot/disentuh; setelah login, kode semua
  halaman dan data menu samping dimuat di latar. Dengan latensi 200 ms: halaman tampil ±50–100 ms (sebelumnya 250–960 ms).
- **Pintasan keyboard kasir** dikelompokkan: F1–F4 (bantuan, cari, scan, pelanggan), F6–F9 (diskon, uang diterima,
  uang pas, **Bayar**), Alt+1–4 metode bayar. Papan antrean: angka **1–6** berurutan (panggil, panggil ulang, mulai,
  selesai, lewati, ambil nomor); huruf lama tetap jalan. Penanda tombol tampil di layar komputer.
  Catatan: bila Panduan pernah diedit lewat Editor panduan, artikel "Tombol pintas keyboard" yang tersimpan tidak
  berubah otomatis; kembalikan artikel itu ke bawaan atau sesuaikan teksnya.
- Perintah baru: `./pos vapid-keys` (membuat kunci Web Push) dan `./pos weekly-recap [--kirim]` (melihat/mengirim rekap
  mingguan Super Admin untuk minggu lalu).

- **Nama paket aplikasi HP diganti** dari `id.kasirku.kasir_app` menjadi `com.arvepos.pos` (APK 1.5.18), sesuai
  domain arvepos.com, sebelum terbit di Play Store dan sebelum Firebase didaftarkan. Android menganggapnya aplikasi
  baru: APK 1.5.18 **tidak menimpa** versi lama. Di setiap HP: pastikan transaksi offline di aplikasi lama sudah
  terkirim (status sinkron di Perangkat & printer), pasang 1.5.18, login, sambungkan printer lagi, lalu hapus
  aplikasi lama. Server tetap melayani versi lama, jadi peralihan bisa bertahap.

## 5d. Merek ARVEPoS dan daftar toko dari aplikasi (6 Nov 2026)

- Warna utama web: biru #0066FF dan navy #0B223D (sebelumnya hijau). Tema landing "Segar" dan "Malam" ikut biru.
  Kalau di Super Admin → Halaman utama pernah diisi warna aksen sendiri, warna itu tetap dipakai; kosongkan supaya ikut biru.
- Nama merek bawaan sekarang "ARVEPoS". Kalau Super Admin sudah mengisi nama atau logo merek, isian itu tetap dipakai.
  Tanpa logo, web memakai tanda "A" di /brand/arvepos-mark.png.
- Favicon, ikon 192/512, apple-touch-icon dan theme-color baru di web/public. Ikon notifikasi web memakai /brand/icon-192.png.
- APK 1.5.19 (com.arvepos.pos): ikon baru, tema biru, nama "ARVEPoS", dan menu "Daftar toko baru" di halaman masuk.
  Server menyediakan GET/POST /api/v1/auth/register (aturan sama dengan daftar di web, batas 5 per jam per IP).

## 5h. Alamat toko lengkap wajib saat daftar (6 Nov 2026, APK 1.5.23)

- Migrasi **0029_store_region** (juga di pos-saas/drizzle): tenants.province_code, regency_code, district_code.
- Daftar toko (web /register dan aplikasi HP) wajib: alamat jalan, provinsi, kabupaten/kota, kecamatan (dipilih
  berjenjang, kecamatan harus di kab/kota itu), dan nomor HP/WhatsApp toko (08…/62…/+62…).
- Data wilayah tertanam di server: internal/core/wilayah.json dari idn-area-data 4.0.1 (ODbL 1.0, lihat
  internal/core/WILAYAH-NOTICE.txt). API publik: GET /api/regions?parent= dan /api/v1/regions?parent=.
- Toko lama tanpa wilayah: Owner/Admin melihat pengingat "Lengkapi alamat toko" di web dan aplikasi. Pengaturan toko versi baru
  mewajibkan alamat lengkap; aplikasi versi lama tetap bisa menyimpan pengaturan tanpa wilayah.
- Aplikasi HP versi lama (sebelum 1.5.23) tidak bisa daftar toko baru karena belum mengirim alamat; minta pengguna memperbarui.

## 5g. Kasir boleh atur stok, ucapan struk, tampilan HP (6 Nov 2026, APK 1.5.23)

- Pengaturan baru di Fitur toko: "Kasir boleh atur stok" (feature_settings.cashierStock, bawaan mati). Bila menyala, peran Kasir
  mendapat izin stock.manage (menu Stok, barang masuk, koreksi, stock opname); dicek di core.UserCan untuk API, halaman, dan menu.
- Struk tanpa "Teks bawah struk" kini mencetak "Terima kasih sudah berbelanja" (server, aplikasi HP, dan web sama).
- Web di HP: halaman Operasional tidak lagi melebar; banner trial/tagihan rapi di layar sempit.
- Aplikasi HP: lembar keranjang naik di atas keyboard (isian kartu/transfer tidak tertutup).

## 5f. Shift lengkap, biaya layanan, retur cepat (6 Nov 2026, APK 1.5.22)

- Migrasi baru **0028_service_cash** (juga disalin ke pos-saas/drizzle, jadi versi Next tetap bisa membuka database yang sama):
  kolom tenants.service_rate dan service_label, sales.service_charge, tabel cash_movements. Berjalan otomatis saat server mulai.
- Biaya layanan (Pengaturan toko): service = (subtotal - diskon) x %, pajak = (harga + service) x %. Rumus sama di server
  (core.ServiceAndTax), kasir web, dan aplikasi HP (termasuk offline). Nilai 0 = perilaku lama.
- Shift: POST /api/v1/shifts/cash (kas masuk/keluar), GET /api/v1/shifts/:id/report (id "current" = shift berjalan; berisi
  escposBase64 untuk dicetak), GET /api/shift-report/:id untuk web. Uang yang diharapkan = modal + tunai - retur tunai + kas masuk - kas keluar.
- Retur: alasan cepat dan Pilih semua (web dan aplikasi). Server tidak berubah.

## 5e. Play Store, hapus akun, struk lebih tipis (6 Nov 2026, APK 1.5.20)

- **Penting:** server 1.5.19 (paket sebelumnya) tidak memasang judul dan meta SEO karena penanda judul di
  web/index.html ikut terganti. Sudah diperbaiki dan dijaga tes (TestIndexTitlePlaceholder). Pakai server ini.
- Hapus akun (syarat Google Play): halaman publik /hapus-akun (masuk dulu, ketik ulang password), menu
  "Hapus akun" di aplikasi, API POST /api/v1/account/delete-request dan /api/web/account/delete-request.
  Permintaan dicatat di audit (ACCOUNT_DELETE_REQUEST), Super Admin dikabari (notifikasi, push, email),
  pemohon dapat email tanda terima. Penghapusan tetap dikerjakan Super Admin. Batas 3 permintaan per hari per akun.
- Masuk dengan ?next=/jalur kembali ke halaman itu setelah login (hanya jalur di situs sendiri).
- Push pengingat langganan hanya berisi kalimat status (tanpa ajakan bayar), aman untuk aplikasi versi Play Store.
- Struk: GET /api/receipt/:id?density=1|2 untuk tulisan lebih tipis (pilihan di tombol Cetak Bluetooth);
  cetak lewat browser kini mencetak struk sebagai gambar hitam-putih selebar titik printer (web/src/lib/escpos-image.ts,
  dari byte ESC/POS yang sama), jadi huruf tajam tanpa bayangan; bila gagal, kembali ke cetak teks hitam murni. APK punya pilihan Ketebalan tulisan dan logo Halus.
- Panduan rilis Play Store: aplikasi-hp/PANDUAN-PLAY-STORE.md.

## 5c. Mengaktifkan push notifikasi

Tanpa pengaturan ini semua fitur lain tetap jalan; layar Notifikasi di HP hanya menulis "belum diaktifkan di server".

**Aplikasi HP (Firebase Cloud Messaging, gratis):**

1. Buka https://console.firebase.google.com → Tambah project (Google Analytics boleh dimatikan).
2. Di project: Tambah aplikasi → Android → nama paket `com.arvepos.pos` → Daftar → unduh
   `google-services.json` (tidak perlu dimasukkan ke APK).
3. Setelan project › Akun layanan → Buat kunci pribadi baru (file JSON, **rahasia**).
   Taruh kedua file di server (mis. folder `rahasia/`, izin 600) lalu di `.env`:
   `FIREBASE_GOOGLE_SERVICES_FILE=/path/google-services.json` dan
   `FCM_SERVICE_ACCOUNT_FILE=/path/firebase-akun-layanan.json`. Cek dengan `./pos push-check`.
   (Alternatif: isi `FIREBASE_API_KEY`, `FIREBASE_APP_ID`, `FIREBASE_SENDER_ID` langsung.)
   Langkah lengkap dan pemecahan masalah: `PANDUAN-NOTIFIKASI.md`.
4. Jalankan ulang `./pos`. Di HP: menu samping › Notifikasi HP › Kirim tes.

**Browser Super Admin (Web Push, tanpa akun apa pun):**

1. `./pos vapid-keys` → salin dua baris `VAPID_PUBLIC_KEY=…` dan `VAPID_PRIVATE_KEY=…` ke `.env`.
   Opsional `VAPID_SUBJECT=mailto:email-kamu` (bawaan: APP_URL).
2. Jalankan ulang `./pos`, buka Super Admin › Kelola toko › kartu "Notifikasi di HP/laptop" › Aktifkan notifikasi
   (ulangi di setiap browser/HP yang ingin menerima). Kunci VAPID jangan diganti-ganti: browser yang sudah aktif
   harus diaktifkan ulang bila kunci berubah.

**Yang dikirim:**

| Jenis | Penerima | Kapan |
|---|---|---|
| Antrean | Owner, Admin, Manager, Kasir | Pelanggan ambil nomor online |
| Pembayaran & saldo | Owner, Admin (hasil topup juga Kasir) | Langganan/isi saldo lunas, penarikan diproses/ditolak, topup berhasil/gagal, saldo topup < Rp 50.000 (maks. 1×/hari) |
| Info toko | Owner, Admin, Manager | Ringkasan penjualan harian 21.00 WIB, pengingat trial/langganan, pengumuman Super Admin |
| Stok menipis | Owner, Admin, Manager, Gudang | Produk/bahan baru saja mencapai stok minimum (sekali, tidak berulang tiap transaksi) |
| Pengguna baru, Langganan, Rekap mingguan, Operasional | Super Admin (browser) | Pendaftaran usaha baru; tagihan lunas; Senin 08.00 WIB; penarikan saldo & saldo VIP-Reseller |

Setiap HP/browser bisa mematikan jenis tertentu. Logout, token dicabut, password diganti, atau aplikasi dihapus
→ HP itu otomatis berhenti menerima.

### Reverse proxy untuk realtime

Supaya perubahan antrean sampai dalam < 1 detik (bukan 3–4 detik cadangan), aliran `/events` jangan di-buffer.
Contoh nginx (taruh sebelum `location /` biasa):

```nginx
location ~ /events$ {
    proxy_pass http://127.0.0.1:3000;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_buffering off;
    proxy_cache off;
    gzip off;
    proxy_read_timeout 1h;
}
```

Bila memakai Cloudflare: jangan aktifkan Rocket Loader/"Cache Everything" untuk `/api/*`.

## 6. Rollback (kembali ke Next)

Kolom baru dari migrasi `0026` diabaikan oleh Next, jadi rollback tetap hanya mengganti proses
(catatan: produk yang dihapus di versi Go akan terlihat lagi di Next sebagai produk **nonaktif**):

1. Hentikan `./pos`.
2. Jalankan lagi proses Next dengan `.env` yang sama.
3. Data yang dibuat selama Go berjalan tetap ada dan terbaca oleh Next.

Pulihkan dari backup (langkah 2 cutover) **hanya** bila data rusak — memulihkan backup membuang transaksi setelah
backup dibuat.

## 7. Menjalankan uji paritas lagi

Folder `parity/` (terpisah dari kode aplikasi) berisi skrip yang menjalankan Next (3120) dan Go (3121) pada salinan
database yang sama lalu membandingkan respons dan isi database:

```sh
./fresh.sh && python3 compare_sales.py          # satu suite
./fresh.sh && python3 security_tenant.py        # uji lintas-tenant
NODE_PATH=$(npm root -g) node shot.js - / /harga && python3 pixdiff.py   # tangkapan layar
```
