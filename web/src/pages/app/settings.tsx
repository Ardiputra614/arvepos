import { Navigate, useLocation, useSearchParams } from "react-router";
import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import { ClearSampleButton } from "@/components/clear-sample-button";
import { FeatureToggles } from "@/components/feature-toggles";
import { defaultFeatures, parseFeatures } from "@/lib/features";
import { BUSINESS_TYPE_INFO, isQueueOnly, type BusinessType } from "@/lib/business-types";
import { SettingsForm } from "@/components/settings-form";
import { ReceiptLogoForm } from "@/components/receipt-logo-form";
import { Card, PageHeader } from "@/components/ui";
import { ApiTokensPanel } from "@/components/api-tokens-panel";
import { PosSettingsCard, type PosSettings } from "@/components/pos-settings-card";
import type { Features } from "@/lib/features";
// Fitur Pengaturan yang ikut dibatasi paket.
const PLAN_FLAG = { priceTiers: "fPriceTiers", variants: "fVariants", options: "fOptions", materials: "fMaterials" } as const;
const PLAN_LOCKABLE = Object.keys(PLAN_FLAG) as (keyof typeof PLAN_FLAG)[];

/* eslint-disable @typescript-eslint/no-explicit-any */
type Data = {
  tenant: { id: string; name: string; address: string | null; phone: string | null; taxRate: number; serviceRate?: number; serviceLabel?: string | null; provinceCode?: string | null; regencyCode?: string | null; districtCode?: string | null; businessType: string; receiptFooter: string | null; parentTenantId: string | null } | null;
  logoPng: string | null; logoAllowed: boolean; hasSampleData: boolean; appsAvailable: boolean; features: Features; defaults: Features;
  planFlags: Record<"fPriceTiers" | "fVariants" | "fOptions" | "fMaterials", boolean>;
  apiTokens: { id: string; name: string; deviceName: string | null; createdAt: string; lastUsedAt: string | null; expiresAt: string }[];
  pos: PosSettings; hasPin: boolean; supervisorCount: number;
};

export default function SettingsPage() {
  const user = useUser();
  void user;
  const [sp] = useSearchParams();
  const { hash } = useLocation();
  useTitle("Pengaturan");
  // Tautan lama (pengingat, halaman bayar yang dibuat sebelum menu Langganan dipisah) diteruskan ke /langganan.
  if (sp.has("bayar") || sp.has("langganan") || hash === "#langganan") {
    const q = new URLSearchParams(sp);
    q.delete("langganan");
    return <Navigate to={{ pathname: "/langganan", search: q.toString() }} replace />;
  }
  return (
    <WithPage<Data> name="settings">
      {(data) => {
  const tenant = data.tenant;
  if (!tenant) return null;
  const { apiTokens } = data;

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
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
