"use client";

import Link from "next/link";
import { useActionState } from "react";
import { login } from "@/app/actions/auth";
import { Button, ErrorText, Field, Input } from "@/components/ui";

export function LoginForm({ canRegister, canReset, androidHref = null }: { canRegister: boolean; canReset: boolean; androidHref?: string | null }) {
  const [state, action, pending] = useActionState(login, undefined);

  return (
    <form action={action} className="space-y-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Masuk</h1>
        <p className="mt-1 text-sm text-muted">Gunakan akun yang dibuat oleh owner atau admin tokomu.</p>
      </div>
      <ErrorText>{state?.error}</ErrorText>
      <Field label="Email">
        <Input name="email" type="email" autoComplete="email" required autoFocus />
      </Field>
      <Field label="Password">
        <Input name="password" type="password" autoComplete="current-password" required />
      </Field>
      <Button type="submit" disabled={pending} className="w-full">
        {pending ? "Memeriksa..." : "Masuk"}
      </Button>
      {canReset ? (
        <p className="text-center text-sm">
          <Link href="/forgot-password" className="font-semibold text-brand underline">
            Lupa password?
          </Link>
        </p>
      ) : null}
      {canRegister ? (
        <p className="text-center text-sm text-muted">
          Belum punya toko?{" "}
          <Link href="/register" className="font-semibold text-brand underline">
            Daftarkan toko
          </Link>
        </p>
      ) : null}
      {androidHref ? (
        <p className="text-center text-sm">
          <Link href={androidHref} className="font-semibold text-brand underline">
            Unduh aplikasi (Android / iPhone)
          </Link>
        </p>
      ) : null}
    </form>
  );
}
