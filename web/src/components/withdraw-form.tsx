"use client";

import { useActionState, useRef, useState } from "react";
import { formatRupiah } from "@/lib/format";
import { submitWithdrawal } from "@/app/actions/topup";
import type { ActionResult } from "@/components/action-form";
import { Button, Field, Input } from "@/components/ui";

type Props = { balance: number; min: number; feeFlat: number; feePercent: number; slaDays: number };

// Form penarikan saldo dengan konfirmasi rincian (nominal, biaya, yang ditransfer, rekening tujuan) sebelum dikirim.
export function WithdrawForm({ balance, min, feeFlat, feePercent, slaDays }: Props) {
  const [state, action, pending] = useActionState<ActionResult, FormData>((_p, fd) => submitWithdrawal(fd), undefined);
  const formRef = useRef<HTMLFormElement>(null);
  const [confirm, setConfirm] = useState<{ amount: number; fee: number; bank: string; no: string; name: string } | null>(null);
  const [error, setError] = useState<string>();

  function review(e: React.FormEvent<HTMLFormElement>) {
    if (confirm) return; // sudah dikonfirmasi: kirim
    e.preventDefault();
    setError(undefined);
    const fd = new FormData(e.currentTarget);
    const amount = Math.round(Number(fd.get("amount")));
    const bank = String(fd.get("bankName") ?? "").trim();
    const no = String(fd.get("accountNo") ?? "").replace(/[\s-]/g, "");
    const name = String(fd.get("accountName") ?? "").trim();
    if (!Number.isFinite(amount) || amount < min) return setError(`Minimal penarikan ${formatRupiah(min)}.`);
    if (amount > balance) return setError(`Saldo tidak cukup (saldo ${formatRupiah(balance)}).`);
    if (!bank || !/^[0-9]{5,30}$/.test(no) || name.length < 2) return setError("Lengkapi bank, nomor rekening (angka saja), dan nama pemilik rekening.");
    const fee = feeFlat + Math.round((amount * feePercent) / 100);
    if (amount <= fee) return setError(`Nominal harus lebih dari biaya penarikan ${formatRupiah(fee)}.`);
    setConfirm({ amount, fee, bank, no, name });
  }

  return (
    <>
      <form ref={formRef} action={action} onSubmit={review} className="grid gap-2 sm:grid-cols-2" aria-busy={pending}>
        <Field label="Nominal"><Input name="amount" type="number" min={min} max={balance} step={1000} required /></Field>
        <Field label="Bank / e-wallet"><Input name="bankName" required maxLength={40} placeholder="BCA, BRI, DANA…" /></Field>
        <Field label="Nomor rekening"><Input name="accountNo" required inputMode="numeric" maxLength={30} /></Field>
        <Field label="Atas nama"><Input name="accountName" required maxLength={80} /></Field>
        <div className="sm:col-span-2"><Button type="submit" variant="secondary" disabled={balance < min || pending}>{pending ? "Mengirim…" : "Ajukan penarikan"}</Button></div>
        {error ? <p role="alert" className="text-sm text-danger sm:col-span-2">{error}</p> : null}
        {state?.error ? <p role="alert" className="text-sm text-danger sm:col-span-2">{state.error}</p> : null}
        {state?.ok ? <p role="status" className="text-sm text-green-700 sm:col-span-2">{state.ok}</p> : null}
      </form>

      {confirm ? (
        <div className="fixed inset-0 z-50 grid place-items-center bg-black/50 p-4" onClick={() => setConfirm(null)}>
          <div role="alertdialog" aria-modal aria-label="Konfirmasi penarikan" className="w-full max-w-md space-y-3 rounded-2xl bg-surface p-5 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <h3 className="text-lg font-bold">Tarik saldo topup?</h3>
            <dl className="space-y-1 rounded-xl bg-paper p-3 text-sm">
              <div className="flex justify-between"><dt>Nominal penarikan</dt><dd className="font-semibold">{formatRupiah(confirm.amount)}</dd></div>
              <div className="flex justify-between text-danger"><dt>Biaya{feePercent ? ` (${feePercent}%${feeFlat ? ` + ${formatRupiah(feeFlat)}` : ""})` : ""}</dt><dd>-{formatRupiah(confirm.fee)}</dd></div>
              <div className="flex justify-between border-t border-line pt-1 text-base"><dt className="font-semibold">Ditransfer</dt><dd className="font-black text-brand">{formatRupiah(confirm.amount - confirm.fee)}</dd></div>
            </dl>
            <p className="rounded-xl border border-line p-3 text-sm">
              Ke <b>{confirm.bank}</b> <span className="font-mono">{confirm.no}</span>
              <br />a.n. <b>{confirm.name}</b>
            </p>
            <p className="text-sm text-muted">
              Saldo {formatRupiah(confirm.amount)} langsung ditahan dan ditransfer paling lambat {slaDays} hari. Pastikan data rekening benar; salah rekening bukan tanggung jawab pengelola.
            </p>
            <div className="flex gap-2">
              <Button variant="secondary" className="flex-1" onClick={() => setConfirm(null)}>Periksa lagi</Button>
              <Button
                className="flex-1"
                onClick={() => {
                  formRef.current?.requestSubmit();
                  setTimeout(() => setConfirm(null), 0);
                }}
              >
                Ya, ajukan
              </Button>
            </div>
          </div>
        </div>
      ) : null}
    </>
  );
}
