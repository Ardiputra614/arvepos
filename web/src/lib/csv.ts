// Tanggal ditulis dalam waktu Indonesia Barat (UTC+7), sama dengan tampilan aplikasi.
export function formatJakarta(d: Date): string {
  const p = new Intl.DateTimeFormat("sv-SE", {
    timeZone: "Asia/Jakarta",
    year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23",
  }).format(d);
  return p + "+07:00"; // format sv-SE: YYYY-MM-DD HH:mm:ss
}

// Pembuatan CSV untuk ekspor. Nilai teks yang diawali =, +, -, @ diberi apostrof
// supaya Excel atau Sheets tidak menjalankannya sebagai rumus (CSV injection).
export function csvCell(value: unknown): string {
  if (value === null || value === undefined) return "";
  if (typeof value === "number") return String(value); // angka tidak perlu diberi apostrof
  let s = value instanceof Date ? formatJakarta(value) : String(value);
  if (/^[=+\-@\t\r]/.test(s)) s = `'${s}`;
  return /[",\n\r]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
}

// BOM di awal agar Excel membaca UTF-8 (nama produk berbahasa Indonesia) dengan benar.
export function toCsv(headers: string[], rows: unknown[][]): string {
  const lines = [headers.map(csvCell).join(","), ...rows.map((r) => r.map(csvCell).join(","))];
  return "﻿" + lines.join("\r\n") + "\r\n";
}

export function csvResponse(filename: string, body: string): Response {
  return new Response(body, {
    headers: {
      "Content-Type": "text/csv; charset=utf-8",
      "Content-Disposition": `attachment; filename="${filename}"`,
      "Cache-Control": "no-store",
    },
  });
}
