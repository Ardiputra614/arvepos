import { useState, useTransition } from "react";
import { callAction, ActionError } from "@/runtime/actions";
import { Button, Input } from "@/components/ui";

type Category = { id: string; name: string; description: string | null; products?: number };
type Result = { ok?: string; error?: string } | undefined;

const run = async (name: string, fd: FormData): Promise<Result> => {
  try {
    return (await callAction(name, [fd])) as Result;
  } catch (e) {
    return { error: e instanceof ActionError ? e.message : "Aksi gagal dijalankan. Coba lagi." };
  }
};

// Satu baris kategori: ubah nama/keterangan di tempat, atau hapus (konfirmasi dua langkah, tanpa dialog browser).
export function CategoryRow({ c, manage }: { c: Category; manage: boolean }) {
  const [mode, setMode] = useState<"view" | "edit" | "confirm">("view");
  const [msg, setMsg] = useState<Result>();
  const [pending, start] = useTransition();
  const used = c.products ?? 0;

  const save = (fd: FormData) =>
    start(async () => {
      fd.set("id", c.id);
      const r = await run("categories.updateCategory", fd);
      setMsg(r);
      if (!r?.error) setMode("view");
    });
  const remove = () =>
    start(async () => {
      const fd = new FormData();
      fd.set("id", c.id);
      const r = await run("categories.deleteCategory", fd);
      setMsg(r);
      if (r?.error) setMode("view");
    });

  if (mode === "edit") {
    return (
      <form action={save} className="grid gap-2 border-b border-line px-4 py-3 last:border-0 sm:grid-cols-[1fr_2fr_auto_auto]" aria-busy={pending}>
        <Input name="name" defaultValue={c.name} required maxLength={60} aria-label="Nama kategori" autoFocus />
        <Input name="description" defaultValue={c.description ?? ""} maxLength={300} aria-label="Keterangan" placeholder="Keterangan" />
        <Button type="submit" disabled={pending}>{pending ? "Menyimpan…" : "Simpan"}</Button>
        <button type="button" className="text-sm text-muted underline" onClick={() => { setMode("view"); setMsg(undefined); }}>Batal</button>
        {msg?.error ? <p role="alert" className="text-sm text-danger sm:col-span-4">{msg.error}</p> : null}
      </form>
    );
  }

  return (
    <div className="flex flex-wrap items-center gap-3 border-b border-line px-4 py-3 last:border-0">
      <div className="min-w-0 flex-1">
        <b>{c.name}</b>
        <span className="ml-2 text-xs text-muted">{used} produk</span>
        <p className="text-sm text-muted">{c.description || "-"}</p>
        {msg?.error ? <p role="alert" className="text-sm text-danger">{msg.error}</p> : msg?.ok ? <p role="status" className="text-sm text-brand">{msg.ok}</p> : null}
      </div>
      {manage ? (
        mode === "confirm" ? (
          <div className="flex flex-wrap items-center gap-2 text-sm">
            <span className="text-muted">{used ? `Hapus? ${used} produk jadi tanpa kategori.` : "Hapus kategori ini?"}</span>
            <button type="button" disabled={pending} onClick={remove} className="rounded-md bg-danger px-3 py-1.5 font-semibold text-white disabled:opacity-60">
              {pending ? "Menghapus…" : "Ya, hapus"}
            </button>
            <button type="button" className="text-muted underline" onClick={() => setMode("view")}>Batal</button>
          </div>
        ) : (
          <div className="flex gap-3 text-sm">
            <button type="button" className="font-medium text-brand underline" onClick={() => { setMsg(undefined); setMode("edit"); }}>Ubah</button>
            <button type="button" className="font-medium text-danger underline" onClick={() => { setMsg(undefined); setMode("confirm"); }}>Hapus</button>
          </div>
        )
      ) : null}
    </div>
  );
}
