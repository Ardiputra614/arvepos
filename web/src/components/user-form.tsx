"use client";

import { useActionState, useRef } from "react";
import { addUser } from "@/app/actions/users";
import { ROLE_DESC, ROLE_LABEL, type Role } from "@/lib/roles";
import { Button, ErrorText, Field, Input, Select } from "@/components/ui";

export function UserForm({ roles }: { roles: Role[] }) {
  const ref = useRef<HTMLFormElement>(null);
  const [state, action, pending] = useActionState(async (prev: Awaited<ReturnType<typeof addUser>>, fd: FormData) => {
    const result = await addUser(prev, fd);
    if (!result?.error) ref.current?.reset();
    return result;
  }, undefined);

  return (
    <form ref={ref} action={action} className="grid gap-4 p-4 sm:grid-cols-2">
      <div className="sm:col-span-2">
        <ErrorText>{state?.error}</ErrorText>
        {state?.ok ? <p className="text-sm" role="status">{state.ok}</p> : null}
      </div>
      <Field label="Nama">
        <Input name="name" required />
      </Field>
      <Field label="Email" hint="Pakai email aktif milik karyawan. Tautan verifikasi bisa dikirim ke sini.">
        <Input name="email" type="email" required />
      </Field>
      <Field label="Password awal" hint="Minimal 8 karakter. Bagikan ke karyawan secara langsung.">
        <Input name="password" type="password" minLength={8} autoComplete="new-password" required />
      </Field>
      <Field label="Peran">
        <Select name="role" defaultValue={roles[roles.length - 2] ?? roles[0]}>
          {roles.map((r) => (
            <option key={r} value={r}>
              {ROLE_LABEL[r]} - {ROLE_DESC[r]}
            </option>
          ))}
        </Select>
      </Field>
      <div className="sm:col-span-2">
        <Button type="submit" disabled={pending}>
          {pending ? "Menyimpan..." : "Tambah pengguna"}
        </Button>
      </div>
    </form>
  );
}
