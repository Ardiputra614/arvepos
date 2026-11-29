import { useEffect, useRef } from "react";
import { refreshData } from "@/runtime/nav";

// Realtime: server mengirim sinyal "ada perubahan" lewat SSE (tanpa data). Halaman lalu memuat ulang datanya
// lewat API biasa, jadi izin tetap diperiksa server. Peramban menyambung ulang sendiri bila koneksi putus.
//
// Server mengirim event "ping" tiap 15 detik. Bila "ready"/"ping" tidak datang dalam 40 detik (koneksi diblokir,
// atau ditahan reverse proxy/CDN), sinyal dianggap tidak bisa diandalkan dan halaman memuat ulang data sendiri
// setiap `fallbackMs` sampai realtime pulih.

const STALE_MS = 40_000;

/** Pantau SSE: `live()` true bila koneksi terbuka dan masih menerima ping. */
export function openLive(url: string, onUpdate: () => void, refetchOnFirstReady = false): { live: () => boolean; close: () => void } {
  if (typeof EventSource === "undefined") return { live: () => false, close: () => {} };
  const es = new EventSource(url);
  let last = 0;
  let first = true;
  const seen = () => {
    last = Date.now();
  };
  es.addEventListener("ready", () => {
    seen();
    // Tersambung lagi: ambil data terbaru, mungkin ada perubahan selama terputus.
    if (!first || refetchOnFirstReady) onUpdate();
    first = false;
  });
  es.addEventListener("ping", seen);
  es.addEventListener("update", () => {
    seen();
    onUpdate();
  });
  return { live: () => es.readyState === EventSource.OPEN && Date.now() - last < STALE_MS, close: () => es.close() };
}

export function useRealtime(
  topics: string[],
  url = "/api/v1/events",
  onUpdate: () => void = refreshData,
  opts: { fallbackMs?: number } = {},
) {
  const key = topics.join(",");
  const cb = useRef(onUpdate);
  cb.current = onUpdate;
  const fallbackMs = opts.fallbackMs ?? 0;
  useEffect(() => {
    if (!key) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    // Beberapa perubahan beruntun digabung menjadi satu kali muat ulang.
    const fire = () => {
      clearTimeout(timer);
      timer = setTimeout(() => cb.current(), 250);
    };
    const conn = openLive(`${url}${url.includes("?") ? "&" : "?"}topics=${encodeURIComponent(key)}`, fire);
    let lastPoll = Date.now();
    const poll = fallbackMs
      ? setInterval(() => {
          if (conn.live() || document.visibilityState !== "visible" || Date.now() - lastPoll < fallbackMs) return;
          lastPoll = Date.now();
          cb.current();
        }, 1000)
      : undefined;
    return () => {
      clearTimeout(timer);
      clearInterval(poll);
      conn.close();
    };
  }, [key, url, fallbackMs]);
}
