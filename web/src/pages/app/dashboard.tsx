import Link from "next/link";
import { formatRupiah } from "@/lib/format";
import { Card, Empty, PageHeader, StatCard } from "@/components/ui";
import { BetaCard, type BetaStatus } from "@/components/beta-card";
import { Icon } from "@/components/icons";
import { BUSINESS_TYPE_INFO, type BusinessType } from "@/lib/business-types";
import { QueueDashboard, type QueueDashboardData } from "@/components/queue-dashboard";
import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";

// Padanan app/(app)/dashboard/page.tsx.
const METHOD_LABEL: Record<string, string> = { CASH: "Tunai", QRIS: "QRIS", CARD: "Kartu", TRANSFER: "Transfer", TEMPO: "Tempo (piutang)" };
const METHOD_COLOR: Record<string, string> = { CASH: "bg-brand", QRIS: "bg-tag", CARD: "bg-[#3d6fd8]", TRANSFER: "bg-[#8a5cd1]" };

type Summary = {
  today: { revenue: number; returns?: number; netRevenue?: number; count: number; grossProfit: number; netProfit: number };
  lowStock: number;
  last7Days: { day: string; total: number }[];
  topProducts: { name: string; qty: number; revenue: number }[];
  paymentMethods: { method: string; total: number }[];
  highlights: { key: string; label: string; value: string; hint?: string; tone: "green" | "yellow" | "blue" | "purple" | "coral" | "white"; href?: string }[];
};
type Attention = Summary["highlights"];
type Data = ({ queueOnly: false; summary: Summary; unread: number; hour: number; attention?: Attention; beta?: BetaStatus | null }) | ({ queueOnly: true } & QueueDashboardData);

export default function DashboardPage() {
  useTitle("Dashboard");
  const user = useUser();
  return <WithPage<Data> name="dashboard">{(data) => (data.queueOnly ? <QueueDashboard user={user} data={data} /> : <Dashboard data={data} />)}</WithPage>;
}

