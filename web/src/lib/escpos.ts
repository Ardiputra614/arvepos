// Pembuat perintah ESC/POS untuk printer struk termal (58 mm atau 80 mm).
// Murni tanpa dependensi, jadi bisa dipakai di server (unduh) maupun di browser (cetak langsung).
// Printer struk umumnya hanya mengenal ASCII di halaman kode standar, jadi karakter lain diganti "?".

export type PaperWidth = 58 | 80;

/** options: pilihan tambahan, dicetak di baris sendiri di bawah nama ("  + Less sugar"). */
export type ReceiptLine = { name: string; qty: number; unit?: string; price: number; subtotal: number; options?: string[] };

export type ReceiptData = {
  shopName: string;
  address?: string | null;
  phone?: string | null;
  number: string;
  dateText: string;
  cashier: string;
  items: ReceiptLine[];
  subtotal: number;
  discount: number;
  tax: number;
  total: number;
  paymentMethod: string;
  paid: number;
  change: number;
  footer?: string | null;
  /**
   * Struk sekaligus tiket antrean: nomor (mis. "A-12") dicetak besar di bagian bawah, dengan perkiraan
   * waktu siap untuk pesanan kafe.
   */
  queueLabel?: string | null;
  queueEtaMinutes?: number | null;
  /** Jam perkiraan siap, mis. "13.01". */
  queueReadyText?: string | null;
  /** Kafe: "Makan di sini" / "Bawa pulang". */
  dineLabel?: string | null;
  /** Baris promosi kecil di paling bawah (paket Gratis), mis. "Dibuat dengan Kasirku". */
  branding?: string | null;
  // Baris tambahan di bawah kasir, mis. pelanggan, nopol, mekanik, status pesanan.
  extraLines?: { label: string; value: string }[];
  voided?: boolean; // transaksi dibatalkan: dicetak tanda DIBATALKAN
  /** Logo toko (hitam-putih), dicetak di paling atas: lebar w titik (kelipatan 8), raster = bit per baris. */
  logo?: { w: number; h: number; raster: Uint8Array } | null;
};

/** Perintah ESC/POS "GS v 0" untuk mencetak gambar raster (logo). */
export function rasterImage(w: number, h: number, raster: Uint8Array): number[] {
  const xb = w / 8;
  return [GS, 0x76, 0x30, 0, xb & 0xff, (xb >> 8) & 0xff, h & 0xff, (h >> 8) & 0xff, ...raster];
}

const ESC = 0x1b;
const GS = 0x1d;
const LF = 0x0a;

// Jumlah karakter per baris untuk font standar.
export function columnsFor(width: PaperWidth): number {
  return width === 58 ? 32 : 48;
}

export function formatMoney(n: number): string {
  const sign = n < 0 ? "-" : "";
  return `${sign}${Math.abs(Math.round(n)).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ".")}`;
}

function ascii(s: string): string {
  return s.replace(/[^\x20-\x7e]/g, "?");
}

// Satu baris dengan teks kiri dan kanan, dipotong agar tidak melebihi lebar.
export function row(left: string, right: string, cols: number): string {
  const r = ascii(right);
  const room = cols - r.length - 1;
  const l = ascii(left).slice(0, Math.max(0, room));
  return l + " ".repeat(Math.max(1, cols - l.length - r.length)) + r;
}

// Teks yang dibungkus per kata agar tidak terpotong di tengah kata.
export function wrap(text: string, cols: number): string[] {
  const out: string[] = [];
  let line = "";
  for (const word of ascii(text).split(/\s+/).filter(Boolean)) {
    if (word.length > cols) {
      if (line) out.push(line);
      line = "";
      for (let i = 0; i < word.length; i += cols) out.push(word.slice(i, i + cols));
      continue;
    }
    if (!line) {
      line = word;
    } else if (line.length + 1 + word.length <= cols) {
      line += " " + word;
    } else {
      out.push(line);
      line = word;
    }
  }
  if (line) out.push(line);
  return out;
}

