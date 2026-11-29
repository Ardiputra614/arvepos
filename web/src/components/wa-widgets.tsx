"use client";

import { useActionState, useEffect, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { sendReceiptWa, testWa, type WaResult } from "@/app/actions/wa";
import { Button, ErrorText, Field, Input } from "@/components/ui";

/** Muat ulang halaman tiap 3 detik selama menunggu QR dipindai. */
export function WaAutoRefresh({ active }: { active: boolean }) {
  const router = useRouter();
  useEffect(() => {
    if (!active) return;
    const t = setInterval(() => router.refresh(), 3000);
    return () => clearInterval(t);
  }, [active, router]);
  return null;
}

export function WaTestForm() {
  const [state, action, pending] = useActionState<WaResult | undefined, FormData>(testWa, undefined);
  return (
    <form action={action} className="grid gap-3 sm:grid-cols-[180px_1fr_auto] sm:items-end">
      <Field label="Nomor tujuan">
        <Input name="phone" placeholder="0812…" required />
      </Field>
      <Field label="Pesan">
        <Input name="text" placeholder="Tes notifikasi dari POS." />
      </Field>
      <Button type="submit" variant="secondary" disabled={pending}>
        {pending ? "Mengirim…" : "Kirim tes"}
      </Button>
      <div className="sm:col-span-3">
        {state?.error ? <ErrorText>{state.error}</ErrorText> : state?.ok ? <p className="text-sm text-brand">{state.ok}</p> : null}
      </div>
    </form>
  );
}

/** Tombol kirim struk ke WhatsApp di detail penjualan. Tanpa gateway, membuka WhatsApp di HP/komputer kasir. */
export function SendReceiptWa({ saleId, defaultPhone }: { saleId: string; defaultPhone: string | null }) {
  const [open, setOpen] = useState(false);
  const [phone, setPhone] = useState(defaultPhone ?? "");
  const [msg, setMsg] = useState<WaResult>({});
  const [pending, start] = useTransition();

  if (!open) {
    return (
      <Button type="button" variant="secondary" onClick={() => setOpen(true)}>
        Kirim struk ke WA
      </Button>
    );
  }
  return (
    <div className="flex flex-wrap items-end gap-2">
      <Input value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="Nomor WA pelanggan" className="w-48" />
      <Button
        type="button"
        disabled={pending}
        onClick={() =>
          start(async () => {
            const r = await sendReceiptWa(saleId, phone);
            setMsg(r);
            if (r.link) window.open(r.link, "_blank", "noopener");
          })
        }
      >
        {pending ? "Mengirim…" : "Kirim"}
      </Button>
      {msg.error ? <span className="text-sm text-danger">{msg.error}</span> : msg.ok ? <span className="text-sm text-brand">{msg.ok}</span> : null}
    </div>
  );
}
