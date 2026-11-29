"use client";

import { useActionState, useState } from "react";
import { resetQueueKey, saveQueueSettings } from "@/app/actions/queue";
import type { QueueService, QueueSettings } from "@/lib/queue-shared";
import { Button, Field, Input } from "@/components/ui";

type Row = { key: number; name: string; prefix: string; counters: string };

const TEMPLATES: { label: string; rows: Omit<Row, "key">[] }[] = [
  { label: "Klinik", rows: [{ name: "Pendaftaran", prefix: "A", counters: "Loket 1, Loket 2" }, { name: "Poli Umum", prefix: "B", counters: "Ruang 1" }, { name: "Poli Gigi", prefix: "C", counters: "Ruang 2" }, { name: "Apotek", prefix: "D", counters: "Loket Obat" }] },
  { label: "Bank / koperasi", rows: [{ name: "Teller", prefix: "A", counters: "Teller 1, Teller 2" }, { name: "Customer service", prefix: "B", counters: "CS 1, CS 2" }] },
  { label: "Kantor layanan", rows: [{ name: "Pendaftaran", prefix: "A", counters: "Loket 1, Loket 2" }, { name: "Pengambilan dokumen", prefix: "B", counters: "Loket 3" }, { name: "Informasi", prefix: "C", counters: "Loket 1, Loket 2, Loket 3" }] },
];

let seq = 0;
const toRows = (list: Omit<Row, "key">[]) => list.map((r) => ({ ...r, key: ++seq }));

