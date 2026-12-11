"use client";

import { useId, useMemo } from "react";

export type PickProduct = { id: string; name: string; sku: string; unit: string; cost: number; stock: number; decimalStock: boolean };

const label = (p: PickProduct) => `${p.name} (${p.sku})`;

// Pilih barang dengan mengetik nama atau SKU (daftar saran bawaan browser, ringan untuk ribuan barang).
export function ProductPicker({ products, value, onChange, ariaLabel = "Barang", name }: { products: PickProduct[]; value: string; onChange: (id: string, p?: PickProduct) => void; ariaLabel?: string; name?: string }) {
  const listId = useId();
  const byLabel = useMemo(() => new Map(products.map((p) => [label(p).toLowerCase(), p])), [products]);
  const current = products.find((p) => p.id === value);
  return (
    <>
      <input
        aria-label={ariaLabel}
        list={listId}
        defaultValue={current ? label(current) : ""}
        key={value || "kosong"}
        placeholder="Ketik nama atau SKU"
        onChange={(e) => {
          const p = byLabel.get(e.target.value.trim().toLowerCase());
          if (p) onChange(p.id, p);
        }}
        onBlur={(e) => {
          const text = e.target.value.trim().toLowerCase();
          if (!text) return onChange("");
          const p = byLabel.get(text) ?? products.find((x) => x.sku.toLowerCase() === text) ?? (() => {
            const hits = products.filter((x) => x.name.toLowerCase().includes(text) || x.sku.toLowerCase().includes(text));
            return hits.length === 1 ? hits[0] : undefined;
          })();
          if (p) {
            e.target.value = label(p);
            onChange(p.id, p);
          } else onChange("");
        }}
        className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm"
      />
      {name ? <input type="hidden" name={name} value={value} /> : null}
      <datalist id={listId}>
        {products.map((p) => <option key={p.id} value={label(p)} />)}
      </datalist>
    </>
  );
}
