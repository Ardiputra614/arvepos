"use client";

import { useActionState, useRef, useState } from "react";
import { changeStock, type StockState } from "@/app/actions/stock";
import { Button, ErrorText, Field, Input, Select } from "@/components/ui";
import { SearchSelect } from "@/components/search-select";

import type { ProductUnit } from "@/lib/product-units";

export type StockProduct = { id: string; name: string; sku: string; stock: number; barcode: string | null; unit: string; decimalStock: boolean; units?: ProductUnit[] | null };

export function StockForm({ products }: { products: StockProduct[] }) {
  const [productId, setProductId] = useState("");
  const [unitId, setUnitId] = useState("");
  const [qty, setQty] = useState("");
  const product = products.find((p) => p.id === productId);
  const pack = product?.units?.find((u) => u.id === unitId);
  const formRef = useRef<HTMLFormElement>(null);
  const [state, action, pending] = useActionState(async (prev: StockState, fd: FormData) => {
    const result = await changeStock(prev, fd);
    if (result?.ok) {
      formRef.current?.reset();
      setProductId("");
      setUnitId("");
      setQty("");
    }
    return result;
  }, undefined);

  return (
    <form ref={formRef} action={action} className="grid gap-4 p-4 sm:grid-cols-2 lg:grid-cols-4">
      <div className="space-y-2 sm:col-span-2 lg:col-span-4">
        <ErrorText>{state?.error}</ErrorText>
        {state?.ok ? (
          <p role="status" className="rounded-md bg-brand-soft px-3 py-2 text-sm text-brand">
            {state.ok}
          </p>
        ) : null}
      </div>
      <Field label="Produk">
        <SearchSelect
          name="productId"
          required
          value={productId}
          onChange={(id) => { setProductId(id); setUnitId(""); }}
          ariaLabel="Produk"
          placeholder="Cari nama atau SKU…"
          options={products.map((p) => ({ value: p.id, label: p.name, hint: `${p.sku} · stok ${p.stock}` }))}
        />
      </Field>
      <Field label="Jenis">
        <Select name="type" defaultValue="RESTOCK">
          <option value="RESTOCK">Barang masuk</option>
          <option value="ADJUST">Koreksi stok</option>
        </Select>
      </Field>
      <Field label="Satuan">
        <Select name="unitId" value={pack?.id ?? ""} onChange={(e) => setUnitId(e.target.value)}>
          <option value="">{product?.unit ?? "Satuan dasar"}</option>
          {product?.units?.map((u) => <option key={u.id} value={u.id}>{u.name} · isi {u.factor} {product.unit}</option>)}
        </Select>
      </Field>
      <Field label="Jumlah" hint="Koreksi boleh negatif, mis. -3 untuk barang rusak.">
        <Input name="qty" type="number" step={pack || !product?.decimalStock ? 1 : "any"} value={qty} onChange={(e) => setQty(e.target.value)} required />
        {pack && qty && <span className="text-xs text-muted">{Number(qty) * pack.factor} {product?.unit}</span>}
      </Field>
      <Field label="Catatan">
        <Input name="note" placeholder="Mis. kiriman supplier" />
      </Field>
      <div className="sm:col-span-2 lg:col-span-4">
        <Button type="submit" disabled={pending}>
          {pending ? "Menyimpan..." : "Simpan perubahan stok"}
        </Button>
      </div>
    </form>
  );
}
