"use client";

import { useActionState, useRef } from "react";
import { changeStock, type StockState } from "@/app/actions/stock";
import { Button, ErrorText, Field, Input, Select } from "@/components/ui";
import { SearchSelect } from "@/components/search-select";

export function StockForm({ products }: { products: { id: string; name: string; sku: string; stock: number }[] }) {
  const formRef = useRef<HTMLFormElement>(null);
  const [state, action, pending] = useActionState(async (prev: StockState, fd: FormData) => {
    const result = await changeStock(prev, fd);
    if (result?.ok) formRef.current?.reset();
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
      <Field label="Jumlah" hint="Koreksi boleh negatif, mis. -3 untuk barang rusak.">
        <Input name="qty" type="number" step={1} required />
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