// Mengubah data struk menjadi byte siap kirim ke printer.
export function buildReceipt(data: ReceiptData, width: PaperWidth = 80): Uint8Array {
  const cols = columnsFor(width);
  const dash = "-".repeat(cols);
  const bytes: number[] = [];
  const text = (s: string) => {
    for (const ch of Array.from(s)) bytes.push(ch.charCodeAt(0));
  };
  const line = (s = "") => {
    text(s);
    bytes.push(LF);
  };
  const align = (n: 0 | 1 | 2) => bytes.push(ESC, 0x61, n); // 0 kiri, 1 tengah, 2 kanan
  const bold = (on: boolean) => bytes.push(ESC, 0x45, on ? 1 : 0);

  bytes.push(ESC, 0x40); // reset printer

  align(1);
  if (data.logo && data.logo.raster.length === (data.logo.w / 8) * data.logo.h) {
    bytes.push(...rasterImage(data.logo.w, data.logo.h, data.logo.raster));
    bytes.push(LF);
  }
  bold(true);
  for (const l of wrap(data.shopName, cols)) line(l);
  bold(false);
  for (const l of [...wrap(data.address ?? "", cols), ...(data.phone ? [ascii(data.phone)] : [])]) line(l);
  align(0);
  line(dash);
  line(row("No", data.number, cols));
  line(row("Tanggal", data.dateText, cols));
  line(row("Kasir", data.cashier, cols));
  for (const x of data.extraLines ?? []) line(row(x.label, x.value, cols));
  if (data.dineLabel) {
    align(1);
    bold(true);
    line(`** ${ascii(data.dineLabel).toUpperCase()} **`);
    bold(false);
    align(0);
  }
  if (data.voided) {
    align(1);
    bold(true);
    line("** DIBATALKAN **");
    bold(false);
    align(0);
  }
  line(dash);

  for (const it of data.items) {
    for (const l of wrap(it.name, cols)) line(l);
    for (const o of it.options ?? []) for (const l of wrap(`  + ${o}`, cols)) line(l);
    line(row(`  ${it.qty}${it.unit ? ` ${it.unit}` : ""} x ${formatMoney(it.price)}`, formatMoney(it.subtotal), cols));
  }
  line(dash);

  line(row("Subtotal", formatMoney(data.subtotal), cols));
  if (data.discount > 0) line(row("Diskon", "-" + formatMoney(data.discount), cols));
  if (data.tax > 0) line(row("Pajak", formatMoney(data.tax), cols));
  bold(true);
  line(row("TOTAL", formatMoney(data.total), cols));
  bold(false);
  line(row(data.paymentMethod, formatMoney(data.paid), cols));
  if (data.change > 0) line(row("Kembali", formatMoney(data.change), cols));
  line(dash);

  align(1);
  if (data.queueLabel) {
    // Struk sekaligus tiket antrean: nomor dua kali lebih besar, lalu perkiraan siap.
    line("No. Antrean");
    bold(true);
    bytes.push(GS, 0x21, 0x11); // lebar & tinggi 2x
    line(ascii(data.queueLabel));
    bytes.push(GS, 0x21, 0x00);
    bold(false);
    if (data.queueEtaMinutes) {
      line(`Estimasi ${data.queueEtaMinutes} menit`);
      if (data.queueReadyText) {
        bold(true);
        line(`Siap sekitar ${ascii(data.queueReadyText)}`);
        bold(false);
      }
    }
    line(dash);
  }
  for (const l of wrap(data.footer ?? "", cols)) line(l);
  if (data.branding) for (const l of wrap(data.branding, cols)) line(l);
  bytes.push(LF, LF, LF);
  bytes.push(GS, 0x56, 0x42, 0x00); // potong kertas (partial cut)
  return Uint8Array.from(bytes);
}

