import { useState } from "react";
import { useSearchParams } from "react-router";
import Link from "next/link";
import { WithPage, useTitle } from "@/runtime/page";
import { callAction } from "@/runtime/actions";
import { ActionForm } from "@/components/action-form";
import { Badge, Button, Card, Empty, PageHeader, StatCard } from "@/components/ui";
import { Icon } from "@/components/icons";
import { ProductPicker, type PickProduct } from "@/components/product-picker";
import { formatRupiah } from "@/lib/format";

type Row = { id: string; number: string; invoiceNo: string | null; supplierName: string; total: number; paid: number; dueAmount: number; dueAt: string | null; overdue: boolean; daysLeft: number; status: string; createdAt: string };
type Data = { items: Row[]; summary: { total: number; overdue: number; count: number; overdueCount: number }; status: string; products: PickProduct[]; suppliers: { id: string; name: string }[] };
type Line = { key: number; productId: string; qty: string; unitCost: string; batchNo: string; expiresAt: string };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const payPayable = (...args: any[]): Promise<any> => callAction("purchases.pay", args);

export function PayablePayForm({ purchaseId, due }: { purchaseId: string; due: number }) {
  return (
    <ActionForm action={payPayable} className="grid gap-2 text-sm sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-end">
      <input type="hidden" name="purchaseId" value={purchaseId} />
      <label>
        <span className="mb-1 block font-medium">Bayar (Rp)</span>
        <input name="amount" type="number" min={1} max={due} defaultValue={due} required className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm" />
      </label>
      <label>
        <span className="mb-1 block font-medium">Cara</span>
        <select name="method" defaultValue="TRANSFER" className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm">
          <option value="TRANSFER">Transfer</option>
          <option value="CASH">Tunai</option>
        </select>
      </label>
      <label>
        <span className="mb-1 block font-medium">Catatan</span>
        <input name="note" maxLength={100} placeholder="mis. transfer BCA 12 Nov" className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm" />
      </label>
      <Button type="submit">Catat bayar</Button>
      <label className="col-span-full flex items-center gap-2">
        <input type="checkbox" name="fromDrawer" className="size-4 accent-brand" />
        <span>Tunai diambil dari laci kasir (dicatat sebagai kas keluar di shift saya)</span>
      </label>
    </ActionForm>
  );
}

let seq = 1;
const emptyLine = (): Line => ({ key: seq++, productId: "", qty: "", unitCost: "", batchNo: "", expiresAt: "" });

