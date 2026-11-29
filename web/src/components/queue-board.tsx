"use client";

import { useRealtime } from "@/runtime/realtime";
import Link from "next/link";
import { useActionState, useEffect, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { callNext, takeTicket, ticketAction, type QueueState } from "@/app/actions/queue";
import { ShortcutHelp, useHotkeys } from "@/components/hotkeys";
import { QUEUE_SHORTCUTS } from "@/lib/shortcuts";
import { Badge, Button, Input } from "@/components/ui";
import { Icon } from "@/components/icons";

export type BoardTicketView = {
  id: string;
  label: string;
  day: string;
  status: string;
  statusLabel: string;
  source: string;
  customerName: string | null;
  phone: string | null;
  note: string | null;
  vehiclePlate: string | null;
  staff: string | null;
  counter: string | null;
  service: string | null;
  saleId: string | null;
  saleNumber: string | null;
  createdAt: Date;
  calledAt: Date | null;
  readyAt: Date | null;
};

type Props = {
  businessType: string;
  tickets: BoardTicketView[];
  counters: string[];
  services: { name: string; prefix: string; counters: string[]; waiting: number }[];
  staff: string[];
  words: { counter: string; staff: string };
  usesReady: boolean;
  payFirst: boolean;
  day: string;
  labels: Record<string, string>;
};

const COUNTER_KEY = "queue-counter";
const STAFF_KEY = "queue-staff";
const SERVICE_KEY = "queue-service";

function minutesSince(d: Date | null, now: number) {
  if (!d) return null;
  return Math.max(0, Math.floor((now - new Date(d).getTime()) / 60000));
}

function ago(min: number | null) {
  if (min === null) return "";
  if (min < 1) return "baru saja";
  if (min < 60) return `${min} mnt`;
  return `${Math.floor(min / 60)} j ${min % 60} m`;
}

export function QueueBoard(p: Props) {
  const router = useRouter();
  const [now, setNow] = useState(() => Date.now());
  const [counter, setCounter] = useState(p.counters[0] ?? "");
  const [me, setMe] = useState("");
  // Filter layanan di papan ("" = semua). Panggil berikutnya mengikuti filter ini.
  const [service, setService] = useState("");
  const [msg, setMsg] = useState<QueueState>();
  const [pending, start] = useTransition();
  const [showForm, setShowForm] = useState(false);
  const [showDone, setShowDone] = useState(false);

  // Pilihan loket/petugas diingat per perangkat (localStorage hanya ada di browser, jadi dibaca setelah tampil).
  useEffect(() => {
    /* eslint-disable react-hooks/set-state-in-effect */
    try {
      const c = localStorage.getItem(COUNTER_KEY);
      if (c && p.counters.includes(c)) setCounter(c);
      const s = localStorage.getItem(STAFF_KEY);
      if (s && p.staff.includes(s)) setMe(s);
      const v = localStorage.getItem(SERVICE_KEY);
      if (v && p.services.some((x) => x.name === v)) setService(v);
    } catch {}
    /* eslint-enable react-hooks/set-state-in-effect */
  }, [p.counters, p.staff, p.services]);

  // Papan diperbarui lewat realtime (SSE) saat ada perubahan; jam diperbarui tiap 5 detik,
  // dan data dimuat ulang tiap 30 detik sebagai cadangan bila koneksi realtime putus.
  useEffect(() => {
    let n = 0;
    const t = setInterval(() => {
      setNow(Date.now());
      if (++n % 6 === 0 && document.visibilityState === "visible") router.refresh();
    }, 5000);
    return () => clearInterval(t);
  }, [router]);
  useRealtime(["queue", "sales"], undefined, undefined, { fallbackMs: 4000 });

  function run(fn: () => Promise<QueueState>) {
    start(async () => {
      const r = await fn();
      setMsg(r);
      router.refresh();
    });
  }
  const act = (id: string, action: string) =>
    run(() => {
      const fd = new FormData();
      fd.set("id", id);
      fd.set("action", action);
      if (counter) fd.set("counter", counter);
      if (me) fd.set("staff", me);
      return ticketAction(fd);
    });
  const next = () =>
    run(() => {
      const fd = new FormData();
      if (counter) fd.set("counter", counter);
      if (me) fd.set("staff", me);
      if (service) fd.set("service", service);
      return callNext(fd);
    });

  const inService = (t: BoardTicketView) => !service || t.service === service;
  // Layanan yang dilayani loket ini: nomor berikutnya dihitung dari layanan itu saja.
  const mine = service ? [service] : p.services.filter((v) => v.counters.includes(counter)).map((v) => v.name);
  const today = p.tickets.filter((t) => (t.day === p.day || ["DIPROSES", "SIAP", "MENUNGGU"].includes(t.status)) && inService(t));
  const waiting = today.filter((t) => t.status === "MENUNGGU").sort((a, b) => new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime());
  const nextUp = waiting.find((t) => !p.services.length || !mine.length || !t.service || mine.includes(t.service));
  const position = (t: BoardTicketView) => waiting.filter((o) => o.service === t.service && new Date(o.createdAt).getTime() < new Date(t.createdAt).getTime()).length;
  const active = today.filter((t) => t.status === "DIPANGGIL" || t.status === "DIPROSES");
  const ready = today.filter((t) => t.status === "SIAP");
  const skipped = today.filter((t) => t.status === "LEWAT");
  // Nomor "saat ini" untuk tombol pintas: yang dipanggil/dilayani di loket ini, paling baru dipanggil.
  const current = [...active]
    .filter((t) => !counter || !t.counter || t.counter === counter)
    .sort((a, b) => new Date(b.calledAt ?? b.createdAt).getTime() - new Date(a.calledAt ?? a.createdAt).getTime())[0];
  const onCurrent = (fn: (t: BoardTicketView) => void) => () => {
    if (pending || !current) return false;
    fn(current);
  };
  const callNextKey = () => (pending || !nextUp ? false : next());
  // Angka 1–6 berurutan sesuai alur kerja (juga numpad); huruf lama tetap jalan.
  const recall = onCurrent((t) => act(t.id, "recall"));
  const startKey = onCurrent((t) => t.status === "DIPANGGIL" && act(t.id, "start"));
  const finish = onCurrent((t) => act(t.id, p.usesReady && t.status === "DIPROSES" ? "ready" : "done"));
  const skip = onCurrent((t) => t.status === "DIPANGGIL" && act(t.id, "skip"));
  const take = () => setShowForm(true);
  useHotkeys({
    "1": callNextKey,
    N: callNextKey,
    F2: callNextKey,
    "2": recall,
    U: recall,
    "3": startKey,
    L: startKey,
    "4": finish,
    S: finish,
    "5": skip,
    T: skip,
    "6": take,
    A: take,
    Escape: () => (showForm ? setShowForm(false) : false),
  });
  const finished = p.tickets.filter((t) => t.day === p.day && (t.status === "SELESAI" || t.status === "BATAL") && inService(t)).reverse();

  return (
    <div className="space-y-5">
      {p.services.length ? (
        <div className="flex flex-wrap gap-2" role="tablist" aria-label="Filter layanan">
          {[{ name: "", label: "Semua layanan", waiting: p.services.reduce((n, v) => n + v.waiting, 0) }, ...p.services.map((v) => ({ name: v.name, label: `${v.prefix} · ${v.name}`, waiting: v.waiting }))].map((v) => (
            <button
              key={v.name || "all"}
              type="button"
              role="tab"
              aria-selected={service === v.name}
              onClick={() => {
                setService(v.name);
                try {
                  localStorage.setItem(SERVICE_KEY, v.name);
                } catch {}
              }}
              className={`rounded-full px-4 py-1.5 text-sm font-semibold transition ${service === v.name ? "bg-ink text-surface" : "border border-line bg-surface hover:border-brand"}`}
            >
              {v.label} <span className={`ml-1 rounded-full px-1.5 text-xs ${service === v.name ? "bg-white/20" : "bg-paper"}`}>{v.waiting}</span>
            </button>
          ))}
        </div>
      ) : null}
      <div className="flex flex-wrap items-end gap-3 rounded-2xl border border-line bg-surface p-4 shadow-sm">
        <label className="block">
          <span className="mb-1 block text-xs font-semibold text-muted">{p.words.counter}</span>
          <select
            value={counter}
            onChange={(e) => {
              setCounter(e.target.value);
              try {
                localStorage.setItem(COUNTER_KEY, e.target.value);
              } catch {}
            }}
            className="rounded-lg border border-line bg-surface px-3 py-2 text-sm"
          >
            {p.counters.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </select>
        </label>
        {p.staff.length ? (
          <label className="block">
            <span className="mb-1 block text-xs font-semibold text-muted">{p.words.staff} (saya)</span>
            <select
              value={me}
              onChange={(e) => {
                setMe(e.target.value);
                try {
                  localStorage.setItem(STAFF_KEY, e.target.value);
                } catch {}
              }}
              className="rounded-lg border border-line bg-surface px-3 py-2 text-sm"
            >
              <option value="">Siapa saja</option>
              {p.staff.map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </label>
        ) : null}
        <Button onClick={next} disabled={pending || !nextUp} className="h-11 rounded-xl px-6 text-base">
          <Icon name="notifications" className="size-5" /> Panggil berikutnya{nextUp ? ` (${nextUp.label})` : ""}
          <span className="ml-1 hidden rounded border border-current/30 px-1 text-[10px] font-semibold opacity-70 lg:inline">1</span>
        </Button>
        <Button variant="tag" onClick={() => setShowForm((v) => !v)} className="h-11 rounded-xl px-5">
          + Ambil nomor
          <span className="ml-1 hidden rounded border border-current/30 px-1 text-[10px] font-semibold opacity-70 lg:inline">6</span>
        </Button>
        <div className="ml-auto"><ShortcutHelp sections={QUEUE_SHORTCUTS} /></div>
        {msg?.error ? <p role="alert" className="w-full text-sm text-danger">{msg.error}</p> : msg?.ok ? <p role="status" className="w-full text-sm text-green-700">{msg.ok}</p> : null}
      </div>

      {showForm ? <TakeForm words={p.words} staff={p.staff} services={p.services} defaultService={service} businessType={p.businessType} onClose={() => setShowForm(false)} /> : null}

      <div className={`grid gap-4 ${p.usesReady ? "lg:grid-cols-3" : "lg:grid-cols-2"}`}>
        <Column title="Menunggu" tone="bg-tag/30 text-[#6b4f00]" count={waiting.length} empty="Belum ada yang menunggu.">
          {waiting.map((t) => (
            <Card key={t.id} t={t} now={now} hint={position(t) === 0 ? "berikutnya" : `${position(t)} di depannya`}>
              <Act onClick={() => act(t.id, "call")} primary disabled={pending}>Panggil</Act>
              <Act onClick={() => act(t.id, "start")} disabled={pending}>Layani</Act>
              <Act onClick={() => act(t.id, "skip")} disabled={pending}>Lewati</Act>
              <PayLink t={t} payFirst={p.payFirst} />
              <Act onClick={() => confirm(`Batalkan ${t.label}?`) && act(t.id, "cancel")} danger disabled={pending}>Batal</Act>
            </Card>
          ))}
        </Column>
        <Column title={p.labels.DIPROSES === "Dilayani" ? "Dipanggil & dilayani" : `Dipanggil & ${p.labels.DIPROSES.toLowerCase()}`} tone="bg-[#e4ecfb] text-[#23468f]" count={active.length} empty="Belum ada yang dipanggil.">
          {active.map((t) => (
            <Card key={t.id} t={t} now={now} hint={t.counter ?? undefined} highlight={t.status === "DIPANGGIL"}>
              {t.status === "DIPANGGIL" ? (
                <>
                  <Act onClick={() => act(t.id, "start")} primary disabled={pending} k={t.id === current?.id ? "3" : undefined}>Mulai {p.labels.DIPROSES.toLowerCase()}</Act>
                  <Act onClick={() => act(t.id, "recall")} disabled={pending} k={t.id === current?.id ? "2" : undefined}>Panggil ulang</Act>
                  <Act onClick={() => act(t.id, "skip")} disabled={pending} k={t.id === current?.id ? "5" : undefined}>Tidak datang</Act>
                </>
              ) : p.usesReady ? (
                <Act onClick={() => act(t.id, "ready")} primary disabled={pending} k={t.id === current?.id ? "4" : undefined}>{p.labels.SIAP}</Act>
              ) : null}
              {!p.usesReady || t.status === "DIPANGGIL" ? <Act onClick={() => act(t.id, "done")} primary={!p.usesReady && t.status !== "DIPANGGIL"} disabled={pending} k={t.id === current?.id ? "4" : undefined}>Selesai</Act> : null}
              <PayLink t={t} payFirst={p.payFirst} />
            </Card>
          ))}
        </Column>
        {p.usesReady ? (
          <Column title={p.labels.SIAP} tone="bg-brand-soft text-brand" count={ready.length} empty="Belum ada pesanan yang siap.">
            {ready.map((t) => (
              <Card key={t.id} t={t} now={now} hint={t.readyAt ? `siap ${ago(minutesSince(t.readyAt, now))} lalu` : undefined}>
                <Act onClick={() => act(t.id, "done")} primary disabled={pending}>{p.labels.SELESAI}</Act>
                <Act onClick={() => act(t.id, "recall")} disabled={pending}>Panggil</Act>
                <PayLink t={t} payFirst={p.payFirst} />
              </Card>
            ))}
          </Column>
        ) : null}
      </div>

      {skipped.length ? (
        <section className="rounded-2xl border border-dashed border-line bg-surface/70 p-4">
          <p className="mb-2 text-sm font-semibold">Dilewati / tidak datang ({skipped.length})</p>
          <div className="flex flex-wrap gap-2">
            {skipped.map((t) => (
              <span key={t.id} className="inline-flex items-center gap-2 rounded-full border border-line bg-surface px-3 py-1 text-sm">
                <b>{t.label}</b> {t.customerName}
                <button type="button" className="font-semibold text-brand underline" onClick={() => act(t.id, "requeue")} disabled={pending}>Antrekan lagi</button>
                <button type="button" className="font-semibold text-brand underline" onClick={() => act(t.id, "call")} disabled={pending}>Panggil</button>
              </span>
            ))}
          </div>
        </section>
      ) : null}

      <section className="rounded-2xl border border-line bg-surface p-4">
        <button type="button" onClick={() => setShowDone((v) => !v)} className="flex w-full items-center justify-between text-sm font-semibold">
          <span>Selesai & batal hari ini ({finished.length})</span>
          <span className="text-muted">{showDone ? "Sembunyikan" : "Tampilkan"}</span>
        </button>
        {showDone ? (
          <ul className="mt-3 divide-y divide-line text-sm">
            {finished.map((t) => (
              <li key={t.id} className="flex flex-wrap items-center gap-3 py-2">
                <b className="w-14">{t.label}</b>
                <span className="flex-1">{t.customerName ?? "-"}{t.staff ? ` · ${t.staff}` : ""}</span>
                <Badge tone={t.status === "BATAL" ? "red" : "green"}>{t.statusLabel}</Badge>
                {t.saleId ? <Link href={`/sales/${t.saleId}`} className="text-brand underline">{t.saleNumber}</Link> : null}
              </li>
            ))}
          </ul>
        ) : null}
      </section>
    </div>
  );
}

function Column({ title, tone, count, empty, children }: { title: string; tone: string; count: number; empty: string; children: React.ReactNode }) {
  return (
    <section className="min-w-0 rounded-2xl border border-line bg-paper/70 p-3">
      <div className="mb-3 flex items-center justify-between px-1">
        <h2 className="font-bold">{title}</h2>
        <span className={`rounded-full px-2.5 py-0.5 text-sm font-bold ${tone}`}>{count}</span>
      </div>
      <div className="space-y-3">{count ? children : <p className="rounded-xl border border-dashed border-line px-3 py-8 text-center text-sm text-muted">{empty}</p>}</div>
    </section>
  );
}

function Card({ t, now, hint, highlight, children }: { t: BoardTicketView; now: number; hint?: string; highlight?: boolean; children: React.ReactNode }) {
  const wait = minutesSince(t.createdAt, now);
  return (
    <article className={`rounded-xl border bg-surface p-3 shadow-sm ${highlight ? "border-brand ring-2 ring-brand/20" : "border-line"}`}>
      <div className="flex items-start gap-3">
        <span className={`grid min-w-16 place-items-center rounded-xl px-2 py-2 text-2xl font-black ${highlight ? "bg-brand text-brand-ink" : "bg-paper"}`}>{t.label}</span>
        <div className="min-w-0 flex-1">
          <p className="truncate font-semibold">{t.customerName ?? <span className="text-muted">Tanpa nama</span>}</p>
          <p className="text-xs text-muted">
            {[t.service, t.vehiclePlate, t.staff, t.counter && t.status !== "MENUNGGU" ? t.counter : null].filter(Boolean).join(" · ") || " "}
          </p>
          <div className="mt-1 flex flex-wrap items-center gap-1.5 text-xs">
            {t.source === "ONLINE" ? <Badge tone="purple">online</Badge> : t.source === "SALE" ? <Badge tone="blue">kasir</Badge> : t.source === "KIOSK" ? <Badge tone="yellow">kios</Badge> : null}
            {t.saleId ? <Link href={`/sales/${t.saleId}`} className="font-medium text-brand underline">{t.saleNumber ?? "nota"}</Link> : null}
            {t.phone ? <Badge tone="green">WA</Badge> : null}
            <span className="text-muted">{ago(wait)}{hint ? ` · ${hint}` : ""}</span>
          </div>
          {t.note ? <p className="mt-1 line-clamp-2 text-xs italic text-muted">“{t.note}”</p> : null}
        </div>
      </div>
      <div className="mt-3 flex flex-wrap gap-1.5">{children}</div>
    </article>
  );
}

function Act({ children, onClick, primary, danger, disabled, k }: { children: React.ReactNode; onClick: () => void; primary?: boolean; danger?: boolean; disabled?: boolean; k?: string }) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className={`rounded-lg px-3 py-1.5 text-xs font-semibold transition disabled:opacity-50 ${primary ? "bg-brand text-brand-ink hover:bg-brand/90" : danger ? "text-danger hover:bg-danger-soft" : "border border-line hover:border-brand"}`}
    >
      {children}
      {k ? <span className="ml-1 hidden rounded border border-current/30 px-1 text-[10px] opacity-70 lg:inline">{k}</span> : null}
    </button>
  );
}

function PayLink({ t, payFirst }: { t: BoardTicketView; payFirst: boolean }) {
  if (t.saleId || payFirst) return null;
  return (
    <Link href={`/pos?antrean=${t.id}`} className="rounded-lg bg-tag px-3 py-1.5 text-xs font-semibold text-ink hover:brightness-95">
      Bayar
    </Link>
  );
}

function TakeForm({ words, staff, services, defaultService, businessType, onClose }: { words: { staff: string }; staff: string[]; services: { name: string; prefix: string }[]; defaultService: string; businessType: string; onClose: () => void }) {
  const [state, action, pending] = useActionState(takeTicket, undefined);
  if (state?.ticket)
    return (
      <div className="flex flex-wrap items-center gap-5 rounded-2xl border-2 border-brand bg-surface p-5 shadow">
        <div className="grid min-w-28 place-items-center rounded-2xl bg-brand px-5 py-4 text-4xl font-black text-brand-ink">{state.ticket.label}</div>
        <div className="flex-1">
          <p className="text-lg font-bold">Nomor antrean dibuat</p>
          <p className="text-sm text-muted">Berikan atau cetak nomor ini. Pelanggan bisa memantau giliran dari QR di tiket.</p>
        </div>
        <div className="flex flex-wrap gap-2">
          <a href={`/queue/${state.ticket.id}/print`} target="_blank" rel="noreferrer" className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-surface">Cetak tiket</a>
          <Button variant="secondary" onClick={onClose}>Tutup</Button>
        </div>
      </div>
    );
  return (
    <form action={action} className="grid gap-3 rounded-2xl border border-line bg-surface p-4 shadow-sm sm:grid-cols-2 lg:grid-cols-[1fr_1fr_1fr_auto]">
      {services.length ? (
        <fieldset className="sm:col-span-2 lg:col-span-4">
          <legend className="mb-1 text-xs font-semibold text-muted">Layanan</legend>
          <div className="flex flex-wrap gap-2">
            {services.map((v, i) => (
              <label key={v.name} className="cursor-pointer">
                <input type="radio" name="service" value={v.name} defaultChecked={defaultService ? v.name === defaultService : i === 0} className="peer sr-only" />
                <span className="inline-flex items-center gap-2 rounded-xl border border-line px-4 py-2 text-sm font-semibold peer-checked:border-brand peer-checked:bg-brand-soft peer-checked:text-brand">
                  <b className="rounded bg-paper px-1.5">{v.prefix}</b> {v.name}
                </span>
              </label>
            ))}
          </div>
        </fieldset>
      ) : null}
      <label className="block"><span className="mb-1 block text-xs font-semibold text-muted">Nama (opsional)</span><Input name="customerName" maxLength={60} autoFocus /></label>
      <label className="block"><span className="mb-1 block text-xs font-semibold text-muted">No. WhatsApp (opsional)</span><Input name="phone" inputMode="tel" maxLength={20} placeholder="08…" /></label>
      {businessType === "BENGKEL" ? (
        <label className="block"><span className="mb-1 block text-xs font-semibold text-muted">Nomor polisi</span><Input name="vehiclePlate" maxLength={15} placeholder="B 1234 XYZ" /></label>
      ) : staff.length ? (
        <label className="block">
          <span className="mb-1 block text-xs font-semibold text-muted">{words.staff}</span>
          <select name="staff" className="w-full rounded-lg border border-line bg-surface px-3 py-2 text-sm">
            <option value="">Siapa saja</option>
            {staff.map((s) => <option key={s}>{s}</option>)}
          </select>
        </label>
      ) : (
        <label className="block"><span className="mb-1 block text-xs font-semibold text-muted">Catatan</span><Input name="note" maxLength={200} placeholder="Mis. potong + cuci" /></label>
      )}
      <div className="flex items-end gap-2">
        <Button type="submit" disabled={pending}>{pending ? "Membuat…" : "Buat nomor"}</Button>
        <Button type="button" variant="secondary" onClick={onClose}>Batal</Button>
      </div>
      {businessType === "BENGKEL" || staff.length ? <label className="block sm:col-span-2 lg:col-span-3"><span className="mb-1 block text-xs font-semibold text-muted">Catatan</span><Input name="note" maxLength={200} placeholder={businessType === "BENGKEL" ? "Mis. ganti oli, rem bunyi" : "Mis. potong + cuci"} /></label> : null}
      {state?.error ? <p role="alert" className="text-sm text-danger sm:col-span-2 lg:col-span-4">{state.error}</p> : null}
    </form>
  );
}
