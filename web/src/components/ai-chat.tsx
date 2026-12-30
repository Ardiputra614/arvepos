"use client";

import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { usePathname } from "next/navigation";

// Tombol ikon asisten mengambang + panel chat. Dipakai di aplikasi (pengguna login, data tokonya)
// dan di halaman utama (CS untuk pengunjung, visitorId acak disimpan di browser).

type Msg = { id: string; role: "user" | "assistant"; content: string; pending?: boolean; error?: boolean };

const VISITOR_KEY = "ai-visitor-id";

function visitorId(): string {
  try {
    let v = localStorage.getItem(VISITOR_KEY);
    if (!v || !/^[A-Za-z0-9_-]{16,64}$/.test(v)) {
      v = crypto.randomUUID().replace(/-/g, "");
      localStorage.setItem(VISITOR_KEY, v);
    }
    return v;
  } catch {
    // Penyimpanan browser diblokir: id per halaman.
    const w = window as unknown as { __aiVisitor?: string };
    w.__aiVisitor ??= crypto.randomUUID().replace(/-/g, "");
    return w.__aiVisitor;
  }
}

/** Tampilan teks jawaban: paragraf, daftar (- atau 1.), dan **tebal**. */
function inline(text: string): ReactNode[] {
  return text.split(/(\*\*[^*]+\*\*)/g).map((part, i) => (part.startsWith("**") && part.endsWith("**") && part.length > 4 ? <strong key={i}>{part.slice(2, -2)}</strong> : <Fragment key={i}>{part}</Fragment>));
}

export function RichText({ text }: { text: string }) {
  const blocks: ReactNode[] = [];
  let list: { ordered: boolean; items: string[] } | null = null;
  const flush = () => {
    if (!list) return;
    const items = list.items.map((it, i) => <li key={i}>{inline(it)}</li>);
    blocks.push(list.ordered ? <ol key={blocks.length} className="ml-5 list-decimal space-y-0.5">{items}</ol> : <ul key={blocks.length} className="ml-5 list-disc space-y-0.5">{items}</ul>);
    list = null;
  };
  for (const raw of text.split("\n")) {
    const line = raw.trimEnd();
    const ul = /^\s*[-*•]\s+(.*)$/.exec(line);
    const ol = /^\s*\d+[.)]\s+(.*)$/.exec(line);
    if (ul || ol) {
      const ordered = !!ol;
      if (!list || list.ordered !== ordered) {
        flush();
        list = { ordered, items: [] };
      }
      list.items.push((ul ?? ol)![1]);
      continue;
    }
    flush();
    if (!line.trim()) continue;
    const h = /^#{1,4}\s+(.*)$/.exec(line);
    blocks.push(h ? <p key={blocks.length} className="font-bold">{inline(h[1])}</p> : <p key={blocks.length}>{inline(line)}</p>);
  }
  flush();
  return <div className="space-y-2">{blocks}</div>;
}

