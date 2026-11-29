"use client";

import { useActionState, useState } from "react";
import { deleteOptionGroup, saveOptionGroup } from "@/app/actions/options";
import { Button } from "@/components/ui";

type Item = { id?: string; name: string; price: number; active: boolean };
export type OptionGroupInitial = { id?: string; name: string; required: boolean; maxSelect: number; active: boolean; items: Item[] };

export const OPTION_TEMPLATES: { label: string; group: OptionGroupInitial }[] = [
  { label: "Tingkat gula", group: { name: "Tingkat gula", required: true, maxSelect: 1, active: true, items: [{ name: "Normal", price: 0, active: true }, { name: "Less sugar", price: 0, active: true }, { name: "Tanpa gula", price: 0, active: true }] } },
  { label: "Es", group: { name: "Es", required: true, maxSelect: 1, active: true, items: [{ name: "Normal ice", price: 0, active: true }, { name: "Less ice", price: 0, active: true }, { name: "Tanpa es", price: 0, active: true }] } },
  { label: "Kekuatan kopi", group: { name: "Kopi", required: false, maxSelect: 1, active: true, items: [{ name: "Normal", price: 0, active: true }, { name: "Strong (+1 shot)", price: 5000, active: true }] } },
  { label: "Topping", group: { name: "Topping", required: false, maxSelect: 3, active: true, items: [{ name: "Boba", price: 4000, active: true }, { name: "Cheese foam", price: 6000, active: true }, { name: "Jelly", price: 3000, active: true }] } },
  { label: "Level pedas", group: { name: "Level pedas", required: true, maxSelect: 1, active: true, items: ["0", "1", "2", "3", "5"].map((n) => ({ name: `Level ${n}`, price: 0, active: true })) } },
];

const cell = "w-full rounded-md border border-line bg-surface px-3 py-2 text-sm";

export function OptionGroupForm({ initial, onDone }: { initial: OptionGroupInitial; onDone?: () => void }) {
  const [state, action, pending] = useActionState(async (prev: Awaited<ReturnType<typeof saveOptionGroup>>, fd: FormData) => {
    const r = await saveOptionGroup(prev, fd);
    if (r?.ok && !initial.id) onDone?.();
    return r;
  }, undefined);
  const [items, setItems] = useState<Item[]>(initial.items.length ? initial.items : [{ name: "", price: 0, active: true }]);
  const [required, setRequired] = useState(initial.required);
  const [multi, setMulti] = useState(initial.maxSelect > 1);
  const [max, setMax] = useState(Math.max(2, initial.maxSelect));
  const set = (i: number, patch: Partial<Item>) => setItems((xs) => xs.map((x, j) => (j === i ? { ...x, ...patch } : x)));
  const move = (i: number, d: number) =>
    setItems((xs) => {
      const j = i + d;
      if (j < 0 || j >= xs.length) return xs;
      const n = [...xs];
      [n[i], n[j]] = [n[j], n[i]];
      return n;
    });

  return (
    <form action={action} className="space-y-4">
      {initial.id ? <input type="hidden" name="id" value={initial.id} /> : null}
      <input type="hidden" name="items" value={JSON.stringify(items.filter((x) => x.name.trim()))} />
      <input type="hidden" name="maxSelect" value={multi ? max : 1} />
      <div className="grid gap-3 sm:grid-cols-[1fr_auto]">
        <label className="block">
          <span className="mb-1 block text-sm font-medium">Nama grup</span>
          <input name="name" defaultValue={initial.name} required maxLength={40} placeholder="Mis. Tingkat gula" className={cell} />
        </label>
        <div className="flex flex-wrap items-end gap-4 text-sm">
          <label className="flex items-center gap-2"><input type="checkbox" name="required" checked={required} onChange={(e) => setRequired(e.target.checked)} className="size-4 accent-brand" />Wajib dipilih</label>
          <label className="flex items-center gap-2"><input type="checkbox" checked={multi} onChange={(e) => setMulti(e.target.checked)} className="size-4 accent-brand" />Boleh pilih beberapa</label>
          {multi ? (
            <label className="flex items-center gap-2">maks.<input aria-label="Maksimal pilihan" type="number" min={2} max={20} value={max} onChange={(e) => setMax(Math.max(2, Number(e.target.value) || 2))} className="w-16 rounded-md border border-line bg-surface px-2 py-1" /></label>
          ) : null}
          {initial.id ? <label className="flex items-center gap-2"><input type="checkbox" name="active" defaultChecked={initial.active} className="size-4 accent-brand" />Aktif</label> : null}
        </div>
      </div>

      <div className="space-y-2">
        <div className="grid grid-cols-[1fr_8rem_auto] gap-2 text-xs font-medium text-muted"><span>Pilihan</span><span>Tambah harga (Rp)</span><span /></div>
        {items.map((it, i) => (
          <div key={i} className={`grid grid-cols-[1fr_8rem_auto] items-center gap-2 ${it.active ? "" : "opacity-60"}`}>
            <input aria-label={`Nama pilihan ${i + 1}`} value={it.name} maxLength={40} onChange={(e) => set(i, { name: e.target.value })} placeholder="Mis. Less sugar" className={cell} />
            <input aria-label={`Tambah harga pilihan ${i + 1}`} type="number" value={it.price || ""} placeholder="0" onChange={(e) => set(i, { price: Number(e.target.value) || 0 })} className={cell} />
            <div className="flex items-center gap-1 text-sm">
              <button type="button" aria-label="Naik" onClick={() => move(i, -1)} className="rounded px-1.5 py-1 hover:bg-paper">↑</button>
              <button type="button" aria-label="Turun" onClick={() => move(i, 1)} className="rounded px-1.5 py-1 hover:bg-paper">↓</button>
              <label className="flex items-center gap-1 px-1" title="Pilihan habis? Matikan sementara"><input type="checkbox" checked={it.active} onChange={(e) => set(i, { active: e.target.checked })} className="size-4 accent-brand" />ada</label>
              <button type="button" aria-label={`Hapus pilihan ${it.name || i + 1}`} onClick={() => setItems((xs) => xs.filter((_, j) => j !== i))} className="rounded px-1.5 py-1 text-danger hover:bg-danger-soft">×</button>
            </div>
          </div>
        ))}
        <button type="button" onClick={() => setItems((xs) => [...xs, { name: "", price: 0, active: true }])} className="rounded-md border border-dashed border-line px-3 py-1.5 text-sm font-medium">
          + Tambah pilihan
        </button>
      </div>

      {state?.error ? <p role="alert" className="text-sm text-danger">{state.error}</p> : null}
      {state?.ok ? <p role="status" className="text-sm text-green-700">{state.ok}</p> : null}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={pending}>{pending ? "Menyimpan..." : initial.id ? "Simpan" : "Tambah grup"}</Button>
        {onDone && !initial.id ? <Button type="button" variant="secondary" onClick={onDone}>Batal</Button> : null}
      </div>
    </form>
  );
}

