"use client";

import { useMemo, useState } from "react";
import { combinations, suggestSku, variantKey, variantLabel, MAX_VARIANT_ATTRS, MAX_VARIANTS, type VariantAttr } from "@/lib/variants";

export type VariantRowState = {
  id?: string;
  values: string[];
  sku: string;
  barcode: string;
  price: number;
  memberPrice: number;
  wholesalePrice: number;
  cost: number;
  stock: number;
  active: boolean;
  existingStock?: number;
};

const PRESETS: { label: string; attr: VariantAttr }[] = [
  { label: "Ukuran baju", attr: { name: "Ukuran", values: ["S", "M", "L", "XL"] } },
  { label: "Warna", attr: { name: "Warna", values: ["Hitam", "Putih"] } },
  { label: "Ukuran gelas", attr: { name: "Ukuran", values: ["Regular", "Large"] } },
  { label: "Panas / dingin", attr: { name: "Suhu", values: ["Panas", "Dingin"] } },
];

const cell = "min-w-0 rounded border border-line bg-surface px-2 py-1.5 text-sm";

// Editor varian di form produk. Hasilnya dikirim sebagai JSON di field tersembunyi "variants".
export function VariantEditor({
  initialAttrs,
  initialRows,
  isService,
  decimal,
  onEnabledChange,
}: {
  initialAttrs: VariantAttr[];
  initialRows: VariantRowState[];
  isService: boolean;
  decimal: boolean;
  onEnabledChange?: (on: boolean) => void;
}) {
  const [enabled, setEnabled] = useState(initialAttrs.length > 0);
  const [attrs, setAttrs] = useState<VariantAttr[]>(initialAttrs.length ? initialAttrs : [{ name: "Ukuran", values: [] }]);
  const [rows, setRows] = useState<VariantRowState[]>(initialRows);
  const [drafts, setDrafts] = useState<string[]>(attrs.map(() => ""));
  const [bulk, setBulk] = useState({ price: "", cost: "", stock: "" });

  const form = () => document.querySelector<HTMLFormElement>("form[data-product-form]");
  const baseValue = (name: string) => (form()?.elements.namedItem(name) as HTMLInputElement | null)?.value ?? "";

  // Baris mengikuti kombinasi nilai. Baris lama dipertahankan, baris baru memakai harga dasar produk.
  function sync(nextAttrs: VariantAttr[]) {
    setAttrs(nextAttrs);
    setRows((prev) => {
      const byKey = new Map(prev.map((r) => [variantKey(r.values), r]));
      const combos = combinations(nextAttrs).slice(0, MAX_VARIANTS);
      const baseSku = baseValue("sku");
      const price = Number(baseValue("price")) || 0;
      const cost = Number(baseValue("cost")) || 0;
      return combos.map(
        (values) =>
          byKey.get(variantKey(values)) ?? {
            values,
            sku: suggestSku(baseSku, values),
            barcode: "",
            price,
            memberPrice: 0,
            wholesalePrice: 0,
            cost,
            stock: 0,
            active: true,
          },
      );
    });
  }

  function addValue(i: number, raw: string) {
    const parts = raw.split(/[,;]/).map((v) => v.trim().replaceAll("/", "-")).filter(Boolean);
    if (!parts.length) return;
    const next = attrs.map((a, j) => (j === i ? { ...a, values: [...a.values, ...parts.filter((p) => !a.values.some((v) => v.toLowerCase() === p.toLowerCase()))] } : a));
    setDrafts((d) => d.map((x, j) => (j === i ? "" : x)));
    sync(next);
  }

  const update = (i: number, patch: Partial<VariantRowState>) => setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  const payload = useMemo(() => {
    if (!enabled) return JSON.stringify({ attrs: [], rows: [] });
    const usable = attrs.filter((a) => a.values.length);
    return JSON.stringify({
      attrs: usable,
      rows: rows.map((r) => ({ id: r.id, values: r.values, sku: r.sku, barcode: r.barcode, price: r.price, memberPrice: r.memberPrice, wholesalePrice: r.wholesalePrice, cost: r.cost, stock: r.id ? 0 : r.stock, active: r.active })),
    });
  }, [enabled, attrs, rows]);

  return (
    <section className="rounded-xl border border-line bg-paper/60 p-4 sm:col-span-2">
      <input type="hidden" name="variants" value={payload} />
      <label className="flex items-start gap-3">
        <input type="checkbox" checked={enabled} onChange={(e) => { setEnabled(e.target.checked); onEnabledChange?.(e.target.checked); }} className="mt-1 size-4 accent-brand" />
        <span>
          <span className="block font-semibold">Produk ini punya varian</span>
          <span className="block text-sm text-muted">Mis. ukuran dan warna baju, atau ukuran gelas. Setiap varian punya SKU, harga, dan stok sendiri. Untuk pilihan tanpa stok (gula, es, level pedas) pakai Pilihan tambahan di bawah.</span>
        </span>
      </label>

      {!enabled && initialAttrs.length ? <p className="mt-3 rounded-md bg-warn-soft px-3 py-2 text-sm">Semua varian akan dinonaktifkan saat disimpan. Riwayat penjualannya tetap ada.</p> : null}
      {enabled ? (
        <div className="mt-4 space-y-4">
          <div className="space-y-3">
            {attrs.map((a, i) => (
              <div key={i} className="rounded-lg border border-line bg-surface p-3">
                <div className="flex flex-wrap items-center gap-2">
                  <input
                    aria-label={`Nama pilihan varian ${i + 1}`}
                    value={a.name}
                    onChange={(e) => sync(attrs.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)))}
                    placeholder="Mis. Ukuran"
                    maxLength={30}
                    className={`${cell} w-40 font-semibold`}
                  />
                  <div className="flex flex-1 flex-wrap items-center gap-1.5">
                    {a.values.map((v) => (
                      <span key={v} className="inline-flex items-center gap-1 rounded-full bg-brand-soft px-2.5 py-1 text-sm font-medium">
                        {v}
                        <button type="button" aria-label={`Hapus ${v}`} className="text-muted hover:text-danger" onClick={() => sync(attrs.map((x, j) => (j === i ? { ...x, values: x.values.filter((y) => y !== v) } : x)))}>
                          ×
                        </button>
                      </span>
                    ))}
                    <input
                      aria-label={`Tambah nilai ${a.name || "varian"}`}
                      value={drafts[i] ?? ""}
                      onChange={(e) => setDrafts((d) => d.map((x, j) => (j === i ? e.target.value : x)))}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" || e.key === ",") {
                          e.preventDefault();
                          addValue(i, drafts[i] ?? "");
                        }
                      }}
                      onBlur={() => addValue(i, drafts[i] ?? "")}
                      placeholder="Ketik nilai lalu Enter, mis. S, M, L"
                      className="min-w-48 flex-1 rounded border border-dashed border-line bg-transparent px-2 py-1 text-sm"
                    />
                  </div>
                  {attrs.length > 1 ? (
                    <button type="button" className="text-sm text-danger underline" onClick={() => { setDrafts((d) => d.filter((_, j) => j !== i)); sync(attrs.filter((_, j) => j !== i)); }}>
                      Hapus
                    </button>
                  ) : null}
                </div>
              </div>
            ))}
            <div className="flex flex-wrap items-center gap-2 text-sm">
              {attrs.length < MAX_VARIANT_ATTRS ? (
                <button type="button" className="rounded-md border border-line bg-surface px-3 py-1.5 font-medium" onClick={() => { setDrafts((d) => [...d, ""]); sync([...attrs, { name: "", values: [] }]); }}>
                  + Jenis varian lain
                </button>
              ) : null}
              <span className="text-muted">Cepat:</span>
              {PRESETS.map((p) => (
                <button
                  key={p.label}
                  type="button"
                  className="rounded-full border border-line bg-surface px-3 py-1 hover:border-brand"
                  onClick={() => {
                    const empty = attrs.findIndex((a) => !a.values.length);
                    if (empty >= 0) sync(attrs.map((a, j) => (j === empty ? p.attr : a)));
                    else if (attrs.length < MAX_VARIANT_ATTRS) { setDrafts((d) => [...d, ""]); sync([...attrs, p.attr]); }
                  }}
                >
                  {p.label}
                </button>
              ))}
            </div>
          </div>

          {rows.length ? (
            <>
              <div className="flex flex-wrap items-end gap-2 rounded-lg bg-surface p-3 text-sm">
                <span className="w-full font-medium sm:w-auto">Isi semua sekaligus:</span>
                <input aria-label="Harga semua varian" type="number" min={0} placeholder="Harga" value={bulk.price} onChange={(e) => setBulk({ ...bulk, price: e.target.value })} className={`${cell} w-28`} />
                <input aria-label="Modal semua varian" type="number" min={0} placeholder="Modal" value={bulk.cost} onChange={(e) => setBulk({ ...bulk, cost: e.target.value })} className={`${cell} w-28`} />
                {!isService ? <input aria-label="Stok awal semua varian baru" type="number" min={0} placeholder="Stok awal" value={bulk.stock} onChange={(e) => setBulk({ ...bulk, stock: e.target.value })} className={`${cell} w-28`} /> : null}
                <button
                  type="button"
                  className="rounded-md bg-ink px-3 py-1.5 font-semibold text-surface"
                  onClick={() =>
                    setRows((rs) =>
                      rs.map((r) => ({
                        ...r,
                        ...(bulk.price !== "" ? { price: Number(bulk.price) || 0 } : {}),
                        ...(bulk.cost !== "" ? { cost: Number(bulk.cost) || 0 } : {}),
                        ...(bulk.stock !== "" && !r.id ? { stock: Number(bulk.stock) || 0 } : {}),
                      })),
                    )
                  }
                >
                  Terapkan
                </button>
              </div>
              <div className="overflow-x-auto rounded-lg border border-line bg-surface">
                <table className="w-full min-w-[760px] text-sm">
                  <thead>
                    <tr className="border-b border-line text-left text-xs text-muted">
                      <th className="px-3 py-2 font-medium">Varian</th>
                      <th className="px-2 py-2 font-medium">SKU</th>
                      <th className="px-2 py-2 font-medium">Barcode</th>
                      <th className="px-2 py-2 font-medium">Harga</th>
                      <th className="px-2 py-2 font-medium">Member</th>
                      <th className="px-2 py-2 font-medium">Modal</th>
                      {!isService ? <th className="px-2 py-2 font-medium">Stok</th> : null}
                      <th className="px-2 py-2 font-medium">Aktif</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((r, i) => {
                      const label = variantLabel(r.values);
                      return (
                        <tr key={variantKey(r.values)} className={`border-b border-line last:border-0 ${r.active ? "" : "opacity-60"}`}>
                          <td className="px-3 py-2 font-medium whitespace-nowrap">{label}</td>
                          <td className="px-2 py-2"><input aria-label={`SKU ${label}`} value={r.sku} maxLength={40} onChange={(e) => update(i, { sku: e.target.value })} className={`${cell} w-40`} /></td>
                          <td className="px-2 py-2"><input aria-label={`Barcode ${label}`} value={r.barcode} maxLength={80} onChange={(e) => update(i, { barcode: e.target.value })} className={`${cell} w-32`} /></td>
                          <td className="px-2 py-2"><input aria-label={`Harga ${label}`} type="number" min={0} value={r.price} onChange={(e) => update(i, { price: Number(e.target.value) || 0 })} className={`${cell} w-28`} /></td>
                          <td className="px-2 py-2"><input aria-label={`Harga member ${label}`} type="number" min={0} value={r.memberPrice || ""} placeholder="= harga" onChange={(e) => update(i, { memberPrice: Number(e.target.value) || 0 })} className={`${cell} w-24`} /></td>
                          <td className="px-2 py-2"><input aria-label={`Modal ${label}`} type="number" min={0} value={r.cost} onChange={(e) => update(i, { cost: Number(e.target.value) || 0 })} className={`${cell} w-24`} /></td>
                          {!isService ? (
                            <td className="px-2 py-2">
                              {r.id ? (
                                <span className="text-muted" title="Ubah stok varian lewat menu Stok">{r.existingStock ?? 0}</span>
                              ) : (
                                <input aria-label={`Stok awal ${label}`} type="number" min={0} step={decimal ? "any" : 1} value={r.stock} onChange={(e) => update(i, { stock: Number(e.target.value) || 0 })} className={`${cell} w-20`} />
                              )}
                            </td>
                          ) : null}
                          <td className="px-2 py-2 text-center"><input aria-label={`Aktifkan ${label}`} type="checkbox" checked={r.active} onChange={(e) => update(i, { active: e.target.checked })} className="size-4 accent-brand" /></td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              <p className="text-xs text-muted">{rows.length} varian. Stok varian yang sudah ada diubah lewat menu Stok. Varian yang dihapus dari daftar menjadi nonaktif (riwayat penjualannya tetap ada).</p>
            </>
          ) : (
            <p className="text-sm text-muted">Isi nilai varian dulu, mis. S, M, L. Daftar varian dibuat otomatis dari semua kombinasi.</p>
          )}
        </div>
      ) : null}
    </section>
  );
}
