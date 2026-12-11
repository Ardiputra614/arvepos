import { z } from "zod";

// Isi halaman utama (company profile) yang diatur Super Admin di /admin/landing.
// Isi disimpan sebagai satu JSON di platform_settings (key "landing"), terpisah dari desain:
// tema hanya menentukan tampilan, jadi mengganti tema tidak mengubah teks dan gambar.
// File ini dipakai server dan editor di browser, jadi tidak boleh mengimpor modul server.

export const THEMES = [
  { id: "segar", label: "Segar", description: "Terang, biru ARVEPoS dan kuning label harga. Cocok untuk kesan bersih dan ramah." },
  { id: "malam", label: "Malam", description: "Latar hijau gelap dengan struk yang menyala. Cocok untuk kesan modern dan tegas." },
] as const;
export type ThemeId = (typeof THEMES)[number]["id"];
export const THEME_IDS = THEMES.map((t) => t.id) as [ThemeId, ...ThemeId[]];

export const SECTION_KEYS = ["stats", "businessTypes", "features", "showcase", "steps", "about", "pricing", "testimonials", "faq", "contact", "cta"] as const;
export type SectionKey = (typeof SECTION_KEYS)[number];
export const SECTION_LABEL: Record<SectionKey, string> = {
  stats: "Fakta singkat",
  businessTypes: "Jenis usaha",
  features: "Fitur",
  showcase: "Tampilan aplikasi",
  steps: "Cara mulai",
  about: "Tentang kami",
  pricing: "Harga",
  testimonials: "Testimoni",
  faq: "Pertanyaan umum",
  contact: "Kontak",
  cta: "Ajakan daftar",
};

const text = (max: number) => z.string().trim().max(max);
const img = z.string().trim().max(500); // dicek lagi di server: harus dari Cloudinary sendiri
const list = <T extends z.ZodTypeAny>(item: T, max: number) => z.array(item).max(max);

