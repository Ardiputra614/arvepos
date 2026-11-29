import { WithPage, useTitle } from "@/runtime/page";
import { PlanEditor } from "@/components/plan-editor";
import { Card, PageHeader } from "@/components/ui";
// Super Admin: tiga tingkat paket (harga, diskon tahunan, batas, fitur). Isi -1 untuk tanpa batas.

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function PlansPage() {
  useTitle("Paket & harga");
  return (
    <WithPage<any> name="admin-paket">
      {(data) => {
  const plans = data.plans;
  const usage = new Map(Object.entries(data.usage as Record<string, number>));

  return (
    <>
      <PageHeader
        title="Paket & harga"
        subtitle="Isi -1 untuk tanpa batas. Perubahan langsung berlaku di halaman utama, halaman Langganan, dan batas usaha yang memakai paket itu. Tagihan yang sudah dibuat tidak berubah. Selama trial, usaha mendapat paket berbayar dengan urutan tertinggi; setelah trial atau langganan berakhir, usaha memakai paket Gratis."
      />
      <div className="grid gap-5 lg:grid-cols-2 2xl:grid-cols-4">
        {plans.map((p: any) => (
          <Card key={p.code} className="p-5">
            <PlanEditor plan={p} users={usage.get(p.code) ?? 0} />
          </Card>
        ))}
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