function Dashboard({ data }: { data: { summary: Summary; unread: number; hour: number; attention?: Attention; beta?: BetaStatus | null } }) {
  const user = useUser();
  const summary = data.summary;
  const { lowStock } = summary;
  const todayRevenue = summary.today.revenue;
  const todayReturns = summary.today.returns ?? 0;
  const todayNet = summary.today.netRevenue ?? todayRevenue - todayReturns;
  const todayCount = summary.today.count;
  const todayProfit = summary.today.grossProfit;
  const todayNetProfit = summary.today.netProfit;
  const perDay = summary.last7Days;
  const maxDay = Math.max(...perDay.map((d) => d.total), 1);
  const top = summary.topProducts.map((r) => [r.name, { qty: r.qty, revenue: r.revenue }] as const);
  const byMethod = new Map(summary.paymentMethods.map((r) => [r.method, r.total] as const));

  const showProfit = user.role !== "CASHIER";
  const highlights = summary.highlights ?? [];
  const attention = data.attention ?? [];
  const notifications = { length: data.unread };
  const hour = data.hour;
  const greeting = hour < 11 ? "Selamat pagi" : hour < 15 ? "Selamat siang" : hour < 18 ? "Selamat sore" : "Selamat malam";
  const weekTotal = perDay.reduce((s, d) => s + d.total, 0);
  const methodTotal = [...byMethod.values()].reduce((s, v) => s + v, 0) || 1;
  const maxTop = Math.max(...top.map(([, v]) => v.revenue), 1);
  const dayName = (day: string) => new Intl.DateTimeFormat("id-ID", { weekday: "short", timeZone: "UTC" }).format(new Date(`${day}T00:00:00Z`));

  return (
    <>
      <PageHeader title="Dashboard" subtitle={`${greeting}, ${shortName(user.name)}. Ini ringkasan ${user.tenantName} hari ini.`}>
        <Link href="/pos" className="inline-flex items-center gap-2 rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink shadow-sm shadow-brand/30 hover:bg-brand/90">
          <Icon name="pos" className="size-4" /> Buka kasir
        </Link>
        <Link href="/reports" className="inline-flex items-center gap-2 rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold hover:border-brand">
          <Icon name="reports" className="size-4" /> Laporan
        </Link>
      </PageHeader>
      {notifications.length ? (
        <Link href="/notifications" className="mb-5 flex items-center gap-3 rounded-2xl border border-[#c9d8f7] bg-[#eef3fd] px-4 py-3 text-sm hover:border-[#3d6fd8]">
          <span className="grid size-9 place-items-center rounded-xl bg-[#3d6fd8] text-white"><Icon name="notifications" className="size-4" /></span>
          <span className="flex-1"><b>Ada {notifications.length} notifikasi baru</b><span className="block text-muted">Pesan dari pengelola platform.</span></span>
          <span className="font-semibold text-[#23468f]">Lihat →</span>
        </Link>
      ) : null}

      <div className={`grid gap-4 sm:grid-cols-2 ${showProfit ? "lg:grid-cols-3 xl:grid-cols-5" : "lg:grid-cols-3"}`}>
        <StatCard tone="green" label="Omzet bersih hari ini" value={formatRupiah(todayNet)} icon={<Icon name="money" />} hint={todayReturns ? `omzet ${formatRupiah(todayRevenue)} − retur ${formatRupiah(todayReturns)}` : `7 hari: ${formatRupiah(weekTotal)}`} />
        <StatCard tone="yellow" label="Transaksi hari ini" value={todayCount} icon={<Icon name="receipt" />} hint={todayCount ? `rata-rata ${formatRupiah(Math.round(todayRevenue / todayCount))}` : "belum ada transaksi"} />
        {showProfit ? <StatCard tone="blue" label="Laba kotor hari ini" value={formatRupiah(todayProfit)} icon={<Icon name="trend" />} hint="omzet bersih dikurangi modal" /> : null}
        {showProfit ? <StatCard tone="purple" label="Laba bersih sederhana" value={formatRupiah(todayNetProfit)} icon={<Icon name="wallet" />} hint="setelah biaya operasional" /> : null}
        <StatCard tone={lowStock > 0 ? "coral" : "white"} label="Stok menipis" value={lowStock} icon={<Icon name="alert" />} hint={lowStock > 0 ? undefined : "semua stok aman"}>
          {lowStock > 0 ? <Link href="/stock" className="inline-flex rounded-full bg-white/20 px-3 py-1 text-xs font-semibold hover:bg-white/30">Lihat produk →</Link> : null}
        </StatCard>
      </div>

      {attention.length ? (
        <section className="mt-6" data-testid="attention">
          <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.14em] text-muted">Perlu perhatian</h2>
          <div className={`grid gap-4 sm:grid-cols-2 ${attention.length >= 3 ? "lg:grid-cols-4" : ""}`}>
            {attention.map((h) => (
              <StatCard key={h.key} tone={h.tone} label={h.label} value={h.value} hint={h.hint}>
                {h.href ? <Link href={h.href} className={`inline-flex rounded-full px-3 py-1 text-xs font-semibold ${h.tone === "white" || h.tone === "yellow" ? "bg-ink/10 hover:bg-ink/15" : "bg-white/20 hover:bg-white/30"}`}>Buka →</Link> : null}
              </StatCard>
            ))}
          </div>
        </section>
      ) : null}

      {data.beta ? <BetaCard beta={data.beta} /> : null}

      {highlights.length ? (
        <section className="mt-6">
          <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.14em] text-muted">Khusus {BUSINESS_TYPE_INFO[user.businessType as BusinessType]?.label ?? "usaha kamu"}</h2>
          <div className={`grid gap-4 sm:grid-cols-2 ${highlights.length >= 3 ? "lg:grid-cols-3" : ""}`}>
            {highlights.map((h) => (
              <StatCard key={h.key} tone={h.tone} label={h.label} value={h.value} hint={h.hint}>
                {h.href ? <Link href={h.href} className={`inline-flex rounded-full px-3 py-1 text-xs font-semibold ${h.tone === "white" || h.tone === "yellow" ? "bg-ink/10 hover:bg-ink/15" : "bg-white/20 hover:bg-white/30"}`}>Lihat →</Link> : null}
              </StatCard>
            ))}
          </div>
        </section>
      ) : null}

      <div className="mt-6 grid gap-6 lg:grid-cols-5">
        <Card className="p-5 lg:col-span-3">
          <div className="flex items-baseline justify-between">
            <h2 className="font-bold">Omzet bersih 7 hari terakhir</h2>
            <span className="text-sm text-muted">total {formatRupiah(weekTotal)}</span>
          </div>
          <div className="mt-6 flex h-52 items-end gap-2 sm:gap-3" role="list" aria-label="Grafik penjualan 7 hari">
            {perDay.map((d, i) => {
              const today = i === perDay.length - 1;
              const pct = (d.total / maxDay) * 100;
              return (
                <div key={d.day} role="listitem" className="group flex h-full flex-1 flex-col items-center justify-end gap-2" title={`${d.day}: ${formatRupiah(d.total)}`}>
                  <span className={`text-[11px] font-semibold ${today ? "text-brand" : "text-muted opacity-0 group-hover:opacity-100"}`}>{d.total ? formatRupiah(d.total).replace("Rp ", "") : "0"}</span>
                  <span className="flex w-full flex-1 items-end rounded-xl bg-paper">
                    <span
                      className={`block w-full rounded-xl transition-all ${today ? "bg-gradient-to-t from-[#f2b705] to-[#ffd84d]" : "bg-gradient-to-t from-brand to-[#4d94ff] group-hover:from-[#0052cc]"}`}
                      style={{ height: `${Math.max(pct, d.total ? 4 : 0)}%` }}
                    />
                  </span>
                  <span className={`text-xs ${today ? "font-bold text-ink" : "text-muted"}`}>{today ? "Hari ini" : dayName(d.day)}</span>
                </div>
              );
            })}
          </div>
        </Card>

        <Card className="p-5 lg:col-span-2">
          <h2 className="font-bold">Metode pembayaran <span className="font-normal text-muted">(30 hari)</span></h2>
          {byMethod.size === 0 ? (
            <Empty title="Belum ada penjualan" />
          ) : (
            <>
              <div className="mt-5 flex h-3 overflow-hidden rounded-full bg-paper">
                {[...byMethod.entries()].map(([m, total]) => (
                  <span key={m} className={METHOD_COLOR[m] ?? "bg-muted"} style={{ width: `${(total / methodTotal) * 100}%` }} />
                ))}
              </div>
              <ul className="mt-5 space-y-3">
                {[...byMethod.entries()].map(([m, total]) => (
                  <li key={m} className="flex items-center gap-3 text-sm">
                    <span className={`size-3 rounded-full ${METHOD_COLOR[m] ?? "bg-muted"}`} />
                    <span className="flex-1 font-medium">{METHOD_LABEL[m] ?? m}</span>
                    <span className="text-muted">{Math.round((total / methodTotal) * 100)}%</span>
                    <span className="w-28 text-right font-semibold">{formatRupiah(total)}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </Card>

        <Card className="lg:col-span-5">
          <h2 className="border-b border-line px-5 py-4 font-bold">Produk terlaris <span className="font-normal text-muted">(30 hari)</span></h2>
          {top.length === 0 ? (
            <Empty title="Belum ada penjualan" />
          ) : (
            <ol className="grid gap-x-8 px-5 py-2 md:grid-cols-2">
              {top.map(([name, v], i) => (
                <li key={name} className="flex items-center gap-3 border-b border-line/70 py-3 text-sm last:border-0 md:[&:nth-last-child(2)]:border-0">
                  <span className={`grid size-8 shrink-0 place-items-center rounded-xl text-sm font-black ${i === 0 ? "bg-tag text-ink" : i < 3 ? "bg-brand text-brand-ink" : "bg-paper text-muted"}`}>{i + 1}</span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-semibold">{name}</span>
                    <span className="mt-1 block h-1.5 rounded-full bg-paper">
                      <span className="block h-1.5 rounded-full bg-brand/70" style={{ width: `${(v.revenue / maxTop) * 100}%` }} />
                    </span>
                  </span>
                  <span className="shrink-0 text-right">
                    <span className="block font-semibold">{formatRupiah(v.revenue)}</span>
                    <span className="block text-xs text-muted">{v.qty} terjual</span>
                  </span>
                </li>
              ))}
            </ol>
          )}
        </Card>
      </div>
    </>
  );
}


/** Nama sapaan: kata pertama, atau dua kata bila kata pertama gelar (mis. "dr. Rina"). */
function shortName(name: string) {
  const [a, b] = name.trim().split(/\s+/);
  return a?.endsWith(".") && b ? `${a} ${b}` : (a ?? name);
}
