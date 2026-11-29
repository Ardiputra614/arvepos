"use client";

import { useEffect, useRef, useState, useTransition } from "react";
import QRCode from "qrcode";
import { takeTicket, type QueueState } from "@/app/actions/queue";
import { ConnectionBanner, usePollStatus, type PublicBoard } from "@/components/queue-public";

const PRINT_KEY = "kios-cetak";
const BACK_AFTER = 12; // detik sebelum kembali ke layar awal

type Taken = { id: string; label: string; token: string; service: string | null; ahead: number; qr: string | null };

// Kios ambil nomor: tombol besar per layanan, nomor tampil besar dengan QR pantau, cetak otomatis.
export function QueueKiosk({ queueKey, initial }: { queueKey: string; initial: PublicBoard }) {
  const { data: b, offline, lastOk } = usePollStatus<PublicBoard>(`/api/queue/${queueKey}`, initial, 5000);
  const [pending, start] = useTransition();
  const [taken, setTaken] = useState<Taken | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [autoPrint, setAutoPrint] = useState(false);
  const [menu, setMenu] = useState(false);
  const [left, setLeft] = useState(BACK_AFTER);
  const [printId, setPrintId] = useState<string | null>(null);
  const [clock, setClock] = useState("");
  const timer = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    try {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setAutoPrint(localStorage.getItem(PRINT_KEY) === "1");
    } catch {}
    const tick = () => setClock(new Intl.DateTimeFormat("id-ID", { weekday: "long", day: "numeric", month: "long", hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" }).format(new Date()));
    tick();
    const t = setInterval(tick, 15000);
    return () => clearInterval(t);
  }, []);

  // Hitung mundur lalu kembali ke layar awal untuk pelanggan berikutnya.
  useEffect(() => {
    if (!taken) return;
    timer.current = setInterval(() => setLeft((n) => n - 1), 1000);
    return () => {
      if (timer.current) clearInterval(timer.current);
    };
  }, [taken]);
  useEffect(() => {
    if (taken && left <= 0) {
      /* eslint-disable react-hooks/set-state-in-effect */
      setTaken(null);
      setPrintId(null);
      /* eslint-enable react-hooks/set-state-in-effect */
    }
  }, [left, taken]);

  function take(service: string | null) {
    setError(null);
    start(async () => {
      const fd = new FormData();
      if (service) fd.set("service", service);
      fd.set("kiosk", "1");
      let r: QueueState;
      try {
        r = await takeTicket(undefined, fd);
      } catch {
        setError("Koneksi terputus. Nomor belum dibuat, silakan coba lagi atau minta ke petugas.");
        return;
      }
      if (!r?.ticket) {
        setError(r?.error ?? "Gagal mengambil nomor. Coba lagi.");
        return;
      }
      const ahead = service ? (b.services.find((v) => v.name === service)?.waiting ?? 0) : b.waitingCount;
      let qr: string | null = null;
      try {
        qr = await QRCode.toString(`${window.location.origin}/antrean/tiket/${r.ticket.token}`, { type: "svg", margin: 0, width: 200 });
      } catch {}
      setLeft(BACK_AFTER);
      setTaken({ ...r.ticket, service, ahead, qr });
      if (autoPrint) setPrintId(r.ticket.id);
    });
  }

  const services = b.services.length ? b.services : null;
  return (
    <main className="queue-public fixed inset-0 flex select-none flex-col overflow-hidden p-6 text-white lg:p-10">
      <header className="flex items-start justify-between gap-4">
        <div>
          <p className="text-sm font-semibold uppercase tracking-[0.3em] text-white/60">Ambil nomor antrean</p>
          <h1 className="text-3xl font-black lg:text-5xl">{b.shop}</h1>
        </div>
        <div className="text-right">
          <p className="text-lg font-semibold text-white/80 lg:text-2xl">{clock}</p>
          <button type="button" onClick={() => setMenu((v) => !v)} className="mt-2 rounded-full bg-white/10 px-3 py-1 text-xs text-white/60" aria-label="Pengaturan kios">
            ⚙ Pengaturan
          </button>
        </div>
      </header>

      {offline ? (
        <div className="mt-4">
          <ConnectionBanner offline={offline} lastOk={lastOk} big />
          <p className="mt-2 text-center text-lg text-white/80">Nomor belum bisa diambil. Silakan minta nomor ke petugas.</p>
        </div>
      ) : null}
      {menu ? (
        <div className="absolute right-6 top-28 z-20 w-72 rounded-2xl bg-white p-4 text-ink shadow-2xl">
          <label className="flex items-center gap-3 text-sm font-semibold">
            <input
              type="checkbox"
              checked={autoPrint}
              onChange={(e) => {
                setAutoPrint(e.target.checked);
                try {
                  localStorage.setItem(PRINT_KEY, e.target.checked ? "1" : "0");
                } catch {}
              }}
              className="size-5 accent-brand"
            />
            Cetak tiket otomatis
          </label>
          <p className="mt-1 text-xs text-muted">Perlu printer struk yang tersambung ke perangkat ini. Di Chrome, jalankan dengan opsi --kiosk-printing supaya tidak muncul dialog cetak.</p>
          <button
            type="button"
            onClick={() => {
              setMenu(false);
              document.documentElement.requestFullscreen?.().catch(() => {});
            }}
            className="mt-3 w-full rounded-xl bg-ink px-4 py-2 text-sm font-semibold text-surface"
          >
            Layar penuh
          </button>
          <a href="/queue" className="mt-2 block text-center text-sm font-semibold text-brand underline">Keluar ke papan antrean</a>
        </div>
      ) : null}

      {taken ? (
        <section className="mt-6 flex flex-1 flex-col items-center justify-center rounded-[2.5rem] bg-white p-8 text-center text-ink shadow-2xl">
          <p className="text-2xl font-bold text-muted lg:text-3xl">Nomor antrean kamu</p>
          {taken.service ? <p className="mt-1 text-2xl font-black text-brand lg:text-4xl">{taken.service}</p> : null}
          <p className="font-black leading-none tracking-tight text-brand" style={{ fontSize: "clamp(6rem, 20vw, 15rem)" }}>{taken.label}</p>
          <p className="mt-2 text-xl lg:text-2xl">{taken.ahead === 0 ? "Kamu berikutnya. Mohon tunggu dipanggil." : `${taken.ahead} orang di depanmu. Mohon tunggu dipanggil.`}</p>
          <div className="mt-6 flex flex-wrap items-center justify-center gap-6">
            {taken.qr ? (
              <div className="flex items-center gap-4 rounded-2xl bg-paper p-3 text-left">
                <div className="w-32 rounded-lg bg-white p-1.5" dangerouslySetInnerHTML={{ __html: taken.qr }} data-qr />
                <p className="max-w-56 text-base font-semibold">Foto atau scan QR ini untuk memantau giliran dari HP.</p>
              </div>
            ) : null}
            <div className="flex flex-col gap-2">
              <button type="button" onClick={() => setPrintId(taken.id + "?" + Date.now())} className="rounded-2xl bg-ink px-6 py-4 text-lg font-bold text-surface">
                🖨 Cetak tiket
              </button>
              <button type="button" onClick={() => { setTaken(null); setPrintId(null); }} className="rounded-2xl border-2 border-line px-6 py-3 text-lg font-bold">
                Selesai ({left})
              </button>
            </div>
          </div>
        </section>
      ) : (
        <section className="mt-6 flex flex-1 flex-col">
          <p className="mb-5 text-center text-2xl font-bold text-white/80 lg:text-3xl">{services ? "Sentuh layanan yang kamu tuju" : "Sentuh tombol untuk mengambil nomor"}</p>
          {services ? (
            <div className={`grid flex-1 content-center gap-5 ${services.length === 1 ? "" : services.length <= 4 ? "sm:grid-cols-2" : "sm:grid-cols-2 xl:grid-cols-3"}`}>
              {services.map((v) => (
                <button
                  key={v.name}
                  type="button"
                  disabled={pending}
                  onClick={() => take(v.name)}
                  className="flex items-center gap-5 rounded-[2rem] bg-white p-6 text-left text-ink shadow-2xl transition active:scale-[0.98] disabled:opacity-60 lg:p-8"
                >
                  <span className="grid size-20 shrink-0 place-items-center rounded-2xl bg-tag text-5xl font-black lg:size-24">{v.prefix}</span>
                  <span className="min-w-0 flex-1">
                    <span className="block text-3xl font-black lg:text-4xl">{v.name}</span>
                    <span className="mt-1 block text-lg text-muted">{v.waiting} menunggu{v.waiting ? ` · ± ${v.estimateMin} menit` : " · langsung dilayani"}</span>
                  </span>
                </button>
              ))}
            </div>
          ) : (
            <div className="grid flex-1 place-items-center">
              <button type="button" disabled={pending} onClick={() => take(null)} className="rounded-[3rem] bg-tag px-20 py-14 text-5xl font-black text-ink shadow-2xl transition active:scale-[0.98] disabled:opacity-60 lg:text-7xl">
                Ambil nomor
              </button>
              <p className="text-2xl text-white/80">{b.waitingCount} menunggu{b.waitingCount ? ` · ± ${b.estimateMin} menit` : ""}</p>
            </div>
          )}
          {error ? <p role="alert" className="mx-auto mt-5 rounded-2xl bg-danger px-6 py-3 text-xl font-bold text-white">{error}</p> : null}
          {b.called[0] ? (
            <p className="mt-6 text-center text-xl text-white/80">
              Sedang dipanggil: <b className="text-3xl text-tag">{b.called[0].label}</b>
              {b.called[0].counter ? ` di ${b.called[0].counter}` : ""}
            </p>
          ) : null}
        </section>
      )}

      {/* Cetak lewat halaman tiket di bingkai tersembunyi (dialog cetak browser / --kiosk-printing). */}
      {printId ? <iframe key={printId} src={`/queue/${printId.split("?")[0]}/print`} title="Cetak tiket" className="pointer-events-none absolute size-px opacity-0" aria-hidden /> : null}
    </main>
  );
}
