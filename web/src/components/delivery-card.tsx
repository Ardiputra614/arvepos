import { useState } from "react";
import Link from "next/link";
import { ActionForm } from "@/components/action-form";
import { Badge, Button, INPUT_BASE } from "@/components/ui";
import { callAction } from "@/runtime/actions";
import { formatRupiah } from "@/lib/format";
import { printFrame } from "@/lib/print-frame";

export type DeliveryItem = { saleItemId: string; name: string; options: string | null; qty: number; unit: string; decimal: boolean };
export type Delivery = {
  id: string; saleId: string; number: string; seq: number; trips: number; status: "PENDING" | "ON_WAY" | "DONE" | "CANCELLED";
  date: string | null; driver: string | null; recipient: string | null; phone: string | null; address: string | null; note: string | null;
  customerName: string | null; due: number; late: boolean; canOpenSale: boolean; sentAt: string | null; deliveredAt: string | null; items: DeliveryItem[];
};

/* eslint-disable @typescript-eslint/no-explicit-any */
const setStatus = (...a: any[]): Promise<any> => callAction("deliveries.status", a);
const update = (...a: any[]): Promise<any> => callAction("deliveries.update", a);
const split = (...a: any[]): Promise<any> => callAction("deliveries.split", a);
const start = (...a: any[]): Promise<any> => callAction("deliveries.start", a);

