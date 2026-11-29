"use client";

import { useRealtime } from "@/runtime/realtime";
import Link from "next/link";
import { useCallback, useEffect, useState, useTransition } from "react";
import { ticketAction } from "@/app/actions/queue";

type Order = { id: string; label: string; status: string; statusLabel: string; customerName: string | null; note: string | null; createdAt: string; etaMinutes: number | null };

// Tombol berikutnya per status: disiapkan → Siap (memanggil di layar TV), siap → Diambil.
const NEXT: Record<string, { action: string; label: string } | undefined> = {
  MENUNGGU: { action: "start", label: "Proses" },
  DIPANGGIL: { action: "start", label: "Proses" },
  DIPROSES: { action: "ready", label: "Siap" },
  SIAP: { action: "done", label: "Diambil" },
};

const time = (iso: string) => new Intl.DateTimeFormat("id-ID", { hour: "2-digit", minute: "2-digit", hour12: false, timeZone: "Asia/Jakarta" }).format(new Date(iso));

// Panel "Pesanan berjalan" di atas kasir: kasir dan barista bisa orang yang sama tanpa bolak-balik ke menu Antrean.
export function ActiveOrders() {
  const [orders, setOrders] = useState<Order[]>([]);
  const [total, setTotal] = useState(0);
  const [enabled, setEnabled] = useState(false);
  // Panel baru tampil setelah data dimuat (enabled), jadi membaca localStorage di sini aman dari beda render server.
  const [hidden, setHidden] = useState(() => {
    try {
      return typeof window !== "undefined" && localStorage.getItem("pos-orders-hidden") === "1";
    } catch {
      return false;
    }
  });
  const [error, setError] = useState<string | null>(null);
  const [pending, start] = useTransition();

  const load = useCallback(async () => {
    try {
      const r = await fetch("/api/pos/orders", { cache: "no-store" });
      if (!r.ok) return;
      const j = (await r.json()) as { enabled: boolean; orders: Order[]; total: number };
      setEnabled(j.enabled);
      setOrders(j.orders);
      setTotal(j.total);
    } catch {
      // Sementara offline: panel memakai data terakhir.
    }
  }, []);

  useEffect(() => {
    // Data dimuat dari server (setState terjadi setelah fetch selesai, bukan langsung di efek).
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void load();
    // Realtime (SSE) memberi tahu saat ada pesanan baru/berubah; polling 30 detik hanya cadangan bila koneksi SSE putus.
    const t = setInterval(() => {
      if (document.visibilityState === "visible") void load();
    }, 30000);
    return () => clearInterval(t);
  }, [load]);
  useRealtime(["queue", "sales"], "/api/v1/events", load, { fallbackMs: 4000 });

  if (!enabled) return null;

  const toggle = () => {
    setHidden((h) => {
      try {
        localStorage.setItem("pos-orders-hidden", h ? "0" : "1");
      } catch {}
      return !h;
    });
  };

  const act = (id: string, action: string) =>
    start(async () => {
      const fd = new FormData();
      fd.set("id", id);
      fd.set("action", action);
      const r = await ticketAction(fd);
      setError(r?.error ?? null);
      await load();
    });

  return (
    <section aria-label="Pesanan berjalan" className="mb-4 rounded-2xl border border-line bg-surface p-3">
      <div className="flex items-center gap-2">
        <h2 className="text-sm font-semibold">Pesanan berjalan</h2>
        <span className="rounded-full bg-brand-soft px-2 text-xs font-semibold">{total}</span>
        <Link href="/queue" className="ml-auto text-xs font-semibold text-brand underline">
          Papan antrean
        </Link>
        <button type="button" onClick={toggle} className="text-xs text-muted underline">
          {hidden ? "Tampilkan" : "Sembunyikan"}
        </button>
      </div>
      {error ? <p className="mt-2 text-xs text-danger">{error}</p> : null}
      {hidden ? null : orders.length === 0 ? (
        <p className="mt-2 text-sm text-muted">Belum ada pesanan yang sedang dibuat.</p>
      ) : (
        <ul className="mt-2 flex gap-2 overflow-x-auto pb-1">
          {orders.map((o) => {
            const next = NEXT[o.status];
            return (
              <li key={o.id} className={`flex shrink-0 items-center gap-2 rounded-xl border px-2.5 py-1.5 ${o.status === "SIAP" ? "border-tag bg-warn-soft" : "border-line"}`}>
                <div>
                  <p className="text-lg font-black leading-none">{o.label}</p>
                  <p className="text-[11px] text-muted">
                    {o.statusLabel}
                    {o.note ? ` · ${o.note}` : ""}
                    {o.customerName ? ` · ${o.customerName}` : ""}
                    {o.etaMinutes && o.status !== "SIAP" ? ` · siap ±${time(new Date(new Date(o.createdAt).getTime() + o.etaMinutes * 60000).toISOString())}` : ""}
                  </p>
                </div>
                {next ? (
                  <button
                    type="button"
                    disabled={pending}
                    onClick={() => act(o.id, next.action)}
                    className={`rounded-lg px-2.5 py-1.5 text-sm font-semibold ${next.action === "done" ? "border border-line bg-surface" : "bg-brand text-brand-ink"} disabled:opacity-60`}
                  >
                    {next.label}
                  </button>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
