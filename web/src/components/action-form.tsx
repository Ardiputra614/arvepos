"use client";

import { startTransition, useActionState, useEffect, useRef, type ReactNode } from "react";

export type ActionResult = { error?: string; ok?: string } | void | undefined;

// Form yang memanggil server action dan menampilkan pesan error/sukses yang dikembalikannya.
// Dikirim lewat onSubmit (bukan action=): React 19 mengosongkan form setiap kali aksi selesai, sehingga isian
// hilang saat simpan gagal. Di sini form hanya dikosongkan setelah berhasil.
export function ActionForm({
  action,
  className,
  children,
}: {
  action: (formData: FormData) => Promise<ActionResult>;
  className?: string;
  children: ReactNode;
}) {
  const [state, formAction, pending] = useActionState<ActionResult, FormData>((_prev, fd) => action(fd), undefined);
  const form = useRef<HTMLFormElement>(null);
  const sent = useRef(false);
  useEffect(() => {
    if (pending || !sent.current) return;
    sent.current = false;
    if (!state?.error) form.current?.reset();
  }, [state, pending]);
  return (
    <form
      ref={form}
      onSubmit={(e) => {
        e.preventDefault();
        const fd = new FormData(e.currentTarget);
        sent.current = true;
        startTransition(() => formAction(fd));
      }}
      className={className}
      aria-busy={pending}
    >
      {children}
      {state?.error ? (
        <p role="alert" className="col-span-full text-sm text-red-600">
          {state.error}
        </p>
      ) : null}
      {state?.ok ? (
        <p role="status" className="col-span-full text-sm text-green-700">
          {state.ok}
        </p>
      ) : null}
    </form>
  );
}
