import { z } from "zod";
import { POS_SHORTCUTS, QUEUE_SHORTCUTS, RECEIPT_SHORTCUTS, shortcutGuideText } from "@/lib/shortcuts";

// Isi halaman Panduan (/panduan). Disimpan sebagai satu JSON di platform_settings (key "guide")
// dan diatur Super Admin di /admin/guide. File ini dipakai server dan editor di browser.
//
// Format isi artikel (sengaja sederhana, tanpa HTML):
//   ## Subjudul
//   1. Langkah bernomor
//   - Poin
//   > Tips atau catatan penting
//   **tebal** di dalam kalimat
//   Baris kosong memisahkan paragraf.

export const GUIDE_ROLES = ["OWNER", "ADMIN", "MANAGER", "CASHIER", "WAREHOUSE", "SUPERADMIN"] as const;
export type GuideRole = (typeof GUIDE_ROLES)[number];
export const GUIDE_ROLE_LABEL: Record<GuideRole, string> = { OWNER: "Owner", ADMIN: "Admin", MANAGER: "Manager", CASHIER: "Kasir", WAREHOUSE: "Gudang", SUPERADMIN: "Super Admin" };

export const GUIDE_TYPES = ["UMUM", "RETAIL", "GROSIR", "APOTEK", "CAFE", "BENGKEL", "LAUNDRY", "SALON", "ANTREAN"] as const;
export type GuideType = (typeof GUIDE_TYPES)[number];
export const GUIDE_TYPE_LABEL: Record<GuideType, string> = { UMUM: "Umum", RETAIL: "Retail", GROSIR: "Grosir", APOTEK: "Apotek", CAFE: "Kafe", BENGKEL: "Bengkel", LAUNDRY: "Laundry", SALON: "Barber/salon", ANTREAN: "Antrean saja" };

const text = (max: number) => z.string().trim().max(max);

export const articleSchema = z.object({
  slug: z
    .string()
    .trim()
    .min(2, "Alamat artikel minimal 2 karakter.")
    .max(60)
    .regex(/^[a-z0-9]+(?:-[a-z0-9]+)*$/, "Alamat artikel hanya huruf kecil, angka, dan tanda hubung."),
  category: text(40).min(1, "Kategori artikel wajib diisi."),
  title: text(90).min(3, "Judul artikel wajib diisi."),
  summary: text(200),
  body: text(12000),
  image: text(500),
  /** Kosong = untuk semua peran. */
  roles: z.array(z.enum(GUIDE_ROLES)).max(GUIDE_ROLES.length),
  /** Kosong = untuk semua jenis usaha. */
  businessTypes: z.array(z.enum(GUIDE_TYPES)).max(GUIDE_TYPES.length),
});
export type GuideArticle = z.infer<typeof articleSchema>;

export const guideSchema = z.object({
  title: text(80).min(2),
  intro: text(400),
  articles: z.array(articleSchema).max(120),
  /** Artikel bawaan yang sudah pernah dilihat editor (artikel bawaan baru di luar daftar ini ditambahkan otomatis). */
  seenDefaults: z.array(z.string().max(60)).max(400).optional(),
});
export type GuideContent = z.infer<typeof guideSchema>;

export function slugify(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60)
    .replace(/-+$/g, "");
}

// Usaha "antrean saja" tidak berjualan: artikel umum yang tampil hanya dari kategori ini.
const QUEUE_ONLY_CATEGORIES = ["Mulai", "Antrean", "Tim & cabang", "Pengaturan & langganan"];

/** Artikel khusus Super Admin (peran hanya "Super Admin") tidak tampil untuk toko maupun pengunjung. */
export function isAdminOnly(a: Pick<GuideArticle, "roles">): boolean {
  return a.roles.length > 0 && a.roles.every((r) => r === "SUPERADMIN");
}
export function visibleTo(a: Pick<GuideArticle, "roles">, role: string | null): boolean {
  return !isAdminOnly(a) || role === "SUPERADMIN";
}

// Artikel relevan untuk peran dan jenis usaha tertentu. Super Admin dan pengunjung melihat semua.
export function relevantFor(a: GuideArticle, role: string | null, businessType: string | null): boolean {
  if (!visibleTo(a, role)) return false;
  if (role === "SUPERADMIN") return true;
  const roleOk = !role || a.roles.length === 0 || (a.roles as string[]).includes(role);
  const typeOk = !businessType || (a.businessTypes as string[]).includes(businessType) || (a.businessTypes.length === 0 && (businessType !== "ANTREAN" || QUEUE_ONLY_CATEGORIES.includes(a.category)));
  return roleOk && typeOk;
}

const POS: GuideRole[] = ["OWNER", "ADMIN", "MANAGER", "CASHIER"];
const LEADS: GuideRole[] = ["OWNER", "ADMIN", "MANAGER"];
const STOCK: GuideRole[] = ["OWNER", "ADMIN", "MANAGER", "WAREHOUSE"];
const SA: GuideRole[] = ["SUPERADMIN"];
const a = (x: Omit<GuideArticle, "image" | "roles" | "businessTypes"> & Partial<GuideArticle>): GuideArticle => ({ image: "", roles: [], businessTypes: [], ...x });

/** Artikel bawaan yang ditambahkan setelah editor panduan ada: muncul juga di panduan yang sudah pernah disimpan Super Admin. */
export const ADDED_DEFAULT_SLUGS = ["aplikasi-hp", "aplikasi-linux", "logo-struk", "topup", "asisten-ai", "sa-kelola-toko", "sa-pembayaran", "sa-paket-harga", "sa-halaman-utama-panduan", "sa-whatsapp", "sa-topup", "sa-chat-ai", "sa-server-backup", "sa-sosmed", "seo-harga"];