export function DeleteOptionGroup({ id, name }: { id: string; name: string }) {
  const [state, action, pending] = useActionState(deleteOptionGroup, undefined);
  return (
    <form
      action={action}
      onSubmit={(e) => {
        if (!confirm(`Hapus "${name}"? Produk yang memakainya tidak lagi menanyakan pilihan ini.`)) e.preventDefault();
      }}
    >
      <input type="hidden" name="id" value={id} />
      <button type="submit" disabled={pending} className="text-sm font-medium text-danger underline">Hapus grup</button>
      {state?.error ? <span className="ml-2 text-sm text-danger">{state.error}</span> : null}
    </form>
  );
}

export function NewOptionGroup() {
  const [open, setOpen] = useState<OptionGroupInitial | null>(null);
  const [key, setKey] = useState(0);
  if (open)
    return (
      <div className="rounded-xl border-2 border-brand/40 bg-surface p-4">
        <p className="mb-3 font-semibold">Grup pilihan baru</p>
        <OptionGroupForm key={key} initial={open} onDone={() => setOpen(null)} />
      </div>
    );
  return (
    <div className="rounded-xl border border-dashed border-line bg-surface p-4">
      <p className="font-semibold">Tambah grup pilihan</p>
      <p className="mb-3 text-sm text-muted">Mulai dari contoh lalu sesuaikan, atau buat kosong.</p>
      <div className="flex flex-wrap gap-2">
        {OPTION_TEMPLATES.map((t) => (
          <button key={t.label} type="button" onClick={() => { setKey((k) => k + 1); setOpen(t.group); }} className="rounded-full border border-line px-3 py-1.5 text-sm font-medium hover:border-brand hover:bg-brand-soft">
            {t.label}
          </button>
        ))}
        <button type="button" onClick={() => { setKey((k) => k + 1); setOpen({ name: "", required: false, maxSelect: 1, active: true, items: [] }); }} className="rounded-full bg-brand px-3 py-1.5 text-sm font-semibold text-brand-ink">
          + Kosong
        </button>
      </div>
    </div>
  );
}