export const landingSchema = z.object({
  enabled: z.boolean(),
  theme: z.enum(THEME_IDS),
  accent: z.union([z.literal(""), z.string().regex(/^#[0-9a-fA-F]{6}$/, "Warna harus format #RRGGBB.")]),
  order: z.array(z.enum(SECTION_KEYS)).max(SECTION_KEYS.length),
  seo: z.object({ title: text(70), description: text(160), image: img }),
  nav: z.object({ loginLabel: text(20), ctaLabel: text(24) }),
  hero: z.object({
    title: text(90).min(3, "Judul utama wajib diisi."),
    subtitle: text(240),
    primaryLabel: text(30),
    secondaryLabel: text(30),
    image: img,
    receiptTitle: text(30),
    receiptLines: list(z.object({ label: text(40), value: text(16) }), 8),
    receiptTotalLabel: text(24),
    receiptTotalValue: text(20),
  }),
  stats: z.object({ show: z.boolean(), items: list(z.object({ value: text(16), label: text(50) }), 6) }),
  businessTypes: z.object({
    show: z.boolean(),
    title: text(80),
    subtitle: text(240),
    items: list(z.object({ name: text(30), description: text(240), image: img, points: list(text(80), 6) }), 10),
  }),
  features: z.object({ show: z.boolean(), title: text(80), subtitle: text(240), items: list(z.object({ title: text(50), description: text(200) }), 15) }),
  showcase: z.object({ show: z.boolean(), title: text(80), subtitle: text(240), items: list(z.object({ image: img, caption: text(80) }), 8) }),
  steps: z.object({ show: z.boolean(), title: text(80), items: list(z.object({ title: text(50), description: text(200) }), 6) }),
  about: z.object({ show: z.boolean(), title: text(80), body: text(2000), image: img, points: list(z.object({ title: text(40), description: text(240) }), 4) }),
  pricing: z.object({
    show: z.boolean(),
    title: text(80),
    subtitle: text(240),
    freeName: text(24),
    freeFeatures: list(text(80), 8),
    proName: text(24),
    proFeatures: list(text(80), 10),
    proPriceFallback: text(40),
    note: text(240),
  }),
  testimonials: z.object({
    show: z.boolean(),
    title: text(80),
    items: list(z.object({ quote: text(400), name: text(50), role: text(60), photo: img }), 9),
  }),
  faq: z.object({ show: z.boolean(), title: text(80), items: list(z.object({ q: text(140), a: text(800) }), 15) }),
  contact: z.object({
    show: z.boolean(),
    title: text(80),
    subtitle: text(240),
    whatsapp: text(20),
    email: z.union([z.literal(""), z.string().trim().email("Format email kontak tidak valid.").max(100)]),
    phone: text(24),
    address: text(240),
    hours: text(80),
    mapsUrl: text(300),
    instagram: text(300),
    facebook: text(300),
    tiktok: text(300),
    youtube: text(300),
  }),
  cta: z.object({ show: z.boolean(), title: text(90), subtitle: text(240), label: text(30) }),
  footer: z.object({ text: text(240) }),
});

export type LandingContent = z.infer<typeof landingSchema>;

// Isi bawaan. Teks `{brand}` diganti nama brand saat ditampilkan, jadi tetap benar saat brand diganti.
// Testimoni sengaja kosong dan disembunyikan: isi hanya dengan testimoni asli dari pelanggan.
export const DEFAULT_LANDING: LandingContent = {
  enabled: true,
  theme: "segar",
  accent: "",
  order: [...SECTION_KEYS],
  seo: {
    title: "{brand}: Aplikasi Kasir Online untuk UMKM & Semua Usaha",
    description: "Aplikasi kasir (POS) online untuk UMKM: jualan cepat, stok otomatis, struk printer termal, laporan, dan banyak cabang. Bisa di HP, tablet, dan laptop.",
    image: "",
  },
  nav: { loginLabel: "Masuk", ctaLabel: "Coba 14 hari" },
  hero: {
    title: "Kasir yang paham cara usahamu berjualan.",
    subtitle:
      "Toko kelontong, grosir, kafe, laundry, atau bengkel. Pilih jenis usahamu saat daftar, dan {brand} hanya menampilkan fitur yang kamu pakai.",
    primaryLabel: "Coba gratis 14 hari",
    secondaryLabel: "Lihat fitur",
    image: "",
    receiptTitle: "{brand}",
    receiptLines: [
      { label: "Jual cepat, scan barcode", value: "✓" },
      { label: "Stok berkurang sendiri", value: "✓" },
      { label: "Struk printer 58/80 mm", value: "✓" },
      { label: "Laporan harian s.d. tahunan", value: "✓" },
      { label: "Banyak cabang, satu akun", value: "✓" },
    ],
    receiptTotalLabel: "Trial 14 hari",
    receiptTotalValue: "Rp 0",
  },
  stats: {
    show: true,
    items: [
      { value: "6", label: "jenis usaha dengan fitur sendiri" },
      { value: "5", label: "peran: owner, admin, manager, kasir, gudang" },
      { value: "58/80 mm", label: "struk printer termal" },
      { value: "0 install", label: "cukup buka di browser" },
    ],
  },
  businessTypes: {
    show: true,
    title: "Satu aplikasi, fitur mengikuti usahamu",
    subtitle: "Menu yang tidak kamu perlukan disembunyikan, jadi kasir tidak bingung dan tim cepat belajar.",
    items: [
      {
        name: "Retail",
        description: "Toko kelontong, minimarket, toko pakaian, dan toko perlengkapan.",
        image: "",
        points: ["Scan barcode atau cari nama produk", "Peringatan stok menipis", "Harga member dan poin pelanggan", "Struk langsung dari printer termal"],
      },
      {
        name: "Grosir",
        description: "Distributor dan toko grosir yang menjual dalam jumlah besar.",
        image: "",
        points: ["Tiga level harga: umum, member, grosir", "Harga otomatis mengikuti jenis pelanggan", "Stok masuk dan penyesuaian tercatat", "Laporan per kasir dan metode bayar"],
      },
      {
        name: "Kafe",
        description: "Kafe, kedai kopi, restoran, dan usaha makanan.",
        image: "",
        points: ["Resep dari bahan baku", "Modal (HPP) dihitung dari bahan", "Catat produksi dan pembelian bahan", "Pembayaran tunai, QRIS, kartu, transfer"],
      },
      {
        name: "Laundry",
        description: "Laundry kiloan dan satuan.",
        image: "",
        points: ["Hitung per kilo, boleh desimal", "Status: diterima, diproses, selesai, diambil", "Layanan tanpa stok", "Nota untuk pelanggan saat ambil"],
      },
      {
        name: "Bengkel",
        description: "Bengkel motor, mobil, dan jasa servis.",
        image: "",
        points: ["Data kendaraan dan plat nomor di nota", "Jasa servis dan suku cadang dalam satu nota", "Status pengerjaan", "Stok suku cadang tetap terhitung"],
      },
      {
        name: "Barbershop / salon",
        description: "Barbershop, salon, dan jasa perawatan.",
        image: "",
        points: ["Antrean walk-in dengan pilihan kapster", "Layar TV memanggil nomor dengan suara", "Bayar langsung dari kartu antrean", "Layanan dan produk dalam satu nota"],
      },
      {
        name: "Umum",
        description: "Belum yakin? Semua menu tampil, kamu bisa pakai fitur apa saja.",
        image: "",
        points: ["Semua fitur aktif", "Barang dan layanan", "Bahan baku dan produksi", "Cocok untuk usaha campuran"],
      },
    ],
  },
  features: {
    show: true,
    title: "Yang kamu dapat",
    subtitle: "Semua yang dibutuhkan toko sehari-hari, dari buka shift sampai tutup buku.",
    items: [
      { title: "Kasir cepat", description: "Scan barcode, diskon, dan bayar tunai, QRIS, kartu, atau transfer. Bisa dari laptop, tablet, atau HP." },
      { title: "Stok otomatis", description: "Stok berkurang setiap ada penjualan. Peringatan saat stok menipis, dan setiap penyesuaian tercatat." },
      { title: "Struk printer termal", description: "Cetak struk 58 atau 80 mm, cetak ulang kapan saja, lengkap dengan info bank untuk kartu dan transfer." },
      { title: "Laporan penjualan", description: "Omzet, modal, dan laba kotor per hari, bulan, atau tahun. Bisa difilter per kasir dan diunduh CSV." },
      { title: "Banyak cabang", description: "Satu akun owner untuk semua cabang, dengan ringkasan gabungan dan staf per cabang." },
      { title: "Hak akses per peran", description: "Kasir hanya melihat kasir, gudang mengurus stok, manager membaca laporan, owner memegang semuanya." },
      { title: "Shift dan kas", description: "Buka shift dengan modal awal, tutup dengan hitung kas, dan lihat selisihnya. Pengeluaran harian juga tercatat." },
      { title: "Retur dan pembatalan", description: "Retur sebagian atau penuh, stok kembali otomatis, dan semua perubahan masuk riwayat." },
      { title: "Pelanggan dan poin", description: "Simpan data pelanggan, beri harga member atau grosir, dan kumpulkan poin." },
    ],
  },
  showcase: { show: true, title: "Lihat tampilannya", subtitle: "Beberapa layar dari aplikasi.", items: [] },
  steps: {
    show: true,
    title: "Mulai dalam tiga langkah",
    items: [
      { title: "Daftar dan pilih jenis usaha", description: "Isi nama usaha dan email, lalu pilih jenis usahamu. Fitur langsung menyesuaikan." },
      { title: "Masukkan produk", description: "Tambah produk lengkap dengan foto, harga, stok, dan kategori." },
      { title: "Mulai berjualan", description: "Buka menu Kasir, tambahkan staf, dan sambungkan printer termal." },
    ],
  },
  about: {
    show: true,
    title: "Tentang {brand}",
    body:
      "{brand} dibuat untuk pemilik usaha yang ingin tokonya rapi tanpa harus belajar sistem yang rumit. Kami percaya aplikasi kasir harus mengikuti cara usaha berjalan, bukan sebaliknya.\n\nItu sebabnya satu aplikasi bisa dipakai toko kelontong, kafe, laundry, sampai bengkel, dengan menu yang menyesuaikan masing-masing.",
    image: "",
    points: [
      { title: "Visi", description: "Membantu setiap usaha kecil dan menengah di Indonesia mencatat penjualan dengan rapi." },
      { title: "Misi", description: "Membuat aplikasi kasir yang mudah dipakai, terjangkau, dan bisa tumbuh bersama usahamu." },
    ],
  },
  pricing: {
    show: true,
    title: "Harga sederhana",
    subtitle: "Mulai gratis dengan trial 14 hari semua fitur. Setelah itu tetap bisa jualan dengan paket Gratis, atau pilih paket yang pas untuk usahamu.",
    freeName: "Trial 14 hari",
    freeFeatures: ["Semua fitur paket tertinggi selama 14 hari", "1 usaha", "Pengguna dan produk tanpa batas", "Tanpa kartu kredit"],
    proName: "Pro",
    proFeatures: ["Pengguna dan produk tanpa batas", "Tambah cabang sesuai kebutuhan", "Semua fitur sesuai jenis usaha", "Ringkasan gabungan semua cabang"],
    proPriceFallback: "Hubungi kami",
    note: "Harga dihitung per usaha/cabang, hemat bila bayar 12 bulan. Bayar lewat QRIS atau transfer virtual account. Langganan berakhir? Usaha turun ke paket Gratis dan data tetap aman.",
  },
  testimonials: { show: false, title: "Kata mereka", items: [] },
  faq: {
    show: true,
    title: "Pertanyaan umum",
    items: [
      { q: "Perlu install aplikasi?", a: "Tidak. Cukup buka {brand} di browser laptop, tablet, atau HP." },
      { q: "Printer apa yang bisa dipakai?", a: "Printer termal 58 mm atau 80 mm. Struk juga bisa dicetak lewat printer biasa dari browser." },
      { q: "Bisa untuk banyak cabang?", a: "Bisa. Owner menambah cabang dari menu Usaha saya, dan setiap cabang punya staf sendiri. Harga paket dihitung per usaha/cabang." },
      { q: "Apakah jenis usaha bisa diganti?", a: "Jenis usaha dipilih saat daftar supaya fitur langsung sesuai. Jika perlu diganti, hubungi kami." },
      { q: "Bagaimana dengan keamanan data?", a: "Data setiap usaha terpisah, setiap peran hanya melihat yang ia perlukan, dan semua perubahan penting tercatat di riwayat." },
      { q: "Bagaimana cara bayar langganan?", a: "Dari menu Pengaturan, pilih paket dan jumlah bulan dan bayar lewat QRIS atau virtual account. Paket aktif otomatis setelah pembayaran diterima." },
      { q: "Apa yang terjadi setelah trial 14 hari?", a: "Jika berlangganan, semua data tetap dan kamu lanjut berjualan. Jika tidak, usaha otomatis memakai paket Gratis (batas transaksi per hari dan fitur dasar). Semua data tetap aman dan fitur lengkap aktif lagi begitu berlangganan." },
    ],
  },
  contact: {
    show: true,
    title: "Hubungi kami",
    subtitle: "Ada pertanyaan atau ingin dibantu memulai? Kami siap membantu.",
    whatsapp: "",
    email: "",
    phone: "",
    address: "",
    hours: "",
    mapsUrl: "",
    instagram: "",
    facebook: "",
    tiktok: "",
    youtube: "",
  },
  cta: { show: true, title: "Siap merapikan usahamu?", subtitle: "Coba gratis 14 hari, pilih jenis usaha, dan mulai berjualan hari ini.", label: "Coba gratis 14 hari" },
  footer: { text: "Aplikasi kasir untuk semua jenis usaha." },
};

// Semua kolom gambar dalam isi, untuk validasi di server.
export function landingImages(c: LandingContent): string[] {
  return [
    c.seo.image,
    c.hero.image,
    c.about.image,
    ...c.businessTypes.items.map((i) => i.image),
    ...c.showcase.items.map((i) => i.image),
    ...c.testimonials.items.map((i) => i.photo),
  ].filter(Boolean);
}

// Urutan bagian yang valid: tanpa duplikat, dan bagian yang belum ada ditambahkan di akhir.
export function normalizeOrder(order: readonly string[]): SectionKey[] {
  const seen = new Set<SectionKey>();
  for (const k of order) if ((SECTION_KEYS as readonly string[]).includes(k)) seen.add(k as SectionKey);
  for (const k of SECTION_KEYS) seen.add(k);
  return [...seen];
}

// Nomor WhatsApp ke format internasional tanpa tanda: 0812… menjadi 62812….
export function normalizeWhatsapp(raw: string): string {
  const digits = raw.replace(/\D/g, "");
  if (!digits) return "";
  if (digits.startsWith("0")) return `62${digits.slice(1)}`;
  return digits;
}
