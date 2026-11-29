const rupiah = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  maximumFractionDigits: 0,
});

export function formatRupiah(n: number): string {
  return rupiah.format(n);
}

// Di browser, tanggal dari server berupa teks ISO; diubah ke Date dulu.
const asDate = (d: Date | number | string): Date | number => (typeof d === "string" ? new Date(d) : d);

export function formatDateTime(d0: Date | number | string): string {
  const d = asDate(d0);
  const date = typeof d === "number" ? new Date(d) : d;
  return new Intl.DateTimeFormat("id-ID", {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: "Asia/Jakarta",
  }).format(date);
}

export function formatDate(d0: Date | number | string): string {
  const d = asDate(d0);
  const date = typeof d === "number" ? new Date(d) : d;
  return new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeZone: "Asia/Jakarta" }).format(date);
}

// Kunci tanggal (YYYY-MM-DD) dalam zona WIB, dipakai untuk pengelompokan laporan.
export function dayKey(d0: Date | string): string {
  const d = new Date(d0);
  return new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta" }).format(d);
}

export function slugify(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 40);
}
