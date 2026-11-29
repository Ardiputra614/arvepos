"use client";

import { useActionState } from "react";
import { saveFeatures } from "@/app/actions/settings";
import { FEATURE_INFO, FEATURE_KEYS, type FeatureKey, type Features } from "@/lib/features";
import { Button } from "@/components/ui";

// Fitur di luar paket ditampilkan terkunci; pilihan tersimpannya dikirim ulang apa adanya supaya tidak hilang saat naik paket.
export function FeatureToggles({ features, defaults, notInPlan = [], planName = "" }: { features: Features; defaults: Features; notInPlan?: FeatureKey[]; planName?: string }) {
  const [state, action, pending] = useActionState(saveFeatures, undefined);
  return (
    <form action={action} className="space-y-3">
      <div className="grid gap-2 sm:grid-cols-2">
        {FEATURE_KEYS.map((k) => {
          const locked = notInPlan.includes(k);
          return (
          <label key={k} className={`flex items-start gap-3 rounded-xl border border-line p-3 ${locked ? "bg-paper opacity-75" : ""}`}>
            {locked && features[k] ? <input type="hidden" name={k} value="on" /> : null}
            <input type="checkbox" name={locked ? undefined : k} defaultChecked={locked ? false : features[k]} disabled={locked} className="mt-0.5 size-4 accent-brand" />
            <span>
              <span className="block font-medium">
                {FEATURE_INFO[k].label}
                {features[k] !== defaults[k] ? <span className="ml-2 rounded-full bg-tag/30 px-2 py-0.5 text-[11px] font-semibold">diubah</span> : null}
              </span>
              <span className="block text-xs text-muted">{FEATURE_INFO[k].description}</span>
              {locked ? <span className="mt-1 block text-xs font-semibold">Tidak termasuk paket {planName}. Naikkan paket di bagian Langganan.</span> : null}
            </span>
          </label>
          );
        })}
      </div>
      <p className="text-xs text-muted">Mematikan fitur hanya menyembunyikan tampilannya. Data yang sudah ada tetap tersimpan dan tetap dihitung.</p>
      {state?.error ? <p role="alert" className="text-sm text-danger">{state.error}</p> : state?.ok ? <p role="status" className="text-sm text-green-700">{state.ok}</p> : null}
      <Button type="submit" variant="secondary" disabled={pending}>{pending ? "Menyimpan…" : "Simpan fitur"}</Button>
    </form>
  );
}
