import { useSearchParams } from "react-router";
import { WithPage, useTitle, d } from "@/runtime/page";
import Link from "next/link";
import { startOfWibDay } from "@/lib/report-range";
import { can } from "@/lib/roles";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { Card, Empty, PageHeader, Badge, type Tone } from "@/components/ui";
import { SalesExport } from "@/components/export-panel";

const METHOD_TONE: Record<string, Tone> = { CASH: "green", QRIS: "yellow", CARD: "blue", TRANSFER: "purple" };

const METHOD_LABEL: Record<string, string> = { CASH: "Tunai", QRIS: "QRIS", CARD: "Kartu", TRANSFER: "Transfer" };

const field = "rounded-md border border-line bg-surface px-3 py-2 text-sm";
const ymdRe = /^\d{4}-\d{2}-\d{2}$/;

export default function SalesPage() {
  useTitle("Penjualan");
  const [sp] = useSearchParams();
  return (
    <WithPage<{ rows: { id: string; number: string; total: number; method: string; status: string; createdAt: string; cashier: string; customer: string | null }[] }> name="sales">
      {(data) => {
  const from = ymdRe.test(sp.get("from") ?? "") ? sp.get("from")! : "";
  const to = ymdRe.test(sp.get("to") ?? "") ? sp.get("to")! : "";
  const method = (sp.get("method") ?? "") in METHOD_LABEL ? sp.get("method")! : "";
  const status = sp.get("status") === "PAID" || sp.get("status") === "VOID" ? sp.get("status")! : "";
  const q = (sp.get("q") ?? "").replace(/[%_]/g, "").trim().slice(0, 40);
  const filtered = !!(from || to || method || status || q);
  const rows = data.rows.map((r) => ({ ...r, createdAt: d(r.createdAt) }));

  return (
    <>
      <PageHeader title="Penjualan">
        <SalesExport />
      </PageHeader>
      <Card className="mb-4">
        <form method="get" className="grid gap-3 p-4 sm:grid-cols-3 lg:grid-cols-6">
          <label className="text-sm">
            <span className="mb-1 block font-medium">Dari</span>
            <input type="date" name="from" defaultValue={from} className={`w-full ${field}`} />
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">Sampai</span>
            <input type="date" name="to" defaultValue={to} className={`w-full ${field}`} />
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">Metode</span>
            <select name="method" defaultValue={method} className={`w-full ${field}`}>
              <option value="">Semua</option>
              {Object.entries(METHOD_LABEL).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">Status</span>
            <select name="status" defaultValue={status} className={`w-full ${field}`}>
              <option value="">Semua</option>
              <option value="PAID">Lunas</option>
              <option value="VOID">Dibatalkan</option>
            </select>
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">No. struk</span>
            <input name="q" defaultValue={q} placeholder="INV-…" className={`w-full ${field}`} />
          </label>
          <div className="flex items-end gap-2">
            <button type="submit" className="rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink">
              Cari
            </button>
            {filtered ? (
              <Link href="/sales" className="px-2 py-2 text-sm text-muted underline">
                Reset
              </Link>
            ) : null}
          </div>
        </form>
        <p className="px-4 pb-3 text-xs text-muted">
          Menampilkan {rows.length === 200 ? "200 transaksi terbaru" : `${rows.length} transaksi`}
          {filtered ? " sesuai filter" : ""}. Ringkasan per hari, bulan, atau tahun ada di menu Laporan.
        </p>
      </Card>
      <Card className="overflow-x-auto">
        {rows.length === 0 ? (
          <Empty title={filtered ? "Tidak ada transaksi yang cocok" : "Belum ada transaksi"}>{filtered ? "Ubah atau reset filter." : "Transaksi dari halaman Kasir akan muncul di sini."}</Empty>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-line text-left text-muted">
                <th className="px-4 py-3 font-medium">Struk</th>
                <th className="px-4 py-3 font-medium">Waktu</th>
                <th className="px-4 py-3 font-medium">Kasir</th>
                <th className="px-4 py-3 font-medium">Metode</th>
                <th className="px-4 py-3 text-right font-medium">Total</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((s) => (
                <tr key={s.id} className="border-b border-line last:border-0">
                  <td className="px-4 py-3">
                    <Link href={`/sales/${s.id}`} className="font-medium text-brand underline">
                      {s.number}
                    </Link>
                    {s.status === "VOID" ? (
                      <span className="ml-2 rounded-full bg-danger-soft px-2.5 py-0.5 text-xs font-semibold text-danger">Dibatalkan</span>
                    ) : null}
                    {s.customer ? <p className="text-xs text-muted">{s.customer}</p> : null}
                  </td>
                  <td className="px-4 py-3 text-muted">{formatDateTime(s.createdAt)}</td>
                  <td className="px-4 py-3">{s.cashier}</td>
                  <td className="px-4 py-3"><Badge tone={METHOD_TONE[s.method] ?? "gray"}>{METHOD_LABEL[s.method] ?? s.method}</Badge></td>
                  <td className={`px-4 py-3 text-right font-semibold ${s.status === "VOID" ? "text-muted line-through" : ""}`}>
                    {formatRupiah(s.total)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </>
  );
      }}
    </WithPage>
  );
}
