"use client";

import { useActionState } from "react";
import { addCustomer } from "@/app/actions/customers";
import { Button, ErrorText, Field, Input, Select } from "@/components/ui";

// Form tambah pelanggan. Padding dan grid sama dengan form lain (mis. user-form), supaya
// input sejajar dengan judul kartu di kiri dan kanan.
export function CustomerForm() {
  const [state, action, pending] = useActionState(addCustomer, undefined);
  return (
    <form action={action} className="grid gap-4 p-4 sm:grid-cols-2">
      {state?.error ? (
        <div className="sm:col-span-2">
          <ErrorText>{state.error}</ErrorText>
        </div>
      ) : null}
      <Field label="Nama">
        <Input name="name" required />
      </Field>
      <Field label="Telepon">
        <Input name="phone" type="tel" />
      </Field>
      <Field label="Email">
        <Input name="email" type="email" />
      </Field>
      <div className="sm:col-span-2">
        <Field label="Alamat (untuk nota besar dan surat jalan)">
          <Input name="address" maxLength={200} />
        </Field>
      </div>
      <Field label="Level harga">
        <Select name="customerType" defaultValue="GENERAL">
          <option value="GENERAL">Umum</option>
          <option value="MEMBER">Member</option>
          <option value="WHOLESALE">Grosir</option>
        </Select>
      </Field>
      <div className="sm:col-span-2">
        <Button type="submit" disabled={pending}>
          {pending ? "Menyimpan..." : "Tambah pelanggan"}
        </Button>
      </div>
    </form>
  );
}
