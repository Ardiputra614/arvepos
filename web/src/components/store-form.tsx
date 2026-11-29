"use client";

import { useActionState, useState } from "react";
import { createStore, type StoreState } from "@/app/actions/stores";
import { Button, ErrorText, Field, Input, Select } from "@/components/ui";
import { SELECTABLE_TYPES, BUSINESS_TYPE_INFO, type BusinessType } from "@/lib/business-types";

// Jenis usaha cabang otomatis sama dengan usaha induk. Boleh diganti untuk usaha yang berbeda
// (mis. Owner laundry yang juga membuka bengkel). Setelah dibuat, jenis usaha cabang terkunci.
export function StoreForm({ currentStore, defaultType, companyName }: { currentStore: string; defaultType: BusinessType; companyName: string }) {
  const [state, action, pending] = useActionState<StoreState, FormData>(createStore, undefined);
  const [type, setType] = useState<BusinessType>(defaultType);
  return (
    <form action={action} className="grid max-w-xl gap-4 p-4">
      <ErrorText>{state?.error}</ErrorText>
      {state?.ok ? (
        <p role="status" className="rounded-md bg-brand-soft px-3 py-2 text-sm text-brand">
          {state.ok}
        </p>
      ) : null}
      <Field label="Nama usaha atau cabang">
        <Input name="name" required minLength={2} maxLength={80} placeholder="Mis. Bengkel Maju Cabang Ungaran" />
      </Field>
      <Field label="Jenis usaha">
        <Select name="businessType" value={type} onChange={(e) => setType(e.target.value as BusinessType)}>
          {SELECTABLE_TYPES.map((t) => (
            <option key={t} value={t}>
              {BUSINESS_TYPE_INFO[t].label}
            </option>
          ))}
        </Select>
        <p className="mt-1 text-xs text-muted">{BUSINESS_TYPE_INFO[type].description}</p>
        <p className={`mt-1 text-xs ${type === defaultType ? "text-muted" : "font-medium text-danger"}`}>
          {type === defaultType
            ? `Sama dengan ${companyName}. Ganti hanya jika ini usaha yang berbeda.`
            : `Berbeda dari ${companyName}. Jenis usaha tidak bisa diubah setelah dibuat.`}
        </p>
      </Field>
      <label className="flex items-start gap-2 text-sm">
        <input type="checkbox" name="copyProducts" className="mt-0.5 size-4 accent-brand" />
        <span>
          Salin kategori dan produk dari <b>{currentStore}</b>. Harga ikut disalin, stok dimulai dari 0.
        </span>
      </label>
      <div>
        <Button type="submit" disabled={pending}>
          {pending ? "Membuat..." : "Tambah usaha"}
        </Button>
      </div>
    </form>
  );
}
