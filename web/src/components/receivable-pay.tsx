"use client";

import { ActionForm } from "@/components/action-form";
import { Button } from "@/components/ui";
import { callAction } from "@/runtime/actions";

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const payReceivable = (...args: any[]): Promise<any> => callAction("receivables.pay", args);

export function ReceivablePayForm({ saleId, due, compact = false }: { saleId: string; due: number; compact?: boolean }) {
  return (
    <ActionForm action={payReceivable} className={`grid gap-2 text-sm ${compact ? "sm:grid-cols-[8rem_7rem_auto]" : "sm:grid-cols-[1fr_1fr_1fr_auto]"} sm:items-end`}>
      <input type="hidden" name="saleId" value={saleId} />
      <label>
        <span className="mb-1 block font-medium">Bayar (Rp)</span>
        <input name="amount" type="number" min={1} max={due} defaultValue={due} required className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm" />
      </label>
      <label>
        <span className="mb-1 block font-medium">Cara</span>
        <select name="method" defaultValue="CASH" className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm">
          <option value="CASH">Tunai</option>
          <option value="TRANSFER">Transfer</option>
          <option value="QRIS">QRIS</option>
          <option value="CARD">Kartu</option>
        </select>
      </label>
      {compact ? null : (
        <label>
          <span className="mb-1 block font-medium">Catatan</span>
          <input name="note" maxLength={120} placeholder="mis. transfer BCA a.n. Budi" className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm" />
        </label>
      )}
      <Button type="submit">Catat bayar</Button>
    </ActionForm>
  );
}