export function AiChat({ mode, name = "Asisten", suggestions }: { mode: "app" | "public"; name?: string; suggestions?: string[] }) {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [enabled, setEnabled] = useState(true);
  const [title, setTitle] = useState(name);
  const [messages, setMessages] = useState<Msg[]>([]);
  const [remaining, setRemaining] = useState<number | null>(null);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const listRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const messageCounter = useRef(0);

  const query = () => (mode === "public" ? `?visitorId=${visitorId()}` : "");

  useEffect(() => {
    if (!open || loaded) return;
    let stop = false;
    fetch(`/api/ai/chat${query()}`, { cache: "no-store" })
      .then((r) => r.json())
      .then((j: { enabled: boolean; name?: string; messages?: Msg[]; remaining?: number }) => {
        if (stop) return;
        setEnabled(j.enabled);
        if (j.name) setTitle(j.name);
        setMessages(j.messages ?? []);
        setRemaining(j.remaining ?? null);
        setLoaded(true);
      })
      .catch(() => !stop && setLoaded(true));
    return () => {
      stop = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, loaded]);

  useEffect(() => {
    listRef.current?.scrollTo({ top: listRef.current.scrollHeight, behavior: "smooth" });
  }, [messages, open]);

  useEffect(() => {
    if (open) setTimeout(() => inputRef.current?.focus(), 50);
  }, [open]);

  async function send(question?: string) {
    const q = (question ?? text).trim();
    if (!q || busy) return;
    setText("");
    setBusy(true);
    const tmp = `tmp-${++messageCounter.current}`;
    setMessages((m) => [...m, { id: `${tmp}-q`, role: "user", content: q }, { id: tmp, role: "assistant", content: "", pending: true }]);
    try {
      const res = await fetch("/api/ai/chat", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ message: q, ...(mode === "public" ? { visitorId: visitorId() } : {}) }) });
      const j = (await res.json().catch(() => ({}))) as { reply?: Msg; error?: string; remaining?: number };
      if (typeof j.remaining === "number") setRemaining(j.remaining);
      setMessages((m) => m.map((x) => (x.id === tmp ? (j.reply ? j.reply : { id: tmp, role: "assistant", content: j.error ?? "Asisten sedang bermasalah. Coba lagi.", error: true }) : x)));
    } catch {
      setMessages((m) => m.map((x) => (x.id === tmp ? { id: tmp, role: "assistant", content: "Tidak tersambung ke internet. Coba lagi.", error: true } : x)));
    } finally {
      setBusy(false);
      inputRef.current?.focus();
    }
  }

  async function reset() {
    setMessages([]);
    await fetch("/api/ai/chat", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ reset: true, ...(mode === "public" ? { visitorId: visitorId() } : {}) }) }).catch(() => null);
  }

  // Di layar Kasir tombol dipindah ke atas supaya tidak menutupi tombol bayar.
  const raised = mode === "app" && /^\/(pos|queue|topup)(\/|$)/.test(pathname ?? "");
  const onPos = mode === "app" && pathname === "/pos";
  // Di kasir layar lebar tombol ini ada di bilah menu kiri, supaya tidak menutupi keranjang.
  const pos = onPos ? "bottom-24 right-4 md:bottom-3 md:left-[10px] md:right-auto" : raised ? "bottom-24 md:bottom-auto md:top-4" : "bottom-4";
  const tips = suggestions ?? (mode === "public" ? ["Berapa harga paketnya?", "Cocok untuk usaha apa saja?", "Bisa dipakai offline?"] : ["Omzet hari ini berapa?", "Barang apa yang hampir habis?", "Cara mencetak struk?"]);

  return (
    <>
      {!open ? (
        <button
          type="button"
          onClick={() => setOpen(true)}
          aria-label={mode === "public" ? "Tanya kami" : `Tanya ${title}`}
          title={mode === "public" ? "Tanya kami" : `Tanya ${title}`}
          className={`fixed ${onPos ? "" : "right-4"} z-40 grid size-14 place-items-center rounded-full bg-brand text-white shadow-lg shadow-black/20 transition hover:scale-105 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand print:hidden ${pos}`}
        >
          {/* Hanya ikon: tidak menutupi isi halaman. Nama asisten tetap terbaca lewat aria-label dan tooltip. */}
          <svg aria-hidden viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.6A8 8 0 1 1 21 12Z" />
            <path d="M8.5 11h.01M12 11h.01M15.5 11h.01" />
          </svg>
        </button>
      ) : null}
      {open ? (
        <section
          role="dialog"
          aria-label={`Chat ${title}`}
          className="fixed inset-x-2 bottom-2 z-50 flex h-[min(620px,calc(100dvh-1rem))] flex-col overflow-hidden rounded-3xl border border-line bg-surface text-ink shadow-2xl shadow-black/25 sm:inset-x-auto sm:right-4 sm:bottom-4 sm:w-[400px] print:hidden"
        >
          <header className="flex items-center gap-3 bg-brand px-4 py-3 text-white">
            <span aria-hidden className="grid h-9 w-9 place-items-center rounded-xl bg-white/15 text-lg font-black">✦</span>
            <div className="min-w-0 flex-1">
              <p className="truncate font-bold leading-tight">{title}</p>
              <p className="text-xs text-white/75">{mode === "public" ? "Dijawab AI, biasanya beberapa detik" : "AI · hanya melihat data tokomu"}</p>
            </div>
            {messages.length ? (
              <button type="button" onClick={reset} className="rounded-lg px-2 py-1 text-xs font-semibold text-white/85 hover:bg-white/15">
                Mulai baru
              </button>
            ) : null}
            <button type="button" onClick={() => setOpen(false)} aria-label="Tutup chat" className="grid h-8 w-8 place-items-center rounded-lg text-xl hover:bg-white/15">
              ×
            </button>
          </header>
          <div ref={listRef} className="flex-1 space-y-3 overflow-y-auto bg-paper px-3 py-4 text-sm">
            {!enabled ? (
              <p className="rounded-2xl bg-surface p-4 text-muted">Asisten belum aktif. Coba lagi nanti.</p>
            ) : messages.length === 0 ? (
              <div className="space-y-3">
                <div className="rounded-2xl rounded-tl-md bg-surface p-3 shadow-sm">
                  {mode === "public" ? <p>Halo! Ada yang bisa kami bantu soal aplikasi kasir, fitur, atau paket harga?</p> : <p>Halo! Tanya apa saja soal cara memakai aplikasi, ringkasan tokomu, atau tips usaha.</p>}
                </div>
                <div className="flex flex-wrap gap-2">
                  {tips.map((t) => (
                    <button key={t} type="button" disabled={!loaded || busy} onClick={() => send(t)} className="rounded-full border border-brand/30 bg-surface px-3 py-1.5 text-xs font-semibold text-brand hover:bg-brand-soft disabled:opacity-50">
                      {t}
                    </button>
                  ))}
                </div>
              </div>
            ) : (
              messages.map((m) =>
                m.role === "user" ? (
                  <div key={m.id} className="ml-10 rounded-2xl rounded-tr-md bg-brand px-3 py-2 whitespace-pre-wrap text-white">
                    {m.content}
                  </div>
                ) : (
                  <div key={m.id} className={`mr-6 rounded-2xl rounded-tl-md px-3 py-2 shadow-sm ${m.error ? "bg-danger-soft text-danger" : "bg-surface"}`}>
                    {m.pending ? (
                      <span className="inline-flex gap-1 py-1" aria-label="Sedang menjawab">
                        <span className="h-2 w-2 animate-bounce rounded-full bg-muted [animation-delay:-0.3s]" />
                        <span className="h-2 w-2 animate-bounce rounded-full bg-muted [animation-delay:-0.15s]" />
                        <span className="h-2 w-2 animate-bounce rounded-full bg-muted" />
                      </span>
                    ) : (
                      <RichText text={m.content} />
                    )}
                  </div>
                ),
              )
            )}
          </div>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              send();
            }}
            className="border-t border-line bg-surface p-3"
          >
            <div className="flex items-end gap-2">
              <textarea
                ref={inputRef}
                value={text}
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey) {
                    e.preventDefault();
                    send();
                  }
                }}
                rows={1}
                maxLength={1500}
                disabled={!enabled}
                placeholder="Tulis pertanyaan…"
                aria-label="Pertanyaan"
                className="max-h-32 min-h-11 flex-1 resize-none rounded-2xl border border-line bg-paper px-3 py-2.5 text-sm outline-none focus:border-brand"
              />
              <button type="submit" disabled={busy || !text.trim() || !enabled} className="h-11 rounded-2xl bg-brand px-4 text-sm font-bold text-white disabled:opacity-40">
                Kirim
              </button>
            </div>
            <p className="mt-1.5 text-[11px] text-muted">
              Jawaban AI bisa keliru. Jangan tulis password atau kode OTP.
              {remaining !== null ? ` Sisa ${remaining} pertanyaan hari ini.` : ""}
            </p>
          </form>
        </section>
      ) : null}
    </>
  );
}
