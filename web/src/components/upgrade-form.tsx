"use client";

import { useActionState, useState } from "react";
import { startCheckout } from "@/app/actions/billing";
import { Button, ErrorText } from "@/components/ui";
import { amountFor, planLines, type PlanView } from "@/lib/plan-price";

const rupiah = (n: number) => new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(n);

// Pilih paket, jumlah usaha/cabang, lalu durasi. Harga final tetap dihitung ulang di server.
export function UpgradeForm({
  plans,
  currentCode,
  months,
  minBranches,
  maxBranches,
  initialBranches,
}: {
  plans: PlanView[];
  currentCode: string;
  months: readonly number[];
  minBranches: number;
  maxBranches: number;
  initialBranches?: number;
}) {
  const [state, action, pending] = useActionState(startCheckout, undefined);
  const [code, setCode] = useState(plans.some((p) => p.code === currentCode) ? currentCode : (plans.find((p) => p.highlight) ?? plans[0])?.code);
  const plan = plans.find((p) => p.code === code) ?? plans[0];
  const cap = plan && plan.maxBranches >= 0 ? Math.min(maxBranches, plan.maxBranches) : maxBranches;
  // Teks dibiarkan apa adanya saat diketik (boleh kosong); angka dijepit ke batas hanya saat dihitung atau saat keluar kolom.
  const [branchesText, setBranchesText] = useState(String(Math.max(minBranches, initialBranches ?? minBranches)));
  const typed = Number(branchesText);
  const branches = branchesText.trim() === "" || !Number.isFinite(typed) ? minBranches : Math.max(minBranches, Math.min(cap, typed));
  if (!plan) return <p className="text-sm text-muted">Belum ada paket yang dijual.</p>;
  const tooFew = cap < minBranches;

  return (
    <form action={action} className="space-y-4">
      <ErrorText>{state?.error}</ErrorText>
      <input type="hidden" name="plan" value={plan.code} />
      <div className="grid gap-2 sm:grid-cols-3" role="radiogroup" aria-label="Pilih paket">
        {plans.map((p) => (
          <button
            key={p.code}
            type="button"
            role="radio"
            aria-checked={p.code === plan.code}
            onClick={() => setCode(p.code)}
            className={`flex flex-col items-stretch justify-start rounded-lg border p-3 text-left text-sm transition ${p.code === plan.code ? "border-brand bg-brand-soft/50 ring-2 ring-brand" : "border-line bg-surface hover:border-brand/50"}`}
          >
            <span className="flex items-center justify-between gap-2">
              <b>{p.name}</b>
              {p.code === currentCode ? <span className="rounded bg-line px-1.5 text-[11px]">paket kamu</span> : p.highlight ? <span className="rounded bg-brand px-1.5 text-[11px] text-brand-ink">populer</span> : null}
            </span>
            <span className="mt-1 block text-base font-semibold">
              {rupiah(p.priceMonthly)}
              <span className="text-xs font-normal text-muted"> /usaha/bulan</span>
            </span>
            <ul className="mt-2 space-y-0.5 text-xs text-muted">
              {planLines(p).map((l) => (
                <li key={l}>✓ {l}</li>
              ))}
            </ul>
          </button>
        ))}
      </div>

      {tooFew ? (
        <p className="rounded-md bg-warn-soft px-3 py-2 text-sm">
          Paket {plan.name} maksimal {cap} usaha, sedangkan cabang aktif kamu {minBranches}. Pilih paket lain atau nonaktifkan cabang dulu.
        </p>
      ) : (
        <>
          {cap > 1 ? (
            <label className="block text-sm">
              <span className="mb-1 block font-medium">Jumlah usaha/cabang (termasuk toko ini)</span>
              <input
                type="text"
                inputMode="numeric"
                autoComplete="off"
                value={branchesText}
                onChange={(e) => setBranchesText(e.target.value.replace(/\D/g, "").slice(0, 3))}
                onBlur={() => setBranchesText(String(branches))}
                className="w-24 rounded-md border border-line bg-surface px-3 py-2 text-sm"
              />
              <input type="hidden" name="branches" value={branches} />
              <span className="mt-1 block text-xs text-muted">
                Minimal {minBranches} (cabang aktif), maksimal {cap} untuk paket {plan.name}.
              </span>
            </label>
          ) : (
            <input type="hidden" name="branches" value={1} />
          )}
          <div className="flex flex-wrap gap-2">
            {months.map((m) => (
              <Button key={m} type="submit" name="months" value={m} disabled={pending} variant={m === 12 ? "primary" : "secondary"}>
                {pending ? "Mengarahkan..." : `${m} bulan · ${rupiah(amountFor(plan, m, branches))}${m === 12 && plan.yearlyDiscount > 0 ? ` (hemat ${plan.yearlyDiscount}%)` : ""}`}
              </Button>
            ))}
          </div>
          <p className="text-xs text-muted">Ganti paket di tengah masa aktif: sisa hari dihitung ulang sesuai harga paket baru, tidak hangus.</p>
        </>
      )}
    </form>
  );
}
