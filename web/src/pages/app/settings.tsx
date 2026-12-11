import { useSearchParams } from "react-router";
import { UntilExpired, validUntilText } from "@/lib/payment-expiry";
import { WithPage, useTitle, d } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import { ClearSampleButton } from "@/components/clear-sample-button";
import { checkPaymentNow } from "@/app/actions/billing";
import { FeatureToggles } from "@/components/feature-toggles";
import { defaultFeatures, parseFeatures } from "@/lib/features";
import { BUSINESS_TYPE_INFO, isQueueOnly, type BusinessType } from "@/lib/business-types";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { SettingsForm } from "@/components/settings-form";
import { ReceiptLogoForm } from "@/components/receipt-logo-form";
import { Card, PageHeader } from "@/components/ui";
import { ApiTokensPanel } from "@/components/api-tokens-panel";
import { SubscriptionPanel, type SubscriptionData } from "@/components/subscription-panel";
import { PosSettingsCard, type PosSettings } from "@/components/pos-settings-card";
import type { Features } from "@/lib/features";
// Fitur Pengaturan yang ikut dibatasi paket.
const PLAN_FLAG = { priceTiers: "fPriceTiers", variants: "fVariants", options: "fOptions", materials: "fMaterials" } as const;
const PLAN_LOCKABLE = Object.keys(PLAN_FLAG) as (keyof typeof PLAN_FLAG)[];

// Tautan /langganan (email/WhatsApp pengingat): gulir ke kartu paket sekali saja.
let scrolledToPlans = false;

const PAYMENT_LABEL: Record<string, string> = { PENDING: "Menunggu pembayaran", PAID: "Lunas", EXPIRED: "Kedaluwarsa", FAILED: "Gagal" };

/* eslint-disable @typescript-eslint/no-explicit-any */
type Data = {
  tenant: { id: string; name: string; address: string | null; phone: string | null; taxRate: number; serviceRate?: number; serviceLabel?: string | null; provinceCode?: string | null; regencyCode?: string | null; districtCode?: string | null; businessType: string; receiptFooter: string | null; parentTenantId: string | null } | null;
  logoPng: string | null; logoAllowed: boolean; hasSampleData: boolean; appsAvailable: boolean; features: Features; defaults: Features;
  planFlags: Record<"fPriceTiers" | "fVariants" | "fOptions" | "fMaterials", boolean>; userCount: number; productCount: number;
  payments: { id: string; plan: string; planName: string; months: number; amount: number; status: string; createdAt: string; paymentUrl: string | null; expiresAt?: string | null }[];
  apiTokens: { id: string; name: string; deviceName: string | null; createdAt: string; lastUsedAt: string | null; expiresAt: string }[];
  subscription: SubscriptionData;
  pos: PosSettings; hasPin: boolean; supervisorCount: number;
};

