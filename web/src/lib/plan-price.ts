// Perhitungan harga paket tanpa akses database, dipakai server dan formulir di browser.

/** Harga tagihan: harga per usaha × bulan × jumlah usaha, dipotong diskon tahunan bila 12 bulan. */
export function amountFor(plan: { priceMonthly: number; yearlyDiscount: number }, months: number, branches: number): number {
  const total = plan.priceMonthly * months * branches;
  return months === 12 && plan.yearlyDiscount > 0 ? Math.round((total * (100 - plan.yearlyDiscount)) / 100) : total;
}

export function limitLabel(n: number): string {
  return n < 0 || !Number.isFinite(n) ? "tanpa batas" : String(n);
}

/** Data paket yang aman dikirim ke browser. */
export type PlanView = {
  code: string;
  name: string;
  tagline: string;
  priceMonthly: number;
  yearlyDiscount: number;
  maxUsers: number;
  maxProducts: number;
  maxBranches: number;
  highlight: boolean;
  maxSalesPerDay: number;
  reportDays: number;
  isFree: boolean;
  features: string[];
};

export const PLAN_FEATURE_LABELS = {
  fPriceTiers: "Harga member & grosir",
  fVariants: "Varian produk (ukuran, warna)",
  fOptions: "Pilihan tambahan (gula, es, extra)",
  fMaterials: "Bahan baku, resep & HPP",
  fQueue: "Antrean & layar TV",
  fGroupReport: "Laporan gabungan semua cabang",
} as const;

/** Baris fitur untuk kartu paket: batas dulu, lalu fitur yang termasuk. */
export function planLines(p: Pick<PlanView, "maxUsers" | "maxProducts" | "maxBranches" | "features"> & Partial<Pick<PlanView, "maxSalesPerDay" | "reportDays">>): string[] {
  return [
    p.maxSalesPerDay !== undefined && p.maxSalesPerDay >= 0 ? `${p.maxSalesPerDay} transaksi per hari` : "Transaksi tanpa batas",
    p.maxUsers < 0 ? "Pengguna tanpa batas" : p.maxUsers === 1 ? "1 pengguna (Owner)" : `${p.maxUsers} pengguna per usaha`,
    p.maxProducts < 0 ? "Produk tanpa batas" : `${p.maxProducts} produk`,
    p.maxBranches < 0 ? "Cabang tanpa batas" : p.maxBranches <= 1 ? "1 usaha (tanpa cabang)" : `Sampai ${p.maxBranches} usaha/cabang`,
    ...(p.reportDays !== undefined && p.reportDays >= 0 ? [`Laporan ${p.reportDays} hari terakhir`] : []),
    ...p.features,
  ];
}
