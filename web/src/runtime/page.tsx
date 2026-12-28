import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { useLocation } from "react-router";
import { api } from "@/runtime/http";
import { navigate } from "@/runtime/nav";

// Data halaman dari server Go (padanan server component Next.js). Dimuat ulang setelah aksi berhasil
// (event pos:refresh) dan saat alamat/parameter berubah.
//
// Supaya pindah halaman terasa langsung: data terakhir tiap halaman disimpan di memori (hilang saat muat ulang/logout),
// jadi halaman yang pernah dibuka langsung tampil lalu diperbarui diam-diam. Tautan menu juga memuat data lebih dulu
// saat disorot/disentuh (prefetchPage), dan permintaan yang sama tidak dikirim dua kali.

type PageReply<T> = { status: number; body: { data?: T; redirect?: string; error?: string } | null };
const cache = new Map<string, { data: unknown; at: number }>();
const inflight = new Map<string, Promise<PageReply<unknown>>>();
let cacheEpoch = 0;
function clearPageCache() {
  cacheEpoch++;
  cache.clear();
  inflight.clear();
}
const MAX_CACHE = 60;
/** Data yang baru dimuat (mis. saat disorot) dianggap masih segar selama ini: tidak diminta ulang saat dibuka. */
const FRESH_MS = 8_000;

const keyOf = (name: string, q: string) => `${name}?${q}`;

/** Buang parameter kosong (`status=&q=`) dan yang kembar, supaya data yang dimuat lebih dulu dari menu cocok dengan yang diminta halaman. */
const cleanQuery = (q: string) => [...new Set(q.split("&"))].filter((x) => x && !/^[^=]*=$/.test(x)).join("&");

function remember(key: string, data: unknown) {
  cache.delete(key);
  cache.set(key, { data, at: Date.now() });
  if (cache.size > MAX_CACHE) cache.delete(cache.keys().next().value as string);
}

function fetchPage<T>(name: string, q: string, signal?: AbortSignal): Promise<PageReply<T>> {
  const key = keyOf(name, q);
  const running = inflight.get(key);
  if (running) return running as Promise<PageReply<T>>;
  const epoch = cacheEpoch;
  const p = api<{ data?: T; redirect?: string; error?: string }>(`/api/web/page/${name}${q ? `?${q}` : ""}`, { signal })
    .then((r) => {
      const reply = { status: r.status, body: r.data };
      if (epoch === cacheEpoch && r.status < 400 && r.data && "data" in r.data && !r.data.redirect) remember(key, r.data.data);
      return reply;
    })
    .finally(() => { if (inflight.get(key) === p) inflight.delete(key); });
  inflight.set(key, p as Promise<PageReply<unknown>>);
  return p;
}

/** Muat data halaman lebih dulu (tanpa menampilkan apa pun). Gagal diabaikan. */
export function prefetchPage(name: string, query = "") {
  const q = cleanQuery(query);
  const hit = cache.get(keyOf(name, q));
  if (hit && Date.now() - hit.at < FRESH_MS) return;
  void fetchPage(name, q).catch(() => {});
}

