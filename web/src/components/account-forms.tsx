"use client";

import Link from "next/link";
import { useActionState } from "react";
import { requestPasswordReset, resendVerification, resetPassword, type AccountState } from "@/app/actions/account";
import { Button, ErrorText, Field, Input } from "@/components/ui";

function Status({ ok }: { ok?: string }) {
  return ok ? (
    <p role="status" className="rounded-md bg-green-50 px-3 py-2 text-sm text-green-800">
      {ok}
    </p>
  ) : null;
}

export function ForgotPasswordForm() {
  const [state, action, pending] = useActionState<AccountState, FormData>(requestPasswordReset, undefined);
  return (
    <form action={action} className="space-y-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Lupa password</h1>
        <p className="mt-1 text-sm text-muted">Masukkan email akunmu. Kami akan mengirim tautan untuk membuat password baru.</p>
      </div>
      <ErrorText>{state?.error}</ErrorText>
      <Status ok={state?.ok} />
      <Field label="Email">
        <Input name="email" type="email" autoComplete="email" required autoFocus />
      </Field>
      <Button type="submit" disabled={pending} className="w-full">
        {pending ? "Mengirim..." : "Kirim tautan"}
      </Button>
      <p className="text-center text-sm">
        <Link href="/login" className="font-semibold text-brand underline">
          Kembali ke halaman masuk
        </Link>
      </p>
    </form>
  );
}

export function ResetPasswordForm({ token }: { token: string }) {
  const [state, action, pending] = useActionState<AccountState, FormData>(resetPassword, undefined);
  return (
    <form action={action} className="space-y-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Password baru</h1>
        <p className="mt-1 text-sm text-muted">Minimal 8 karakter. Sesi lama di perangkat lain akan ikut keluar.</p>
      </div>
      <input type="hidden" name="token" value={token} />
      <ErrorText>{state?.error}</ErrorText>
      <Status ok={state?.ok} />
      {!state?.ok ? (
        <Field label="Password baru">
          <Input name="password" type="password" minLength={8} autoComplete="new-password" required autoFocus />
        </Field>
      ) : null}
      {!state?.ok ? (
        <Button type="submit" disabled={pending} className="w-full">
          {pending ? "Menyimpan..." : "Simpan password"}
        </Button>
      ) : (
        <p className="text-center text-sm">
          <Link href="/login" className="font-semibold text-brand underline">
            Masuk
          </Link>
        </p>
      )}
    </form>
  );
}

export function ResendVerificationForm() {
  const [state, action, pending] = useActionState<AccountState, FormData>(resendVerification, undefined);
  return (
    <form action={action} className="space-y-4">
      <ErrorText>{state?.error}</ErrorText>
      <Status ok={state?.ok} />
      <Field label="Email">
        <Input name="email" type="email" autoComplete="email" required />
      </Field>
      <Button type="submit" variant="secondary" disabled={pending} className="w-full">
        {pending ? "Mengirim..." : "Kirim ulang email verifikasi"}
      </Button>
    </form>
  );
}
