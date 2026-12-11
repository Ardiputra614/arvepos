import { useParams } from "react-router";
import Link from "next/link";
import { WithPage, d, useTitle } from "@/runtime/page";
import { callAction } from "@/runtime/actions";
import { ActionForm } from "@/components/action-form";
import { Badge, Button, Card, PageHeader } from "@/components/ui";
import { formatRupiah } from "@/lib/format";
import { PayablePayForm } from "./purchases";

type Item = { id: string; name: string; qty: number; unitCost: number; subtotal: number; batchNo: string | null; expiresAt: string | null; unit: string | null };
type Pay = { id: string; amount: number; method: string; note: string | null; userName: string; createdAt: string };
type Data = { purchase: { id: string; number: string; invoiceNo: string | null; supplierName: string; total: number; paid: number; dueAmount: number; dueAt: string | null; overdue: boolean; status: string; note: string | null; createdAt: string }; items: Item[]; payments: Pay[] };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const voidPurchase = (...args: any[]): Promise<any> => callAction("purchases.void", args);
const day = (v: string) => new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric", timeZone: "Asia/Jakarta" }).format(d(v));
const dayTime = (v: string) => new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" }).format(d(v));

export default function PurchasePage() {
  const { id = "" } = useParams();
  useTitle("Pembelian");
  return (
    <WithPage<Data> name="purchase" query={`id=${encodeURIComponent(id)}`}>
      {({ purchase: p, items, payments }) => (
        <>
          <PageHeader title={`Pembelian ${p.number}`} subtitle={<Link href="/purchases" className="underline">← Semua pembelian</Link>} />
          <Card className="mb-4 max-w-3xl p-4 text-sm">
            <p className="font-semibold">{p.supplierName} {p.status === "VOID" ? <Badge tone="red">Dibatalkan</Badge> : p.dueAmount > 0 ? <Badge tone={p.overdue ? "red" : "gray"}>Hutang {formatRupiah(p.dueAmount)}</Badge> : <Badge tone="green">Lunas</Badge>}</p>
            <p className="text-muted">{p.createdAt}{p.invoiceNo ? ` · faktur ${p.invoiceNo}` : ""}{p.dueAt && p.dueAmount > 0 ? ` · jatuh tempo ${p.dueAt}` : ""}</p>
            {p.note ? <p className="mt-1">{p.note}</p> : null}
          </Card>
          <Card className="mb-4 max-w-3xl overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="border-b border-line text-left text-muted">
                <tr><th className="px-4 py-3 font-medium">Barang</th><th className="px-4 py-3 text-right font-medium">Jumlah</th><th className="px-4 py-3 text-right font-medium">Harga beli</th><th className="px-4 py-3 font-medium">Batch / kedaluwarsa</th><th className="px-4 py-3 text-right font-medium">Subtotal</th></tr>
              </thead>
              <tbody>
                {items.map((i) => (
                  <tr key={i.id} className="border-b border-line last:border-0">
                    <td className="px-4 py-3 font-medium">{i.name}</td>
                    <td className="px-4 py-3 text-right">{i.qty} {i.unit ?? ""}</td>
                    <td className="px-4 py-3 text-right">{formatRupiah(i.unitCost)}</td>
                    <td className="px-4 py-3">{i.batchNo || "-"}{i.expiresAt ? ` · ${day(i.expiresAt)}` : ""}</td>
                    <td className="px-4 py-3 text-right">{formatRupiah(i.subtotal)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <div className="space-y-1 border-t border-line p-4 text-sm">
              <p className="flex justify-between font-bold"><span>Total</span><span>{formatRupiah(p.total)}</span></p>
              <p className="flex justify-between"><span>Sudah dibayar</span><span>{formatRupiah(p.paid)}</span></p>
              <p className="flex justify-between font-bold"><span>Sisa hutang</span><span>{formatRupiah(p.dueAmount)}</span></p>
            </div>
          </Card>
          {payments.length > 0 ? (
            <Card className="mb-4 max-w-3xl p-4 text-sm">
              <p className="mb-2 font-medium">Riwayat pembayaran</p>
              <ul className="space-y-1">
                {payments.map((x) => (
                  <li key={x.id} className="flex flex-wrap justify-between gap-2"><span>{dayTime(x.createdAt)} · {x.method === "CASH" ? "Tunai" : "Transfer"} · {x.userName}{x.note ? ` · ${x.note}` : ""}</span><span className="font-medium">{formatRupiah(x.amount)}</span></li>
                ))}
              </ul>
            </Card>
          ) : null}
          {p.status !== "VOID" && p.dueAmount > 0 ? <Card className="mb-4 max-w-3xl p-4"><PayablePayForm purchaseId={p.id} due={p.dueAmount} /></Card> : null}
          {p.status !== "VOID" && payments.length === 0 ? (
            <details className="max-w-3xl rounded-md border border-line bg-surface p-3 text-sm">
              <summary className="cursor-pointer font-medium">Batalkan pembelian (salah catat)</summary>
              <ActionForm action={voidPurchase} className="mt-3 space-y-2">
                <input type="hidden" name="purchaseId" value={p.id} />
                <p className="text-muted">Stok dikurangi kembali sebesar jumlah yang dibeli. Tidak bisa bila barangnya sudah terjual. Harga modal tidak dihitung mundur.</p>
                <Button type="submit" variant="danger">Batalkan pembelian ini</Button>
              </ActionForm>
            </details>
          ) : null}
        </>
      )}
    </WithPage>
  );
}
