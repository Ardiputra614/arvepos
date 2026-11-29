import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import Link from "next/link";
import { can } from "@/lib/roles";
import { PAY_FIRST, QUEUE_STATUSES, estimateMinutes, statusLabel } from "@/lib/queue-shared";
import { PageHeader, StatCard } from "@/components/ui";
import { isQueueOnly } from "@/lib/business-types";
import { Icon } from "@/components/icons";
import { QueueBoard } from "@/components/queue-board";


/* eslint-disable @typescript-eslint/no-explicit-any */
export default function QueuePage() {
  const user = useUser();
  useTitle("Antrean");
  return (
    <WithPage<{ board: any; key: string | null }> name="queue">
      {(data) => {
  const b = data.board;
  const manage = can(user.role as never, "settings.manage");
  const labels = Object.fromEntries(QUEUE_STATUSES.map((s) => [s, statusLabel(b.businessType, s)])) as Record<string, string>;
  const key = data.key;
  if (!b.settings.enabled)
    return (
      <>
        <PageHeader title="Antrean" />
        <div className="max-w-xl rounded-2xl border border-line bg-surface p-6">
          <p className="text-lg font-bold">Antrean belum aktif</p>
          <p className="mt-1 text-sm text-muted">Aktifkan untuk memberi nomor antrean ke pelanggan, memanggil lewat layar TV bersuara, dan memantau pesanan yang sedang dikerjakan.</p>
          {manage ? <Link href="/queue/settings" className="mt-4 inline-flex rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink">Buka pengaturan antrean</Link> : <p className="mt-3 text-sm">Minta Owner atau Admin mengaktifkannya.</p>}
        </div>
      </>
    );

  return (
    <>
      <PageHeader title="Antrean" subtitle={`Hari ini ${b.stats.total} nomor${b.stats.avgWaitMin !== null ? ` · rata-rata menunggu ${b.stats.avgWaitMin} menit` : ""}`}>
        <a href={`/antrean/${key}/tv`} target="_blank" rel="noreferrer" className="inline-flex items-center gap-2 rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-surface">
          <Icon name="pos" className="size-4" /> Layar TV
        </a>
        {b.settings.online ? (
          <a href={`/antrean/${key}`} target="_blank" rel="noreferrer" className="inline-flex items-center gap-2 rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold">
            Halaman ambil nomor
          </a>
        ) : null}
        <a href="/kios-antrean" target="_blank" rel="noreferrer" className="inline-flex items-center gap-2 rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold">
          <Icon name="kiosk" className="size-4" /> Kios
        </a>
        {can(user.role, "dashboard.view") ? (
          <Link href="/queue/report" className="inline-flex items-center gap-2 rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold">
            <Icon name="queue-report" className="size-4" /> Laporan
          </Link>
        ) : null}
        {manage ? (
          <Link href="/queue/settings" className="inline-flex items-center gap-2 rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold">
            <Icon name="settings" className="size-4" /> Pengaturan & QR
          </Link>
        ) : null}
      </PageHeader>

      <div className={`mb-5 grid gap-4 sm:grid-cols-2 ${b.usesReady ? "xl:grid-cols-4" : "xl:grid-cols-3"}`}>
        <StatCard tone="yellow" label="Menunggu" value={b.stats.waiting} icon={<Icon name="shift" />} hint={b.stats.waiting ? `perkiraan ${estimateMinutes(b.stats.waiting, b.stats.avgServiceMin, b.counters.length)} menit untuk yang terakhir` : "antrean kosong"} />
        <StatCard tone="blue" label={`Dipanggil & ${labels.DIPROSES.toLowerCase()}`} value={b.stats.inService} icon={<Icon name="notifications" />} hint={`rata-rata ${b.stats.avgServiceMin} menit per orang`} />
        {b.usesReady ? <StatCard tone="green" label={labels.SIAP} value={b.stats.ready} icon={<Icon name="receipt" />} hint="menunggu diambil" /> : null}
        <StatCard tone="white" label="Selesai hari ini" value={b.stats.served} icon={<Icon name="trend" />} />
      </div>

      <QueueBoard
        businessType={b.businessType}
        tickets={b.tickets}
        counters={b.counters}
        services={b.services}
        staff={b.settings.staff}
        words={b.words}
        usesReady={b.usesReady}
        payFirst={PAY_FIRST.includes(b.businessType) || isQueueOnly(b.businessType)}
        day={b.day}
        labels={labels}
      />
    </>
  );
      }}
    </WithPage>
  );
}
