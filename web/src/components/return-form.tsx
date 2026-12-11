"use client";

import { startTransition, useActionState, useState } from "react";
import { returnSale } from "@/app/actions/operations";
import { Button, ErrorText, Input } from "@/components/ui";
import { SupervisorPinDialog, type Supervisor } from "@/components/supervisor-pin";

type Item = { id: string; name: string; unit: string; price: number; qty: number; returned: number; decimal: boolean };
type State = { error?: string; ok?: string } | undefined;

// Alasan yang sering dipakai (sama dengan aplikasi HP): satu klik mengisi kolom alasan.
const QUICK_REASONS = ["Produk retur", "Salah transaksi", "Pembatalan pesanan"];

const rupiah = (n: number) => new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(n);

// Retur sebagian: pilih jumlah per barang yang dikembalikan. Stok bertambah, uang dicatat dikembalikan,
// dan transaksi asli tetap ada. Jumlah dibatasi sisa yang belum pernah diretur.
// supervisors diisi untuk kasir: retur perlu PIN supervisor (Owner/Admin/Manager) sebelum dikirim.
export function ReturnForm({ saleId, items, supervisors }: { saleId: string; items: Item[]; supervisors?: Supervisor[] }) {
  const [ask, setAsk] = useState<FormData | null>(null);
  const [qty, setQty] = useState<Record<string, number>>({});
  const [reason, setReason] = useState("");
  // Setelah retur berhasil, isian dikosongkan. Sisa per barang ikut diperbarui dari server.
  const [state, action, pending] = useActionState<State, FormData>(async (_prev, fd) => {
    if (supervisors && !fd.get("approvalBy")) {
      setAsk(fd);
      return undefined;
    }
    const result = await returnSale(fd);
    if (result?.ok) {
      setQty({});
      setReason("");
    }
    return result;
  }, undefined);

  const remaining = (it: Item) => Math.max(0, Math.round((it.qty - it.returned) * 1000) / 1000);
  const total = items.reduce((sum, it) => sum + Math.round(it.price * (qty[it.id] ?? 0)), 0);
  const anySelected = items.some((it) => (qty[it.id] ?? 0) > 0);
  const set = (it: Item, v: number) => setQty((q) => ({ ...q, [it.id]: Math.min(Math.max(0, Number.isFinite(v) ? v : 0), remaining(it)) }));

  return (
    <>
    {ask ? (
      <SupervisorPinDialog
        supervisors={supervisors ?? []}
        reason="Catat retur"
        onCancel={() => setAsk(null)}
        onOk={(a) => {
          const fd = ask;
          setAsk(null);
          fd.set("approvalBy", a.by);
          fd.set("approvalPin", a.pin);
          startTransition(() => action(fd));
        }}
      />
    ) : null}
    <form action={action} className="space-y-3">
      <input type="hidden" name="saleId" value={saleId} />
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm text-muted">Isi jumlah barang yang dikembalikan pelanggan. Stok akan bertambah dan uangnya dicatat sebagai dikembalikan.</p>
        <button type="button" onClick={() => setQty(Object.fromEntries(items.map((it) => [it.id, remaining(it)])))} className="rounded border border-line px-2 py-1 text-xs font-semibold hover:bg-brand-soft">
          Pilih semua
        </button>
      </div>
      <div className="divide-y divide-line rounded-md border border-line">
        {items.map((it) => {
          const left = remaining(it);
          return (
            <div key={it.id} className="grid grid-cols-[1fr_auto] items-center gap-3 p-3 text-sm">
              <div className="min-w-0">
                <p className="font-medium">{it.name}</p>
                <p className="text-xs text-muted">
                  Dibeli {it.qty} {it.unit} · {rupiah(it.price)}/{it.unit}
                  {it.returned > 0 ? ` · sudah diretur ${it.returned}` : ""}
                </p>
              </div>
              {left > 0 ? (
                <div className="flex items-center gap-2">
                  <label className="sr-only" htmlFor={`ret-${it.id}`}>
                    Jumlah {it.name} yang dikembalikan
                  </label>
                  <div className="w-20">
                    <Input
                      id={`ret-${it.id}`}
                      name={`qty_${it.id}`}
                      type="number"
                      min={0}
                      max={left}
                      step={it.decimal ? "any" : 1}
                      value={qty[it.id] ? String(qty[it.id]) : ""}
                      placeholder="0"
                      onChange={(e) => set(it, Number(e.target.value))}
                    />
                  </div>
                  <span className="whitespace-nowrap text-xs text-muted">dari {left}</span>
                  <button type="button" onClick={() => set(it, left)} className="rounded border border-line px-2 py-1 text-xs font-medium hover:bg-brand-soft">
                    Semua
                  </button>
                </div>
              ) : (
                <span className="text-xs text-muted">Sudah diretur semua</span>
              )}
            </div>
          );
        })}
      </div>
      <div className="flex flex-wrap gap-2" role="group" aria-label="Alasan cepat">
        {QUICK_REASONS.map((r) => (
          <button key={r} type="button" aria-pressed={reason === r} onClick={() => setReason(reason === r ? "" : r)} className={`rounded-full border px-3 py-1 text-xs font-semibold ${reason === r ? "border-brand bg-brand text-brand-ink" : "border-line hover:border-brand/50"}`}>
            {r}
          </button>
        ))}
      </div>
      <Input name="reason" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Alasan retur (opsional), mis. barang rusak" maxLength={200} />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm">
          Uang dikembalikan: <b>{rupiah(total)}</b>
        </p>
        <Button type="submit" disabled={!anySelected || pending}>
          {pending ? "Memproses..." : anySelected ? "Proses retur" : "Isi jumlah barang dulu"}
        </Button>
      </div>
      <ErrorText>{state?.error}</ErrorText>
      {state?.ok ? (
        <p role="status" className="rounded-md bg-brand-soft px-3 py-2 text-sm text-brand">
          {state.ok}
        </p>
      ) : null}
    </form>
    </>
  );
}
