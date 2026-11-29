"use client";

import { useActionState, useState } from "react";
import { savePlan } from "@/app/actions/plans";
import { Button, ErrorText, Field, Input } from "@/components/ui";
import { amountFor, PLAN_FEATURE_LABELS } from "@/lib/plan-price";

type PlanRow = {
  code: string; name: string; tagline: string; priceMonthly: number; yearlyDiscount: number; maxUsers: number; maxProducts: number; maxBranches: number;
  sort: number; highlight: boolean; active: boolean; maxSalesPerDay: number; reportDays: number; receiptBranding: boolean; isFree: boolean;
} & Record<keyof typeof PLAN_FEATURE_LABELS, boolean>;

const rupiah = (n: number) => new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(n);

function Check({ name, label, defaultChecked, hint }: { name: string; label: string; defaultChecked: boolean; hint?: string }) {
  return (
    <label className="flex items-start gap-2 text-sm">
      <input type="checkbox" name={name} defaultChecked={defaultChecked} className="mt-0.5 size-4 accent-[var(--brand)]" />
      <span>
        {label}
        {hint ? <span className="block text-xs text-muted">{hint}</span> : null}
      </span>
    </label>
  );
}

export function PlanEditor({ plan, users }: { plan: PlanRow; users: number }) {
  const [state, action, pending] = useActionState(savePlan, undefined);
  const [price, setPrice] = useState(plan.priceMonthly);
  const [disc, setDisc] = useState(plan.yearlyDiscount);
  return (
    <form action={action} className="space-y-4">
      <input type="hidden" name="code" value={plan.code} />
      <p className="text-xs font-semibold uppercase tracking-widest text-muted">
        Kode: {plan.code} · {plan.isFree ? "paket gratis" : `dipakai ${users} perusahaan`}
      </p>
      {plan.isFree ? (
        <p className="rounded-md bg-brand-soft px-3 py-2 text-xs">
          Tujuan otomatis setelah trial atau langganan berakhir. Tidak bisa dibeli dan selalu Rp 0. Hilangkan centang &quot;Dijual&quot; untuk menyembunyikannya dari halaman utama.
        </p>
      ) : null}
      <div className="grid grid-cols-[1fr_5rem] gap-3">
        <Field label="Nama">
          <Input name="name" required maxLength={30} defaultValue={plan.name} />
        </Field>
        <Field label="Urutan">
          <Input name="sort" type="number" min={0} max={99} defaultValue={plan.sort} />
        </Field>
      </div>
      <Field label="Keterangan singkat">
        <Input name="tagline" maxLength={80} defaultValue={plan.tagline} />
      </Field>
      <div className="grid grid-cols-2 gap-3">
        {plan.isFree ? (
          <>
            <input type="hidden" name="priceMonthly" value={0} />
            <input type="hidden" name="yearlyDiscount" value={0} />
          </>
        ) : (
          <>
        <Field label="Harga / usaha / bulan (Rp)">
          <Input name="priceMonthly" type="number" min={1000} required value={price} onChange={(e) => setPrice(Number(e.target.value))} />
        </Field>
        <Field label="Diskon 12 bulan (%)" hint={`12 bulan = ${rupiah(amountFor({ priceMonthly: price || 0, yearlyDiscount: disc || 0 }, 12, 1))}`}>
          <Input name="yearlyDiscount" type="number" min={0} max={90} value={disc} onChange={(e) => setDisc(Number(e.target.value))} />
        </Field>
          </>
        )}
        <Field label="Maks. transaksi / hari / usaha">
          <Input name="maxSalesPerDay" type="number" min={-1} defaultValue={plan.maxSalesPerDay} />
        </Field>
        <Field label="Riwayat laporan (hari)">
          <Input name="reportDays" type="number" min={-1} defaultValue={plan.reportDays} />
        </Field>
        <Field label="Maks. pengguna aktif / usaha">
          <Input name="maxUsers" type="number" min={-1} defaultValue={plan.maxUsers} />
        </Field>
        <Field label="Maks. produk / usaha">
          <Input name="maxProducts" type="number" min={-1} defaultValue={plan.maxProducts} />
        </Field>
        <Field label="Maks. usaha/cabang" hint="Termasuk toko induk. 1 = tanpa cabang.">
          <Input name="maxBranches" type="number" min={-1} defaultValue={plan.maxBranches} />
        </Field>
      </div>
      <fieldset className="space-y-2 rounded-lg border border-line p-3">
        <legend className="px-1 text-sm font-medium">Fitur termasuk</legend>
        {(Object.keys(PLAN_FEATURE_LABELS) as (keyof typeof PLAN_FEATURE_LABELS)[]).map((k) => (
          <Check key={k} name={k} label={PLAN_FEATURE_LABELS[k]} defaultChecked={plan[k]} />
        ))}
      </fieldset>
      <div className="space-y-2">
        {plan.isFree ? null : <Check name="highlight" label='Tandai "Paling populer"' defaultChecked={plan.highlight} />}
        <Check name="receiptBranding" label="Tulisan promosi di struk" hint='Contoh: "Dibuat dengan Kasirku" di bawah struk.' defaultChecked={plan.receiptBranding} />
        <Check name="active" label="Dijual" defaultChecked={plan.active} hint="Paket yang tidak dijual tetap berlaku dan bisa diperpanjang oleh pelanggan lamanya." />
      </div>
      <ErrorText>{state?.error}</ErrorText>
      {state?.ok ? <p className="text-sm text-brand">{state.ok}</p> : null}
      <Button type="submit" disabled={pending} className="w-full">
        {pending ? "Menyimpan..." : `Simpan paket ${plan.name}`}
      </Button>
    </form>
  );
}
