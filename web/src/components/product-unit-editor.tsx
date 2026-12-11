import { useState } from "react";
import { NumberInput } from "@/components/number-input";
import { Button, Field, Input } from "@/components/ui";
import { formatRupiah } from "@/lib/format";
import { unitPrice, type ProductUnit } from "@/lib/product-units";

type Props = {
  initial: ProductUnit[];
  base: string;
  prices: { price: number; memberPrice: number; wholesalePrice: number };
  barcode: boolean;
  tiers: boolean;
  enabled: boolean;
};

export function ProductUnitEditor({ initial, base, prices, barcode, tiers, enabled }: Props) {
  const [rows, setRows] = useState(() => initial.map((unit, key) => ({ key, unit })));
  const [nextKey, setNextKey] = useState(initial.length);
  const update = (key: number, changes: Partial<ProductUnit>) => {
    setRows((old) => old.map((row) => row.key === key ? { key, unit: { ...row.unit, ...changes } } : row));
  };
  return (
    <section hidden={!enabled} className="space-y-3 rounded-xl border border-line bg-paper/60 p-4 sm:col-span-2">
      <input type="hidden" name="units" disabled={!enabled} value={JSON.stringify(rows.map((r) => r.unit))} />
      <div>
        <h2 className="font-semibold">Satuan bertingkat</h2>
        <p className="text-sm text-muted">Stok tetap dicatat dalam {base || "satuan dasar"}. Kosongkan harga untuk mengikuti isi × harga satuan dasar.</p>
      </div>
      {rows.map(({ key, unit }, index) => (
        <fieldset key={key} className="space-y-3 rounded-lg border border-line bg-surface p-3">
          <legend className="px-1 text-sm font-semibold">Satuan {index + 1}</legend>
          <div className="grid gap-3 sm:grid-cols-3">
            <Field label="Nama satuan">
              <Input value={unit.name} maxLength={20} placeholder="Dus" onChange={(e) => update(key, { name: e.target.value })} />
            </Field>
            <Field label={`Isi dalam ${base || "satuan dasar"}`}>
              <NumberInput ui min={2} max={1000000} fallback={2} value={unit.factor} onValueChange={(n) => update(key, { factor: n })} />
            </Field>
            {barcode && <Field label="Barcode satuan">
              <Input value={unit.barcode} maxLength={80} placeholder="Opsional" onChange={(e) => update(key, { barcode: e.target.value })} />
            </Field>}
            {([
              ["price", "Harga umum", "GENERAL"],
              ...(tiers ? [["memberPrice", "Harga member", "MEMBER"], ["wholesalePrice", "Harga grosir", "WHOLESALE"]] as const : []),
            ] as const).map(([field, label, type]) => (
              <Field key={field} label={label} hint={`Otomatis ${formatRupiah(unitPrice(prices, type, { ...unit, [field]: null }))}`}>
                <Input type="number" min={0} max={1000000000} step={1} value={unit[field] ?? ""} placeholder="Otomatis" onChange={(e) => update(key, { [field]: e.target.value === "" ? null : Number(e.target.value) })} />
              </Field>
            ))}
          </div>
          <button type="button" className="text-sm font-semibold text-danger" onClick={() => setRows((old) => old.filter((r) => r.key !== key))}>Hapus satuan</button>
        </fieldset>
      ))}
      <Button type="button" variant="secondary" disabled={rows.length >= 20} onClick={() => {
        setRows((old) => [...old, { key: nextKey, unit: { id: "", name: "", factor: 2, barcode: "", price: null, memberPrice: null, wholesalePrice: null } }]);
        setNextKey((n) => n + 1);
      }}>+ Tambah satuan</Button>
    </section>
  );
}
