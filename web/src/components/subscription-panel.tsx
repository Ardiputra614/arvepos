import { formatDate, formatDateTime } from "@/lib/format";
import { UpgradeForm } from "@/components/upgrade-form";
import type { PlanView } from "@/lib/plan-price";

// Status langganan perusahaan dan form berlangganan. Dipakai di halaman Langganan dan di layar akun terkunci.
// Data dihitung di server (GET /api/web/page/...: subscription).
type Plan = { code: string; name: string; isFree: boolean; maxSalesPerDay: number; maxUsers: number; maxProducts: number; maxBranches: number; reportDays: number };
export type SubscriptionData = {
  access: { state: "trial" | "paid" | "free"; trialEndsAt: string | null; trialDaysLeft: number | null; endsAt: string | null; everPaid: boolean };
  ent: Plan;
  free: Plan;
  planExpiresAt: string | null;
  used: number;
  quota: number;
  isBranch: boolean;
  companyName: string;
  canPay: boolean;
  configured: boolean;
  plans: PlanView[];
  currentCode: string;
  months: number[];
  maxBranches: number;
  trialDays: number;
};

const limitLabel = (n: number) => (n < 0 ? "tanpa batas" : String(n));

export function SubscriptionPanel({ data, initialBranches }: { data: SubscriptionData | null; initialBranches?: number }) {
  if (!data) return null;
  const { access: a, ent, free, used, quota } = data;
  const freeRule = `${free.maxSalesPerDay >= 0 ? `${free.maxSalesPerDay} transaksi per hari, ` : ""}${limitLabel(free.maxUsers)} pengguna, ${limitLabel(free.maxProducts)} produk`;

  return (
    <div className="space-y-3">
      {a.state === "trial" ? (
        <p className="rounded-md bg-warn-soft px-3 py-2 text-sm">
          <strong>Trial</strong>: sisa {a.trialDaysLeft} hari, berakhir {formatDateTime(new Date(a.trialEndsAt!))}. Semua fitur paket {ent.name} aktif untuk 1 usaha. Jika belum
          berlangganan saat trial habis, usaha turun ke paket {free.name} ({freeRule}). Data tetap aman.
        </p>
      ) : null}
      {a.state === "paid" ? (
        <p className="text-sm">
          Paket <strong>{ent.name}</strong>
          {data.planExpiresAt ? <> aktif sampai {formatDate(new Date(data.planExpiresAt))}</> : <> tanpa batas waktu</>}. Kuota cabang: <b>{used}</b> dipakai dari <b>{quota}</b>.
          <span className="block text-muted">
            Batas paket: {limitLabel(ent.maxUsers)} pengguna aktif dan {limitLabel(ent.maxProducts)} produk per usaha, maks. {limitLabel(ent.maxBranches)} usaha/cabang.
          </span>
        </p>
      ) : null}
      {a.state === "free" ? (
        <p role="status" className="rounded-md bg-warn-soft px-3 py-2 text-sm">
          Paket <strong>{free.name}</strong>: {freeRule}, laporan {free.reportDays >= 0 ? `${free.reportDays} hari terakhir` : "lengkap"}.{" "}
          {a.everPaid ? "Langganan sudah berakhir." : "Masa trial sudah berakhir."} Data fitur berbayar (cabang, varian, bahan baku, pengguna tambahan) tetap
          tersimpan dan aktif lagi begitu berlangganan.
        </p>
      ) : null}

      {data.isBranch ? (
        <p className="text-sm text-muted">Toko ini adalah cabang. Langganan dikelola di {data.companyName}.</p>
      ) : !data.canPay ? (
        <p className="text-sm text-muted">Hubungi Owner untuk berlangganan.</p>
      ) : data.configured ? (
        <div className="space-y-2 border-t border-line pt-3">
          <p className="text-sm font-medium">{a.state === "paid" ? "Perpanjang, ganti paket, atau tambah cabang" : "Pilih paket"}</p>
          <p className="text-sm text-muted">Dibayar online (transfer/VA, QRIS, dan lainnya). Trial {data.trialDays} hari hanya sekali di awal.</p>
          <p className="text-sm text-muted">Perpanjang menambah masa aktif saja, bukan batas pengguna. Batas pengguna berlaku per usaha sesuai paket; untuk menambah pengguna, naikkan paket atau tambah jumlah cabang (tiap cabang punya kuota pengguna sendiri).</p>
          <UpgradeForm plans={data.plans} currentCode={data.currentCode} months={data.months} minBranches={used} maxBranches={data.maxBranches} initialBranches={initialBranches} />
        </div>
      ) : (
        <p className="border-t border-line pt-3 text-sm text-muted">Pembayaran online belum diaktifkan di server ini. Hubungi pengelola platform.</p>
      )}
    </div>
  );
}