function PurchaseForm({ products, suppliers, onDone }: { products: PickProduct[]; suppliers: { id: string; name: string }[]; onDone: () => void }) {
  const [lines, setLines] = useState<Line[]>([emptyLine()]);
  const [supplierId, setSupplierId] = useState("");
  const [invoiceNo, setInvoiceNo] = useState("");
  const [note, setNote] = useState("");
  const [paid, setPaid] = useState("");
  const [dueDate, setDueDate] = useState("");
  const [updateCost, setUpdateCost] = useState(true);
  const [fromDrawer, setFromDrawer] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string }>();
  const set = (key: number, patch: Partial<Line>) => setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)));
  const filled = lines.filter((l) => l.productId);
  const total = filled.reduce((s, l) => s + Math.round((Number(l.qty) || 0) * (Number(l.unitCost) || 0)), 0);
  const paidNum = paid === "" ? total : Number(paid) || 0;
  const due = Math.max(total - paidNum, 0);

  async function save() {
    setMsg(undefined);
    if (filled.length === 0) return setMsg({ ok: false, text: "Isi minimal satu barang." });
    setBusy(true);
    try {
      const res = (await callAction("purchases.create", [{
        supplierId, invoiceNo, note, paid: paidNum, dueDate, updateCost, fromDrawer,
        items: filled.map((l) => ({ productId: l.productId, qty: Number(l.qty) || 0, unitCost: Number(l.unitCost) || 0, batchNo: l.batchNo, expiresAt: l.expiresAt })),
      }])) as { ok?: string; error?: string };
      if (res?.error) return setMsg({ ok: false, text: res.error });
      setMsg({ ok: true, text: res?.ok ?? "Tersimpan." });
      setLines([emptyLine()]);
      setInvoiceNo(""); setNote(""); setPaid(""); setDueDate(""); setFromDrawer(false);
      onDone();
    } catch (e) {
      setMsg({ ok: false, text: e instanceof Error && e.message ? e.message : "Gagal menyimpan pembelian." });
    } finally {
      setBusy(false);
    }
  }
  const input = "w-full rounded-md border border-line bg-surface px-2 py-2 text-sm";
  return (
    <Card className="mb-6 p-4">
      <h2 className="mb-3 text-base font-bold">Catat barang datang</h2>
      <div className="grid gap-3 text-sm sm:grid-cols-3">
        <label>
          <span className="mb-1 block font-medium">Pemasok</span>
          <select aria-label="Pemasok" value={supplierId} onChange={(e) => setSupplierId(e.target.value)} className={input}>
            <option value="">(tanpa pemasok)</option>
            {suppliers.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
          <span className="mt-1 block text-xs text-muted">Pemasok baru ditambah di menu <Link href="/operations" className="underline">Operasional</Link>.</span>
        </label>
        <label>
          <span className="mb-1 block font-medium">No. faktur pemasok</span>
          <input aria-label="No. faktur" value={invoiceNo} onChange={(e) => setInvoiceNo(e.target.value)} maxLength={60} className={input} />
        </label>
        <label>
          <span className="mb-1 block font-medium">Catatan</span>
          <input aria-label="Catatan pembelian" value={note} onChange={(e) => setNote(e.target.value)} maxLength={200} className={input} />
        </label>
      </div>
      <div className="mt-4 overflow-x-auto">
        <table className="w-full min-w-[720px] text-sm">
          <thead>
            <tr className="text-left text-xs text-muted">
              <th className="pb-1 pr-2 font-medium">Barang</th>
              <th className="w-24 pb-1 pr-2 font-medium">Jumlah</th>
              <th className="w-32 pb-1 pr-2 font-medium">Harga beli / satuan</th>
              <th className="w-28 pb-1 pr-2 font-medium">No. batch</th>
              <th className="w-36 pb-1 pr-2 font-medium">Kedaluwarsa</th>
              <th className="w-28 pb-1 pr-2 text-right font-medium">Subtotal</th>
              <th className="w-8 pb-1" />
            </tr>
          </thead>
          <tbody>
            {lines.map((l, i) => {
              const p = products.find((x) => x.id === l.productId);
              return (
                <tr key={l.key} className="align-top">
                  <td className="pb-2 pr-2">
                    <ProductPicker products={products} value={l.productId} ariaLabel={`Barang baris ${i + 1}`} onChange={(id, picked) => set(l.key, { productId: id, ...(picked && !l.unitCost ? { unitCost: String(picked.cost || "") } : {}) })} />
                    {p ? <span className="text-xs text-muted">stok {p.stock} {p.unit}</span> : null}
                  </td>
                  <td className="pb-2 pr-2"><input aria-label={`Jumlah baris ${i + 1}`} type="number" min={0} step={p?.decimalStock ? "0.01" : "1"} value={l.qty} onChange={(e) => set(l.key, { qty: e.target.value })} className={input} /></td>
                  <td className="pb-2 pr-2"><input aria-label={`Harga beli baris ${i + 1}`} type="number" min={0} value={l.unitCost} onChange={(e) => set(l.key, { unitCost: e.target.value })} className={input} /></td>
                  <td className="pb-2 pr-2"><input aria-label={`Batch baris ${i + 1}`} value={l.batchNo} maxLength={40} onChange={(e) => set(l.key, { batchNo: e.target.value })} className={input} /></td>
                  <td className="pb-2 pr-2"><input aria-label={`Kedaluwarsa baris ${i + 1}`} type="date" value={l.expiresAt} onChange={(e) => set(l.key, { expiresAt: e.target.value })} className={input} /></td>
                  <td className="pb-2 pr-2 pt-2 text-right">{formatRupiah(Math.round((Number(l.qty) || 0) * (Number(l.unitCost) || 0)))}</td>
                  <td className="pb-2 pt-1"><button type="button" aria-label={`Hapus baris ${i + 1}`} onClick={() => setLines((ls) => (ls.length > 1 ? ls.filter((x) => x.key !== l.key) : [emptyLine()]))} className="rounded px-2 py-1 text-muted hover:bg-paper">×</button></td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <Button variant="secondary" onClick={() => setLines((ls) => [...ls, emptyLine()])}>+ Baris</Button>
      <p className="mt-2 text-xs text-muted">Jumlah dan harga beli dalam satuan dasar barang (mis. pcs, bukan dus). Batch dan kedaluwarsa boleh kosong.</p>
      <div className="mt-4 grid gap-3 border-t border-line pt-4 text-sm sm:grid-cols-4 sm:items-end">
        <div>
          <p className="text-muted">Total</p>
          <p className="text-xl font-black">{formatRupiah(total)}</p>
        </div>
        <label>
          <span className="mb-1 block font-medium">Dibayar sekarang (Rp)</span>
          <input aria-label="Dibayar sekarang" type="number" min={0} max={total} value={paid} placeholder={String(total)} onChange={(e) => setPaid(e.target.value)} className={input} />
          <span className="mt-1 block text-xs text-muted">Kosong = lunas. Isi 0 bila semuanya hutang.</span>
        </label>
        <label>
          <span className="mb-1 block font-medium">Jatuh tempo hutang</span>
          <input aria-label="Jatuh tempo hutang" type="date" value={dueDate} disabled={due <= 0} onChange={(e) => setDueDate(e.target.value)} className={input} />
          <span className="mt-1 block text-xs text-muted">Kosong = 30 hari.</span>
        </label>
        <div>
          <p className="text-muted">Menjadi hutang</p>
          <p className={`text-xl font-black ${due > 0 ? "text-danger" : ""}`}>{formatRupiah(due)}</p>
        </div>
      </div>
      <div className="mt-3 space-y-1 text-sm">
        <label className="flex items-center gap-2"><input type="checkbox" checked={updateCost} onChange={(e) => setUpdateCost(e.target.checked)} className="size-4 accent-brand" />Perbarui harga modal barang (rata-rata dengan stok lama)</label>
        <label className="flex items-center gap-2"><input type="checkbox" checked={fromDrawer} disabled={paidNum <= 0} onChange={(e) => setFromDrawer(e.target.checked)} className="size-4 accent-brand" />Pembayaran diambil dari laci kasir (kas keluar di shift saya)</label>
      </div>
      <div className="mt-4 flex flex-wrap items-center gap-3">
        <Button disabled={busy || filled.length === 0} onClick={() => void save()}>{busy ? "Menyimpan…" : "Simpan pembelian"}</Button>
        {msg ? <p role={msg.ok ? "status" : "alert"} className={`text-sm ${msg.ok ? "text-green-700" : "text-red-600"}`}>{msg.text}</p> : null}
      </div>
    </Card>
  );
}

export default function PurchasesPage() {
  useTitle("Pembelian & hutang");
  const [sp, setSp] = useSearchParams();
  const status = sp.get("status") ?? "";
  const q = sp.get("q") ?? "";
  const [rev, setRev] = useState(0);
  const [formOpen, setFormOpen] = useState(false);
  const tab = (v: string, label: string) => (
    <button type="button" onClick={() => setSp(v ? { status: v } : {})} className={`rounded-full border px-3 py-1.5 text-sm font-semibold ${status === v ? "border-brand bg-brand text-brand-ink" : "border-line hover:border-brand/50"}`}>{label}</button>
  );
  return (
    <WithPage<Data> name="purchases" query={`status=${encodeURIComponent(status)}&q=${encodeURIComponent(q)}&r=${rev || ""}`}>
      {({ items, summary, products, suppliers }) => (
        <>
          <PageHeader title="Pembelian & hutang pemasok" subtitle="Catat barang datang, hutang ke pemasok, dan pembayarannya.">
            <Button onClick={() => setFormOpen((v) => !v)}>{formOpen ? "Tutup form" : "+ Catat barang datang"}</Button>
          </PageHeader>
          <div className="mb-5 grid max-w-3xl gap-4 sm:grid-cols-2">
            <StatCard tone="blue" label="Hutang belum lunas" value={formatRupiah(summary.total)} hint={`${summary.count} pembelian`} icon={<Icon name="wallet" />} />
            <StatCard tone={summary.overdue > 0 ? "coral" : "white"} label="Lewat jatuh tempo" value={formatRupiah(summary.overdue)} hint={summary.overdue > 0 ? `${summary.overdueCount} pembelian harus dibayar` : "tidak ada yang terlambat"} icon={<Icon name="alert" />} />
          </div>
          {formOpen || items.length === 0 ? <PurchaseForm products={products} suppliers={suppliers} onDone={() => setRev((n) => n + 1)} /> : null}
          <div className="mb-4 flex flex-wrap items-center gap-2">
            {tab("", "Semua")}
            {tab("due", "Belum lunas")}
            {tab("overdue", "Lewat tempo")}
            {tab("paid", "Lunas")}
            <form className="ml-auto" onSubmit={(e) => { e.preventDefault(); const v = String(new FormData(e.currentTarget).get("q") ?? "").trim(); setSp({ ...(status ? { status } : {}), ...(v ? { q: v } : {}) }); }}>
              <input name="q" defaultValue={q} placeholder="Cari pemasok / nomor / faktur" aria-label="Cari pembelian" className="rounded-md border border-line bg-surface px-3 py-2 text-sm" />
            </form>
          </div>
          {items.length === 0 ? (
            <Card><Empty title="Belum ada pembelian">Catat barang datang di form di atas. Stok bertambah otomatis.</Empty></Card>
          ) : (
            <ul className="space-y-3">
              {items.map((r) => (
                <li key={r.id}>
                  <Card className="p-4">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="min-w-0">
                        <p className="font-semibold">{r.supplierName} {r.status === "VOID" ? <Badge tone="red">Dibatalkan</Badge> : null}</p>
                        <p className="text-sm text-muted"><Link href={`/purchases/${r.id}`} className="underline">{r.number}</Link>{r.invoiceNo ? ` · faktur ${r.invoiceNo}` : ""} · {r.createdAt} · total {formatRupiah(r.total)}</p>
                        {r.status !== "VOID" ? (
                          <p className="mt-1 text-sm">
                            {r.dueAmount > 0 ? <>Jatuh tempo {r.dueAt} {r.overdue ? <Badge tone="red">lewat {Math.abs(r.daysLeft)} hari</Badge> : <Badge tone="gray">{r.daysLeft} hari lagi</Badge>}</> : <Badge tone="green">Lunas</Badge>}
                          </p>
                        ) : null}
                      </div>
                      {r.status !== "VOID" ? (
                        <div className="text-right">
                          <p className="text-xs text-muted">Sisa hutang</p>
                          <p className="text-xl font-black">{formatRupiah(r.dueAmount)}</p>
                        </div>
                      ) : null}
                    </div>
                    {r.status !== "VOID" && r.dueAmount > 0 ? <div className="mt-3 border-t border-line pt-3"><PayablePayForm purchaseId={r.id} due={r.dueAmount} /></div> : null}
                  </Card>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </WithPage>
  );
}
