// Daftar tombol pintas keyboard (komputer/laptop). Dipakai jendela bantuan (F1) dan halaman Panduan,
// supaya yang tertulis selalu sama dengan yang dipasang di halaman.

export type Shortcut = { keys: string[]; label: string };
export type ShortcutSection = { title: string; items: Shortcut[] };

export const HELP_SHORTCUT: Shortcut = { keys: ["F1", "?"], label: "Tampilkan daftar tombol pintas" };

// Kasir: tombol dikelompokkan seperti keyboard. F1–F4 = cari & tambah barang (urut kiri ke kanan),
// F6–F9 = pembayaran (F5 dilewati karena memuat ulang halaman). Metode bayar Alt+1–4 berdampingan.
export const POS_SHORTCUTS: ShortcutSection[] = [
  {
    title: "Cari & tambah barang (F1–F4)",
    items: [
      { keys: ["F2", "/"], label: "Ke kotak cari produk" },
      { keys: ["Enter"], label: "Di kotak cari: tambah produk sesuai barcode/SKU, atau satu-satunya hasil pencarian" },
      { keys: ["F3"], label: "Scan barcode dengan kamera" },
      { keys: ["F4"], label: "Pilih pelanggan" },
    ],
  },
  {
    title: "Pembayaran (F6–F9)",
    items: [
      { keys: ["F6"], label: "Isi diskon" },
      { keys: ["F7"], label: "Isi uang diterima (tunai)" },
      { keys: ["F8"], label: "Uang pas" },
      { keys: ["F9", "Ctrl+Enter"], label: "Bayar (juga Enter di kotak uang diterima)" },
      { keys: ["Alt+1", "Alt+2", "Alt+3", "Alt+4"], label: "Tunai / QRIS / Kartu / Transfer" },
    ],
  },
  {
    title: "Keranjang",
    items: [
      { keys: ["+", "−"], label: "Tambah / kurangi jumlah barang terakhir" },
      { keys: ["Delete"], label: "Hapus barang terakhir dari keranjang" },
      { keys: ["Alt+X"], label: "Kosongkan keranjang" },
      { keys: ["Alt+L"], label: "Tambah layanan custom" },
      { keys: ["Alt+M"], label: "Kafe: ganti makan di sini / bawa pulang" },
    ],
  },
  {
    title: "Umum",
    items: [HELP_SHORTCUT, { keys: ["Esc"], label: "Tutup jendela / hapus pencarian" }],
  },
];

export const RECEIPT_SHORTCUTS: ShortcutSection[] = [
  {
    title: "Struk",
    items: [
      { keys: ["Ctrl+P", "P"], label: "Cetak struk (ukuran kertas sesuai pilihan 58/80 mm)" },
      { keys: ["T"], label: "Cetak tiket antrean (bila ada)" },
      { keys: ["Enter", "F2"], label: "Transaksi baru (kembali ke Kasir)" },
      HELP_SHORTCUT,
    ],
  },
];

// Papan antrean: angka 1–6 berurutan sesuai alur (juga dari numpad). Huruf lama tetap bisa dipakai.
export const QUEUE_SHORTCUTS: ShortcutSection[] = [
  {
    title: "Papan antrean (angka 1–6)",
    items: [
      { keys: ["1", "N"], label: "Panggil nomor berikutnya" },
      { keys: ["2", "U"], label: "Panggil ulang nomor yang sedang dipanggil di loket ini" },
      { keys: ["3", "L"], label: "Mulai layani nomor yang sedang dipanggil" },
      { keys: ["4", "S"], label: "Selesai (nomor yang sedang dipanggil/dilayani di loket ini)" },
      { keys: ["5", "T"], label: "Tidak datang / lewati nomor yang sedang dipanggil" },
      { keys: ["6", "A"], label: "Ambil nomor baru" },
      { keys: ["Esc"], label: "Tutup form" },
      HELP_SHORTCUT,
    ],
  },
];

/** Teks Markdown sederhana (format Panduan) dari daftar pintasan. */
export function shortcutGuideText(sections: ShortcutSection[]): string {
  return sections.map((s) => `**${s.title}**\n\n${s.items.map((i) => `- **${i.keys.join(" / ")}**: ${i.label}`).join("\n")}`).join("\n\n");
}