const STATUS = { PENDING: ["Belum dikirim", "yellow"], ON_WAY: ["Di jalan", "blue"], DONE: ["Sampai", "green"], CANCELLED: ["Dibatalkan", "gray"] } as const;
const angka = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 3 });
/** "2026-12-31" → "Kam, 31 Des" */
export const dayLabel = (v: string) => new Intl.DateTimeFormat("id-ID", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" }).format(new Date(v + "T00:00:00Z"));

function Fields({ v, drivers }: { v?: Partial<Delivery>; drivers: string[] }) {
  const field = (name: keyof Delivery, label: string, extra: Record<string, unknown> = {}, wide = false) => (
    <label className={wide ? "sm:col-span-2" : ""}>
      <span className="mb-1 block text-xs text-muted">{label}</span>
      <input name={name} defaultValue={(v?.[name] as string) ?? ""} className={INPUT_BASE} {...extra} />
    </label>
  );
  return (
    <div className="grid gap-2 sm:grid-cols-2">
      {field("address", "Alamat kirim", { maxLength: 200 }, true)}
      {field("date", "Tanggal antar", { type: "date" })}
      {field("driver", "Sopir", { maxLength: 60, list: "delivery-drivers", autoComplete: "off" })}
      {field("recipient", "Nama penerima", { maxLength: 80 })}
      {field("phone", "HP penerima", { maxLength: 30, inputMode: "tel" })}
      {field("note", "Catatan", { maxLength: 200, placeholder: "mis. masuk lewat gang samping" }, true)}
      <datalist id="delivery-drivers">{drivers.map((d) => <option key={d} value={d} />)}</datalist>
    </div>
  );
}

function Move({ id, to, children, main = false }: { id: string; to: Delivery["status"]; children: string; main?: boolean }) {
  return (
    <ActionForm action={setStatus}>
      <input type="hidden" name="id" value={id} />
      <input type="hidden" name="to" value={to} />
      <Button type="submit" variant={main ? "primary" : "secondary"}>{children}</Button>
    </ActionForm>
  );
}

/** Satu kiriman: status, jadwal, sopir, isi, dan kirim sebagian. Dipakai di halaman Pengiriman dan di nota. */
export function DeliveryCard({ d, drivers = [], showSale = true }: { d: Delivery; drivers?: string[]; showSale?: boolean }) {
  const [open, setOpen] = useState<"" | "edit" | "split">("");
  const [label, tone] = STATUS[d.status];
  const toggle = (k: "edit" | "split") => setOpen((o) => (o === k ? "" : k));
  const link = "py-1 text-[13px] font-semibold text-muted hover:text-ink";
  // Form ditutup hanya bila berhasil; pesan salah tetap tampil di form.
  const close = (fn: typeof update) => async (fd: FormData) => {
    const r = await fn(fd);
    if (!r?.error) setOpen("");
    return r;
  };
  return (
    <article className={`rounded-2xl border bg-surface p-4 text-sm shadow-sm ${d.late ? "border-danger/50" : "border-line"} ${d.status === "CANCELLED" ? "opacity-60" : ""}`} data-testid="delivery">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="text-base font-bold">{d.recipient || d.customerName || "Tanpa nama"}</p>
          <p className="text-xs text-muted">
            {showSale ? (d.canOpenSale ? <Link href={`/sales/${d.saleId}`} className="underline">{d.number}</Link> : d.number) : null}
            {showSale && d.recipient && d.customerName && d.recipient !== d.customerName ? ` · ${d.customerName}` : ""}
            {d.trips > 1 ? `${showSale ? " · " : ""}Kiriman ${d.seq} dari ${d.trips}` : !showSale ? "Semua barang" : ""}
          </p>
        </div>
        <div className="flex shrink-0 flex-wrap justify-end gap-1.5">
          {d.late ? <Badge tone="red">Terlambat</Badge> : null}
          <Badge tone={tone}>{label}</Badge>
        </div>
      </div>

      <p className="mt-2 font-medium">{d.address || <span className="text-danger">Alamat belum diisi</span>}</p>
      <p className="mt-0.5 text-muted">
        {d.date ? dayLabel(d.date) : "Tanggal belum diatur"} · {d.driver ? `Sopir ${d.driver}` : "Sopir belum diatur"}
        {d.phone ? <> · <a href={`tel:${d.phone.replace(/[^+\d]/g, "")}`} className="font-semibold text-ink underline">{d.phone}</a></> : null}
      </p>
      {d.note ? <p className="mt-0.5 text-muted">Catatan: {d.note}</p> : null}
      {d.status === "DONE" && d.deliveredAt ? <p className="mt-0.5 text-muted">Sampai {d.deliveredAt}</p> : d.status === "ON_WAY" && d.sentAt ? <p className="mt-0.5 text-muted">Berangkat {d.sentAt}</p> : null}

      <ul className="mt-2 space-y-0.5 rounded-xl bg-paper px-3 py-2">
        {d.items.map((it) => (
          <li key={it.saleItemId} className="flex justify-between gap-3">
            <span className="min-w-0">{it.name}{it.options ? ` (${it.options})` : ""}</span>
            <b className="shrink-0">{angka.format(it.qty)} {it.unit}</b>
          </li>
        ))}
      </ul>
      {d.due > 0 && d.status !== "CANCELLED" ? <p className="mt-2 rounded-xl bg-warn-soft px-3 py-2 font-semibold">Nota ini belum lunas, sisa {formatRupiah(d.due)}</p> : null}

      {d.status !== "CANCELLED" ? (
        <div className="mt-3 flex flex-wrap items-center gap-2">
          {d.status === "PENDING" ? <Move id={d.id} to="ON_WAY" main>Berangkat</Move> : null}
          {d.status === "ON_WAY" ? <Move id={d.id} to="DONE" main>Sampai</Move> : null}
          <Button variant="secondary" onClick={() => printFrame(`/api/receipt/${encodeURIComponent(d.saleId)}?kiriman=${encodeURIComponent(d.id)}&as=html`)}>Surat jalan</Button>
          {d.status === "ON_WAY" ? <Move id={d.id} to="PENDING">Belum jadi berangkat</Move> : null}
          {d.status === "DONE" ? <Move id={d.id} to="ON_WAY">Belum sampai</Move> : null}
          <span className="ml-auto flex gap-4">
            {d.status === "PENDING" && (d.items.length > 1 || d.items.some((i) => i.qty > 1 || i.decimal)) ? <button type="button" className={link} aria-expanded={open === "split"} onClick={() => toggle("split")}>Kirim sebagian</button> : null}
            {d.status !== "DONE" ? <button type="button" className={link} aria-expanded={open === "edit"} onClick={() => toggle("edit")}>Ubah</button> : null}
          </span>
        </div>
      ) : null}

      {open === "edit" && d.status !== "DONE" ? (
        <ActionForm action={close(update)} className="mt-3 space-y-3 border-t border-line pt-3">
          <input type="hidden" name="id" value={d.id} />
          <Fields v={d} drivers={drivers} />
          <Button type="submit">Simpan</Button>
        </ActionForm>
      ) : null}
      {open === "split" && d.status === "PENDING" ? (
        <ActionForm action={close(split)} className="mt-3 space-y-3 border-t border-line pt-3">
          <input type="hidden" name="id" value={d.id} />
          <p className="font-semibold">Berapa yang ikut kiriman ini?</p>
          <div className="space-y-2">
            {d.items.map((it) => (
              <label key={it.saleItemId} className="flex items-center justify-between gap-3">
                <span className="min-w-0">{it.name} <span className="text-muted">dari {angka.format(it.qty)} {it.unit}</span></span>
                <input name={`qty_${it.saleItemId}`} type="number" min={0} max={it.qty} step={it.decimal ? "any" : 1} defaultValue={it.qty} inputMode="decimal" aria-label={`Jumlah ${it.name} dikirim sekarang`} className={`${INPUT_BASE} !w-24 shrink-0 text-right`} />
              </label>
            ))}
          </div>
          <label className="block sm:w-1/2">
            <span className="mb-1 block text-xs text-muted">Sisanya diantar tanggal (boleh kosong)</span>
            <input name="restDate" type="date" className={INPUT_BASE} />
          </label>
          <Button type="submit">Bagi kiriman</Button>
        </ActionForm>
      ) : null}
    </article>
  );
}

/** Nota tanpa kiriman: buat belakangan. */
export function StartDelivery({ saleId, address, phone }: { saleId: string; address: string | null; phone: string | null }) {
  return (
    <details className="mb-4 max-w-3xl rounded-md border border-line bg-surface p-3 text-sm">
      <summary className="cursor-pointer font-medium">Antar barang di nota ini</summary>
      <ActionForm action={start} className="mt-3 space-y-3">
        <input type="hidden" name="saleId" value={saleId} />
        <Fields v={{ address, phone }} drivers={[]} />
        <Button type="submit">Buat kiriman</Button>
      </ActionForm>
    </details>
  );
}
