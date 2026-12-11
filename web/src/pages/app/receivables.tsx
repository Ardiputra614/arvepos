import { useSearchParams } from "react-router";
import Link from "next/link";
import { WithPage, useTitle } from "@/runtime/page";
import { Badge, Card, Empty, PageHeader, StatCard } from "@/components/ui";
import { Icon } from "@/components/icons";
import { formatRupiah } from "@/lib/format";
import { ReceivablePayForm } from "@/components/receivable-pay";

type Item = { saleId: string; number: string; customerId: string; customerName: string; customerPhone: string | null; total: number; creditAmount: number; dueAmount: number; dueAt: string; createdAt: string; overdue: boolean; daysLeft: number };
type Data = { items: Item[]; summary: { total: number; overdue: number; count: number; overdueCount: number }; status: string; canPay: boolean };

export default function ReceivablesPage() {
  useTitle("Piutang");
  const [sp, setSp] = useSearchParams();
  const status = sp.get("status") ?? "";
  const q = sp.get("q") ?? "";
  const tab = (v: string, label: string) => (
    <button type="button" onClick={() => setSp(v ? { status: v } : {})} className={`rounded-full border px-3 py-1.5 text-sm font-semibold ${status === v ? "border-brand bg-brand text-brand-ink" : "border-line hover:border-brand/50"}`}>
      {label}
    </button>
  );
  return (
    <WithPage<Data> name="receivables" query={`status=${encodeURIComponent(status)}&q=${encodeURIComponent(q)}`}>
      {({ items, summary, canPay }) => (
        <>
          <PageHeader title="Piutang" subtitle="Nota jual tempo yang belum lunas dan pembayarannya." />
          <div className="mb-5 grid max-w-3xl gap-4 sm:grid-cols-2">
            <StatCard tone="green" label="Piutang belum lunas" value={formatRupiah(summary.total)} hint={`${summary.count} nota tempo`} icon={<Icon name="wallet" />} />
            <StatCard tone={summary.overdue > 0 ? "coral" : "white"} label="Lewat jatuh tempo" value={formatRupiah(summary.overdue)} hint={summary.overdue > 0 ? `${summary.overdueCount} nota perlu ditagih` : "tidak ada yang terlambat"} icon={<Icon name="alert" />} />
          </div>
          <div className="mb-4 flex flex-wrap items-center gap-2">
            {tab("", "Belum lunas")}
            {tab("overdue", "Lewat tempo")}
            {tab("paid", "Sudah lunas")}
            <form
              className="ml-auto"
              onSubmit={(e) => {
                e.preventDefault();
                const v = String(new FormData(e.currentTarget).get("q") ?? "").trim();
                setSp({ ...(status ? { status } : {}), ...(v ? { q: v } : {}) });
              }}
            >
              <input name="q" defaultValue={q} placeholder="Cari pelanggan / nomor nota" aria-label="Cari piutang" className="rounded-md border border-line bg-surface px-3 py-2 text-sm" />
            </form>
          </div>
          {items.length === 0 ? (
            <Card>
              <Empty title={status === "paid" ? "Belum ada nota tempo yang lunas" : "Tidak ada piutang"}>Jual tempo dibuat dari Kasir: pilih pelanggan, lalu centang &quot;Jual tempo&quot;.</Empty>
            </Card>
          ) : (
            <ul className="space-y-3">
              {items.map((r) => (
                <li key={r.saleId}>
                  <Card className="p-4">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="min-w-0">
                        <p className="font-semibold">{r.customerName}{r.customerPhone ? <span className="font-normal text-muted"> · {r.customerPhone}</span> : null}</p>
                        <p className="text-sm text-muted">
                          <Link href={`/sales/${r.saleId}`} className="underline">{r.number}</Link> · {r.createdAt} · total {formatRupiah(r.total)}
                        </p>
                        <p className="mt-1 text-sm">
                          Jatuh tempo {r.dueAt}{" "}
                          {r.dueAmount > 0 ? (r.overdue ? <Badge tone="red">lewat {Math.abs(r.daysLeft)} hari</Badge> : <Badge tone="gray">{r.daysLeft} hari lagi</Badge>) : <Badge tone="green">Lunas</Badge>}
                        </p>
                      </div>
                      <div className="text-right">
                        <p className="text-xs text-muted">Sisa piutang</p>
                        <p className="text-xl font-black">{formatRupiah(r.dueAmount)}</p>
                        <p className="text-xs text-muted">dari {formatRupiah(r.creditAmount)}</p>
                      </div>
                    </div>
                    {canPay && r.dueAmount > 0 ? (
                      <div className="mt-3 border-t border-line pt-3">
                        <ReceivablePayForm saleId={r.saleId} due={r.dueAmount} />
                      </div>
                    ) : null}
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