export default function SettingsPage() {
  const user = useUser();
  void user;
  const [sp] = useSearchParams();
  const bayar = sp.get("bayar");
  useTitle("Pengaturan");
  return (
    <WithPage<Data> name="settings">
      {(data) => {
  const tenant = data.tenant;
  if (!tenant) return null;
  const { userCount, productCount, payments, apiTokens } = data;
  const isBranch = !!tenant.parentTenantId;

  return (
    <>
      <PageHeader title="Pengaturan toko" />
      <div className="space-y-6">
        <Card>
          <SettingsForm initial={{ name: tenant.name, address: tenant.address, phone: tenant.phone, taxRate: tenant.taxRate, serviceRate: tenant.serviceRate, serviceLabel: tenant.serviceLabel, provinceCode: tenant.provinceCode, regencyCode: tenant.regencyCode, districtCode: tenant.districtCode, businessType: tenant.businessType, receiptFooter: tenant.receiptFooter }} />
        </Card>

        <Card className="max-w-3xl space-y-3 p-4">
          <h2 className="font-semibold">Logo di struk</h2>
          <ReceiptLogoForm current={data.logoPng} allowed={data.logoAllowed} />
        </Card>

        {data.hasSampleData ? (
          <Card className="flex max-w-3xl flex-wrap items-center justify-between gap-3 border-tag/60 bg-warn-soft p-4">
            <div>
              <h2 className="font-semibold">Masih ada data contoh</h2>
              <p className="text-sm text-muted">Produk berkode CTH- dibuat otomatis saat daftar. Hapus kalau sudah memasukkan data asli: semua produk, kategori, dan pilihan contoh dihapus permanen. Riwayat penjualan tetap tersimpan.</p>
            </div>
            <ClearSampleButton />
          </Card>
        ) : null}

        {isQueueOnly(tenant.businessType) ? null : (
        <Card className="max-w-3xl space-y-3 p-4">
          <div>
            <h2 className="font-semibold">Fitur yang tampil</h2>
            <p className="text-sm text-muted">Sudah disesuaikan untuk jenis usaha {BUSINESS_TYPE_INFO[tenant.businessType as BusinessType]?.label ?? tenant.businessType}. Nyalakan atau matikan sesuai kebutuhan.</p>
          </div>
          <FeatureToggles
            features={data.features}
            defaults={data.defaults}
            notInPlan={PLAN_LOCKABLE.filter((k) => !data.planFlags[PLAN_FLAG[k]])}
            planName={user.planName}
          />
        </Card>
        )}

        {isQueueOnly(tenant.businessType) ? null : (
          <PosSettingsCard pos={data.pos} canEdit={user.role === "OWNER" || user.role === "ADMIN"} supervisorCount={data.supervisorCount} />
        )}

        <Card className="flex max-w-xl flex-wrap items-center justify-between gap-3 p-4">
          <div>
            <h2 className="font-semibold">Antrean</h2>
            <p className="text-sm text-muted">Nomor antrean per layanan, layar TV, kios, QR ambil nomor, dan laporan.</p>
          </div>
          <a href="/queue/settings" className="rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink">Atur antrean</a>
        </Card>

        {data.appsAvailable ? (
          <Card className="flex max-w-xl flex-wrap items-center justify-between gap-3 p-4">
            <div>
              <h2 className="font-semibold">Aplikasi HP</h2>
              <p className="text-sm text-muted">Pasang di HP kasir dan tablet: bisa offline, cetak ke printer Bluetooth, scan kamera.</p>
            </div>
            <a href="/unduh" target="_blank" rel="noreferrer" className="rounded-lg border border-line px-4 py-2 text-sm font-semibold">Unduh & QR</a>
          </Card>
        ) : null}

        <div id="langganan" className="scroll-mt-20" ref={(el) => { if (el && sp.get("langganan") && !scrolledToPlans) { scrolledToPlans = true; el.scrollIntoView({ block: "start" }); } }} />
        <Card className="max-w-3xl space-y-3 p-4">
          <h2 className="font-semibold">Paket langganan</h2>

          {bayar === "selesai" ? (
            <p role="status" className="rounded-md bg-brand-soft px-3 py-2 text-sm text-brand">
              Terima kasih. Paket akan aktif otomatis begitu pembayaran dikonfirmasi iPaymu (biasanya hitungan detik sampai menit). Muat ulang halaman ini untuk melihat statusnya.
            </p>
          ) : null}
          {bayar === "batal" ? <p className="rounded-md bg-paper px-3 py-2 text-sm text-muted">Pembayaran dibatalkan.</p> : null}
          <SubscriptionPanel data={data.subscription} initialBranches={Number(sp.get("cabang")) || undefined} />
          {!isBranch ? (
            <ul className="border-t border-line pt-3 text-sm text-muted">
              <li>Pengguna: {userCount}</li>
              <li>Produk: {productCount}</li>
            </ul>
          ) : null}
        </Card>

        {apiTokens.length ? (
        <Card className="max-w-3xl">
          <ApiTokensPanel
            tokens={apiTokens.map((t) => ({
              id: t.id,
              name: t.deviceName ? `HP: ${t.deviceName}` : t.name,
              createdAt: t.createdAt,
              lastUsedAt: t.lastUsedAt,
              expiresAt: t.expiresAt,
            }))}
          />
        </Card>
        ) : null}

        {payments.length > 0 ? (
          <Card className="max-w-xl">
            <h2 className="border-b border-line px-4 py-3 font-semibold">Riwayat pembayaran</h2>
            <ul className="divide-y divide-line text-sm">
              {payments.map((p) => (
                <li key={p.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
                  <div>
                    <p className="font-medium">
                      {p.planName} {p.months} bulan · {formatRupiah(p.amount)}
                    </p>
                    <p className="text-xs text-muted">{formatDateTime(d(p.createdAt))}</p>
                  </div>
                  <div className="text-right">
                    <p className={p.status === "PAID" ? "font-medium text-brand" : "text-muted"}>{p.status === "PENDING" ? <UntilExpired expiresAt={p.expiresAt} expired={PAYMENT_LABEL.EXPIRED}>{PAYMENT_LABEL.PENDING}</UntilExpired> : PAYMENT_LABEL[p.status] ?? p.status}</p>
                    {p.status === "PENDING" ? (
                      <UntilExpired expiresAt={p.expiresAt} expired={<p className="text-xs text-muted">Buat tagihan baru bila ingin membayar.</p>}>
                        {validUntilText(p.expiresAt) ? <p className="mb-1 text-xs text-muted">{validUntilText(p.expiresAt)}</p> : null}
                      <div className="flex flex-wrap justify-end gap-3">
                        <form action={checkPaymentNow}>
                          <input type="hidden" name="paymentId" value={p.id} />
                          <button type="submit" className="text-xs font-medium text-brand underline">
                            Sudah bayar? Cek status
                          </button>
                        </form>
                        {p.paymentUrl ? (
                          <a href={p.paymentUrl} className="rounded-lg bg-brand px-3 py-1.5 text-xs font-semibold text-brand-ink">
                            Lanjutkan pembayaran
                          </a>
                        ) : null}
                      </div>
                      </UntilExpired>
                    ) : null}
                  </div>
                </li>
              ))}
            </ul>
          </Card>
        ) : null}
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
