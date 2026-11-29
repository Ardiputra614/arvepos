import Link from "next/link";
import type { CurrentUser } from "@/lib/auth";
import { Card, PageHeader } from "@/components/ui";
import { Icon } from "@/components/icons";
import { QueueDayChart, QueueHourChart, QueueStats } from "@/components/queue-report-view";

// Dashboard untuk usaha "antrean saja": kondisi antrean sekarang, ringkasan hari ini, dan 7 hari.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type QueueDashboardData = { board: any; today: any; week: any; key: string | null; hour: number };

export function QueueDashboard({ user, data }: { user: CurrentUser; data: QueueDashboardData }) {
  const { board: b, today, week, key, hour } = data;
  const greeting = hour < 11 ? "Selamat pagi" : hour < 15 ? "Selamat siang" : hour < 18 ? "Selamat sore" : "Selamat malam";
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const calling = b.tickets.filter((t: any) => t.status === "DIPANGGIL" || t.status === "DIPROSES");

  return (
    <>
      <PageHeader title="Dashboard" subtitle={`${greeting}, ${shortName(user.name)}. Ini kondisi antrean ${user.tenantName} hari ini.`}>
        <Link href="/queue" className="inline-flex items-center gap-2 rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink shadow-sm shadow-brand/30 hover:bg-brand/90">
          <Icon name="queue" className="size-4" /> Papan antrean
        </Link>
        {key ? (
          <a href={`/antrean/${key}/tv`} target="_blank" rel="noreferrer" className="inline-flex items-center gap-2 rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-surface">
            <Icon name="pos" className="size-4" /> Layar TV
          </a>
        ) : null}
        <a href="/kios-antrean" target="_blank" rel="noreferrer" className="inline-flex items-center gap-2 rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold hover:border-brand">
          <Icon name="kiosk" className="size-4" /> Kios
        </a>
        <Link href="/queue/report" className="inline-flex items-center gap-2 rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold hover:border-brand">
          <Icon name="queue-report" className="size-4" /> Laporan
        </Link>
      </PageHeader>

      {!b.settings.enabled ? (
        <Card className="mb-5 border-tag bg-tag/20 p-5">
          <p className="font-bold">Antrean belum aktif</p>
          <p className="text-sm text-muted">Aktifkan dan atur layanan di Antrean → Pengaturan.</p>
          <Link href="/queue/settings" className="mt-3 inline-flex rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink">Atur antrean</Link>
        </Card>
      ) : null}

      <div className="space-y-5">
        <QueueStats r={today} />

        <div className="grid gap-5 lg:grid-cols-[1.3fr_1fr]">
          <Card className="p-5">
            <div className="mb-3 flex items-baseline justify-between">
              <p className="font-bold">Antrean sekarang</p>
              <p className="text-sm text-muted">{b.stats.waiting} menunggu · {b.stats.inService} dilayani</p>
            </div>
            {b.services.length ? (
              <ul className="space-y-2">
                {b.services.map((v: { name: string; prefix: string; counters: string[]; waiting: number }) => {
                  // eslint-disable-next-line @typescript-eslint/no-explicit-any
                  const now = calling.find((t: any) => t.service === v.name);
                  return (
                    <li key={v.name} className="flex items-center gap-3 rounded-xl border border-line px-3 py-2">
                      <span className="grid size-10 place-items-center rounded-lg bg-tag text-lg font-black">{v.prefix}</span>
                      <span className="flex-1">
                        <b>{v.name}</b>
                        <span className="block text-xs text-muted">{v.counters.join(", ")}</span>
                      </span>
                      <span className="text-right text-sm">
                        <b className="text-lg">{v.waiting}</b> menunggu
                        <span className="block text-xs text-muted">{now ? `dilayani ${now.label}` : "belum ada panggilan"}</span>
                      </span>
                    </li>
                  );
                })}
              </ul>
            ) : (
              <p className="text-sm text-muted">Satu antrean. Tambah layanan (mis. Pendaftaran, Poli Gigi) di pengaturan supaya tiap layanan punya nomor sendiri.</p>
            )}
          </Card>
          <QueueHourChart r={week} />
        </div>
        <QueueDayChart r={week} />
      </div>
    </>
  );
}


/** Nama sapaan: kata pertama, atau dua kata bila kata pertama gelar (mis. "dr. Rina"). */
function shortName(name: string) {
  const [a, b] = name.trim().split(/\s+/);
  return a?.endsWith(".") && b ? `${a} ${b}` : (a ?? name);
}