// Isi bawaan: satu artikel per fitur yang ada di aplikasi. `{brand}` diganti nama brand saat ditampilkan.
export const DEFAULT_GUIDE: GuideContent = {
  title: "Panduan {brand}",
  intro: "Cara memakai setiap fitur, langkah demi langkah. Pilih topik atau cari dengan kata kunci.",
  articles: [
    a({
      slug: "memulai",
      category: "Mulai",
      title: "Daftar dan langkah pertama",
      summary: "Membuat akun, memilih jenis usaha, dan menyiapkan toko sampai siap berjualan.",
      roles: ["OWNER"],
      body: `## Daftar akun
1. Buka halaman **Daftar**.
2. Isi nama usaha, namamu, email, dan password (minimal 8 karakter).
3. Pilih **jenis usaha**: Retail, Grosir, Kafe, Laundry, Bengkel, atau Umum.
4. Buka email dan klik tautan verifikasi. Setelah itu kamu bisa masuk.

Akun baru langsung mendapat **trial Pro 14 hari**. Baca **Trial dan langganan Pro** untuk aturan setelah trial.

> Jenis usaha menentukan menu yang tampil dan dikunci setelah daftar. Pilih Umum jika belum yakin, karena semua menu tampil. Jika perlu diganti, hubungi pengelola platform.

## Siapkan toko
1. Buka **Pengaturan**, isi alamat, telepon, dan teks bawah struk. Data ini tampil di struk.
2. Isi **Pajak penjualan (%)** jika memungut pajak. Isi 0 jika tidak.
3. Buka **Kategori** dan buat kategori produk, mis. Minuman, Makanan.
4. Buka **Produk**, lalu **Tambah produk**.
5. Buka **Pengguna** untuk menambah kasir dan staf lain.
6. Buka **Kasir** dan coba satu transaksi.`,
    }),
    a({
      slug: "menu-dan-peran",
      category: "Mulai",
      title: "Mengenal menu dan peran pengguna",
      summary: "Siapa bisa melihat apa, dan cara memakai menu di komputer dan HP.",
      body: `Setiap pengguna punya satu **peran**. Menu di samping hanya menampilkan yang boleh dibuka oleh peran itu.

- **Owner**: pemilik usaha. Semua menu, termasuk cabang, langganan, dan pengguna.
- **Admin**: mengurus toko sehari-hari, pengguna, dan pengaturan.
- **Manager**: kasir, produk, stok, pelanggan, laporan, dan pembatalan transaksi.
- **Kasir**: menu Kasir, riwayat penjualannya sendiri, pelanggan, dan shift kasir.
- **Gudang**: produk dan stok.

## Menu di komputer
Klik **« Tutup menu** untuk menyembunyikan menu supaya layar lebih luas. Klik **☰ Menu** untuk membukanya lagi. Pilihan ini diingat.

## Menu di HP
Ketuk **☰** di kiri atas untuk membuka menu. Menu tertutup sendiri setelah kamu memilih halaman.`,
    }),
    a({
      slug: "akun-dan-password",
      category: "Mulai",
      title: "Lupa password dan keamanan akun",
      summary: "Membuat password baru dan menjaga akun tetap aman.",
      body: `## Lupa password
1. Di halaman **Masuk**, klik **Lupa password**.
2. Masukkan email akunmu.
3. Buka email, klik tautannya, lalu buat password baru.

## Password karyawan
Owner atau Admin bisa membuat password baru untuk karyawan dari menu **Pengguna**.

> Saat password diganti, semua perangkat yang masih masuk dengan password lama otomatis keluar.

- Jangan memakai satu akun bersama-sama. Buat akun untuk setiap karyawan supaya riwayat transaksi jelas.
- Nonaktifkan akun karyawan yang sudah tidak bekerja.

## Ganti password sendiri
1. Klik namamu di menu samping, atau tautan **Akun & password**. Halaman **Akun saya** terbuka.
2. Isi password lama, lalu password baru dua kali (minimal 8 karakter, Super Admin minimal 12).
3. Simpan. Browser ini tetap masuk, sedangkan HP dan browser lain otomatis keluar. Email pemberitahuan dikirim ke alamat akunmu.

> Tidak ada yang berhak meminta password-mu, termasuk CS dan Asisten AI.`,
    }),
    a({
      slug: "transaksi-kasir",
      category: "Kasir",
      title: "Melayani transaksi di Kasir",
      summary: "Dari memilih barang sampai struk keluar.",
      roles: POS,
      body: `1. Buka menu **Kasir**.
2. Cari produk dengan nama, SKU, atau barcode, lalu ketuk produknya. Produk masuk ke keranjang.
3. Ubah jumlah di keranjang jika perlu. Produk dengan stok habis ditandai **Stok habis** dan tidak bisa dipilih.
4. Pilih **Pelanggan** jika pembeli terdaftar. Harga otomatis mengikuti level pelanggan (umum, member, atau grosir).
5. Isi **Diskon (Rp)** jika ada.
6. Pilih metode bayar: Tunai, QRIS, Kartu, atau Transfer.
7. Untuk tunai, isi **Uang diterima**. Kembalian dihitung otomatis.
8. Tekan **Bayar**. Struk langsung tampil dan bisa dicetak.

## Di HP
Keranjang tersimpan di tombol 🛒 di kanan bawah. Angka di tombol menunjukkan jumlah barang. Ketuk untuk membuka keranjang dan membayar.

## Layanan custom
Untuk jasa yang harganya berbeda-beda, tekan **Layanan custom**, isi nama layanan dan harganya, lalu tambahkan ke keranjang.

> Diskon kasir dibatasi maksimal 10% dari subtotal. Diskon lebih besar harus dilakukan Manager, Admin, atau Owner.`,
    }),
    a({
      slug: "tombol-pintas-keyboard",
      category: "Kasir",
      title: "Tombol pintas keyboard (komputer & laptop)",
      summary: "Melayani kasir, mencetak struk, dan memanggil antrean tanpa mouse.",
      roles: POS,
      body: `Di komputer atau laptop, hampir semua pekerjaan kasir bisa dilakukan dengan keyboard. Tekan **F1** (atau **?**) di halaman Kasir, Struk, atau Papan antrean untuk melihat daftar tombol kapan saja.

> Contoh alur cepat: **F2**, ketik nama atau scan barcode, **Enter** (barang masuk keranjang), **F8** (uang pas) atau **F7** lalu ketik uang diterima, **F9** atau **Enter** (bayar), **Ctrl+P** (cetak struk), **Enter** (transaksi baru).

## Kasir
${shortcutGuideText(POS_SHORTCUTS)}

## Halaman struk (setelah bayar)
${shortcutGuideText(RECEIPT_SHORTCUTS)}

## Papan antrean
${shortcutGuideText(QUEUE_SHORTCUTS)}

## Catatan
- Tombol huruf, angka (termasuk 1–6 di papan antrean), **+**, **−**, dan **Delete** tidak jalan saat kursor ada di kotak isian, supaya tidak mengganggu mengetik. Tekan **Esc** dulu untuk keluar dari kotak isian.
- Tombol **F**, **Ctrl+…**, dan **Alt+…** tetap jalan walau kursor di kotak isian.
- Scanner barcode USB/Bluetooth bekerja seperti keyboard: arahkan kursor ke kotak cari (**F2**), lalu scan.
- Untuk cetak tanpa dialog, buka Chrome dengan opsi **--kiosk-printing** dan pilih printer struk sebagai printer bawaan.
- Di Mac, **Ctrl** bisa diganti **⌘**. Di beberapa laptop, tombol F perlu ditekan bersama **Fn**.
- Di HP dan tablet tanpa keyboard, tombol pintas tidak dipakai; semua tetap bisa diketuk seperti biasa.`,
    }),
    a({
      slug: "scan-barcode",
      category: "Kasir",
      title: "Scan barcode",
      summary: "Memakai scanner barcode atau kamera HP.",
      roles: POS,
      body: `## Scanner barcode USB atau Bluetooth
Klik kolom **Scan barcode** di Kasir, lalu scan barang. Scanner bekerja seperti keyboard, jadi produk dengan barcode itu langsung masuk keranjang. Barcode juga bisa diketik manual di kolom yang sama.

## Kamera HP atau tablet
1. Tekan **Scan barcode** di Kasir.
2. Izinkan akses kamera saat diminta.
3. Arahkan kamera ke barcode sampai terbaca. Produk langsung masuk keranjang.

> Scan kamera membutuhkan browser yang mendukung pembaca barcode, seperti Chrome di Android. Jika tidak didukung, ketik barcode secara manual.

Barcode diisi di form produk. Satu barcode hanya untuk satu produk.`,
    }),
    a({
      slug: "metode-pembayaran",
      category: "Kasir",
      title: "Tunai, QRIS, kartu, dan transfer",
      summary: "Mencatat pembayaran non-tunai supaya mudah dicocokkan dengan mutasi bank.",
      roles: POS,
      body: `- **Tunai**: isi uang yang diterima, kembalian dihitung otomatis.
- **QRIS**: pembeli membayar ke QRIS tokomu, lalu pilih QRIS dan tekan Bayar.
- **Kartu**: isi bank atau mesin EDC, lalu 4 digit terakhir kartu atau kode approval.
- **Transfer**: isi bank tujuan atau pengirim, lalu nama pengirim atau nomor referensi.

Info bank dan referensi tampil di struk, detail penjualan, dan file CSV.

> Jangan pernah mengisi nomor kartu lengkap. Sistem menolak nomor kartu panjang demi keamanan pelanggan.`,
    }),
    a({
      slug: "pelanggan-dan-poin",
      category: "Kasir",
      title: "Pelanggan, harga member, dan poin",
      summary: "Menyimpan data pelanggan, memberi harga khusus, dan menukar poin.",
      roles: POS,
      body: `## Menambah pelanggan
1. Buka menu **Pelanggan**.
2. Isi nama, telepon, email, dan **Level harga**: Umum, Member, atau Grosir.
3. Tekan **Tambah pelanggan**.

## Harga per level
Setiap produk punya harga umum, harga member, dan harga grosir. Saat pelanggan dipilih di Kasir, harga otomatis mengikuti levelnya.

## Poin
- Pelanggan mendapat **1 poin setiap Rp10.000** belanja.
- Saat pelanggan punya poin, kolom **Tukar poin** muncul di Kasir. **1 poin = Rp100** potongan.`,
    }),
    a({
      slug: "shift-kasir",
      category: "Kasir",
      title: "Buka dan tutup shift kasir",
      summary: "Mencatat modal awal dan menghitung selisih kas di akhir shift.",
      roles: POS,
      body: `1. Saat mulai bekerja, buka **Shift kasir** (atau **Operasional** untuk Manager ke atas).
2. Isi **Modal awal**, yaitu uang di laci kas, lalu tekan **Buka shift**.
3. Layani transaksi seperti biasa.
4. Di akhir shift, hitung uang di laci, isi **Uang kas akhir**, lalu tekan **Tutup shift**.

Sistem menghitung kas yang seharusnya (modal awal + penjualan tunai - retur tunai) dan menampilkan **Selisih**.

> Selisih minus berarti uang kurang dari seharusnya. Tulis penjelasan di kolom Catatan.`,
    }),
    a({
      slug: "struk-dan-printer",
      category: "Kasir",
      title: "Mencetak struk dan printer termal",
      summary: "Mencetak struk 58 mm atau 80 mm, dan mencetak ulang.",
      roles: POS,
      body: `## Mencetak struk
1. Setelah transaksi, halaman struk terbuka.
2. Pilih **Lebar kertas**: Kertas 58 mm atau Kertas 80 mm.
3. Tekan tombol cetak dan pilih printer termalmu.

## Mencetak ulang
Buka **Penjualan**, pilih transaksinya, lalu cetak lagi.

## Tips printer
- Pasang driver printer termal di komputer, dan atur ukuran kertas sesuai printer.
- Di jendela cetak browser, matikan header dan footer, dan atur margin ke "Tidak ada".
- Nama toko, alamat, telepon, dan teks bawah struk diatur di **Pengaturan**.
- Paket berbayar bisa menambahkan **logo toko** di atas struk. Baca artikel **Logo toko di struk**.
- Aplikasi HP mencetak ke printer Bluetooth, dan aplikasi komputer Linux ke printer USB. Baca **Aplikasi kasir di HP Android** dan **Aplikasi kasir di komputer Linux**.

## Printer Bluetooth dari browser
Browser (Chrome, Safari, dan lainnya) **tidak bisa** langsung memakai printer termal Bluetooth: browser hanya mencetak ke printer yang sudah terpasang di sistem. Pilihannya:
- **Paling mudah: pakai aplikasi HP {brand}.** Printer Bluetooth tersambung otomatis.
- **Browser di HP Android:** pasang aplikasi gratis **RawBT** dari Play Store, sambungkan printer di RawBT, lalu di halaman struk tekan **Cetak Bluetooth**. Struk dikirim lewat RawBT ke printer. Tombol ini hanya muncul di Android.
- **Laptop/komputer:** pasangkan printer Bluetooth di pengaturan Bluetooth Windows/Mac dan pasang driver printernya, sampai printer muncul di daftar printer. Setelah itu tombol **Cetak struk** bisa memilihnya. Kalau printer tidak punya driver, pakai printer termal USB.
- iPhone/iPad: browser tidak bisa mencetak ke printer termal Bluetooth. Pakai printer yang mendukung AirPrint, atau cetak dari HP Android/komputer.

## Printer di aplikasi HP tersambung otomatis
Printer yang dipilih di **Perangkat & printer** disimpan, dan otomatis disambungkan saat aplikasi dibuka atau dibuka kembali. Kalau sambungan putus (mis. printer sempat mati atau tidur), aplikasi menyambung ulang sendiri saat mencetak, hingga 3 kali. Pastikan printer menyala, sudah dipasangkan (pair) di pengaturan Bluetooth HP, dan izin **Perangkat di sekitar** diberikan.`,
    }),
    a({
      slug: "batal-dan-retur",
      category: "Penjualan",
      title: "Membatalkan transaksi dan retur",
      summary: "Kapan memakai void dan kapan memakai retur sebagian.",
      roles: LEADS,
      body: `## Batalkan (void)
Untuk transaksi yang salah input. Seluruh transaksi dibatalkan dan stok kembali.
1. Buka **Penjualan**, pilih transaksinya.
2. Tekan **Batalkan transaksi**.

Transaksi yang dibatalkan tetap tersimpan dengan status Dibatalkan, dan tercatat di Riwayat perubahan.

## Retur sebagian
Untuk pelanggan yang mengembalikan sebagian barang, mis. 1 dari 3 botol.
1. Buka transaksinya di **Penjualan**.
2. Di bagian retur, isi alasan.
3. Isi jumlah yang dikembalikan untuk setiap barang. Tekan **Semua** untuk mengembalikan seluruh sisa barang itu.
4. Periksa perkiraan uang yang dikembalikan, lalu proses.

Stok barang yang diretur kembali otomatis. Retur tunai mengurangi kas di shift. Barang yang sudah diretur tidak bisa diretur lagi melebihi sisa, dan riwayat retur tampil di bawah transaksi.

> Hanya Manager, Admin, dan Owner yang bisa membatalkan atau meretur transaksi.`,
    }),
    a({
      slug: "riwayat-penjualan",
      category: "Penjualan",
      title: "Mencari dan memfilter penjualan",
      summary: "Menemukan transaksi berdasarkan tanggal, metode bayar, status, atau nomor nota.",
      roles: POS,
      body: `1. Buka menu **Penjualan**.
2. Isi rentang tanggal, pilih metode bayar atau status, atau ketik nomor nota.
3. Tekan tombol cari. Tekan **Reset** untuk menghapus filter.

Klik sebuah transaksi untuk melihat detail, mencetak ulang struk, atau memproses retur.

> Kasir hanya melihat transaksi yang ia layani sendiri.`,
    }),
    a({
      slug: "laporan-penjualan",
      category: "Laporan",
      title: "Membaca laporan penjualan",
      summary: "Omzet, modal, laba kotor, dan produk terlaris per hari, bulan, atau tahun.",
      roles: LEADS,
      body: `1. Buka menu **Laporan**.
2. Pilih periode: hari ini, kemarin, 7 hari, bulan ini, bulan lalu, tahun ini, tahun lalu, atau tanggal bebas.
3. Pilih **Kelompokkan** per hari, bulan, atau tahun.
4. Saring per kasir atau metode bayar jika perlu.

## Arti angka
- **Omzet**: total penjualan selesai, setelah diskon dan pajak.
- **HPP**: modal barang yang terjual.
- **Laba kotor**: omzet dikurangi HPP, sebelum biaya operasional.
- **Retur**: uang yang dikembalikan ke pelanggan. **Omzet bersih** = omzet - retur.
- **Void**: transaksi yang dibatalkan, tidak dihitung di omzet.

Tekan **Unduh CSV** untuk membuka laporan di Excel atau Google Sheets. Klik tanggal di tabel untuk melihat transaksi hari itu.`,
    }),
    a({
      slug: "dashboard-dan-notifikasi",
      category: "Laporan",
      title: "Dashboard dan notifikasi",
      summary: "Ringkasan hari ini, stok menipis, dan pesan dari pengelola platform.",
      roles: LEADS,
      body: `**Dashboard** menampilkan penjualan, transaksi, laba kotor, dan laba bersih sederhana hari ini, penjualan 7 hari terakhir, produk terlaris dan metode pembayaran 30 hari, serta jumlah produk yang stoknya menipis.

**Notifikasi** berisi pesan dari pengelola platform, mis. info pemeliharaan atau perpanjangan paket. Tekan **Tandai dibaca** setelah membacanya.`,
    }),
    a({
      slug: "biaya-dan-supplier",
      category: "Laporan",
      title: "Biaya operasional dan supplier",
      summary: "Mencatat pengeluaran harian dan daftar supplier.",
      roles: ["OWNER", "ADMIN"],
      body: `## Biaya operasional
1. Buka **Operasional**.
2. Di **Biaya operasional**, isi kategori (mis. listrik, sewa, gaji), jumlah, dan keterangan.
3. Tekan **Catat biaya**.

Biaya dipakai untuk menghitung laba bersih sederhana di Dashboard.

## Supplier
Isi nama, telepon, dan alamat supplier di bagian **Supplier**, lalu tekan **Tambah supplier**. Supplier dipakai saat mencatat pembelian bahan.`,
    }),
    a({
      slug: "unduh-data",
      category: "Laporan",
      title: "Mengunduh data (CSV)",
      summary: "Membawa data penjualan, produk, pelanggan, dan laporan ke Excel.",
      roles: LEADS,
      body: `File CSV bisa dibuka di Excel atau Google Sheets.

- **Penjualan**: di menu Penjualan, pilih rentang tanggal lalu unduh.
- **Laporan**: tombol **Unduh CSV** di menu Laporan, sesuai filter yang dipilih.
- **Produk**: tombol **Unduh CSV produk** di menu Produk.
- **Pelanggan**: tombol **Unduh CSV pelanggan** di menu Pelanggan.`,
    }),
    a({
      slug: "produk",
      category: "Produk & stok",
      title: "Menambah dan mengubah produk",
      summary: "Nama, harga, modal, stok, barcode, kategori, dan foto produk.",
      roles: STOCK,
      body: `1. Buka **Produk**, lalu **Tambah produk**.
2. Pilih jenis: **Barang** (punya stok) atau **Layanan** (jasa, tanpa stok).
3. Isi nama, SKU, dan barcode jika ada.
4. Pilih kategori. Pilih **+ Kategori baru…** untuk membuat kategori langsung dari sini.
5. Isi **Harga umum**, **Harga member**, **Harga grosir**, dan **Harga modal**. Harga modal dipakai menghitung laba.
6. Untuk barang, isi **Stok awal** dan **Batas stok menipis**. Saat stok sampai batas ini, produk masuk daftar stok menipis.
7. Unggah foto produk jika ada (tombol **Pilih gambar** di web, **Tambah foto** di aplikasi HP), lalu simpan.

## Foto produk
- Format JPG, PNG, WebP, atau GIF, maksimal 5 MB. Foto besar diperkecil otomatis supaya cepat tampil.
- Foto tampil di Kasir (web dan aplikasi HP) dan di daftar produk. Produk tanpa foto memakai huruf depan berwarna.
- Hanya Owner, Admin, Manager, dan Gudang yang bisa mengunggah. Foto disimpan di folder tokomu sendiri.

## Satuan
Barang memakai satuan seperti pcs, kg, atau liter. Layanan memakai satuan seperti jasa, kali, atau jam. Centang **Izinkan qty desimal** untuk barang atau layanan yang dijual per kilo atau per liter, mis. 1,5 kg.

## Menonaktifkan produk
Buka produk, lalu hilangkan centang **Produk aktif**. Produk nonaktif tidak tampil di Kasir, tetapi riwayatnya tetap ada.`,
    }),
    a({
      slug: "varian-dan-pilihan",
      category: "Produk & stok",
      title: "Varian (ukuran, warna) dan pilihan tambahan (gula, es)",
      summary: "Satu produk dengan banyak ukuran/warna, atau pilihan seperti less sugar dan extra shot.",
      roles: STOCK,
      body: `Ada dua cara membuat produk "bercabang". Pilih sesuai kebutuhan:

- **Varian**: untuk ukuran, warna, atau ukuran gelas. Tiap varian punya SKU, barcode, harga, dan stok sendiri. Contoh: Kaos S/M/L × Hitam/Putih.
- **Pilihan tambahan**: untuk pilihan tanpa stok yang ditanyakan kasir, bisa menambah harga. Contoh: gula normal/less/tanpa, es, level pedas, extra shot +Rp5.000.

## Membuat varian
1. Buka **Produk**, lalu tambah atau ubah produk.
2. Centang **Produk ini punya varian**.
3. Isi jenis varian, mis. **Ukuran**, lalu ketik nilainya satu per satu dan tekan Enter (S, M, L, XL). Tombol **Cepat** mengisi contoh yang sering dipakai.
4. Tambah jenis lain jika perlu, mis. **Warna**. Daftar varian dibuat otomatis dari semua kombinasi.
5. Isi SKU, harga, modal, dan stok awal tiap varian. Pakai **Isi semua sekaligus** supaya cepat.
6. Simpan.

Stok varian yang sudah ada diubah lewat menu **Stok**, sama seperti produk biasa. Varian yang dihapus dari daftar menjadi nonaktif, riwayat penjualannya tetap ada. Laporan dan produk terlaris menampilkan tiap varian sendiri, mis. "Kaos Polos - L / Hitam".

## Membuat pilihan tambahan
1. Buka **Produk**, lalu **Pilihan tambahan**.
2. Pilih contoh (Tingkat gula, Es, Kekuatan kopi, Topping, Level pedas) atau buat kosong.
3. Atur **Wajib dipilih** dan **Boleh pilih beberapa**. Isi tambahan harga jika ada.
4. Buka form produk, lalu centang pilihan yang dipakai di bagian **Pilihan tambahan**.

Pilihan yang sedang habis cukup dihilangkan centangnya (tidak perlu dihapus).

## Di kasir
Ketuk produk bervarian atau berpilihan: muncul jendela pilihan. Pilih ukuran/warna dan pilihan tambahan, atur jumlah, lalu **Tambah**. Kombinasi yang stoknya habis dicoret. Scan barcode varian langsung memilih varian itu. Pilihan tampil di keranjang dan di struk, mis. "Es Kopi Susu (Less sugar, Extra shot)". Semua ini juga berjalan di aplikasi HP saat offline.`,
    }),
    a({
      slug: "fitur-per-usaha",
      category: "Pengaturan & langganan",
      title: "Fitur yang tampil dan data contoh",
      summary: "Menu dan kolom disesuaikan dengan jenis usaha, bisa dinyalakan atau dimatikan sendiri.",
      roles: ["OWNER", "ADMIN"],
      body: `Saat daftar, aplikasi menyesuaikan tampilan dengan jenis usaha. Misalnya Laundry tidak menampilkan barcode dan harga grosir, Kafe menampilkan resep dan pilihan gula/es, Bengkel menampilkan barcode untuk suku cadang.

## Mengubah fitur yang tampil
1. Buka **Pengaturan**, lalu bagian **Fitur yang tampil**.
2. Centang atau hilangkan centang: Barcode & scan, Harga member & grosir, Varian produk, Pilihan tambahan, Bahan baku & produksi.
3. Tekan **Simpan fitur**. Perubahan langsung berlaku di web dan aplikasi HP (setelah aplikasi dibuka ulang atau disinkronkan).

Mematikan fitur hanya menyembunyikan tampilannya. Data yang sudah ada tetap tersimpan. Jika harga member/grosir dimatikan, semua pelanggan membayar harga umum.

## Kartu khusus di dashboard
Dashboard menampilkan kartu sesuai usaha: cucian yang siap diambil dan yang belum diambil lebih dari 3 hari (Laundry), kendaraan yang sedang dikerjakan (Bengkel), antrean dan kapster tersibuk (Barbershop), pesanan yang sedang disiapkan dan menu terlaris (Kafe), serta nilai stok dan stok habis (Retail/Grosir).

## Data contoh
Jika saat daftar mencentang **Isi data contoh**, akun langsung berisi produk/layanan contoh berkode **CTH-** supaya bisa langsung mencoba kasir. Hapus sekaligus lewat **Pengaturan → Hapus data contoh**. Semua produk, kategori, dan pilihan contoh dihapus permanen, termasuk yang sudah pernah terjual saat mencoba kasir. Transaksi percobaan tetap ada di riwayat penjualan dengan nama barangnya. Produk contoh yang sudah pernah terjual hanya dinonaktifkan supaya riwayat penjualan tetap utuh.`,
    }),
    a({
      slug: "kategori",
      category: "Produk & stok",
      title: "Kategori produk",
      summary: "Mengelompokkan produk supaya mudah dicari di Kasir.",
      roles: STOCK,
      body: `1. Buka **Kategori**.
2. Isi nama dan keterangan, lalu tekan **Tambah kategori**.

Di Kasir, kategori muncul sebagai filter supaya kasir cepat menemukan produk.`,
    }),
    a({
      slug: "stok",
      category: "Produk & stok",
      title: "Barang masuk, koreksi stok, dan stock opname",
      summary: "Menjaga jumlah stok di aplikasi sama dengan barang di rak.",
      roles: STOCK,
      body: `Stok berkurang otomatis setiap ada penjualan dan bertambah saat ada retur atau pembatalan.

## Barang masuk
1. Buka **Stok**.
2. Di **Catat perubahan stok**, pilih produk, pilih jenis **Barang masuk**, lalu isi jumlah.
3. Tulis catatan, mis. "kiriman supplier", lalu simpan.

## Koreksi stok
Pilih jenis **Koreksi stok**. Jumlah boleh minus, mis. -3 untuk barang rusak atau hilang.

## Stock opname
Untuk menghitung ulang stok fisik.
1. Di **Stock opname**, scan atau cari produk.
2. Isi **Stok fisik** hasil hitungan.
3. Simpan. Sistem mencatat selisihnya sebagai koreksi.

Semua perubahan stok tercatat di **Riwayat terbaru**, lengkap dengan siapa yang mengubah.

## Stock opname di aplikasi HP (scan barcode)
Paling praktis untuk menghitung barang langsung di rak.
1. Buka menu **Stok**, tekan **Stock opname**.
2. Scan barcode dengan tombol kamera, atau pakai scanner USB/Bluetooth (kode langsung terbaca). Bisa juga ketik SKU atau nama.
3. Produk terpilih dan stok di sistem tampil. Isi **Stok fisik** hasil hitungan; selisihnya langsung terlihat.
4. Tekan **Simpan & scan berikutnya**, lalu lanjut ke barang berikutnya.

Barang yang sudah dihitung tercatat di daftar **Sudah dihitung**. Produk layanan tidak memakai stok, dan produk bervarian dihitung per varian (scan barcode variannya).`,
    }),
    a({
      slug: "bahan-dan-produksi",
      category: "Produk & stok",
      title: "Bahan baku, resep, dan produksi",
      summary: "Untuk usaha yang membuat sendiri produknya, seperti kafe dan dapur.",
      roles: STOCK,
      businessTypes: ["CAFE", "UMUM"],
      body: `## Bahan
1. Buka **Bahan & Produksi**.
2. Di **Tambah bahan**, isi nama bahan, satuan, stok awal, dan modal terakhir, lalu **Simpan bahan**.

## Resep
Tentukan bahan yang dibutuhkan untuk 1 produk. Pilih produk, pilih bahan, isi **Kebutuhan / 1 produk**, lalu **Simpan resep**. Modal produk dihitung dari resep.

## Pembelian bahan
Di **Pembelian bahan**, pilih bahan dan supplier, isi qty dan harga satuan, lalu **Catat pembelian**. Stok bahan bertambah. Ringkasan pembelian per tahun tampil di bagian bawah.

## Produksi
Di **Produksi produk jadi**, pilih produk dan **Jumlah dibuat**, lalu tekan **Produksi**. Stok bahan berkurang sesuai resep, dan stok produk jadi bertambah.

## Waste
Catat bahan yang terbuang di **Waste / bahan terbuang** (bahan, qty terbuang, dan alasan) supaya stok bahan tetap akurat.`,
    }),
    a({
      slug: "pengguna",
      category: "Tim & cabang",
      title: "Menambah pengguna dan mengatur peran",
      summary: "Membuat akun karyawan, mengganti peran, dan menonaktifkan akun.",
      roles: ["OWNER", "ADMIN"],
      body: `1. Buka **Pengguna**.
2. Isi nama, email, dan **Password awal** (minimal 8 karakter).
3. Pilih **Peran**: Admin, Manager, Kasir, atau Gudang.
4. Tekan **Tambah pengguna**, lalu beri tahu karyawan email dan password awalnya secara langsung.

Di **Daftar pengguna**, kamu bisa mengganti peran, membuat password baru, atau menonaktifkan akun.

> Selama trial dan berlangganan Pro, jumlah pengguna tidak dibatasi.`,
    }),
    a({
      slug: "cabang",
      category: "Tim & cabang",
      title: "Menambah cabang dan berpindah usaha",
      summary: "Satu akun owner untuk banyak usaha atau cabang.",
      roles: ["OWNER"],
      body: `## Menambah cabang
1. Buka **Usaha saya**.
2. Di **Tambah usaha atau cabang**, isi nama cabang.
3. Jenis usaha otomatis sama dengan usaha induk. Ganti hanya jika cabang ini memang usaha yang berbeda.
4. Simpan.

Setiap cabang punya produk, stok, staf, dan laporan sendiri. **Ringkasan semua usaha** di halaman yang sama menampilkan penjualan gabungan.

## Berpindah usaha
Di menu samping, pilih usaha dari daftar **Pindah usaha**, lalu tekan **Pindah**.

> Selama trial hanya 1 usaha. Untuk menambah cabang, berlangganan Pro dengan jumlah cabang yang dibutuhkan. Cabang di luar kuota ditandai **Di luar kuota**.`,
    }),
    a({
      slug: "riwayat-perubahan",
      category: "Tim & cabang",
      title: "Riwayat perubahan",
      summary: "Melihat siapa mengubah apa dan kapan.",
      roles: ["OWNER", "ADMIN"],
      body: `Menu **Riwayat perubahan** mencatat aksi penting lengkap dengan nama pengguna dan waktunya:

- perubahan harga produk
- koreksi stok
- pembatalan transaksi
- password baru untuk pengguna
- pembuatan usaha atau cabang baru
- perubahan jenis usaha oleh pengelola platform

Gunakan menu ini untuk memeriksa jika ada angka yang tidak cocok.`,
    }),
    a({
      slug: "pengaturan-toko",
      category: "Pengaturan & langganan",
      title: "Pengaturan toko dan pajak",
      summary: "Data toko di struk, pajak penjualan, dan jenis usaha.",
      roles: ["OWNER", "ADMIN"],
      body: `Di **Pengaturan** kamu bisa mengubah:

- **Nama toko**, **Alamat**, dan **Telepon**, yang tampil di struk.
- **Teks bawah struk**, mis. "Terima kasih, barang yang sudah dibeli tidak bisa ditukar."
- **Pajak penjualan (%)**. Isi 0 jika tidak memungut pajak, atau mis. 11 untuk PPN.

Jenis usaha hanya ditampilkan dan tidak bisa diubah di sini. Hubungi pengelola platform jika perlu diganti.`,
    }),
    a({
      slug: "langganan",
      category: "Pengaturan & langganan",
      title: "Trial, paket Gratis, dan langganan",
      summary: "Trial 14 hari, paket Gratis, paket berbayar, pengingat jatuh tempo, dan pemakaian offline di HP.",
      roles: ["OWNER"],
      body: `## Trial 14 hari
Setiap usaha baru mendapat **trial 14 hari** dengan semua fitur paket tertinggi untuk 1 usaha. Cabang tambahan hanya untuk pelanggan berbayar.

## Paket Gratis
Setelah trial (atau langganan) berakhir tanpa berlangganan, usaha **otomatis memakai paket Gratis**. Kasir tetap bisa dipakai dengan batas, antara lain jumlah transaksi per hari, 1 pengguna (Owner), jumlah produk, laporan beberapa hari terakhir, dan tanpa fitur seperti varian, bahan baku, harga member/grosir, atau antrean. Batas lengkapnya ada di halaman harga.

- **Data tidak dihapus.** Data fitur berbayar (cabang, pengguna tambahan, varian, resep) tetap tersimpan dan aktif lagi begitu berlangganan.
- Karyawan di luar batas pengguna tidak bisa masuk sampai paket dinaikkan.
- Usaha Gratis yang belum pernah berlangganan dan tidak dipakai 180 hari dihapus, dengan pemberitahuan 15 hari sebelumnya.

## Pengingat jatuh tempo
Pelanggan berbayar diingatkan **7, 3, dan 1 hari** sebelum langganan berakhir (notifikasi, email, dan WhatsApp untuk H-3 dan H-1). Di aplikasi HP muncul pita peringatan.

## Aplikasi HP saat offline
- Aplikasi tetap bisa berjualan offline, tetapi perlu tersambung ke internet **setidaknya sekali dalam 7 hari**. Lewat dari itu ada peringatan, lalu kasir dikunci sampai online.
- Lewat tanggal berakhir langganan, aplikasi langsung memakai aturan paket Gratis walau sedang offline. Sudah membayar? Sambungkan internet sebentar supaya terbaca.
- Mengubah jam HP tidak mengakali batas ini; aplikasi akan meminta online.
- Transaksi offline tidak pernah hilang. Transaksi yang dibuat saat masih berlangganan dihitung dengan fitur paket saat itu.

## Harga
Paket berbayar dihitung **per usaha/cabang per bulan**, ada potongan bila bayar 12 bulan.

## Perpanjang tidak menambah pengguna
Perpanjang langganan (paket yang sama) **hanya menambah masa aktif**, dihitung dari sisa masa aktif sekarang. Batas pengguna tidak ikut bertambah, misalnya Pro tetap sesuai batas pengguna Pro walau dibayar 12 bulan.
- Batas pengguna berlaku **per usaha/cabang** sesuai paket.
- Butuh lebih banyak pengguna: **naikkan paket** ke yang batasnya lebih besar, atau **tambah jumlah cabang** saat membayar (setiap cabang punya kuota pengguna sendiri).

## Cara membayar
1. Buka **Pengaturan**, bagian **Paket langganan**, atau menu **Langganan** di aplikasi HP (Owner/Admin).
2. Pilih paket, jumlah bulan, dan jumlah cabang.
3. Bayar lewat transfer/VA, QRIS, atau metode lain yang tersedia.
4. Paket aktif otomatis setelah pembayaran diterima. Riwayatnya tampil di **Riwayat pembayaran**.

## Tagihan belum dibayar
Selama ada tagihan yang belum dibayar, pita di atas halaman (dan panel di layar Langganan aplikasi HP) menampilkan tombol **Lanjutkan pembayaran**. Tombol ini membuka halaman bayar yang sama, tanpa membuat tagihan baru. Sudah membayar tapi paket belum berubah? Tekan **Sudah bayar? Cek status**. Tagihan yang tidak dibayar dalam 24 jam otomatis kedaluwarsa; buat tagihan baru bila masih ingin membayar.

## Masa aktif
- Batas langganan selalu tampil di kotak toko pada menu samping, mis. "Pro · aktif s/d 28 Nov 2026 (30 hari lagi)".
- Membayar saat trial masih berjalan: sisa hari trial tidak hangus, masa aktif dihitung dari akhir trial.
- Memperpanjang sebelum habis: bulan baru ditambahkan di atas sisa masa aktif.`,
    }),
    a({
      slug: "alur-laundry",
      category: "Jenis usaha",
      title: "Alur kerja laundry",
      summary: "Dari cucian diterima sampai diambil pelanggan.",
      businessTypes: ["LAUNDRY", "UMUM"],
      body: `## Menyiapkan layanan
Tambah produk berjenis **Layanan**, mis. "Cuci setrika", dengan satuan **kg** dan centang **Izinkan qty desimal**. Untuk satuan potong, pakai satuan **pcs**.

## Menerima cucian
1. Di **Kasir**, pilih layanan dan isi beratnya, mis. 3,5 kg.
2. Pilih pelanggan, lalu bayar di depan atau sesuai kebiasaan tokomu.
3. Cetak nota untuk pelanggan.

## Status pesanan
Buka transaksinya di **Penjualan** dan ubah statusnya: **Diterima → Diproses → Selesai → Sudah diambil**. Dengan begitu tim tahu cucian mana yang siap diambil.`,
    }),
    a({
      slug: "alur-bengkel",
      category: "Jenis usaha",
      title: "Alur kerja bengkel",
      summary: "Jasa servis, suku cadang, data kendaraan, dan status pengerjaan.",
      businessTypes: ["BENGKEL", "UMUM"],
      body: `## Menyiapkan produk
- Jasa servis sebagai produk berjenis **Layanan**, mis. "Ganti oli", "Servis ringan".
- Suku cadang sebagai **Barang** dengan stok.

## Membuat nota servis
1. Di **Kasir**, tambahkan jasa dan suku cadang yang dipakai ke keranjang.
2. Isi **Nomor polisi** dan nama **Mekanik**.
3. Bayar dan cetak nota. Nomor polisi dan mekanik tampil di nota.

## Status pengerjaan
Di detail transaksi, ubah status **Diterima → Diproses → Selesai → Sudah diambil**. Data kendaraan juga bisa diperbarui di sana.`,
    }),
    a({
      slug: "alur-grosir",
      category: "Jenis usaha",
      title: "Harga grosir dan member",
      summary: "Satu produk dengan tiga harga yang dipilih otomatis.",
      businessTypes: ["GROSIR", "RETAIL", "UMUM"],
      body: `1. Di form produk, isi **harga umum**, **harga member**, dan **harga grosir**.
2. Di menu **Pelanggan**, atur level pelanggan menjadi Member atau Grosir.
3. Di Kasir, pilih pelanggannya. Harga di keranjang otomatis berubah sesuai level.

> Jika tidak memakai harga khusus, samakan harga member dan grosir dengan harga umum.`,
    }),
    a({
      slug: "alur-kafe",
      category: "Jenis usaha",
      title: "Alur kerja kafe",
      summary: "Menu dari resep, modal dari bahan, dan stok bahan yang terjaga.",
      businessTypes: ["CAFE", "UMUM"],
      body: `1. Daftarkan bahan baku di **Bahan & Produksi**, mis. kopi, susu, gula.
2. Buat produk menu, mis. "Kopi susu", lalu atur resepnya.
3. Catat pembelian bahan setiap belanja.
4. Untuk produk yang dibuat lebih dulu (mis. kue), catat **Produksi**.
5. Jual seperti biasa di **Kasir**, dan lihat laba kotor di **Laporan**.

Baca juga artikel **Bahan baku, resep, dan produksi** untuk penjelasan lengkap.

Nomor pesanan otomatis tercetak di struk. Saat pesanan selesai dibuat, tekan **Siap diambil** di menu **Antrean**. Nomornya tampil di layar TV dan dipanggil dengan suara. Baca artikel **Antrean dan layar TV**.`,
    }),
    a({
      slug: "antrean",
      category: "Antrean",
      title: "Antrean dan layar TV",
      summary: "Nomor antrean, panggil pelanggan, layar TV bersuara, ambil nomor lewat QR, dan kabar ke pelanggan.",
      roles: POS,
      body: `Menu **Antrean** membantu mengatur pelanggan yang menunggu dilayani atau menunggu pesanannya selesai. Menu ini otomatis aktif untuk Barbershop/salon, Bengkel, Laundry, dan Kafe. Jenis usaha lain bisa mengaktifkannya di **Pengaturan → Atur antrean**.

## Cara kerja per jenis usaha
- **Barbershop / salon**: pelanggan ambil nomor (di kasir atau lewat QR), bisa memilih kapster, lalu dipanggil. Setelah selesai, tekan **Bayar** di kartunya untuk membuka kasir. Antrean otomatis selesai setelah dibayar.
- **Bengkel**: ambil nomor saat motor/mobil datang, isi nomor polisi, panggil, lalu **Mulai dikerjakan** dan **Siap diambil**. Bayar saat kendaraan diambil.
- **Laundry**: setiap nota otomatis dapat nomor. Ubah status Dicuci, Siap diambil, lalu Diambil. Status pesanan di nota ikut berubah.
- **Kafe**: setiap transaksi otomatis dapat nomor pesanan berstatus **Disiapkan**. Tekan **Siap diambil** saat pesanan jadi.

## Memanggil
1. Pilih loket/kursi kamu (dan nama kamu jika ada daftar petugas). Pilihan ini diingat di perangkat.
2. Tekan **Panggil berikutnya**. Yang paling dulu mengambil nomor dipanggil lebih dulu. Tiket yang meminta petugas tertentu hanya dipanggil oleh petugas itu. Jika memakai layanan, loket hanya memanggil layanan yang dilayaninya.
3. Pelanggan tidak datang? Tekan **Tidak datang**. Nomornya pindah ke daftar dilewati dan bisa **diantrekan lagi**.

## Layar TV
Buka **Antrean → Layar TV** di TV atau monitor, lalu ketuk sekali untuk menyalakan suara. Nomor yang dipanggil tampil besar dengan bunyi dan suara "Nomor antrean A, 12, silakan ke Kursi 1". Untuk Kafe dan Laundry, layar juga menampilkan pesanan yang **siap diambil**.

## Ambil nomor sendiri (QR)
Aktifkan **Pelanggan bisa ambil nomor sendiri** di pengaturan antrean, lalu cetak **poster QR** dan tempel di lokasi. Pelanggan scan, isi nama (nomor WhatsApp boleh dikosongkan), lalu bisa memantau posisinya dari HP tanpa harus menunggu di tempat. HP bergetar dan berbunyi saat nomornya dipanggil. Satu nomor WA hanya bisa punya satu antrean aktif, dan ada batas nomor online per hari.

## Kabar WhatsApp
Pesan WA dikirim seperlunya saja, karena satu nomor WA dipakai banyak toko dan terlalu banyak pesan bisa membuat nomor diblokir.\n\n- **Laundry dan Bengkel** (barang ditinggal): pelanggan dapat satu pesan saat pesanan selesai dan siap diambil.\n- **Barber, Kafe, dan usaha lain** (pelanggan menunggu di tempat): bawaannya tanpa WA. Pelanggan melihat layar TV dan memantau posisinya lewat halaman tiket (QR di kertas antrean atau setelah ambil nomor online).\n\nPesan antrean di tempat (nomor dibuat, hampir giliran, dipanggil) bisa dinyalakan oleh pengelola platform jika diperlukan.

## Di aplikasi HP
Menu **Antrean** juga ada di aplikasi Android: ambil nomor, panggil, ubah status, cetak tiket ke printer Bluetooth, dan bayar. Antrean butuh internet karena nomor dibuat oleh server. Transaksi kasir tetap bisa offline.`,
    }),
    a({
      slug: "catatan",
      category: "Mulai",
      title: "Catatan",
      summary: "Catatan biasa dengan judul dan tanggal dibuat, untuk tim atau pribadi.",
      body: `Menu **Catatan** ada untuk semua peran dan semua jenis usaha, di web dan aplikasi HP.

## Menulis catatan
1. Buka **Catatan**, lalu **Catatan baru**.
2. Isi **judul** (boleh dikosongkan) dan isi catatan. Tanggal dibuat tercatat otomatis.
3. Centang **Sematkan** supaya selalu di paling atas, atau **Pribadi** supaya hanya kamu yang bisa melihat.
4. Tekan **Simpan catatan**.

## Siapa yang bisa melihat dan mengubah
- **Catatan tim** (bawaan): terlihat semua pengguna di usaha ini. Yang bisa mengubah atau menghapus: penulisnya, Owner, dan Admin.
- **Catatan pribadi**: hanya penulisnya, Owner pun tidak bisa melihat.

Setiap catatan menampilkan tanggal dibuat, penulis, dan tanggal terakhir diubah. Gunakan kotak **Cari** untuk mencari di judul dan isi, atau filter **Tim** dan **Tulisan saya**.`,
    }),
    a({
      slug: "layanan-kios-laporan",
      category: "Antrean",
      title: "Layanan & loket, kios, dan laporan antrean",
      summary: "Nomor berbeda per layanan (A, B, C), tablet ambil nomor di pintu masuk, dan laporan waktu tunggu.",
      roles: POS,
      body: `## Layanan & loket
Dipakai bila ada beberapa jenis layanan dengan antrean sendiri, mis. Pendaftaran (A), Poli Umum (B), Poli Gigi (C), atau Teller (A) dan Customer service (B).
1. Buka **Antrean → Pengaturan**, bagian **Layanan & loket**. Pilih contoh (Klinik, Bank, Kantor layanan) atau **Tambah layanan**.
2. Isi nama, huruf nomor, dan loket yang melayani (pisahkan koma). Satu loket boleh melayani beberapa layanan.
3. Simpan. Nomor tiap layanan mulai dari 1 setiap hari: A-1, A-2, B-1, …

Di papan antrean, pilih loket kamu lalu tekan **Panggil berikutnya**: hanya layanan yang dilayani loket itu yang dipanggil. Tombol layanan di atas papan menyaring tampilan.

## Kios ambil nomor
Tablet atau HP di pintu masuk tempat pelanggan menekan layanan yang dituju.
1. Login di tablet dengan akun petugas (peran Kasir cukup), lalu buka **Antrean → Kios**.
2. Ketuk **⚙ Pengaturan → Layar penuh**. Nyalakan **Cetak tiket otomatis** jika tablet tersambung ke printer struk.
3. Pelanggan menekan layanan, nomornya tampil besar dengan QR untuk memantau giliran dari HP. Layar kembali ke awal setelah beberapa detik.

Kios hanya bisa dibuka oleh akun yang login, jadi orang luar tidak bisa membuat nomor dari rumah. Untuk ambil nomor dari rumah, pakai QR/tautan **ambil nomor sendiri** yang punya batas harian.

## Laporan antrean
Buka **Laporan antrean** (atau **Antrean → Laporan**): jumlah nomor, rata-rata dan terlama menunggu, lama layanan, yang tidak datang, jam ramai, dan rincian per layanan, loket, petugas, serta sumber nomor (petugas, kios, online). Pilih hari ini, 7 hari, 30 hari, atau tanggal sendiri, lalu **Unduh CSV** untuk dibuka di Excel.`,
    }),
    a({
      slug: "alur-antrean",
      category: "Jenis usaha",
      title: "Alur kerja usaha antrean saja (klinik, kantor, bank)",
      summary: "Memakai sistem antrean tanpa kasir: layanan, loket, layar TV, kios, dan laporan.",
      businessTypes: ["ANTREAN"],
      body: `Jenis usaha **Layanan antrean saja** menampilkan menu antrean tanpa kasir, produk, dan stok.

1. **Atur layanan**: Antrean → Pengaturan → Layanan & loket. Contoh klinik: Pendaftaran (A: Loket 1, Loket 2), Poli Umum (B: Ruang 1), Poli Gigi (C: Ruang 2), Apotek (D).
2. **Tambah petugas**: menu **Pengguna**. Peran Kasir cukup untuk petugas loket dan tablet kios.
3. **Pasang layar TV**: buka **Layar TV** di TV ruang tunggu dan ketuk sekali untuk suara. TV menampilkan nomor yang dipanggil, loketnya, dan jumlah yang menunggu per layanan.
4. **Pasang kios** di pintu masuk (tablet), atau tempel **poster QR** supaya pengunjung ambil nomor dari HP.
5. **Petugas loket**: buka **Antrean**, pilih loket, tekan **Panggil berikutnya**, lalu **Selesai** setelah dilayani. Tidak datang? **Tidak datang**, bisa diantrekan lagi.
6. **Pantau**: Dashboard menampilkan antrean sekarang per layanan, rata-rata menunggu, dan jam ramai. Rinciannya ada di **Laporan antrean**.

Pengunjung yang mengambil nomor lewat QR atau kios bisa memantau giliran di HP. HP bergetar dan berbunyi saat dipanggil, tanpa perlu WhatsApp.`,
    }),
    a({
      slug: "alur-salon",
      category: "Jenis usaha",
      title: "Alur kerja barbershop / salon",
      summary: "Layanan, kapster, antrean walk-in, dan bayar dari antrean.",
      businessTypes: ["SALON", "UMUM"],
      body: `1. Tambahkan layanan di **Produk**, mis. Potong rambut, Cuci + blow, Creambath. Produk baru otomatis berjenis Layanan.
2. Jual juga produk seperti pomade atau shampo sebagai Barang supaya stoknya tercatat.
3. Di **Pengaturan → Atur antrean**, isi daftar kursi dan kapster. Cetak poster QR supaya pelanggan bisa ambil nomor sendiri.
4. Pelanggan datang: ambil nomor di **Antrean**, atau pelanggan scan QR.
5. Kapster memilih namanya, lalu tekan **Panggil berikutnya**. Nomor tampil di layar TV.
6. Setelah selesai, tekan **Bayar** di kartu antrean. Kasir terbuka dengan nomor antreannya, dan antrean selesai setelah dibayar.

Gunakan **Pilihan tambahan** untuk pilihan seperti panjang rambut atau tambahan vitamin.`,
    }),
    a({
      slug: "aplikasi-hp",
      category: "Aplikasi HP & komputer",
      title: "Aplikasi kasir di HP Android",
      summary: "Memasang aplikasi, masuk, berjualan offline, printer Bluetooth, scan kamera, dan sinkron.",
      body: `## Memasang
1. Unduh aplikasi dari halaman **Unduh** di situs ini (atau tautan dari pengelola), lalu pasang. Jika HP menolak, izinkan "Pasang aplikasi tidak dikenal" untuk browser yang dipakai.
2. Buka aplikasi dan masuk dengan email dan password akunmu. Beri nama perangkat, mis. "Kasir depan".

## Berjualan
- Menu sama dengan web, sesuai peranmu dan jenis usaha: Kasir, Penjualan, Produk, Stok, Antrean, Topup, Catatan, Panduan, dan lainnya.
- Kotak produk menampilkan gambar produk (bila ada) atau huruf depan berwarna. Ketuk untuk menambah ke keranjang.
- **Scan barcode**: tombol kamera di kolom cari, atau scanner Bluetooth yang dipasangkan ke HP.
- Tombol **Bayar** di bawah membuka keranjang dan pembayaran.

## Offline
Kasir tetap bisa berjualan tanpa internet. Transaksi disimpan di HP dan dikirim otomatis saat online (ikon awan di kanan atas). Katalog diperbarui saat online, atau tekan tombol sinkron. Aplikasi perlu online setidaknya sekali dalam 7 hari. Topup dan Asisten AI hanya bisa dipakai saat online.

## Printer Bluetooth
1. Pasangkan printer termal di pengaturan Bluetooth HP.
2. Di aplikasi buka **Perangkat & printer**, pilih printernya, lalu **Tes cetak**.
3. Android 12 ke atas meminta izin **Perangkat di sekitar**: pilih Izinkan. Tanpa izin ini aplikasi tidak bisa melihat printer.

## Lainnya
- **Langganan** (Owner/Admin): bayar paket, lanjutkan tagihan yang tertunda, dan lihat masa aktif.
- **Asisten AI**: tanya cara memakai fitur atau ringkasan tokomu.`,
    }),
    a({
      slug: "aplikasi-linux",
      category: "Aplikasi HP & komputer",
      title: "Aplikasi kasir di komputer Linux",
      summary: "Kasir desktop untuk Ubuntu/Mint/Debian dengan printer USB dan scanner.",
      roles: POS,
      body: `Aplikasi kasir juga tersedia untuk komputer **Linux 64-bit** (Ubuntu 22.04 ke atas, Linux Mint 21 ke atas, Debian 12). Cara pakainya sama dengan aplikasi HP, termasuk berjualan offline.

## Memasang
1. Unduh file **kasir-linux-x64-….tar.gz**, lalu ekstrak.
2. Buka terminal di folder hasil ekstrak, jalankan **./install.sh**. Pemasang mengecek pustaka yang kurang dan memberi tahu perintah untuk memasangnya.
3. Buka **Kasir** dari menu aplikasi, lalu masuk dengan akunmu.

## Printer dan scanner
- Printer termal USB terbaca otomatis (perangkat /dev/usb/lp…), atau lewat printer yang dipasang di sistem (CUPS), termasuk printer jaringan. Pilih di **Perangkat & printer**, lalu **Tes cetak**.
- Scanner barcode USB langsung bisa dipakai di kolom cari Kasir dan di Stock opname.

## Tidak mau terbuka?
Jalankan ulang **./install.sh** untuk melihat pustaka yang kurang. Untuk menghapus, jalankan **./uninstall.sh**. Data offline tersimpan di folder ~/.local/share/kasir.`,
    }),
    a({
      slug: "logo-struk",
      category: "Pengaturan & langganan",
      title: "Logo toko di struk",
      summary: "Menambahkan logo di atas struk (paket berbayar).",
      roles: ["OWNER", "ADMIN"],
      body: `Paket berbayar (di atas Gratis) bisa mencetak **logo toko** di bagian atas struk: dari web, aplikasi HP, dan aplikasi komputer, termasuk struk offline.

1. Buka **Pengaturan**, bagian **Logo di struk**.
2. Pilih gambar logo (PNG atau JPG). Logo dengan latar putih dan garis tegas hasilnya paling bagus.
3. Logo otomatis diubah menjadi hitam-putih untuk printer termal. Atur **Lebar** dan **Ketajaman** sambil melihat pratinjau.
4. Tekan **Simpan logo**. Aplikasi HP memakai logo baru setelah sinkron.

Untuk menghapus, tekan **Hapus logo**.

> Saat usaha turun ke paket Gratis, logo tidak dicetak tetapi tetap tersimpan, dan muncul lagi begitu berlangganan.`,
    }),
    a({
      slug: "topup",
      category: "Kasir",
      title: "Topup pulsa, paket data, token PLN, dan voucher game",
      summary: "Menjual produk digital dari menu Topup & Tagihan.",
      roles: POS,
      body: `Menu **Topup & Tagihan** muncul bila layanan ini dinyalakan oleh pengelola platform. Topup hanya bisa dipakai saat online.

## Menjual
1. Buka **Topup & Tagihan**, pilih layanan, mis. Pulsa Telkomsel, Token PLN, atau Mobile Legends.
2. Isi nomor tujuan sesuai petunjuk di kolom, mis. nomor HP, nomor meter/ID pelanggan, atau User ID + Zone ID untuk game.
3. Pilih nominal, lalu periksa harganya dan tekan **Jual**.
4. Status tampil langsung: **Diproses**, lalu **Berhasil** (dengan SN/token) atau **Gagal**. Halaman memperbarui status sendiri.
5. Cetak struk. Struk memuat nomor tujuan, status, dan SN/token.

## Produk tidak bisa dipilih?
Produk dimatikan sementara bila stok di provider habis, sedang jam cut-off (tertulis jamnya, WIB), atau sedang gangguan. Alasannya tertulis di bawah produk, dan biasanya pulih sendiri.

## Riwayat
Tab **Riwayat** berisi semua transaksi topup dengan statusnya. Transaksi gagal tidak ditagihkan. Bila status lama tertahan, tunggu beberapa menit; sistem mengecek ulang otomatis.`,
    }),
    a({
      slug: "asisten-ai",
      category: "Mulai",
      title: "Asisten AI",
      summary: "Bertanya cara memakai fitur, ringkasan toko, dan tips usaha.",
      body: `**Asisten AI** menjawab pertanyaan seputar aplikasi dan usahamu, kapan saja.

## Membuka
- Web: tombol bulat **Tanya Asisten** di pojok kanan bawah setiap halaman.
- Aplikasi HP dan komputer: menu **Asisten AI**.

## Yang bisa ditanyakan
- Cara memakai fitur, mis. "Cara menambah varian ukuran?" atau "Kenapa printer Bluetooth tidak terdeteksi?".
- Ringkasan tokomu (sesuai izin peranmu), mis. "Omzet hari ini berapa?", "Barang apa yang hampir habis?", "Produk terlaris bulan ini?".
- Tips usaha, mis. cara menghitung HPP, ide promo, atau menata stok.

Asisten hanya melihat data tokomu sendiri dan tidak bisa mengubah data, membuat transaksi, atau mengganti paket. Untuk itu, ikuti langkah yang ditunjukkan. Jawaban AI bisa keliru, jadi periksa lagi angka penting di menu **Laporan**.

## Batas
Setiap pengguna punya batas pertanyaan per hari (lebih besar untuk paket berbayar). Sisa kuota tampil di bawah kolom pertanyaan. Tekan **Mulai baru** untuk percakapan baru.

> Jangan pernah menuliskan password, PIN, atau kode OTP di chat.`,
    }),
    a({
      slug: "sa-kelola-toko",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: kelola toko, paket toko, dan brand",
      summary: "Mengatur paket, masa aktif, kuota cabang, jenis usaha, penangguhan, notifikasi, dan brand aplikasi.",
      body: `Menu **Kelola toko** adalah pusat kendali semua usaha yang mendaftar.

## Daftar toko
Setiap toko menampilkan pemilik, jenis usaha, paket, masa aktif, dan cabangnya. Yang bisa diubah per toko:
- **Paket** dan **Aktif sampai** (kosong = tanpa batas). Dipakai untuk memberi paket manual, mis. toko uji coba atau pembayaran di luar gateway.
- **Kuota cabang**: jumlah usaha/cabang yang boleh dibuat.
- **Trial (hari dari sekarang)**: memperpanjang masa trial.
- **Jenis usaha**: mengganti jenis usaha (Umum, Retail, Grosir, Kafe, Bengkel, Laundry, Salon). Menu yang tampil di toko ikut berubah.
- **Ditangguhkan**: toko tidak bisa login sampai diaktifkan lagi. Data tetap aman.

Cabang ikut paket toko induknya.

## Kirim notifikasi
Isi judul dan pesan untuk satu toko. Pesan muncul di menu **Notifikasi** toko tersebut.

## Brand aplikasi
**Nama brand** dan **Logo** tampil di halaman login, menu, struk paket Gratis ("Dibuat dengan …"), email, dan Panduan.

## Usaha yang datanya dihapus otomatis
Usaha yang trial-nya habis lama tanpa berlangganan dihapus otomatis. Daftar ini mencatat nama dan email pemiliknya untuk follow-up.

> Ganti password Super Admin di menu **Akun saya** (minimal 12 karakter).`,
    }),
    a({
      slug: "sa-pembayaran",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: pembayaran langganan (Tripay/iPaymu)",
      summary: "Status tagihan, kedaluwarsa 24 jam, Cek status bayar, tandai lunas manual, dan pengaturan gateway.",
      body: `Toko membayar langganan lewat Tripay atau iPaymu (QRIS, VA, dan lainnya). Di Tripay, pembeli memilih metode di halaman pembayaran ARVEPoS; nomor VA dan QRIS tampil di halaman itu juga, sedangkan e-wallet diteruskan ke halaman Tripay. Setelah lunas, paket aktif otomatis, pita trial hilang, dan masa aktif bertambah. Kalau dibayar saat trial masih berjalan, sisa hari trial tidak hangus.

## Status di "Pembayaran terbaru"
- **Menunggu**: tagihan dibuat, belum lunas. Toko melihat tombol **Lanjutkan pembayaran** di semua halaman.
- **Lunas**: gateway menyatakan pembayaran berhasil (callback atau pengecekan berkala).
- **Kedaluwarsa**: tidak dibayar 24 jam (sebagian metode Tripay lebih singkat). Kalau ternyata dibayar, callback tetap melunasinya.
- **Gagal**: ditolak atau dibatalkan gateway.

## Kalau toko sudah bayar tapi masih "Menunggu"
1. Tekan **Cek status bayar**. Sistem menanyakan status langsung dan menjelaskan alasannya: belum dibayar, ReferenceId kosong, nominal kurang, atau beda lingkungan sandbox/production.
2. Kalau uang terbukti masuk (mutasi/dashboard gateway), tekan **Tandai lunas manual…**, isi bukti (no. transaksi), lalu **Tandai lunas**. Tercatat di Riwayat perubahan.

## Pengaturan di server (.env)
- Tripay: \`TRIPAY_API_KEY\`, \`TRIPAY_PRIVATE_KEY\`, \`TRIPAY_MERCHANT_CODE\`, \`TRIPAY_MODE\` (\`production\` untuk uang sungguhan). Selama belum lengkap, tagihan baru tetap lewat iPaymu.
- \`IPAYMU_VA\`, \`IPAYMU_API_KEY\`, \`IPAYMU_ENV\` (\`sandbox\` untuk uji, \`production\` untuk uang sungguhan; kunci sandbox dan production berbeda).
- \`PAYMENT_GATEWAY=ipaymu\` memaksa kembali ke iPaymu. Tagihan lama tetap diselesaikan gateway pembuatnya.
- \`APP_URL\` harus alamat publik HTTPS (mis. https://arvepos.com). Dipakai untuk alamat callback \`/api/tripay/notify\` dan \`/api/ipaymu/notify\`, halaman pilih metode, dan halaman kembali.

> Alasan callback yang tidak melunasi tercatat di log server dengan awalan \`[tripay]\` atau \`[ipaymu]\`.`,
    }),
    a({
      slug: "sa-paket-harga",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: paket & harga",
      summary: "Membuat dan mengubah paket Gratis, Basic, Pro, Bisnis: harga, batas, dan fitur.",
      body: `Menu **Paket & harga** mengatur paket yang dijual di halaman utama, halaman Langganan toko, dan dijawab oleh chat AI.

## Isian per paket
- **Nama**, **Keterangan singkat**, **Urutan**, dan **Dijual** (paket yang tidak dijual tetap berlaku untuk toko yang sudah memakainya).
- **Harga / usaha / bulan (Rp)** dan **Diskon 12 bulan (%)**.
- Batas: **Maks. pengguna aktif / usaha**, **Maks. produk / usaha**, **Maks. usaha/cabang**, **Maks. transaksi / hari / usaha**, **Riwayat laporan (hari)**. Isi -1 untuk tanpa batas.
- **Fitur termasuk**: harga member & grosir, varian, pilihan tambahan, bahan baku & HPP, antrean & layar TV, laporan gabungan cabang.
- **Tulisan promosi di struk** (biasanya untuk paket Gratis).

## Yang perlu diketahui
- Trial memakai paket tertinggi. Setelah trial habis tanpa membayar, toko turun ke paket Gratis dan datanya tetap aman.
- Mengubah harga tidak mengubah tagihan yang sudah dibuat.
- Fitur berbayar seperti **Logo di struk** hanya untuk paket selain Gratis.`,
    }),
    a({
      slug: "sa-halaman-utama-panduan",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: halaman utama dan editor panduan",
      summary: "Mengubah isi halaman promosi, tema, SEO, kontak, FAQ, dan artikel Panduan.",
      body: `## Halaman utama
Menu **Halaman utama** mengatur isi situs promosi: hero, statistik, jenis usaha, fitur, galeri, langkah, tentang, harga, testimoni, **pertanyaan umum (FAQ)**, **kontak** (WhatsApp, email, jam layanan, media sosial), dan ajakan daftar. Setiap bagian bisa disembunyikan.
- Coba tema lain tanpa menyimpan dengan membuka \`/?tema=<nama-tema>\` saat login sebagai Super Admin.
- Kalau halaman utama dimatikan, pengunjung langsung diarahkan ke halaman login.
- FAQ dan kontak juga dipakai chat AI untuk menjawab pengunjung, jadi isi selengkap mungkin.

## Editor panduan
Menu **Editor panduan** mengubah artikel di halaman Panduan (web dan aplikasi HP).
- Setiap artikel punya kategori, judul, ringkasan, isi, gambar, serta **peran** dan **jenis usaha** yang melihatnya (kosong = semua). Artikel dengan peran **Super Admin** saja tidak tampil untuk toko maupun pengunjung.
- Format isi: \`## Subjudul\`, \`1.\` langkah bernomor, \`-\` poin, \`>\` tips, \`**tebal**\`.
- Artikel bawaan untuk fitur baru otomatis ditambahkan, kecuali pernah dihapus.

> Panduan adalah sumber utama jawaban chat AI. Kalau AI menjawab kurang tepat soal fitur, perbaiki atau lengkapi artikelnya di sini.`,
    }),
    a({
      slug: "sa-whatsapp",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: notifikasi WhatsApp",
      summary: "Menyambungkan wa-gateway, pesan otomatis, dan pesan tes.",
      body: `Notifikasi WhatsApp dikirim lewat layanan **wa-gateway** (folder \`wa-gateway/\`) yang berjalan di server.

## Menyambungkan
1. Jalankan wa-gateway dan pindai kode QR dengan nomor WhatsApp pengirim.
2. Isi \`WA_GATEWAY_URL\` dan \`WA_GATEWAY_TOKEN\` di \`.env\` POS (token sama dengan di wa-gateway), lalu restart POS.
3. Buka menu **WhatsApp**. Bagian **Sambungan** menunjukkan status.

## Pesan otomatis
Bisa dinyalakan/dimatikan, mis. **ringkasan penjualan harian pukul 21.00 WIB** ke nomor telepon setiap toko. Ada kuota per usaha per hari (lebih kecil untuk trial/Gratis) supaya nomor tidak diblokir.

## Kirim pesan tes
Kirim satu pesan ke nomor sendiri untuk memastikan sambungan berjalan.

> Jangan memakai fitur ini untuk blast/promosi massal: nomor WhatsApp bisa diblokir.`,
    }),
    a({
      slug: "sa-topup",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: topup, saldo VIP-Reseller, dan penarikan",
      summary: "Menyalakan menu Topup, saldo VIP, produk & harga, transaksi yang perlu dicek, saldo toko, dan penarikan.",
      body: `Toko menjual pulsa, paket data, token PLN, e-money, dan voucher game lewat VIP-Reseller. Rincian teknis ada di \`docs/TOPUP.md\`.

## Menyambungkan
1. Isi \`VIP_RESELLER_API_ID\` dan \`VIP_RESELLER_API_KEY\` di \`.env\`, lalu restart.
2. Di dashboard VIP-Reseller: whitelist IP server dan isi URL callback \`https://<domain>/api/topup/vip-callback\`.
3. Menu **Topup & saldo** › **Atur produk & harga** › **Sinkron sekarang**, lalu nyalakan menu Topup.

Katalog disinkron otomatis tiap 10 menit. Produk yang stoknya habis di provider, sedang jam cut-off, atau gangguan otomatis tidak dijual sementara.

## Saldo VIP-Reseller
Dicek tiap 15 menit dan dari setiap transaksi. Di bawah **Saldo VIP minimal** (bawaan Rp 300.000), semua produk topup dimatikan sementara dan Super Admin diberi tahu. Produk aktif lagi otomatis setelah saldo VIP diisi (manual di dashboard VIP-Reseller).

## Transaksi masih diproses
Kalau koneksi ke VIP putus saat mengirim pesanan, pesanan tidak dikirim ulang. Sistem mencocokkannya dengan riwayat VIP. Yang tidak ketemu setelah 10 menit ditandai **perlu dicek**: periksa di riwayat VIP, lalu pilih berhasil (isi SN) atau **Gagal (kembalikan saldo)**.

## Saldo toko dan penarikan
- **Saldo per usaha**: deposit toko untuk berjualan topup. **Koreksi saldo** (nominal +/− dan alasan) tercatat di riwayat.
- **Penarikan saldo**: transfer manual ke rekening toko, lalu tekan **Sudah ditransfer** (isi no. referensi) atau tolak dengan alasan (saldo kembali).
- **Pengaturan**: untung platform per transaksi, untung toko bawaan, minimal/maksimal isi saldo, saldo maksimal per usaha, minimal & biaya penarikan, jeda antar penarikan.`,
    }),
    a({
      slug: "sa-sosmed",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: upload media sosial ke Buffer",
      summary: "Mengunggah gambar/video promosi ke Cloudinary lalu menyimpannya sebagai draft Buffer.",
      body: `Menu **Upload media sosial** (kelompok Platform) membuat **draft** di Buffer dari gambar atau video. Tidak ada yang diterbitkan otomatis: periksa dan terbitkan dari Buffer.

## Yang perlu disiapkan di server
- Cloudinary: \`CLOUDINARY_CLOUD_NAME\`, \`CLOUDINARY_API_KEY\`, \`CLOUDINARY_API_SECRET\` di \`.env\`.
- CLI buffer-publisher yang sudah terhubung ke akun Buffer: isi \`BUFFER_PUBLISHER_CLI\` (path skrip) dan \`BUFFER_CREDENTIALS\` (path file kredensial) di \`.env\`, lalu restart.
- Opsional: \`SOCIAL_MEDIA_FOLDER\` untuk nama folder di Cloudinary (bawaan arvepos-social).

## Membuat draft
1. Pilih file gambar (JPG, PNG, WebP, GIF) atau video (MP4, MOV, WebM, M4V), maksimal 100 MB.
2. Pilih channel Buffer dan tulis caption (maksimal 5.000 karakter).
3. Tekan **Unggah & buat draft Buffer**. File langsung dari browser ke Cloudinary, lalu server mengecek file itu di Cloudinary sebelum membuat draft.

> Halaman memberi tahu bila Cloudinary atau Buffer belum diatur. Kredensial tidak pernah dikirim ke browser.`,
    }),
    a({
      slug: "seo-harga",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: halaman harga, sitemap, dan robots",
      summary: "Halaman /harga, sitemap.xml, robots.txt, dan alamat canonical untuk mesin pencari.",
      body: `## Halaman /harga
Halaman harga publik membaca paket dari **Paket & harga**, jadi harga, batas, dan potongan tahunan selalu sama dengan yang ditagihkan. Ubah paket di sana; halaman ikut berubah.

## Sitemap dan robots
- \`/sitemap.xml\` berisi halaman publik: beranda (bila aktif), harga, unduh, panduan dan artikelnya (tanpa artikel Super Admin), privasi, syarat.
- \`/robots.txt\` mengizinkan halaman publik, menutup API dan halaman admin, dan menyebut alamat sitemap.
- Alamat lengkap memakai \`APP_URL\` di \`.env\`. Pastikan terisi alamat domain (mis. https://arvepos.com).

> Bila Cloudflare "Managed robots.txt" aktif, isi robots dari Cloudflare bisa menggantikan robots aplikasi. Daftarkan sitemap juga di Google Search Console.`,
    }),
    a({
      slug: "sa-chat-ai",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: chat AI (asisten dan CS otomatis)",
      summary: "Menyambungkan model (mis. 9router), batas harian, info tambahan, dan memantau pertanyaan pengunjung.",
      body: `Chat AI tampil di tiga tempat: **CS otomatis** di halaman utama dan Panduan untuk pengunjung, **asisten** di semua halaman aplikasi web, dan menu **Asisten AI** di aplikasi HP/komputer. Semua paket bisa memakainya.

## Menyambungkan model
Isi di \`.env\` lalu restart:
- \`AI_BASE_URL\`: alamat endpoint bergaya OpenAI sampai \`/v1\`, mis. 9router di VPS yang sama (cek alamat & port di dashboard 9router).
- \`AI_MODEL\`: nama model yang dipakai.
- \`AI_API_KEY\`: kunci API bila diminta.

Di menu **Chat AI**, bagian **Model** menampilkan status dan tombol uji koneksi.

## Pengaturan
- Nyalakan/matikan chat AI dan **topik bebas**. Bawaan: AI hanya menjawab soal aplikasi dan usaha; topik lain ditolak sopan supaya kuota tidak habis.
- **Batas pertanyaan per hari**: paket Gratis, paket berbayar, dan per pengunjung halaman utama (0 = CS halaman utama mati).
- **Nama asisten** dan **info tambahan** (promo, jam CS manusia, kebijakan) yang ikut dipakai AI.

## Dari mana AI tahu jawabannya
Artikel Panduan yang paling cocok dengan pertanyaan, daftar paket & harga, FAQ dan kontak halaman utama, info tambahan, dan untuk pengguna toko: ringkasan data tokonya sendiri sesuai izin perannya (omzet, terlaris, stok menipis). AI tidak bisa mengubah data atau melihat toko lain.

## Pemakaian
Jumlah pertanyaan hari ini dan 7 hari, serta **pertanyaan terbaru pengunjung**. Pakai daftar ini untuk melengkapi FAQ dan info tambahan. Riwayat chat disimpan 90 hari.`,
    }),
    a({
      slug: "sa-server-backup",
      category: "Super Admin",
      roles: SA,
      title: "Super Admin: server, pembaruan, dan backup",
      summary: "Isi .env, memperbarui aplikasi, migrasi database otomatis, backup harian, dan memulihkan data.",
      body: `## Pengaturan server (.env)
Rahasia dan kunci hanya disimpan di \`.env\` di server, jangan dikirim lewat chat. Yang wajib: \`DATABASE_URL\`, \`SESSION_SECRET\`, dan \`APP_URL\` (alamat HTTPS publik). Yang opsional: Tripay, iPaymu, email SMTP (verifikasi daftar dan lupa password), Cloudinary (gambar; tanpa Cloudinary gambar disimpan di server sendiri di folder \`data/uploads\`), WhatsApp, VIP-Reseller, chat AI, dan unduhan APK. Daftar lengkap ada di \`.env.example\`.

## Memperbarui aplikasi
1. Salin kode baru ke server, \`npm ci\`, lalu \`npm run build\`.
2. Restart (mis. \`pm2 restart pos\`). **Migrasi database berjalan otomatis saat start**; data lama tetap ada.
3. Cek log dengan \`pm2 logs pos\`.

> Jangan menimpa database server dengan "database kosong": semua data toko akan hilang.

## Backup
- Jadwalkan \`npm run backup\` setiap hari, mis. cron \`0 2 * * * cd /opt/pos && npm run backup\`. Hasil diperiksa (integrity check) dan backup lebih tua dari 14 hari dihapus.
- Salin ke luar server: isi \`BACKUP_COPY_CMD\` (mis. \`rclone copy {file} gdrive:pos-backup\`) dan \`BACKUP_ENCRYPT_KEY\` supaya salinannya terenkripsi. Simpan kata sandinya di pengelola password.
- **Gambar** yang disimpan di server sendiri ada di folder \`data/uploads\` (bukan di database). Salin juga ke luar server, mis. cron \`30 2 * * * rclone sync /opt/pos/data/uploads gdrive:pos-uploads\`. Tidak perlu bila memakai Cloudinary.
- Status backup terakhir tampil di **Kelola toko** › **Backup database**. Peringatan "Belum ada backup" berarti jadwal belum berjalan.

## Memulihkan
\`BACKUP_ENCRYPT_KEY=... npm run backup:decrypt -- file.db.enc pulih.db\`, hentikan aplikasi, ganti file database dengan hasilnya, lalu jalankan lagi.

## Aplikasi HP
Taruh file APK di \`data/downloads/\` (atau isi \`ANDROID_APK_URL\`) supaya halaman /unduh menawarkannya. \`MIN_APP_BUILD\` memaksa aplikasi lama memperbarui.`,
    }),
  ],
};
