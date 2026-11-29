import { useEffect, useState } from "react";
import { api, errorText } from "@/runtime/http";
import { Button, Card } from "@/components/ui";

// Notifikasi browser untuk Super Admin: pengguna baru, langganan lunas, rekap mingguan, dan operasional.
// Langganan push dibuat di browser ini (bisa di HP/laptop), lalu kuncinya disimpan di server untuk akun ini.

type Topic = { key: string; label: string; desc: string };
type Status = { vapidKey: string; registered: boolean; muted: string[] | null; topics: Topic[] };

function keyBytes(b64: string): Uint8Array {
  const s = atob(b64.replace(/-/g, "+").replace(/_/g, "/") + "=".repeat((4 - (b64.length % 4)) % 4));
  return Uint8Array.from(s, (c) => c.charCodeAt(0));
}

const supported = () => typeof window !== "undefined" && "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;

async function currentSub(): Promise<PushSubscription | null> {
  const reg = await navigator.serviceWorker.getRegistration("/");
  return reg ? reg.pushManager.getSubscription() : null;
}

export function AdminPushCard() {
  const [st, setSt] = useState<Status | null>(null);
  const [sub, setSub] = useState<PushSubscription | null>(null);
  const [muted, setMuted] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const load = async () => {
    const s = supported() ? await currentSub().catch(() => null) : null;
    setSub(s);
    const r = await api<Status>(`/api/admin/push${s ? `?endpoint=${encodeURIComponent(s.endpoint)}` : ""}`);
    if (r.status === 200) {
      setSt(r.data);
      setMuted(r.data.muted ?? []);
    }
  };
  useEffect(() => {
    void load();
  }, []);

  const on = Boolean(sub && st?.registered);
  const run = async (fn: () => Promise<string>) => {
    setBusy(true);
    setMsg(null);
    try {
      setMsg({ ok: true, text: await fn() });
    } catch (e) {
      setMsg({ ok: false, text: e instanceof Error ? e.message : String(e) });
    } finally {
      setBusy(false);
      void load();
    }
  };

  const enable = () =>
    run(async () => {
      if (!st?.vapidKey) throw new Error("Server belum diatur untuk notifikasi browser.");
      const perm = await Notification.requestPermission();
      if (perm !== "granted") throw new Error("Izin notifikasi ditolak di browser. Izinkan lewat ikon gembok di sebelah alamat situs.");
      const reg = await navigator.serviceWorker.register("/push-sw.js", { scope: "/" });
      await navigator.serviceWorker.ready;
      let s = await reg.pushManager.getSubscription();
      if (!s) s = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(st.vapidKey) as BufferSource });
      const j = s.toJSON();
      const r = await api("/api/admin/push", { method: "POST", json: { endpoint: j.endpoint, keys: j.keys, muted } });
      if (r.status !== 200) throw new Error(errorText(r.data));
      return "Notifikasi aktif di browser ini.";
    });

  const disable = () =>
    run(async () => {
      const s = await currentSub();
      if (s) {
        await api(`/api/admin/push?endpoint=${encodeURIComponent(s.endpoint)}`, { method: "DELETE" });
        await s.unsubscribe();
      }
      return "Notifikasi dimatikan di browser ini.";
    });

  const toggle = (key: string) =>
    run(async () => {
      const next = muted.includes(key) ? muted.filter((k) => k !== key) : [...muted, key];
      setMuted(next);
      if (sub && on) {
        const r = await api("/api/admin/push", { method: "PATCH", json: { endpoint: sub.endpoint, muted: next } });
        if (r.status !== 200) throw new Error(errorText(r.data));
      }
      return "Pilihan disimpan.";
    });

  const test = () =>
    run(async () => {
      const r = await api<{ devices: number }>("/api/admin/push/test", { method: "POST", json: {} });
      if (r.status !== 200) throw new Error(errorText(r.data));
      return `Tes dikirim ke ${r.data.devices} browser. Notifikasi muncul dalam beberapa detik.`;
    });

  return (
    <Card>
      <h2 className="border-b border-line px-4 py-3 font-semibold">Notifikasi di HP/laptop</h2>
      <div className="space-y-3 p-4 text-sm">
        {!supported() ? (
          <p className="text-muted">Browser ini belum mendukung notifikasi. Pakai Chrome, Edge, atau Firefox (di iPhone: tambahkan situs ke Layar Utama dulu).</p>
        ) : !st ? (
          <p className="text-muted">Memuat…</p>
        ) : !st.vapidKey ? (
          <p className="text-muted">
            Belum aktif di server. Jalankan <code>./pos vapid-keys</code>, salin dua barisnya ke <code>.env</code>, lalu jalankan ulang server.
          </p>
        ) : (
          <>
            <p className="text-muted">Notifikasi tetap muncul walau tab ini ditutup, selama browser masih berjalan. Aktifkan di setiap browser/HP yang ingin menerima.</p>
            <ul className="divide-y divide-line rounded-xl border border-line">
              {st.topics.map((t) => (
                <li key={t.key} className="flex items-start gap-3 px-3 py-2">
                  <input id={`push-${t.key}`} type="checkbox" className="mt-1 size-4" checked={!muted.includes(t.key)} disabled={busy} onChange={() => toggle(t.key)} />
                  <label htmlFor={`push-${t.key}`} className="flex-1">
                    <b>{t.label}</b>
                    <span className="block text-muted">{t.desc}</span>
                  </label>
                </li>
              ))}
            </ul>
            <div className="flex flex-wrap items-center gap-2">
              {on ? (
                <>
                  <span className="rounded-full bg-brand-soft px-3 py-1 font-semibold text-brand">Aktif di browser ini</span>
                  <Button type="button" variant="secondary" disabled={busy} onClick={test}>Kirim tes</Button>
                  <Button type="button" variant="danger" disabled={busy} onClick={disable}>Matikan</Button>
                </>
              ) : (
                <Button type="button" disabled={busy} onClick={enable}>Aktifkan notifikasi</Button>
              )}
            </div>
          </>
        )}
        {msg ? <p role="status" className={msg.ok ? "text-brand" : "text-danger"}>{msg.text}</p> : null}
      </div>
    </Card>
  );
}
