"use client";

import { useState } from "react";
import { cashMove, closeShift, openShift } from "@/app/actions/operations";
import { ActionForm } from "@/components/action-form";
import { Button, Card, Field, Input } from "@/components/ui";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { printEscposUrl, savePaper, savedPaper } from "@/lib/escpos-print";
import { d } from "@/runtime/page";

export type ShiftReport = {
  id: string; userName: string; openedAt: string; closedAt: string | null;
  openingCash: number; cashSales: number; cashRefunds: number; cashIn: number; cashOut: number; expectedCash: number;
  closingCash: number | null; difference: number | null; transactions: number; salesTotal: number; itemsSold: number; itemsReturned: number; voids: number;
  byMethod: { method: string; label: string; count: number; total: number }[];
  movements: { id: string; type: "IN" | "OUT"; amount: number; note: string; user: string; createdAt: string }[];
};
type ShiftRow = { id: string; userId: string; userName?: string | null; openedAt: string; closedAt: string | null; openingCash: number; closingCash: number | null; difference: number | null };

function Line({ label, value, strong, minus }: { label: string; value: number; strong?: boolean; minus?: boolean }) {
  return (
    <div className={`flex justify-between py-1 ${strong ? "font-bold" : ""}`}>
      <dt>{label}</dt>
      <dd className={minus && value > 0 ? "text-danger" : ""}>{minus && value > 0 ? "-" : ""}{formatRupiah(value)}</dd>
    </div>
  );
}

