import { z } from "zod";

// Bagian antrean yang dipakai server dan browser: status, label per jenis usaha, dan pengaturan.

export const QUEUE_STATUSES = ["MENUNGGU", "DIPANGGIL", "DIPROSES", "SIAP", "SELESAI", "LEWAT", "BATAL"] as const;
export type QueueStatus = (typeof QUEUE_STATUSES)[number];
export const ACTIVE_STATUSES: readonly QueueStatus[] = ["MENUNGGU", "DIPANGGIL", "DIPROSES", "SIAP"];
export const FINAL_STATUSES: readonly QueueStatus[] = ["SELESAI", "BATAL"];

export function isQueueStatus(v: unknown): v is QueueStatus {
  return typeof v === "string" && (QUEUE_STATUSES as readonly string[]).includes(v);
}

// Jenis usaha yang antreannya otomatis aktif, dan yang tiketnya dibuat dari transaksi kasir.
export const QUEUE_DEFAULT_ON = ["BENGKEL", "LAUNDRY", "CAFE", "SALON", "ANTREAN"];
export const QUEUE_FROM_SALES = ["BENGKEL", "LAUNDRY", "CAFE"];
// Jenis usaha yang memakai tahap "siap diambil" (pesanan ditinggal lalu diambil).
const USES_READY = ["BENGKEL", "LAUNDRY", "CAFE"];
// Pelanggan membayar di awal: tiket dari kasir tetap berjalan setelah bayar.
export const PAY_FIRST = ["LAUNDRY", "CAFE"];

export const usesReady = (businessType: string) => USES_READY.includes(businessType);

const BASE_LABEL: Record<QueueStatus, string> = {
  MENUNGGU: "Menunggu",
  DIPANGGIL: "Dipanggil",
  DIPROSES: "Dilayani",
  SIAP: "Siap",
  SELESAI: "Selesai",
  LEWAT: "Dilewati",
  BATAL: "Batal",
};

const TYPE_LABEL: Record<string, Partial<Record<QueueStatus, string>>> = {
  CAFE: { MENUNGGU: "Antre", DIPROSES: "Disiapkan", SIAP: "Siap diambil", SELESAI: "Diambil" },
  LAUNDRY: { MENUNGGU: "Diterima", DIPROSES: "Dicuci", SIAP: "Siap diambil", SELESAI: "Diambil" },
  BENGKEL: { MENUNGGU: "Antre", DIPROSES: "Dikerjakan", SIAP: "Siap diambil", SELESAI: "Diambil" },
  SALON: { DIPROSES: "Dilayani" },
};

export function statusLabel(businessType: string, status: string): string {
  if (!isQueueStatus(status)) return status;
  return TYPE_LABEL[businessType]?.[status] ?? BASE_LABEL[status];
}

export const ticketLabel = (t: { prefix: string; number: number }) => (t.prefix ? `${t.prefix}-${t.number}` : String(t.number));

// Kata yang dipakai untuk "loket" dan "petugas" sesuai jenis usaha.
export function queueWords(businessType: string) {
  if (businessType === "SALON") return { counter: "Kursi", staff: "Kapster" };
  if (businessType === "BENGKEL") return { counter: "Bay", staff: "Mekanik" };
  if (businessType === "CAFE") return { counter: "Meja ambil", staff: "Barista" };
  return { counter: "Loket", staff: "Petugas" };
}

const list = z.array(z.string().trim().min(1).max(30)).max(30);

// Layanan antrean (mis. Pendaftaran A, Poli Gigi B, Teller C). Tiap layanan punya awalan nomor dan
// loket sendiri; satu loket boleh melayani beberapa layanan. Kosong = satu antrean biasa.
export const serviceSchema = z.object({
  name: z.string().trim().min(1, "Nama layanan wajib diisi").max(40),
  prefix: z.string().trim().min(1, "Setiap layanan perlu huruf awalan").max(3).regex(/^[A-Za-z]+$/, "Awalan nomor hanya huruf, maks. 3"),
  counters: list,
});
export type QueueService = z.output<typeof serviceSchema>;

export const queueSettingsSchema = z.object({
  enabled: z.boolean(),
  // Pelanggan boleh mengambil nomor sendiri lewat QR/tautan.
  online: z.boolean(),
  prefix: z.string().trim().max(3).regex(/^[A-Za-z]*$/, "Awalan nomor hanya huruf, maks. 3"),
  counters: list,
  staff: list,
  // Kirim WA "sebentar lagi giliranmu" saat tinggal sebanyak ini.
  notifyAhead: z.number().int().min(0).max(20),
  // Buat tiket otomatis dari transaksi kasir.
  fromSales: z.boolean(),
  // Batas nomor yang bisa diambil sendiri per hari.
  onlineDailyLimit: z.number().int().min(1).max(5000),
  services: z.array(serviceSchema).max(12),
});
export type QueueSettings = z.output<typeof queueSettingsSchema>;

export function defaultQueueSettings(businessType: string): QueueSettings {
  const w = queueWords(businessType);
  return {
    enabled: QUEUE_DEFAULT_ON.includes(businessType),
    online: businessType === "SALON" || businessType === "ANTREAN",
    prefix: "A",
    counters: [`${w.counter} 1`],
    staff: [],
    notifyAhead: 3,
    fromSales: QUEUE_FROM_SALES.includes(businessType),
    onlineDailyLimit: 200,
    services: businessType === "ANTREAN" ? [{ name: "Umum", prefix: "A", counters: ["Loket 1"] }] : [],
  };
}

/** Loket yang dipakai: gabungan loket semua layanan, atau daftar loket biasa. */
export function countersOf(s: Pick<QueueSettings, "counters" | "services">): string[] {
  if (!s.services.length) return s.counters;
  return [...new Set(s.services.flatMap((v) => v.counters))];
}

/** Layanan yang dilayani satu loket (semua layanan jika loket tidak terdaftar di layanan mana pun). */
export function servicesForCounter(s: Pick<QueueSettings, "services">, counter?: string | null): QueueService[] {
  if (!counter) return s.services;
  const mine = s.services.filter((v) => v.counters.includes(counter));
  return mine.length ? mine : s.services;
}

/** Pengaturan tersimpan digabung dengan nilai awal jenis usaha. */
export function parseQueueSettings(json: string | null | undefined, businessType: string): QueueSettings {
  const base = defaultQueueSettings(businessType);
  if (!json) return base;
  try {
    const r = queueSettingsSchema.partial().safeParse(JSON.parse(json));
    return r.success ? { ...base, ...r.data } : base;
  } catch {
    return base;
  }
}

/** Perkiraan menit menunggu: posisi × rata-rata lama layanan, dibagi jumlah loket/kursi yang melayani. */
export const estimateMinutes = (ahead: number, avgServiceMin: number, servers = 1) => Math.round((ahead * Math.max(1, avgServiceMin)) / Math.max(1, servers));
