"use client";

import { useActionState } from "react";
import { clearSampleData } from "@/app/actions/settings";
import { Button } from "@/components/ui";

export function ClearSampleButton() {
  const [state, action, pending] = useActionState(async () => clearSampleData(), undefined);
  if (state?.ok) return <p role="status" className="text-sm text-green-700">{state.ok}</p>;
  return (
    <form action={action} onSubmit={(e) => { if (!confirm("Hapus permanen semua produk, kategori, dan pilihan contoh (termasuk yang sudah pernah terjual)? Riwayat penjualan tetap tersimpan.")) e.preventDefault(); }}>
      <Button type="submit" variant="secondary" disabled={pending}>{pending ? "Menghapus…" : "Hapus data contoh"}</Button>
      {state?.error ? <p className="text-sm text-danger">{state.error}</p> : null}
    </form>
  );
}