// Shift kasir: buka, kas masuk/keluar, rincian laci kasir, tutup dengan hitungan selisih, dan cetak laporan shift.
export function ShiftPanel({ current, shifts, showUser = false }: { current: ShiftReport | null; shifts: ShiftRow[]; showUser?: boolean }) {
  const [paper, setPaper] = useState<"58" | "80">(savedPaper);
  const [counted, setCounted] = useState("");
  const [printError, setPrintError] = useState("");
  async function print(id: string) {
    setPrintError("");
    savePaper(paper);
    if (!(await printEscposUrl(`/api/shift-report/${encodeURIComponent(id)}?width=${paper}`, paper))) setPrintError("Laporan shift gagal dimuat. Coba lagi.");
  }
  const diff = counted.trim() === "" ? null : Number(counted) - (current?.expectedCash ?? 0);

  return (
    <Card className="min-w-0 p-4 lg:col-span-2">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-semibold">{showUser ? "Shift kasir" : "Shift kasir saya"}</h2>
        <label className="text-sm">
          <span className="sr-only">Lebar kertas</span>
          <select value={paper} onChange={(e) => setPaper(e.target.value as "58" | "80")} className="rounded-md border border-line bg-surface px-2 py-1.5 text-sm">
            <option value="58">Kertas 58 mm</option>
            <option value="80">Kertas 80 mm</option>
          </select>
        </label>
      </div>
      {printError ? <p role="alert" className="mb-2 text-sm text-danger">{printError}</p> : null}
      {!current ? (
        <ActionForm action={openShift} className="flex flex-wrap items-end gap-3">
          <Field label="Modal awal di laci"><Input name="openingCash" type="number" min="0" defaultValue="0" required /></Field>
          <Button type="submit">Buka shift</Button>
        </ActionForm>
      ) : (
        <div className="grid min-w-0 grid-cols-1 gap-5 lg:grid-cols-2">
          <div>
            <p className="mb-2 text-sm text-muted">Dibuka {formatDateTime(d(current.openedAt))} · {current.transactions} transaksi · {current.itemsSold} barang</p>
            <dl className="rounded-xl bg-paper p-3 text-sm" data-testid="shift-drawer">
              <Line label="Modal awal" value={current.openingCash} />
              <Line label="Penjualan tunai" value={current.cashSales} />
              <Line label="Retur tunai" value={current.cashRefunds} minus />
              <Line label="Kas masuk" value={current.cashIn} />
              <Line label="Kas keluar" value={current.cashOut} minus />
              <div className="border-t border-line pt-1"><Line label="Uang yang diharapkan di laci" value={current.expectedCash} strong /></div>
            </dl>
            {current.byMethod.length ? (
              <dl className="mt-3 text-sm">
                {current.byMethod.map((m) => <Line key={m.method} label={`${m.label} (${m.count})`} value={m.total} />)}
                <div className="border-t border-line"><Line label="Total penjualan" value={current.salesTotal} strong /></div>
              </dl>
            ) : null}
            {current.movements.length ? (
              <ul className="mt-3 space-y-1 text-sm" data-testid="cash-moves">
                {current.movements.map((m) => (
                  <li key={m.id} className="flex justify-between gap-2">
                    <span>{formatDateTime(d(m.createdAt))} · {m.note}</span>
                    <span className={m.type === "OUT" ? "text-danger" : ""}>{m.type === "OUT" ? "-" : "+"}{formatRupiah(m.amount)}</span>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>
          <div className="grid content-start gap-4">
            <ActionForm action={cashMove} className="grid gap-3 rounded-xl border border-line p-3 sm:grid-cols-2">
              <p className="font-semibold sm:col-span-2">Kas masuk / keluar</p>
              <Field label="Jenis">
                <select name="type" className="w-full rounded-md border border-line bg-surface px-3 py-2" defaultValue="OUT">
                  <option value="OUT">Kas keluar (ambil uang)</option>
                  <option value="IN">Kas masuk (tambah uang)</option>
                </select>
              </Field>
              <Field label="Jumlah"><Input name="amount" type="number" min="1" required /></Field>
              <div className="sm:col-span-2"><Field label="Keterangan"><Input name="note" placeholder="Beli es batu / tambah uang kembalian" maxLength={100} required /></Field></div>
              <Button type="submit" variant="secondary">Catat</Button>
            </ActionForm>
            <ActionForm action={closeShift} className="grid gap-3 rounded-xl border border-line p-3 sm:grid-cols-2">
              <p className="font-semibold sm:col-span-2">Tutup shift</p>
              <input type="hidden" name="shiftId" value={current.id} />
              <Field label="Uang di laci (dihitung)"><Input name="closingCash" type="number" min="0" required value={counted} onChange={(e) => setCounted(e.target.value)} /></Field>
              <Field label="Selisih">
                <Input readOnly value={diff == null || Number.isNaN(diff) ? "—" : `${diff > 0 ? "+" : ""}${formatRupiah(diff)}`} className={diff && diff < 0 ? "text-danger" : ""} />
              </Field>
              <div className="sm:col-span-2"><Field label="Catatan"><Input name="note" maxLength={200} /></Field></div>
              <div className="flex flex-wrap gap-2 sm:col-span-2">
                <Button type="submit">Tutup shift</Button>
                <Button type="button" variant="secondary" onClick={() => void print(current.id)}>Cetak laporan shift</Button>
              </div>
            </ActionForm>
          </div>
        </div>
      )}
      <div className="mt-5 overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-line">
              {showUser ? <th className="p-2 text-left">Kasir</th> : null}<th className="p-2 text-left">Dibuka</th><th className="p-2 text-left">Ditutup</th><th className="p-2 text-right">Modal</th>
              <th className="p-2 text-right">Kas akhir</th><th className="p-2 text-right">Selisih</th><th className="p-2" />
            </tr>
          </thead>
          <tbody>
            {shifts.map((s) => (
              <tr key={s.id} className="border-b border-line">
                {showUser ? <td className="p-2">{s.userName ?? "-"}</td> : null}
                <td className="p-2">{formatDateTime(d(s.openedAt))}</td>
                <td className="p-2">{s.closedAt ? formatDateTime(d(s.closedAt)) : "Masih buka"}</td>
                <td className="p-2 text-right">{formatRupiah(s.openingCash)}</td>
                <td className="p-2 text-right">{s.closingCash == null ? "—" : formatRupiah(s.closingCash)}</td>
                <td className={`p-2 text-right ${(s.difference ?? 0) < 0 ? "text-danger" : ""}`}>{s.difference == null ? "—" : formatRupiah(s.difference)}</td>
                <td className="p-2 text-right"><button type="button" className="font-semibold text-brand hover:underline" onClick={() => void print(s.id)}>Cetak</button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  );
}
