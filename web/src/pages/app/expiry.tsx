import { useState } from "react";
import { useSearchParams } from "react-router";
import { WithPage, useTitle } from "@/runtime/page";
import { callAction } from "@/runtime/actions";
import { ActionForm } from "@/components/action-form";
import { Badge, Button, Card, Empty, PageHeader, StatCard } from "@/components/ui";
import { Icon } from "@/components/icons";
import { ProductPicker, type PickProduct } from "@/components/product-picker";
import { formatRupiah } from "@/lib/format";

type Row = { id: string; productName: string; unit: string; batchNo: string; expiresAt: string | null; daysLeft: number | null; expired: boolean; qty: number; value: number };
type Data = { items: Row[]; summary: { expired: number; expiredValue: number; soon: number; soonValue: number }; filter: string; products: PickProduct[] };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const addBatch = (...args: any[]): Promise<any> => callAction("batches.add", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const disposeBatch = (...args: any[]): Promise<any> => callAction("batches.dispose", args);

function AddBatchForm({ products }: { products: PickProduct[] }) {
  const [pid, setPid] = useState("");
  const input = "w-full rounded-md border border-line bg-surface px-2 py-2 text-sm";
  return (
    <details className="mb-4 rounded-md border border-line bg-surface p-3 text-sm">
      <summary className="cursor-pointer font-medium">Catat batch untuk stok yang sudah ada di rak</summary>
      <p className="mt-2 text-muted">Untuk stok awal yang belum punya batch. Angka stok tidak berubah. Barang datang baru dicatat di menu Pembelian.</p>
      <ActionForm action={addBatch} className="mt-3 grid gap-2 sm:grid-cols-[2fr_1fr_1fr_1fr_auto] sm:items-end">
        <label><span className="mb-1 block font-medium">Barang</span><ProductPicker products={products} value={pid} onChange={setPid} name="productId" /></label>
        <label><span className="mb-1 block font-medium">No. batch</span><input name="batchNo" maxLength={40} className={input} /></label>
        <label><span className="mb-1 block font-medium">Kedaluwarsa</span><input name="expiresAt" type="date" className={input} /></label>
        <label><span className="mb-1 block font-medium">Jumlah</span><input name="qty" type="number" min={0} step="0.01" required className={input} /></label>
        <Button type="submit">Catat</Button>
      </ActionForm>
    </details>
  );
}

export default function ExpiryPage() {
  useTitle("Kedaluwarsa");
  const [sp, setSp] = useSearchParams();
  const filter = sp.get("filter") ?? "";
  const q = sp.get("q") ?? "";
  const tab = (v: string, label: string) => (
    <button type="button" onClick={() => setSp(v ? { filter: v } : {})} className={`rounded-full border px-3 py-1.5 text-sm font-semibold ${filter === v ? "border-brand bg-brand text-brand-ink" : "border-line hover:border-brand/50"}`}>{label}</button>
  );
  return (
    <WithPage<Data> name="expiry" query={`filter=${encodeURIComponent(filter)}&q=${encodeURIComponent(q)}`}>
      {({ items, summary, products }) => (
        <>
          <PageHeader title="Kedaluwarsa & batch" subtitle="Yang paling dulu kedaluwarsa terjual lebih dulu. Batch kedaluwarsa tidak ikut terjual." />
          <div className="mb-5 grid max-w-3xl gap-4 sm:grid-cols-2">
            <StatCard tone={summary.expired > 0 ? "coral" : "white"} label="Sudah kedaluwarsa" value={`${summary.expired} batch`} hint={summary.expired > 0 ? `nilai modal ${formatRupiah(summary.expiredValue)}` : "tidak ada"} icon={<Icon name="alert" />} />
            <StatCard tone={summary.soon > 0 ? "yellow" : "white"} label="Kedaluwarsa dalam 90 hari" value={`${summary.soon} batch`} hint={`nilai modal ${formatRupiah(summary.soonValue)}`} icon={<Icon name="expiry" />} />
          </div>
          <AddBatchForm products={products} />
          <div className="mb-4 flex flex-wrap items-center gap-2">
            {tab("", "Semua batch")}
            {tab("expired", "Sudah kedaluwarsa")}
            {tab("30", "≤ 30 hari")}
            {tab("90", "≤ 90 hari")}
            <form className="ml-auto" onSubmit={(e) => { e.preventDefault(); const v = String(new FormData(e.currentTarget).get("q") ?? "").trim(); setSp({ ...(filter ? { filter } : {}), ...(v ? { q: v } : {}) }); }}>
              <input name="q" defaultValue={q} placeholder="Cari barang / batch" aria-label="Cari batch" className="rounded-md border border-line bg-surface px-3 py-2 text-sm" />
            </form>
          </div>
          {items.length === 0 ? (
            <Card><Empty title="Tidak ada batch">Batch dibuat saat mencatat pembelian dengan nomor batch atau tanggal kedaluwarsa.</Empty></Card>
          ) : (
            <Card className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="border-b border-line text-left text-muted">
                  <tr><th className="px-4 py-3 font-medium">Barang</th><th className="px-4 py-3 font-medium">Batch</th><th className="px-4 py-3 font-medium">Kedaluwarsa</th><th className="px-4 py-3 text-right font-medium">Sisa</th><th className="px-4 py-3 text-right font-medium">Nilai modal</th><th className="px-4 py-3" /></tr>
                </thead>
                <tbody>
                  {items.map((b) => (
                    <tr key={b.id} className="border-b border-line align-top last:border-0">
                      <td className="px-4 py-3 font-medium">{b.productName}</td>
                      <td className="px-4 py-3">{b.batchNo || "-"}</td>
                      <td className="px-4 py-3">
                        {b.expiresAt ?? "-"}{" "}
                        {b.expired ? <Badge tone="red">kedaluwarsa</Badge> : b.daysLeft !== null && b.daysLeft <= 90 ? <Badge tone={b.daysLeft <= 30 ? "red" : "gray"}>{b.daysLeft} hari lagi</Badge> : null}
                      </td>
                      <td className="px-4 py-3 text-right">{b.qty} {b.unit}</td>
                      <td className="px-4 py-3 text-right">{formatRupiah(b.value)}</td>
                      <td className="px-4 py-3">
                        <details>
                          <summary className="cursor-pointer text-danger">Keluarkan</summary>
                          <ActionForm action={disposeBatch} className="mt-2 space-y-2">
                            <input type="hidden" name="batchId" value={b.id} />
                            <input name="reason" maxLength={100} defaultValue={b.expired ? "Kedaluwarsa" : ""} placeholder="Alasan (kedaluwarsa, rusak, retur pemasok)" aria-label="Alasan" className="w-56 rounded-md border border-line bg-surface px-2 py-1.5 text-sm" />
                            <Button type="submit" variant="danger">Keluarkan {b.qty} {b.unit} dari stok</Button>
                          </ActionForm>
                        </details>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </Card>
          )}
        </>
      )}
    </WithPage>
  );
}