// Struk sebagai teks biasa (tanpa kode printer), mis. untuk dikirim lewat WhatsApp.
export function receiptText(data: ReceiptData, width: PaperWidth = 58): string {
  const cols = columnsFor(width);
  const dash = "-".repeat(cols);
  const center = (s: string) => {
    const pad = Math.floor((cols - s.length) / 2);
    return pad > 0 ? " ".repeat(pad) + s : s;
  };
  const out: string[] = [];
  out.push(...wrap(data.shopName, cols).map(center));
  out.push(...wrap(data.address ?? "", cols).map(center));
  if (data.phone) out.push(center(ascii(data.phone)));
  out.push(dash, row("No", data.number, cols), row("Tanggal", data.dateText, cols), row("Kasir", data.cashier, cols));
  for (const x of data.extraLines ?? []) out.push(row(x.label, x.value, cols));
  if (data.dineLabel) out.push(center(`** ${ascii(data.dineLabel).toUpperCase()} **`));
  if (data.voided) out.push(center("** DIBATALKAN **"));
  out.push(dash);
  for (const it of data.items) {
    out.push(...wrap(it.name, cols));
    for (const o of it.options ?? []) out.push(...wrap(`  + ${o}`, cols));
    out.push(row(`  ${it.qty}${it.unit ? ` ${it.unit}` : ""} x ${formatMoney(it.price)}`, formatMoney(it.subtotal), cols));
  }
  out.push(dash, row("Subtotal", formatMoney(data.subtotal), cols));
  if (data.discount > 0) out.push(row("Diskon", "-" + formatMoney(data.discount), cols));
  if (data.tax > 0) out.push(row("Pajak", formatMoney(data.tax), cols));
  out.push(row("TOTAL", formatMoney(data.total), cols), row(data.paymentMethod, formatMoney(data.paid), cols));
  if (data.change > 0) out.push(row("Kembali", formatMoney(data.change), cols));
  out.push(dash);
  if (data.queueLabel) {
    out.push(center("No. Antrean"), center(`*** ${ascii(data.queueLabel)} ***`));
    if (data.queueEtaMinutes) {
      out.push(center(`Estimasi ${data.queueEtaMinutes} menit`));
      if (data.queueReadyText) out.push(center(`Siap sekitar ${ascii(data.queueReadyText)}`));
    }
    out.push(dash);
  }
  out.push(...wrap(data.footer ?? "", cols).map(center));
  if (data.branding) out.push(...wrap(data.branding, cols).map(center));
  return out.join("\n");
}

export type QueueTicketPrint = { shopName: string; label: string; lines: string[]; dateText: string; footer?: string | null };

/** Tiket antrean: nomor besar (tinggi & lebar 4×) di tengah, lalu nama, tanggal, dan catatan. */
export function buildQueueTicket(data: QueueTicketPrint, width: PaperWidth = 58): Uint8Array {
  const cols = columnsFor(width);
  const bytes: number[] = [];
  const text = (s: string) => {
    for (const ch of Array.from(ascii(s))) bytes.push(ch.charCodeAt(0));
  };
  const line = (s = "") => {
    text(s);
    bytes.push(LF);
  };
  bytes.push(ESC, 0x40, ESC, 0x61, 1); // reset, rata tengah
  bytes.push(ESC, 0x45, 1);
  for (const l of wrap(data.shopName, cols)) line(l);
  bytes.push(ESC, 0x45, 0);
  line("Nomor antrean");
  bytes.push(GS, 0x21, 0x33); // ukuran karakter 4x lebar, 4x tinggi
  line(data.label);
  bytes.push(GS, 0x21, 0x00);
  for (const l of data.lines) for (const w of wrap(l, cols)) line(w);
  line(data.dateText);
  line("-".repeat(cols));
  for (const l of wrap(data.footer ?? "Mohon tunggu sampai nomor dipanggil.", cols)) line(l);
  bytes.push(LF, LF, LF, GS, 0x56, 0x42, 0x00); // potong kertas
  return new Uint8Array(bytes);
}
