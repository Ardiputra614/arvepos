import { PLATFORM_SLUG } from "@/lib/config";

// Status langganan perusahaan (toko induk):
// - trial: 14 hari pertama, semua fitur paket tertinggi untuk 1 usaha (tanpa cabang tambahan).
// - paid: berlangganan (Basic/Pro/Bisnis) dan masa aktifnya belum habis.
// - free: trial atau langganan sudah berakhir. Usaha turun otomatis ke paket Gratis (batas ketat,
//   mis. 20 transaksi per hari), tidak dikunci dan datanya tidak dihapus.
// Usaha Gratis yang belum pernah membayar dan tidak aktif INACTIVE_DAYS hari dihapus (lib/subscription-jobs.ts).

export const TRIAL_DAYS = 14;
/** Usaha Gratis yang belum pernah membayar dihapus setelah tidak aktif selama ini (hari). */
export const INACTIVE_DAYS = 180;
/** Pemberitahuan penghapusan dikirim sekian hari sebelumnya. */
export const INACTIVE_NOTICE_DAYS = 15;
/** Paling lama aplikasi HP boleh dipakai berjualan tanpa tersambung ke server, lalu toleransi sebelum kasir dikunci. */
export const OFFLINE_LEASE_DAYS = 7;
export const OFFLINE_GRACE_DAYS = 2;
const DAY = 24 * 60 * 60 * 1000;

export type AccessState = "trial" | "paid" | "free";

type CompanyLike = {
  slug: string;
  plan: string;
  planExpiresAt: Date | null;
  trialEndsAt: Date | null;
  createdAt: Date;
};

export type Access = {
  state: AccessState;
  /** Akhir trial (untuk yang belum pernah berlangganan). */
  trialEndsAt: Date | null;
  /** Sisa hari trial (dibulatkan ke atas), atau null jika tidak sedang trial. */
  trialDaysLeft: number | null;
  /** Akhir masa trial/langganan yang sedang berjalan (null = tanpa batas waktu, atau sudah Gratis). */
  endsAt: Date | null;
  /** Sejak kapan turun ke Gratis (null bila masih trial/berlangganan). */
  freeSince: Date | null;
  /** Pernah berlangganan berbayar. */
  everPaid: boolean;
};

export function trialEndFor(company: Pick<CompanyLike, "trialEndsAt" | "createdAt">): Date {
  return company.trialEndsAt ?? new Date(company.createdAt.getTime() + TRIAL_DAYS * DAY);
}

export function accessOf(company: CompanyLike, now = new Date()): Access {
  const base = { trialEndsAt: null, trialDaysLeft: null, endsAt: null, freeSince: null };
  if (company.slug === PLATFORM_SLUG) return { ...base, state: "paid", everPaid: true };
  const everPaid = company.plan === "pro";
  if (everPaid && (!company.planExpiresAt || company.planExpiresAt.getTime() > now.getTime())) {
    return { ...base, state: "paid", endsAt: company.planExpiresAt, everPaid };
  }
  if (everPaid) return { ...base, state: "free", freeSince: company.planExpiresAt, everPaid };

  const trialEndsAt = trialEndFor(company);
  if (trialEndsAt.getTime() > now.getTime()) {
    return { ...base, state: "trial", trialEndsAt, endsAt: trialEndsAt, trialDaysLeft: Math.ceil((trialEndsAt.getTime() - now.getTime()) / DAY), everPaid };
  }
  return { ...base, state: "free", trialEndsAt, freeSince: trialEndsAt, everPaid };
}

/** Pengguna di luar kuota pengguna paket (mis. kasir tambahan setelah turun ke Gratis). */
export const SEAT_LOCKED_MESSAGE = "Akun ini di luar batas pengguna paket usaha. Minta Owner menaikkan paket di Pengaturan › Langganan.";
// Nama lama dipertahankan untuk kode yang sudah memakainya.
export const LOCKED_MESSAGE = SEAT_LOCKED_MESSAGE;