export function usePage<T>(name: string, extraQuery = "", opts: { withSearch?: boolean } = {}): { data: T | undefined; error: string | null; reload: () => void } {
  const { search } = useLocation();
  const q = cleanQuery([opts.withSearch === false ? "" : search.replace(/^\?/, ""), extraQuery].join("&"));
  const key = keyOf(name, q);
  const [state, setState] = useState<{ key: string; data: T | undefined }>(() => ({ key, data: cache.get(key)?.data as T | undefined }));
  const [error, setError] = useState<string | null>(null);
  const seq = useRef(0);
  // Alamat berubah: jangan tampilkan data halaman sebelumnya untuk rute lain; pakai data tersimpan alamat baru bila ada.
  const data = state.key === key ? state.data : cache.get(key)?.data as T | undefined;
  const load = useCallback(async (force = true) => {
    const my = ++seq.current;
    const hit = cache.get(key);
    if (!force && hit && Date.now() - hit.at < FRESH_MS) {
      setState({ key, data: hit.data as T });
      setError(null);
      return;
    }
    // Jangan pernah tertahan di "Memuat…": koneksi putus, balasan bukan JSON, atau server lambat menjadi pesan
    // dengan tombol coba lagi. Gangguan jaringan sesaat dicoba ulang sekali secara otomatis.
    for (let attempt = 0; attempt < 2; attempt++) {
      const ctl = new AbortController();
      const timer = setTimeout(() => ctl.abort(), 20_000);
      try {
        const { status, body } = await (force ? (inflight.delete(key), fetchPage<T>(name, q, ctl.signal)) : fetchPage<T>(name, q, ctl.signal));
        if (my !== seq.current) return;
        if (body?.redirect) {
          clearPageCache();
          // Belum login: kembali ke halaman ini setelah masuk (mis. tautan langganan dari email/WhatsApp).
          const here = window.location.pathname + window.location.search;
          navigate(body.redirect === "/login" && here !== "/" ? `/login?next=${encodeURIComponent(here)}` : body.redirect, { replace: true });
          return;
        }
        if (status >= 400) {
          clearPageCache();
          setError(typeof body?.error === "string" ? body.error : "Halaman gagal dimuat. Coba lagi.");
          return;
        }
        if (!body || !("data" in body)) throw new Error("balasan tidak dikenali");
        setError(null);
        setState({ key, data: body.data as T });
        return;
      } catch {
        if (my !== seq.current) return;
        if (attempt === 0) {
          await new Promise((r) => setTimeout(r, 1200));
          if (my !== seq.current) return;
          continue;
        }
        // Data lama tetap tampil bila ada; pesan hanya bila belum ada apa pun.
        if (!cache.get(key)) setError("Halaman gagal dimuat. Periksa koneksi internet lalu coba lagi.");
      } finally {
        clearTimeout(timer);
      }
    }
  }, [name, q, key]);
  useEffect(() => {
    // Dibuka: pakai hasil muat-lebih-dulu bila masih segar, selain itu ambil yang terbaru.
    void load(false);
    const on = () => { clearPageCache(); void load(true); };
    window.addEventListener("pos:refresh", on);
    return () => {
      seq.current++;
      window.removeEventListener("pos:refresh", on);
    };
  }, [load]);
  return { data, error, reload: () => void load(true) };
}

export function Loading() {
  return (
    <div className="grid min-h-40 place-items-center text-sm text-muted" role="status" aria-live="polite">
      Memuat…
    </div>
  );
}

export function PageError({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <p role="alert" className="flex flex-wrap items-center gap-3 rounded-2xl bg-danger-soft px-4 py-3 text-sm text-danger">
      <span className="flex-1">{message}</span>
      {onRetry ? (
        <button type="button" onClick={onRetry} className="rounded-lg border border-danger/40 bg-surface px-3 py-1.5 font-semibold">
          Coba lagi
        </button>
      ) : null}
    </p>
  );
}

/** Pembungkus umum: tampilkan memuat/error, lalu render halaman dengan data. */
export function WithPage<T>({ name, query, children }: { name: string; query?: string; children: (data: T) => ReactNode }) {
  const { data, error, reload } = usePage<T>(name, query);
  if (error) return <PageError message={error} onRetry={reload} />;
  if (data === undefined) return <Loading />;
  return <PageBody fn={children} data={data} />;
}

// Callback dirender sebagai komponen sendiri: hook di dalam callback (useTitle, useQr, dll.) tidak
// mengubah jumlah hook WithPage antara tampilan "memuat" dan tampilan data.
function PageBody<T>({ fn, data }: { fn: (data: T) => ReactNode; data: T }) {
  return <>{fn(data)}</>;
}

export function useTitle(title: string | undefined, brand?: string) {
  useEffect(() => {
    if (title) document.title = brand ? `${title} | ${brand}` : title;
  }, [title, brand]);
}

/** Tanggal dari JSON (string ISO) menjadi Date. */
export const d = (v: string | Date): Date => (v instanceof Date ? v : new Date(v));
export const dn = (v: string | Date | null | undefined): Date | null => (v ? d(v) : null);
