import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import Link from "next/link";
import { formatRupiah } from "@/lib/format";
import { GROUP_LABEL, PRESETS, resolveGroup, resolveRange, type GroupBy } from "@/lib/report-range";
import { Card, Empty, PageHeader, StatCard } from "@/components/ui";
import { Icon } from "@/components/icons";
const METHOD_LABEL: Record<string, string> = { CASH: "Tunai", QRIS: "QRIS", CARD: "Kartu", TRANSFER: "Transfer" };
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
const field = "rounded-md border border-line bg-surface px-3 py-2 text-sm";

function periodLabel(p: string, g: GroupBy) {
  if (g === "year") return p;
  const [y, m, d] = p.split("-");
  if (g === "month") return `${MONTHS[Number(m) - 1]} ${y}`;
  return `${Number(d)} ${MONTHS[Number(m) - 1]} ${y}`;
}

type Sums = { count: number; subtotal: number; discount: number; tax: number; total: number; returns?: number; cogs: number; grossProfit: number };
type Named = { name: string; count: number; total: number };
type Report = {
  range: { label: string };
  summary: Sums & { averageTicket: number; refunds: number; refundCount: number; netRevenue: number; voidCount: number; voidTotal: number };
  periods: (Sums & { period: string })[];
  deliveryFee?: number;
  byMethod: { method: string; count: number; total: number; channels?: Named[] }[];
  bySource?: Named[];
  byCashier: { cashierId: string; name: string; count: number; total: number }[];
  topProducts: { name: string; qty: number; revenue: number }[];
};
type Data = { range: { preset: string; from: string; to: string; label: string; limited: boolean }; groupBy: GroupBy; method: string | null; cashierId: string | null; users: { id: string; name: string }[]; r: Report; plan: { name: string; reportDays: number } };

