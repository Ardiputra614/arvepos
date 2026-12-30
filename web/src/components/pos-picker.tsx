"use client";

import { useMemo, useState } from "react";
import { NumberInput } from "@/components/number-input";
import { ProductThumb } from "@/components/product-thumb";
import { Button, Field, Input } from "@/components/ui";
import type { CustomItem, PosOptionGroup, PosProduct } from "@/components/pos-terminal";
import { formatRupiah } from "@/lib/format";
import type { ProductUnit } from "@/lib/product-units";
import { variantKey } from "@/lib/variants";

// Jendela pilih varian dan pilihan tambahan sebelum masuk keranjang.
export function ProductPicker({
  parent,
  initialVariantId,
  initialUnit,
  variants,
  groups,
  price,
  inCart,
  onAdd,
  onClose,
}: {
  parent: PosProduct;
  initialVariantId?: string;
  initialUnit?: ProductUnit;
  variants: PosProduct[];
  groups: PosOptionGroup[];
  price: (p: PosProduct, unit?: ProductUnit) => number;
  inCart: (productId: string) => number;
  onAdd: (p: PosProduct, options: string[], qty: number, unit?: ProductUnit) => void;
  onClose: () => void;
}) {
  const attrs = parent.hasVariants ? parent.variantAttrs ?? [] : [];
  const byKey = useMemo(() => new Map(variants.map((v) => [variantKey((v.variantLabel ?? "").split(" / ")), v])), [variants]);
  const initial = initialVariantId ? variants.find((v) => v.id === initialVariantId) : undefined;
  const [values, setValues] = useState<(string | null)[]>(() => {
    if (initial) return (initial.variantLabel ?? "").split(" / ");
    // Nilai yang hanya ada satu langsung dipilih.
    return attrs.map((a) => (a.values.length === 1 ? a.values[0] : null));
  });
  const [chosen, setChosen] = useState<Record<string, string[]>>(() => Object.fromEntries(groups.map((g) => [g.id, g.minSelect > 0 && g.maxSelect === 1 && g.items[0] ? [g.items[0].id] : []])));
  const [qty, setQty] = useState(1);
  const [packageId, setPackageId] = useState(initialUnit?.id ?? "");

  const variant = parent.hasVariants ? (values.every(Boolean) ? byKey.get(variantKey(values as string[])) : undefined) : parent;
  const available = (v: PosProduct | undefined) => Boolean(v) && (v!.productType === "SERVICE" || v!.stock - inCart(v!.id) > 0);
  // Nilai yang tidak punya varian aktif (atau stoknya habis) dengan pilihan lain saat ini dibuat redup.
  const valueState = (ai: number, val: string) => {
    const test = values.map((v, i) => (i === ai ? val : v));
    const candidates = variants.filter((v) => {
      const vals = (v.variantLabel ?? "").split(" / ");
      return test.every((t, i) => t === null || vals[i] === t);
    });
    if (!candidates.length) return "none";
    return candidates.some(available) ? "ok" : "out";
  };
  const extra = groups.flatMap((g) => g.items.filter((i) => chosen[g.id]?.includes(i.id))).reduce((s, i) => s + i.price, 0);
  const pack = variant?.units?.find((u) => u.id === packageId);
  const unit = variant ? Math.max(0, price(variant, pack) + extra) : 0;
  const enough = variant && (variant.productType === "SERVICE" || variant.stock - inCart(variant.id) >= qty * (pack?.factor ?? 1));
  const missing = groups.filter((g) => (chosen[g.id]?.length ?? 0) < g.minSelect);
  // Tanpa pilihan tambahan, tidak ada lagi yang perlu diisi: varian atau satuan yang diketuk langsung masuk keranjang.
  const quick = groups.length === 0;
  const canAdd = Boolean(enough) && missing.length === 0 && qty > 0 && (!pack || qty * pack.factor <= 1000000);

  function pickValue(ai: number, val: string | null) {
    const next = values.map((v, i) => (i === ai ? val : v));
    setValues(next);
    const v = next.every(Boolean) ? byKey.get(variantKey(next as string[])) : undefined;
    if (quick && v && !v.units?.length && available(v)) onAdd(v, [], 1);
  }

  function pickUnit(u?: ProductUnit) {
    setPackageId(u?.id ?? "");
    if (quick && variant) onAdd(variant, [], 1, u);
  }

  function toggle(g: PosOptionGroup, id: string) {
    setChosen((c) => {
      const cur = c[g.id] ?? [];
      if (g.maxSelect === 1) return { ...c, [g.id]: cur.includes(id) && g.minSelect === 0 ? [] : [id] };
      if (cur.includes(id)) return { ...c, [g.id]: cur.filter((x) => x !== id) };
      if (cur.length >= g.maxSelect) return c;
      return { ...c, [g.id]: [...cur, id] };
    });
  }

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-black/50 sm:items-center sm:p-4" onClick={onClose}>
      <div role="dialog" aria-modal aria-label={`Pilih ${parent.name}`} className="max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-surface shadow-2xl sm:rounded-3xl" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-start gap-3 border-b border-line p-4">
          {parent.imageUrl ? <ProductThumb src={parent.imageUrl} className="size-16 shrink-0 rounded-xl object-cover" /> : null}
          <div className="min-w-0 flex-1">
            <p className="text-lg font-bold leading-tight">{parent.name}</p>
            <p className="text-sm text-muted">{variant ? `${variant.variantLabel ? `${variant.variantLabel} · ` : ""}${variant.productType === "SERVICE" ? "Layanan" : `stok ${variant.stock}`}` : "Pilih varian"}</p>
          </div>
          <button type="button" onClick={onClose} aria-label="Tutup" className="rounded-full px-2 text-2xl leading-none text-muted hover:text-ink">×</button>
        </div>
        <div className="space-y-5 p-4">
          {attrs.map((a, ai) => (
            <fieldset key={a.name + ai}>
              <legend className="mb-2 text-sm font-semibold">{a.name}</legend>
              <div className="flex flex-wrap gap-2">
                {a.values.map((val) => {
                  const st = valueState(ai, val);
                  const on = values[ai] === val;
                  return (
                    <button
                      key={val}
                      type="button"
                      disabled={st === "none"}
                      onClick={() => pickValue(ai, on ? null : val)}
                      className={`min-w-12 rounded-xl border-2 px-4 py-2 text-sm font-semibold transition ${on ? "border-brand bg-brand text-brand-ink" : st === "out" ? "border-dashed border-line text-muted line-through" : "border-line hover:border-brand"} disabled:cursor-not-allowed disabled:opacity-30`}
                    >
                      {val}
                    </button>
                  );
                })}
              </div>
            </fieldset>
          ))}
          {variant && !!variant.units?.length && (
            <fieldset>
              <legend className="mb-2 text-sm font-semibold">Satuan jual</legend>
              <div className="grid grid-cols-2 gap-2">
                {[undefined, ...variant.units].map((u) => {
                  const out = variant.productType !== "SERVICE" && variant.stock - inCart(variant.id) < (u?.factor ?? 1);
                  const on = !quick && packageId === (u?.id ?? "");
                  return (
                    <button
                      key={u?.id ?? "dasar"}
                      type="button"
                      disabled={out}
                      onClick={() => pickUnit(u)}
                      className={`rounded-xl border-2 px-3 py-2.5 text-left text-sm transition disabled:cursor-not-allowed disabled:opacity-40 ${on ? "border-brand bg-brand-soft" : "border-line hover:border-brand"}`}
                    >
                      <span className="block font-semibold">{u?.name ?? variant.unit}</span>
                      <span className="block text-xs text-muted">{u ? `isi ${u.factor} ${variant.unit}` : "satuan dasar"}</span>
                      <span className="mt-1 block font-bold">{formatRupiah(price(variant, u))}</span>
                    </button>
                  );
                })}
              </div>
            </fieldset>
          )}
          {groups.map((g) => (
            <fieldset key={g.id}>
              <legend className="mb-2 flex w-full items-center justify-between text-sm font-semibold">
                <span>{g.name}</span>
                <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${g.minSelect > 0 ? (missing.includes(g) ? "bg-danger-soft text-danger" : "bg-brand-soft text-brand") : "bg-paper text-muted"}`}>
                  {g.minSelect > 0 ? "Wajib" : "Opsional"}{g.maxSelect > 1 ? ` · maks. ${g.maxSelect}` : ""}
                </span>
              </legend>
              <div className="grid gap-2 sm:grid-cols-2">
                {g.items.map((i) => {
                  const on = chosen[g.id]?.includes(i.id) ?? false;
                  return (
                    <button
                      key={i.id}
                      type="button"
                      role={g.maxSelect === 1 ? "radio" : "checkbox"}
                      aria-checked={on}
                      onClick={() => toggle(g, i.id)}
                      className={`flex items-center justify-between gap-2 rounded-xl border-2 px-3 py-2.5 text-left text-sm transition ${on ? "border-brand bg-brand-soft font-semibold" : "border-line hover:border-brand/60"}`}
                    >
                      <span className="flex items-center gap-2">
                        <span aria-hidden className={`grid size-4 place-items-center border-2 ${g.maxSelect === 1 ? "rounded-full" : "rounded"} ${on ? "border-brand bg-brand" : "border-line"}`}>{on ? <span className="size-1.5 rounded-full bg-white" /> : null}</span>
                        {i.name}
                      </span>
                      {i.price ? <span className="text-xs text-muted">{i.price > 0 ? "+" : "−"}{formatRupiah(Math.abs(i.price))}</span> : null}
                    </button>
                  );
                })}
              </div>
            </fieldset>
          ))}
        </div>
        {quick ? (
          <p className="border-t border-line px-4 py-3 text-center text-sm text-muted">
            {variant && !enough ? <b className="text-danger">Stok tidak cukup</b> : "Ketuk pilihannya, langsung masuk keranjang."}
          </p>
        ) : (
          <div className="sticky bottom-0 flex items-center gap-3 border-t border-line bg-surface p-4">
            <div className="flex items-center rounded-xl border border-line">
              <button type="button" aria-label="Kurangi" className="px-3 py-2 text-lg" onClick={() => setQty((q) => Math.max(1, q - 1))}>−</button>
              <span className="w-8 text-center font-bold" aria-live="polite">{qty}</span>
              <button type="button" aria-label="Tambah" className="px-3 py-2 text-lg" onClick={() => setQty((q) => q + 1)}>+</button>
            </div>
            <Button className="h-12 flex-1 rounded-xl text-base" disabled={!canAdd} onClick={() => variant && onAdd(variant, Object.values(chosen).flat(), qty, pack)}>
              {!variant ? "Pilih varian" : !enough ? "Stok tidak cukup" : missing.length ? `Pilih ${missing[0].name}` : `Tambah · ${formatRupiah(unit * qty)}`}
            </Button>
          </div>
        )}
      </div>
    </div>
  );
}

export function ServiceForm({ onAdd, onClose }: { onAdd: (x: CustomItem) => void; onClose: () => void }) {
  const [n, setN] = useState("");
  const [d, setD] = useState("");
  const [p, setP] = useState(0);
  const [q, setQ] = useState(1);
  return (
    <div className="space-y-3">
      <Field label="Nama layanan"><Input value={n} onChange={(e) => setN(e.target.value)} placeholder="Contoh: Potong akrilik" /></Field>
      <Field label="Harga"><NumberInput ui min={0} value={p} onValueChange={setP} /></Field>
      <Field label="Qty"><NumberInput ui min={0.01} fallback={1} allowDecimal value={q} onValueChange={setQ} /></Field>
      <Field label="Keterangan"><textarea value={d} onChange={(e) => setD(e.target.value)} className="min-h-20 w-full rounded-md border border-line p-2 text-sm" /></Field>
      <div className="flex gap-2">
        <Button disabled={!n || p < 0} onClick={() => onAdd({ name: n, description: d, price: p, qty: q })}>Tambah</Button>
        <Button variant="secondary" onClick={onClose}>Batal</Button>
      </div>
    </div>
  );
}
