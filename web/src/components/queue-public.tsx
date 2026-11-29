"use client";

import Link from "next/link";
import { useActionState, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { cancelTicketPublic, takeTicketPublic } from "@/app/actions/queue";
import { openLive } from "@/runtime/realtime";

export type PublicBoard = {
  shop: string;
  businessType: string;
  words: { counter: string; staff: string };
  usesReady: boolean;
  online: boolean;
  enabled: boolean;
  staff: string[];
  called: { id: string; label: string; name: string | null; counter: string | null; staff: string | null; service: string | null; calledAt: number | null }[];
  serving: { id: string; label: string; counter: string | null }[];
  ready: { id: string; label: string; name: string | null }[];
  waiting: { id: string; label: string }[];
  waitingCount: number;
  estimateMin: number;
  services: { name: string; prefix: string; waiting: number; estimateMin: number; nowServing: string | null }[];
  serverTime: number;
};

const TOKEN_KEY = (k: string) => `antrean-tiket-${k}`;

/**
 * Ambil data terbaru tiap beberapa detik, sekaligus tahu kalau koneksi terputus.
 * offline = HP/TV melaporkan offline, atau 2 kali berturut-turut gagal mengambil data.
 */
export function usePollStatus<T>(url: string, initial: T, ms = 4000): { data: T; offline: boolean; lastOk: number } {
  const [data, setData] = useState(initial);
  const [fails, setFails] = useState(0);
  const [lastOk, setLastOk] = useState(() => Date.now());
  const [netDown, setNetDown] = useState(false);
  useEffect(() => {
    let stop = false;
    const tick = async () => {
      if (document.visibilityState !== "visible") return;
      try {
        const r = await fetch(url, { cache: "no-store" });
        if (stop) return;
        if (!r.ok) throw new Error(String(r.status));
        setData((await r.json()) as T);
        setFails(0);
        setLastOk(Date.now());
      } catch {
        if (!stop) setFails((n) => n + 1);
      }
    };
    // Realtime: server memberi sinyal lewat SSE saat antrean berubah. Selama realtime hidup, polling hanya cadangan
    // jarang; bila realtime tidak tersambung atau ditahan proxy (ping tidak datang), data diambil tiap `ms`.
    const conn = openLive(`${url.split("?")[0]}/events`, () => void tick(), true);
    let lastFetch = Date.now();
    const t = setInterval(() => {
      const gap = conn.live() ? Math.max(ms * 4, 15000) : ms;
      if (Date.now() - lastFetch < gap) return;
      lastFetch = Date.now();
      void tick();
    }, 1000);
    const down = () => setNetDown(true);
    const up = () => {
      setNetDown(false);
      void tick();
    };
    window.addEventListener("offline", down);
    window.addEventListener("online", up);
    return () => {
      stop = true;
      clearInterval(t);
      conn.close();
      window.removeEventListener("offline", down);
      window.removeEventListener("online", up);
    };
  }, [url, ms]);
  return { data, offline: netDown || fails >= 2, lastOk };
}

/** Ambil data terbaru tiap beberapa detik. */
export function usePoll<T>(url: string, initial: T, ms = 4000): T {
  return usePollStatus(url, initial, ms).data;
}

/** Pita peringatan saat koneksi ke server terputus. Data di layar adalah data terakhir. */
export function ConnectionBanner({ offline, lastOk, big = false }: { offline: boolean; lastOk: number; big?: boolean }) {
  if (!offline) return null;
  const at = new Intl.DateTimeFormat("id-ID", { hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" }).format(new Date(lastOk));
  return (
    <div role="alert" className={`flex items-center gap-3 rounded-2xl bg-danger font-bold text-white shadow-lg ${big ? "px-6 py-4 text-2xl" : "px-4 py-3 text-sm"}`}>
      <span aria-hidden className={`inline-block shrink-0 animate-pulse rounded-full bg-white ${big ? "size-4" : "size-2.5"}`} />
      <span>Koneksi internet terputus. Data terakhir pukul {at}. Mencoba tersambung lagi…</span>
    </div>
  );
}

function Shell({ shop, children }: { shop: string; children: React.ReactNode }) {
  return (
    <main className="queue-public min-h-screen px-4 py-8">
      <div className="mx-auto max-w-md space-y-5">
        <div className="text-center text-white">
          <p className="text-xs font-semibold uppercase tracking-[0.3em] text-white/60">Antrean</p>
          <h1 className="text-2xl font-black">{shop}</h1>
        </div>
        {children}
        <p className="text-center text-xs text-white/50">Dibuat dengan sistem antrean kasir</p>
      </div>
    </main>
  );
}

export function TakeNumberPublic({ queueKey, initial, plateField }: { queueKey: string; initial: PublicBoard; plateField: boolean }) {
  const { data: board, offline, lastOk } = usePollStatus<PublicBoard>(`/api/queue/${queueKey}`, initial);
  const router = useRouter();
  const [mine, setMine] = useState<string | null>(null);
  const [state, action, pending] = useActionState(takeTicketPublic.bind(null, queueKey), undefined);

  // Tiket yang pernah diambil di HP ini (localStorage hanya ada di browser).
  useEffect(() => {
    try {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setMine(localStorage.getItem(TOKEN_KEY(queueKey)));
    } catch {}
  }, [queueKey]);
  useEffect(() => {
    if (state?.ticket) {
      try {
        localStorage.setItem(TOKEN_KEY(queueKey), state.ticket.token);
      } catch {}
      router.push(`/antrean/tiket/${state.ticket.token}`);
    }
  }, [state, queueKey, router]);

  const nowCalling = board.called[0];
  return (
    <Shell shop={board.shop}>
      <ConnectionBanner offline={offline} lastOk={lastOk} />
      <section className="grid grid-cols-2 gap-3">
        <div className="rounded-2xl bg-white/10 p-4 text-center text-white ring-1 ring-white/15">
          <p className="text-xs text-white/70">Sedang dipanggil</p>
          <p className="text-4xl font-black text-tag">{nowCalling?.label ?? "-"}</p>
          {nowCalling?.counter ? <p className="text-xs text-white/70">{nowCalling.counter}</p> : null}
        </div>
        <div className="rounded-2xl bg-white/10 p-4 text-center text-white ring-1 ring-white/15">
          <p className="text-xs text-white/70">Menunggu</p>
          <p className="text-4xl font-black">{board.waitingCount}</p>
          <p className="text-xs text-white/70">± {board.estimateMin} menit</p>
        </div>
      </section>

      {mine ? (
        <Link href={`/antrean/tiket/${mine}`} className="block rounded-2xl bg-tag px-4 py-3 text-center font-bold text-ink">
          Lihat nomor antreanku →
        </Link>
      ) : null}

      <section className="rounded-3xl bg-white p-5 shadow-2xl">
        {!board.enabled || !board.online ? (
          <div className="text-center">
            <p className="text-lg font-bold">Ambil nomor di lokasi</p>
            <p className="mt-1 text-sm text-muted">Saat ini nomor antrean hanya bisa diambil di tempat. Kamu tetap bisa memantau antrean di halaman ini.</p>
          </div>
        ) : (
          <form action={action} className="space-y-3">
            <p className="text-lg font-black">Ambil nomor antrean</p>
            <input name="website" tabIndex={-1} autoComplete="off" className="hidden" aria-hidden />
            <label className="block">
              <span className="mb-1 block text-sm font-semibold">Nama</span>
              <input name="customerName" required maxLength={60} autoComplete="name" className="w-full rounded-xl border border-line px-4 py-3 text-base" />
            </label>
            <label className="block">
              <span className="mb-1 block text-sm font-semibold">Nomor WhatsApp</span>
              <input name="phone" inputMode="tel" maxLength={20} placeholder="08…" autoComplete="tel" className="w-full rounded-xl border border-line px-4 py-3 text-base" />
              <span className="mt-1 block text-xs text-muted">Boleh dikosongkan. Pantau giliranmu dari halaman yang terbuka setelah ambil nomor.</span>
            </label>
            {plateField ? (
              <label className="block">
                <span className="mb-1 block text-sm font-semibold">Nomor polisi</span>
                <input name="vehiclePlate" maxLength={15} placeholder="B 1234 XYZ" className="w-full rounded-xl border border-line px-4 py-3 text-base uppercase" />
              </label>
            ) : null}
            {board.services.length ? (
              <fieldset>
                <legend className="mb-1 block text-sm font-semibold">Pilih layanan</legend>
                <div className="grid gap-2">
                  {board.services.map((v, i) => (
                    <label key={v.name} className="cursor-pointer">
                      <input type="radio" name="service" value={v.name} defaultChecked={i === 0} className="peer sr-only" />
                      <span className="flex items-center gap-3 rounded-xl border-2 border-line px-4 py-3 peer-checked:border-brand peer-checked:bg-brand-soft">
                        <b className="grid size-10 place-items-center rounded-lg bg-paper text-lg">{v.prefix}</b>
                        <span className="flex-1 font-semibold">{v.name}</span>
                        <span className="text-right text-xs text-muted">{v.waiting} menunggu<br />± {v.estimateMin} mnt</span>
                      </span>
                    </label>
                  ))}
                </div>
              </fieldset>
            ) : null}
            {board.staff.length ? (
              <label className="block">
                <span className="mb-1 block text-sm font-semibold">{board.words.staff}</span>
                <select name="staff" className="w-full rounded-xl border border-line bg-white px-4 py-3 text-base">
                  <option value="">Siapa saja (lebih cepat)</option>
                  {board.staff.map((s) => <option key={s}>{s}</option>)}
                </select>
              </label>
            ) : null}
            <label className="block">
              <span className="mb-1 block text-sm font-semibold">Catatan (opsional)</span>
              <input name="note" maxLength={200} className="w-full rounded-xl border border-line px-4 py-3 text-base" />
            </label>
            {state?.error ? <p role="alert" className="rounded-xl bg-danger-soft px-3 py-2 text-sm text-danger">{state.error}</p> : null}
            <p className="text-xs text-muted">
              Nama dan nomor hanya dipakai untuk antrean ini oleh {board.shop}.{" "}
              <Link href="/privasi" target="_blank" className="underline">Kebijakan privasi</Link>
            </p>
            <button type="submit" disabled={pending} className="h-14 w-full rounded-2xl bg-brand text-lg font-bold text-brand-ink shadow-lg disabled:opacity-60">
              {pending ? "Mengambil nomor…" : "Ambil nomor"}
            </button>
          </form>
        )}
      </section>
    </Shell>
  );
}

export type PublicTicket = {
  label: string;
  status: string;
  statusLabel: string;
  shop: string;
  shopAddress: string | null;
  businessType: string;
  words: { counter: string; staff: string };
  usesReady: boolean;
  counter: string | null;
  staff: string | null;
  service: string | null;
  customerName: string | null;
  ahead: number;
  estimateMin: number;
  nowServing: string[];
  cancellable: boolean;
  day: string;
  serverTime: number;
};

export function TicketStatus({ token, initial }: { token: string; initial: PublicTicket }) {
  const { data: t, offline, lastOk } = usePollStatus<PublicTicket>(`/api/queue/tiket/${token}`, initial, 4000);
  const [cancel, setCancel] = useState<{ error?: string; ok?: string }>();
  const prev = useRef(initial.status);

  // Getar dan bunyi singkat saat nomor dipanggil atau pesanan siap (jika HP mengizinkan).
  useEffect(() => {
    if (t.status !== prev.current) {
      prev.current = t.status;
      if (t.status === "DIPANGGIL" || t.status === "SIAP") {
        try {
          navigator.vibrate?.([400, 150, 400, 150, 400]);
          const ctx = new AudioContext();
          [0, 0.5, 1].forEach((at) => {
            const o = ctx.createOscillator();
            o.frequency.value = 880;
            o.connect(ctx.destination);
            o.start(ctx.currentTime + at);
            o.stop(ctx.currentTime + at + 0.3);
          });
        } catch {}
        // Notifikasi HP bila pelanggan mengizinkan (berguna saat layar ganti aplikasi lain).
        try {
          if ("Notification" in window && Notification.permission === "granted") {
            new Notification(t.status === "DIPANGGIL" ? `Giliranmu: ${t.label}` : `Pesanan ${t.label} siap`, { body: t.status === "DIPANGGIL" ? (t.counter ? `Silakan ke ${t.counter}` : t.shop) : t.shop });
          }
        } catch {}
      }
    }
  }, [t.status]);

  const called = t.status === "DIPANGGIL";
  const ready = t.status === "SIAP";
  const finished = ["SELESAI", "BATAL", "LEWAT"].includes(t.status);
  return (
    <Shell shop={t.shop}>
      <ConnectionBanner offline={offline} lastOk={lastOk} />
      <section className={`rounded-3xl p-6 text-center shadow-2xl ${called || ready ? "bg-tag text-ink" : "bg-white"}`}>
        <p className="text-sm font-semibold text-muted">{t.customerName ? `Halo ${t.customerName}, nomormu` : "Nomor antreanmu"}</p>
        <p className={`my-2 text-7xl font-black tracking-tight ${called || ready ? "" : "text-brand"}`}>{t.label}</p>
        <p className="inline-flex rounded-full bg-ink/10 px-4 py-1 text-sm font-bold">{t.service ? `${t.service} · ` : ""}{t.statusLabel}</p>
        {called ? (
          <p className="mt-4 text-xl font-black">Giliranmu sekarang!{t.counter ? ` Silakan ke ${t.counter}.` : ""}</p>
        ) : ready ? (
          <p className="mt-4 text-xl font-black">Pesananmu sudah siap diambil.</p>
        ) : t.status === "MENUNGGU" ? (
          <div className="mt-5 grid grid-cols-2 gap-3 text-left">
            <div className="rounded-2xl bg-paper p-3">
              <p className="text-xs text-muted">Di depanmu</p>
              <p className="text-3xl font-black">{t.ahead}</p>
            </div>
            <div className="rounded-2xl bg-paper p-3">
              <p className="text-xs text-muted">Perkiraan</p>
              <p className="text-3xl font-black">{t.ahead === 0 ? "segera" : `± ${t.estimateMin} m`}</p>
            </div>
          </div>
        ) : t.status === "DIPROSES" ? (
          <p className="mt-4 text-lg font-semibold">Sedang {t.statusLabel.toLowerCase()}{t.staff ? ` oleh ${t.staff}` : ""}.</p>
        ) : t.status === "LEWAT" ? (
          <p className="mt-4 text-sm">Nomormu sudah dipanggil tapi kamu belum datang. Hubungi petugas untuk dipanggil lagi.</p>
        ) : null}
        {t.nowServing.length && !finished && !called ? <p className="mt-4 text-sm text-muted">Sedang dilayani: <b>{t.nowServing.join(", ")}</b></p> : null}
      </section>
      <section className="rounded-2xl bg-white/10 p-4 text-sm text-white/80 ring-1 ring-white/15">
        <p>Halaman ini diperbarui otomatis, HP bergetar dan berbunyi saat nomormu dipanggil. Biarkan halaman ini terbuka.</p>
        {t.status === "MENUNGGU" ? <NotifyButton /> : null}
        {t.shopAddress ? <p className="mt-2 text-white/60">{t.shopAddress}</p> : null}
      </section>
      {t.cancellable && !cancel?.ok ? (
        <button
          type="button"
          onClick={async () => {
            if (!confirm("Batalkan antrean ini?")) return;
            setCancel(await cancelTicketPublic(token));
          }}
          className="w-full rounded-2xl border border-white/30 px-4 py-3 text-sm font-semibold text-white"
        >
          Batalkan antrean
        </button>
      ) : null}
      {cancel?.error ? <p className="text-center text-sm text-red-200">{cancel.error}</p> : cancel?.ok ? <p className="text-center text-sm text-white">{cancel.ok}</p> : null}
    </Shell>
  );
}

/** Minta izin notifikasi supaya panggilan tetap terasa saat pelanggan membuka aplikasi lain. */
function NotifyButton() {
  const [perm, setPerm] = useState<string>("default");
  useEffect(() => {
    try {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setPerm("Notification" in window ? Notification.permission : "unsupported");
    } catch {
      setPerm("unsupported");
    }
  }, []);
  if (perm !== "default") return perm === "granted" ? <p className="mt-2 text-white">Notifikasi aktif ✓</p> : null;
  return (
    <button
      type="button"
      onClick={async () => {
        try {
          setPerm(await Notification.requestPermission());
        } catch {}
      }}
      className="mt-3 w-full rounded-xl bg-white/15 px-4 py-2 font-semibold text-white"
    >
      🔔 Nyalakan notifikasi panggilan
    </button>
  );
}
