"use client";

import { useEffect, useRef, useState } from "react";
import { ConnectionBanner, usePollStatus, type PublicBoard } from "@/components/queue-public";

// Ucapkan nomor dengan jelas: "A-12" menjadi "A, 12".
function spoken(label: string) {
  return label.replace("-", ", ");
}

function chime() {
  try {
    const ctx = new AudioContext();
    [660, 880].forEach((f, i) => {
      const o = ctx.createOscillator();
      const g = ctx.createGain();
      o.frequency.value = f;
      g.gain.setValueAtTime(0.25, ctx.currentTime + i * 0.35);
      g.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + i * 0.35 + 0.6);
      o.connect(g).connect(ctx.destination);
      o.start(ctx.currentTime + i * 0.35);
      o.stop(ctx.currentTime + i * 0.35 + 0.6);
    });
  } catch {}
}

function speak(text: string) {
  try {
    const synth = window.speechSynthesis;
    const u = new SpeechSynthesisUtterance(text);
    u.lang = "id-ID";
    u.rate = 0.9;
    const voice = synth.getVoices().find((v) => v.lang.toLowerCase().startsWith("id"));
    if (voice) u.voice = voice;
    synth.speak(u);
  } catch {}
}

export function QueueTv({ queueKey, initial, qr }: { queueKey: string; initial: PublicBoard; qr: string | null }) {
  const { data: b, offline, lastOk } = usePollStatus<PublicBoard>(`/api/queue/${queueKey}`, initial, 3000);
  const [sound, setSound] = useState(false);
  const [clock, setClock] = useState("");
  const seen = useRef<Map<string, number>>(new Map());
  const first = useRef(true);

  useEffect(() => {
    const tick = () => setClock(new Intl.DateTimeFormat("id-ID", { hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" }).format(new Date()));
    tick();
    const t = setInterval(tick, 10000);
    return () => clearInterval(t);
  }, []);

  // Umumkan panggilan baru (termasuk panggil ulang) dan pesanan yang baru siap.
  useEffect(() => {
    const events: string[] = [];
    for (const c of [...b.called].reverse()) {
      const at = c.calledAt ?? 0;
      const key = `c:${c.id}`;
      if ((seen.current.get(key) ?? 0) < at) {
        seen.current.set(key, at);
        if (!first.current) {
          events.push(`Nomor antrean ${spoken(c.label)}${c.name ? `, atas nama ${c.name}` : ""}. Silakan ke ${c.counter ?? b.words.counter}.`);
        }
      }
    }
    for (const r of b.ready) {
      const key = `r:${r.id}`;
      if (!seen.current.has(key)) {
        seen.current.set(key, 1);
        if (!first.current) events.push(`Pesanan nomor ${spoken(r.label)} sudah siap diambil.`);
      }
    }
    first.current = false;
    if (sound && events.length) {
      chime();
      setTimeout(() => events.forEach(speak), 900);
    }
  }, [b, sound]);

  const main = b.called[0];
  // Sorot nomor yang baru dipanggil selama 8 detik.
  const flash = main?.calledAt ? b.serverTime - main.calledAt < 8000 : false;
  // Kafe/Laundry tanpa panggilan aktif: layar utama menampilkan pesanan yang siap diambil.
  const readyMode = b.usesReady && !main && b.ready.length > 0;
  const others = b.called.slice(1, 5);
  return (
    <main className="queue-public fixed inset-0 flex flex-col overflow-hidden p-6 text-white lg:p-10">
      {!sound ? (
        <button type="button" onClick={() => { setSound(true); speak("Suara antrean aktif"); }} className="absolute bottom-6 right-6 z-10 rounded-full bg-tag px-6 py-3 text-base font-bold text-ink shadow-lg">
          🔊 Ketuk untuk menyalakan suara
        </button>
      ) : null}
      {offline ? (
        <div className="absolute inset-x-6 top-4 z-20 lg:inset-x-10">
          <ConnectionBanner offline={offline} lastOk={lastOk} big />
        </div>
      ) : null}
      <header className="flex items-center justify-between">
        <div>
          <p className="text-sm font-semibold uppercase tracking-[0.3em] text-white/60">Antrean</p>
          <h1 className="text-3xl font-black lg:text-5xl">{b.shop}</h1>
        </div>
        <p className="text-4xl font-black tabular-nums lg:text-6xl">{clock}</p>
      </header>

      <div className={`mt-6 grid flex-1 gap-6 ${b.usesReady ? "lg:grid-cols-[1.4fr_1fr]" : "lg:grid-cols-[1.6fr_1fr]"}`}>
        {readyMode ? (
          <section className="flex flex-col rounded-[2.5rem] bg-tag p-8 text-ink shadow-2xl">
            <p className="text-3xl font-black lg:text-5xl">Pesanan siap diambil</p>
            <div className="mt-6 flex flex-1 flex-wrap content-start gap-5">
              {b.ready.map((r) => (
                <span key={r.id} className="rounded-3xl bg-white px-8 py-4 font-black shadow-lg" style={{ fontSize: "clamp(3rem, 7vw, 7rem)" }}>
                  {r.label}
                </span>
              ))}
            </div>
          </section>
        ) : (
          <section className={`flex flex-col items-center justify-center rounded-[2.5rem] bg-white text-ink shadow-2xl transition ${flash ? "ring-[12px] ring-tag" : ""}`}>
            <p className="text-2xl font-bold text-muted lg:text-3xl">Nomor dipanggil</p>
            {main ? (
              <>
                <p className={`font-black leading-none tracking-tight text-brand ${flash ? "animate-pulse" : ""}`} style={{ fontSize: "clamp(6rem, 18vw, 16rem)" }}>
                  {main.label}
                </p>
                <p className="mt-2 rounded-full bg-tag px-8 py-2 text-3xl font-black lg:text-5xl">{main.counter ?? b.words.counter}</p>
                {main.name || main.service ? <p className="mt-3 text-2xl font-semibold text-muted">{[main.service, main.name].filter(Boolean).join(" · ")}</p> : null}
              </>
            ) : (
              <p className="mt-6 text-3xl text-muted">Belum ada panggilan</p>
            )}
          </section>
        )}

        <aside className="flex min-h-0 flex-col gap-6">
          {others.length ? (
            <div className="rounded-3xl bg-white/10 p-5 ring-1 ring-white/15">
              <p className="mb-3 text-lg font-bold text-white/70">Sebelumnya</p>
              <div className="grid grid-cols-2 gap-3">
                {others.map((c) => (
                  <div key={c.id} className="rounded-2xl bg-white/10 px-4 py-3">
                    <p className="text-4xl font-black">{c.label}</p>
                    <p className="text-sm text-white/70">{c.counter}</p>
                  </div>
                ))}
              </div>
            </div>
          ) : null}
          {readyMode && b.serving.length ? (
            <div className="rounded-3xl bg-white/10 p-5 ring-1 ring-white/15">
              <p className="mb-3 text-lg font-bold text-white/70">Sedang disiapkan</p>
              <div className="flex flex-wrap gap-3">
                {b.serving.map((r) => <span key={r.id} className="rounded-2xl bg-white/15 px-4 py-2 text-4xl font-black">{r.label}</span>)}
              </div>
            </div>
          ) : null}
          {b.usesReady && !readyMode ? (
            <div className="flex-1 rounded-3xl bg-tag p-5 text-ink">
              <p className="mb-3 text-2xl font-black">Siap diambil</p>
              <div className="flex flex-wrap gap-3">
                {b.ready.length ? b.ready.map((r) => <span key={r.id} className="rounded-2xl bg-white px-5 py-3 text-4xl font-black shadow">{r.label}</span>) : <span className="text-lg">Belum ada</span>}
              </div>
            </div>
          ) : null}
          {b.services.length ? (
            <div className="grid gap-3 rounded-3xl bg-white/10 p-4 ring-1 ring-white/15">
              {b.services.map((v) => (
                <div key={v.name} className="flex items-center gap-4 rounded-2xl bg-white/10 px-4 py-3">
                  <span className="grid size-14 shrink-0 place-items-center rounded-xl bg-tag text-3xl font-black text-ink">{v.prefix}</span>
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-xl font-bold">{v.name}</p>
                    <p className="text-white/70">{v.waiting} menunggu{v.waiting ? ` · ± ${v.estimateMin} mnt` : ""}</p>
                  </div>
                  <div className="text-right">
                    <p className="text-xs uppercase tracking-wider text-white/60">Dilayani</p>
                    <p className="text-4xl font-black tabular-nums">{v.nowServing ?? "-"}</p>
                  </div>
                </div>
              ))}
            </div>
          ) : null}
          <div className={`rounded-3xl bg-white/10 p-5 ring-1 ring-white/15 ${b.services.length ? "hidden xl:block" : ""}`}>
            <div className="flex items-baseline justify-between">
              <p className="text-lg font-bold text-white/70">Menunggu</p>
              <p className="text-5xl font-black">{b.waitingCount}</p>
            </div>
            <div className="mt-3 flex flex-wrap gap-2">
              {b.waiting.slice(0, 10).map((w) => <span key={w.id} className="rounded-xl bg-white/15 px-3 py-1 text-2xl font-bold">{w.label}</span>)}
            </div>
            {b.waitingCount ? <p className="mt-3 text-white/70">Perkiraan tunggu ± {b.estimateMin} menit</p> : null}
          </div>
        </aside>
      </div>

      {qr ? (
        <footer className="mt-6 flex items-center gap-5 rounded-3xl bg-white/10 p-4 ring-1 ring-white/15">
          <div className="w-24 shrink-0 rounded-xl bg-white p-1.5" dangerouslySetInnerHTML={{ __html: qr }} data-qr />
          <p className="text-2xl font-bold">Scan untuk ambil nomor antrean dari HP dan pantau giliranmu tanpa harus menunggu di sini.</p>
        </footer>
      ) : null}
    </main>
  );
}