export function QueueSettingsForm({ s, words, queueOnly, showFromSales }: { s: QueueSettings; words: { counter: string; staff: string }; queueOnly: boolean; showFromSales: boolean }) {
  const [state, action, pending] = useActionState(saveQueueSettings, undefined);
  const [rows, setRows] = useState<Row[]>(() => toRows(s.services.map((v: QueueService) => ({ name: v.name, prefix: v.prefix, counters: v.counters.join(", ") }))));
  const check = "mt-0.5 size-4 accent-brand";
  const set = (key: number, patch: Partial<Row>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  const nextPrefix = () => String.fromCharCode(65 + Math.min(25, rows.length));
  const usesServices = rows.length > 0;

  return (
    <form action={action} className="space-y-5">
      <div className="space-y-4">
        <label className="flex items-start gap-3">
          <input type="checkbox" name="enabled" defaultChecked={s.enabled} className={check} />
          <span><b>Aktifkan antrean</b><span className="block text-sm text-muted">Menu Antrean tampil untuk petugas, di web dan aplikasi HP.</span></span>
        </label>
        <label className="flex items-start gap-3">
          <input type="checkbox" name="online" defaultChecked={s.online} className={check} />
          <span><b>Pelanggan bisa ambil nomor sendiri</b><span className="block text-sm text-muted">Lewat QR yang ditempel di lokasi atau tautan yang dibagikan (mis. di Instagram/WA).</span></span>
        </label>
        {showFromSales ? (
          <label className="flex items-start gap-3">
            <input type="checkbox" name="fromSales" defaultChecked={s.fromSales} className={check} />
            <span><b>Buat nomor otomatis dari transaksi kasir</b><span className="block text-sm text-muted">Untuk Laundry, Bengkel, dan Kafe: setiap nota dapat nomor antrean/pesanan yang tercetak di struk.</span></span>
          </label>
        ) : null}
      </div>

      <section className="rounded-2xl border border-line bg-paper/60 p-4">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <p className="font-bold">Layanan & loket{queueOnly ? "" : " (opsional)"}</p>
            <p className="text-sm text-muted">
              Tiap layanan punya huruf nomor sendiri (A-1, B-1, …) dan loket yang melayaninya. Satu loket boleh melayani beberapa layanan.
              {queueOnly ? "" : " Kosongkan jika cukup satu antrean."}
            </p>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {TEMPLATES.map((t) => (
              <button key={t.label} type="button" onClick={() => setRows(toRows(t.rows))} className="rounded-full border border-line bg-surface px-3 py-1 text-xs font-semibold hover:border-brand">
                Contoh {t.label}
              </button>
            ))}
          </div>
        </div>
        {rows.length ? (
          <div className="mt-3 space-y-2">
            <div className="hidden grid-cols-[1fr_5rem_1.4fr_2rem] gap-2 px-1 text-xs font-semibold text-muted sm:grid">
              <span>Nama layanan</span>
              <span>Huruf</span>
              <span>{words.counter} yang melayani (pisahkan koma)</span>
              <span />
            </div>
            {rows.map((r) => (
              <div key={r.key} className="grid grid-cols-[1fr_5rem] gap-2 rounded-xl border border-line bg-surface p-2 sm:grid-cols-[1fr_5rem_1.4fr_2rem] sm:border-0 sm:bg-transparent sm:p-0">
                <Input name="svcName" value={r.name} onChange={(e) => set(r.key, { name: e.target.value })} maxLength={40} placeholder="Mis. Pendaftaran" aria-label="Nama layanan" />
                <Input name="svcPrefix" value={r.prefix} onChange={(e) => set(r.key, { prefix: e.target.value.toUpperCase() })} maxLength={3} placeholder="A" aria-label="Huruf nomor" className="text-center font-bold uppercase" />
                <Input name="svcCounters" value={r.counters} onChange={(e) => set(r.key, { counters: e.target.value })} placeholder={`${words.counter} 1, ${words.counter} 2`} aria-label={`${words.counter} yang melayani`} className="col-span-2 sm:col-span-1" />
                <button type="button" onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))} className="col-span-2 rounded-lg text-sm font-semibold text-danger hover:bg-danger-soft sm:col-span-1" aria-label={`Hapus layanan ${r.name}`}>
                  ✕
                </button>
              </div>
            ))}
          </div>
        ) : null}
        <button type="button" onClick={() => setRows((rs) => [...rs, { key: ++seq, name: "", prefix: nextPrefix(), counters: "" }])} className="mt-3 rounded-lg border border-dashed border-brand px-3 py-1.5 text-sm font-semibold text-brand">
          + Tambah layanan
        </button>
      </section>

      <div className="grid gap-4 sm:grid-cols-2">
        {usesServices ? null : (
          <>
            <Field label={`Daftar ${words.counter.toLowerCase()}`} hint="Pisahkan dengan koma, mis. Loket 1, Loket 2"><Input name="counters" defaultValue={s.counters.join(", ")} /></Field>
            <Field label="Awalan nomor" hint="Mis. A menjadi A-1, A-2. Kosongkan untuk angka saja."><Input name="prefix" defaultValue={s.prefix} maxLength={3} /></Field>
          </>
        )}
        <Field label={`Daftar ${words.staff.toLowerCase()} (opsional)`} hint="Pelanggan bisa memilih saat ambil nomor."><Input name="staff" defaultValue={s.staff.join(", ")} placeholder="Mis. Andi, Budi" /></Field>
        <Field label="Batas ambil nomor online per hari"><Input name="onlineDailyLimit" type="number" min={1} max={5000} defaultValue={s.onlineDailyLimit} /></Field>
        <Field label="Kabari lewat WA saat tinggal … nomor" hint="Hanya terkirim bila pengelola platform menyalakan WA antrean. 0 untuk mematikan."><Input name="notifyAhead" type="number" min={0} max={20} defaultValue={s.notifyAhead} /></Field>
      </div>
      {usesServices ? (
        <>
          <input type="hidden" name="counters" value={s.counters.join(", ")} />
          <input type="hidden" name="prefix" value={s.prefix} />
        </>
      ) : null}
      {state?.error ? <p role="alert" className="text-sm text-danger">{state.error}</p> : state?.ok ? <p role="status" className="text-sm text-green-700">{state.ok}</p> : null}
      <Button type="submit" disabled={pending}>{pending ? "Menyimpan…" : "Simpan pengaturan"}</Button>
    </form>
  );
}

export function ResetKeyButton() {
  const [state, action, pending] = useActionState(async () => resetQueueKey(), undefined);
  return (
    <form action={action} onSubmit={(e) => { if (!confirm("Ganti tautan? QR dan layar TV lama tidak berlaku lagi.")) e.preventDefault(); }}>
      <button type="submit" disabled={pending} className="text-sm font-medium text-danger underline">Ganti tautan & QR</button>
      {state?.ok ? <span className="ml-2 text-sm text-green-700">{state.ok}</span> : null}
    </form>
  );
}
