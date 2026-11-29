import { useState, useTransition } from "react";
import { callAction, ActionError } from "@/runtime/actions";
import { navigate } from "@/runtime/nav";

// Tombol hapus produk dengan konfirmasi dua langkah (tanpa dialog browser). Riwayat penjualan tetap tersimpan.
export function ProductDelete({ id, name, variants = 0, after, compact = false }: { id: string; name: string; variants?: number; after?: string; compact?: boolean }) {
  const [confirm, setConfirm] = useState(false);
  const [error, setError] = useState<string>();
  const [pending, start] = useTransition();
  const remove = () =>
    start(async () => {
      setError(undefined);
      const fd = new FormData();
      fd.set("id", id);
      try {
        const r = (await callAction("products.deleteProduct", [fd])) as { error?: string } | undefined;
        if (r?.error) return setError(r.error);
        if (after) navigate(after);
      } catch (e) {
        setError(e instanceof ActionError ? e.message : "Gagal menghapus. Coba lagi.");
      }
    });
  if (!confirm) {
    return (
      <span className="inline-flex flex-col items-end">
        <button type="button" className="font-medium text-danger underline" onClick={() => setConfirm(true)} aria-label={`Hapus ${name}`}>
          Hapus
        </button>
        {error ? <span role="alert" className="text-xs text-danger">{error}</span> : null}
      </span>
    );
  }
  return (
    <span className={`inline-flex flex-wrap items-center justify-end gap-2 ${compact ? "text-xs" : "text-sm"}`}>
      <span className="text-muted">Hapus {name}{variants ? ` dan ${variants} varian` : ""}? Riwayat penjualan tetap tersimpan.</span>
      <button type="button" disabled={pending} onClick={remove} className="rounded-md bg-danger px-3 py-1.5 font-semibold text-white disabled:opacity-60">
        {pending ? "Menghapus…" : "Ya, hapus"}
      </button>
      <button type="button" className="text-muted underline" onClick={() => setConfirm(false)}>Batal</button>
      {error ? <span role="alert" className="w-full text-right text-danger">{error}</span> : null}
    </span>
  );
}
