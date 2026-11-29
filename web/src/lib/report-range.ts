// Rentang tanggal laporan dalam WIB (UTC+7). Murni tanpa database, jadi bisa dipakai di halaman, API, dan tes.

export const PRESETS = {
  today: "Hari ini",
  yesterday: "Kemarin",
  last7: "7 hari terakhir",
  thisMonth: "Bulan ini",
  lastMonth: "Bulan lalu",
  thisYear: "Tahun ini",
  lastYear: "Tahun lalu",
  custom: "Pilih tanggal",
} as const;
export type Preset = keyof typeof PRESETS;
export type GroupBy = "day" | "month" | "year";
export const GROUP_LABEL: Record<GroupBy, string> = { day: "Per hari", month: "Per bulan", year: "Per tahun" };

const DAY = 24 * 60 * 60 * 1000;
const ymdRe = /^\d{4}-\d{2}-\d{2}$/;

// Tanggal kalender WIB dari sebuah waktu.
function wibParts(d: Date) {
  const w = new Date(d.getTime() + 7 * 60 * 60 * 1000);
  return { y: w.getUTCFullYear(), m: w.getUTCMonth() + 1, day: w.getUTCDate() };
}
const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (y: number, m: number, d: number) => `${y}-${pad(m)}-${pad(d)}`;
// Awal hari WIB untuk tanggal YYYY-MM-DD.
export function startOfWibDay(s: string): Date {
  return new Date(`${s}T00:00:00+07:00`);
}

export type Range = { preset: Preset; from: string; to: string; fromDate: Date; toExclusive: Date; label: string; /** Awal dipotong batas riwayat paket. */ limited: boolean };

// `from` dan `to` inklusif dalam tanggal WIB. Rentang dibatasi maksimal 5 tahun.
// maxDays: riwayat laporan paket (mis. Gratis 7 hari); -1 atau kosong = tanpa batas.
export function resolveRange(params: { preset?: string | null; from?: string | null; to?: string | null; maxDays?: number }, now = new Date()): Range {
  const preset = (params.preset && params.preset in PRESETS ? params.preset : "thisMonth") as Preset;
  const t = wibParts(now);
  let from: string;
  let to: string;
  switch (preset) {
    case "today":
      from = to = ymd(t.y, t.m, t.day);
      break;
    case "yesterday": {
      const y = wibParts(new Date(now.getTime() - DAY));
      from = to = ymd(y.y, y.m, y.day);
      break;
    }
    case "last7": {
      const s = wibParts(new Date(now.getTime() - 6 * DAY));
      from = ymd(s.y, s.m, s.day);
      to = ymd(t.y, t.m, t.day);
      break;
    }
    case "lastMonth": {
      const y = t.m === 1 ? t.y - 1 : t.y;
      const m = t.m === 1 ? 12 : t.m - 1;
      from = ymd(y, m, 1);
      to = ymd(y, m, new Date(Date.UTC(y, m, 0)).getUTCDate());
      break;
    }
    case "thisYear":
      from = ymd(t.y, 1, 1);
      to = ymd(t.y, 12, 31);
      break;
    case "lastYear":
      from = ymd(t.y - 1, 1, 1);
      to = ymd(t.y - 1, 12, 31);
      break;
    case "custom": {
      const f = params.from && ymdRe.test(params.from) ? params.from : ymd(t.y, t.m, 1);
      const e = params.to && ymdRe.test(params.to) ? params.to : ymd(t.y, t.m, t.day);
      [from, to] = f <= e ? [f, e] : [e, f];
      break;
    }
    default:
      from = ymd(t.y, t.m, 1);
      to = ymd(t.y, t.m, new Date(Date.UTC(t.y, t.m, 0)).getUTCDate());
  }
  let fromDate = startOfWibDay(from);
  const toExclusive = new Date(startOfWibDay(to).getTime() + DAY);
  // Batas 5 tahun supaya laporan tetap ringan.
  if (toExclusive.getTime() - fromDate.getTime() > 5 * 366 * DAY) {
    fromDate = new Date(toExclusive.getTime() - 5 * 366 * DAY);
    const p = wibParts(fromDate);
    from = ymd(p.y, p.m, p.day);
  }
  let limited = false;
  if (params.maxDays !== undefined && params.maxDays > 0) {
    const s = wibParts(new Date(now.getTime() - (params.maxDays - 1) * DAY));
    const min = ymd(s.y, s.m, s.day);
    if (from < min) {
      from = min;
      fromDate = startOfWibDay(min);
      limited = true;
      if (to < min) to = min;
    }
  }
  const label = from === to ? from : `${from} s/d ${to}`;
  return { preset, from, to, fromDate, toExclusive: limited && toExclusive < fromDate ? new Date(fromDate.getTime() + DAY) : toExclusive, label, limited };
}

export function resolveGroup(raw?: string | null, range?: Range): GroupBy {
  if (raw === "day" || raw === "month" || raw === "year") return raw;
  // Bawaan: per hari untuk rentang pendek, per bulan untuk satu tahun.
  if (range && (range.preset === "thisYear" || range.preset === "lastYear")) return "month";
  return "day";
}