export default function ReportsPage() {
  const user = useUser();
  void user;
  useTitle("Laporan penjualan");
  return (
    <WithPage<Data> name="reports">
      {(data) => {
  const { range, groupBy, method, cashierId, users, r, plan } = data;
  const query = new URLSearchParams({ preset: range.preset, from: range.from, to: range.to, group: groupBy, ...(method ? { method } : {}), ...(cashierId ? { cashier: cashierId } : {}) });
  const maxPeriod = Math.max(1, ...r.periods.map((p) => p.total));
  const cards = [
    { label: "Omzet", value: formatRupiah(r.summary.total), note: `${r.summary.count} transaksi${r.deliveryFee ? ` · termasuk ongkir ${formatRupiah(r.deliveryFee)}` : ""}` },
    { label: "Laba kotor", value: formatRupiah(r.summary.grossProfit), note: r.summary.refunds ? `omzet bersih − HPP ${formatRupiah(r.summary.cogs)} (setelah retur)` : `HPP ${formatRupiah(r.summary.cogs)}` },
    { label: "Rata-rata per transaksi", value: formatRupiah(r.summary.averageTicket), note: `Diskon ${formatRupiah(r.summary.discount)}` },
    { label: "Retur", value: formatRupiah(r.summary.refunds), note: `${r.summary.refundCount} retur · omzet bersih ${formatRupiah(r.summary.netRevenue)}` },
    { label: "Pajak", value: formatRupiah(r.summary.tax), note: "" },
    { label: "Transaksi batal", value: String(r.summary.voidCount), note: formatRupiah(r.summary.voidTotal) },
  ];


  return (
    <>
      <PageHeader title="Laporan penjualan">
        <a href={`/api/export/report?${query}`} className="rounded-md border border-line bg-surface px-3 py-2 text-sm font-medium hover:bg-brand-soft">
          Unduh CSV
        </a>
      </PageHeader>

      {range.limited ? (
        <p className="mb-4 rounded-md bg-warn-soft px-3 py-2 text-sm">
          Paket {plan.name} menampilkan laporan {plan.reportDays} hari terakhir (sejak {range.from}). Data lama tetap tersimpan dan bisa diunduh lewat CSV.{" "}
          <a href="/langganan" className="font-semibold text-brand underline">
            Naikkan paket
          </a>{" "}
          untuk riwayat lengkap.
        </p>
      ) : null}

      <Card className="mb-6">
        <form method="get" className="grid gap-3 p-4 sm:grid-cols-3 lg:grid-cols-6">
          <label className="text-sm">
            <span className="mb-1 block font-medium">Periode</span>
            <select name="preset" defaultValue={range.preset} className={`w-full ${field}`}>
              {Object.entries(PRESETS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">Dari</span>
            <input type="date" name="from" defaultValue={range.from} className={`w-full ${field}`} />
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">Sampai</span>
            <input type="date" name="to" defaultValue={range.to} className={`w-full ${field}`} />
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">Kelompokkan</span>
            <select name="group" defaultValue={groupBy} className={`w-full ${field}`}>
              {Object.entries(GROUP_LABEL).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">Kasir</span>
            <select name="cashier" defaultValue={cashierId ?? ""} className={`w-full ${field}`}>
              <option value="">Semua kasir</option>
              {users.map((u) => (
                <option key={u.id} value={u.id}>
                  {u.name}
                </option>
              ))}
            </select>
          </label>
          <label className="text-sm">
            <span className="mb-1 block font-medium">Metode bayar</span>
            <select name="method" defaultValue={method ?? ""} className={`w-full ${field}`}>
              <option value="">Semua metode</option>
              {Object.entries(METHOD_LABEL).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </label>
          <div className="flex flex-wrap items-center gap-3 sm:col-span-3 lg:col-span-6">
            <button type="submit" className="rounded-md bg-brand px-4 py-2 text-sm font-semibold text-brand-ink">
              Tampilkan
            </button>
            <p className="text-xs text-muted">
              Tanggal Dari dan Sampai dipakai jika Periode = Pilih tanggal. Semua tanggal dalam WIB. Menampilkan: <b>{r.range.label}</b>.
            </p>
          </div>
        </form>
      </Card>

      <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-3">
        {cards.map((c, i) => (
          <StatCard key={c.label} tone={(["green", "blue", "yellow", "white", "white", "white"] as const)[i]} label={c.label} value={c.value} hint={c.note || undefined} icon={<Icon name={["money", "trend", "receipt", "sales", "wallet", "alert"][i]} />} />
        ))}
      </div>

      <Card className="mb-6">
        <h2 className="border-b border-line px-4 py-3 font-semibold">{GROUP_LABEL[groupBy]}</h2>
        {r.periods.length === 0 ? (
          <Empty title="Tidak ada penjualan di periode ini" />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-line text-left text-muted">
                  <th className="px-4 py-3 font-medium">Periode</th>
                  <th className="px-4 py-3 text-right font-medium">Transaksi</th>
                  <th className="px-4 py-3 text-right font-medium">Omzet</th>
                  <th className="px-4 py-3 text-right font-medium">Diskon</th>
                  <th className="px-4 py-3 text-right font-medium">Retur</th>
                  <th className="px-4 py-3 text-right font-medium">HPP</th>
                  <th className="px-4 py-3 text-right font-medium">Laba kotor</th>
                  <th className="hidden px-4 py-3 md:table-cell" />
                </tr>
              </thead>
              <tbody>
                {r.periods.map((p) => (
                  <tr key={p.period} className="border-b border-line last:border-0">
                    <td className="px-4 py-3 font-medium">
                      {groupBy === "day" ? (
                        <Link className="underline decoration-line underline-offset-2 hover:text-brand" href={`/sales?from=${p.period}&to=${p.period}`}>
                          {periodLabel(p.period, groupBy)}
                        </Link>
                      ) : (
                        periodLabel(p.period, groupBy)
                      )}
                    </td>
                    <td className="px-4 py-3 text-right tabular-nums">{p.count}</td>
                    <td className="px-4 py-3 text-right tabular-nums">{formatRupiah(p.total)}</td>
                    <td className="px-4 py-3 text-right tabular-nums text-muted">{formatRupiah(p.discount)}</td>
                    <td className="px-4 py-3 text-right tabular-nums text-muted">{p.returns ? `−${formatRupiah(p.returns)}` : formatRupiah(0)}</td>
                    <td className="px-4 py-3 text-right tabular-nums text-muted">{formatRupiah(p.cogs)}</td>
                    <td className="px-4 py-3 text-right tabular-nums">{formatRupiah(p.grossProfit)}</td>
                    <td className="hidden w-40 px-4 py-3 md:table-cell">
                      <span className="block h-2 rounded-sm bg-brand" style={{ width: `${(p.total / maxPeriod) * 100}%` }} />
                    </td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="border-t border-line font-semibold">
                  <td className="px-4 py-3">Total</td>
                  <td className="px-4 py-3 text-right tabular-nums">{r.summary.count}</td>
                  <td className="px-4 py-3 text-right tabular-nums">{formatRupiah(r.summary.total)}</td>
                  <td className="px-4 py-3 text-right tabular-nums">{formatRupiah(r.summary.discount)}</td>
                  <td className="px-4 py-3 text-right tabular-nums">{r.summary.returns ? `−${formatRupiah(r.summary.returns)}` : formatRupiah(0)}</td>
                  <td className="px-4 py-3 text-right tabular-nums">{formatRupiah(r.summary.cogs)}</td>
                  <td className="px-4 py-3 text-right tabular-nums">{formatRupiah(r.summary.grossProfit)}</td>
                  <td className="hidden md:table-cell" />
                </tr>
              </tfoot>
            </table>
          </div>
        )}
      </Card>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card>
          <h2 className="border-b border-line px-4 py-3 font-semibold">Metode bayar</h2>
          {r.byMethod.length === 0 ? (
            <Empty title="Belum ada data" />
          ) : (
            <ul className="divide-y divide-line text-sm">
              {r.byMethod.map((m) => (
                <li key={m.method} className="px-4 py-3">
                  <p className="flex justify-between gap-3">
                    <span>
                      {m.method === "TEMPO" ? "Tempo (piutang)" : METHOD_LABEL[m.method] ?? m.method} <span className="text-muted">· {m.count}</span>
                    </span>
                    <span className="font-medium tabular-nums">{formatRupiah(m.total)}</span>
                  </p>
                  {(m.channels ?? []).map((c) => (
                    <p key={c.name} className="mt-1 flex justify-between gap-3 pl-3 text-xs text-muted">
                      <span>{c.name || "Tidak dicatat"} · {c.count}</span>
                      <span className="tabular-nums">{formatRupiah(c.total)}</span>
                    </p>
                  ))}
                </li>
              ))}
            </ul>
          )}
          {r.bySource?.length ? (
            <>
              <h3 className="border-y border-line px-4 py-2 text-sm font-semibold">Pesanan dari</h3>
              <ul className="divide-y divide-line text-sm" data-testid="report-sources">
                {r.bySource.map((x) => (
                  <li key={x.name} className="flex justify-between gap-3 px-4 py-2.5">
                    <span>{x.name} <span className="text-muted">· {x.count}</span></span>
                    <span className="font-medium tabular-nums">{formatRupiah(x.total)}</span>
                  </li>
                ))}
              </ul>
            </>
          ) : null}
        </Card>
        <Card>
          <h2 className="border-b border-line px-4 py-3 font-semibold">Per kasir</h2>
          {r.byCashier.length === 0 ? (
            <Empty title="Belum ada data" />
          ) : (
            <ul className="divide-y divide-line text-sm">
              {r.byCashier.map((c) => (
                <li key={c.cashierId} className="flex justify-between gap-3 px-4 py-3">
                  <span>
                    {c.name} <span className="text-muted">· {c.count}</span>
                  </span>
                  <span className="font-medium tabular-nums">{formatRupiah(c.total)}</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card>
          <h2 className="border-b border-line px-4 py-3 font-semibold">Produk terlaris</h2>
          {r.topProducts.length === 0 ? (
            <Empty title="Belum ada data" />
          ) : (
            <ul className="divide-y divide-line text-sm">
              {r.topProducts.map((p) => (
                <li key={p.name} className="flex justify-between gap-3 px-4 py-3">
                  <span className="min-w-0 truncate">
                    {p.name} <span className="text-muted">· {p.qty}</span>
                  </span>
                  <span className="font-medium tabular-nums">{formatRupiah(p.revenue)}</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
