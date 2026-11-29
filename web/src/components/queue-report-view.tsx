import { Card, StatCard } from "@/components/ui";
import { Icon } from "@/components/icons";
import type { QueueReport } from "@/lib/queue-report";

// Tampilan laporan antrean (dipakai halaman Laporan antrean dan dashboard usaha antrean).

const mins = (m: number | null) => (m === null ? "-" : m < 60 ? `${m} mnt` : `${Math.floor(m / 60)} j ${m % 60} m`);
const pct = (a: number, b: number) => (b ? `${Math.round((a / b) * 100)}%` : "-");
const dayName = (day: string) => new Intl.DateTimeFormat("id-ID", { weekday: "short", day: "numeric", timeZone: "UTC" }).format(new Date(`${day}T00:00:00Z`));

export function QueueStats({ r }: { r: QueueReport }) {
  const s = r.summary;
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard tone="green" label="Nomor diambil" value={s.total} icon={<Icon name="queue" />} hint={`${s.served} dilayani · ${pct(s.served, s.total)}`} />
      <StatCard tone="yellow" label="Rata-rata menunggu" value={mins(s.avgWait)} icon={<Icon name="shift" />} hint={s.maxWait !== null ? `terlama ${mins(s.maxWait)}` : "belum ada data"} />
      <StatCard tone="blue" label="Rata-rata dilayani" value={mins(s.avgService)} icon={<Icon name="notifications" />} hint="dari dipanggil sampai selesai" />
      <StatCard tone="white" label="Tidak datang" value={s.skipped} icon={<Icon name="audit" />} hint={`${pct(s.skipped, s.total)} · batal ${s.cancelled} · online ${s.online}`} />
    </div>
  );
}

export function QueueDayChart({ r }: { r: QueueReport }) {
  const max = Math.max(...r.byDay.map((d) => d.total), 1);
  return (
    <Card className="p-5">
      <p className="mb-4 font-bold">Nomor per hari</p>
      <div className="flex h-44 items-end gap-1.5 overflow-x-auto">
        {r.byDay.map((d) => (
          <div key={d.day} className="flex min-w-8 flex-1 flex-col items-center gap-1" title={`${d.day}: ${d.total} nomor, rata-rata tunggu ${mins(d.avgWait)}`}>
            <span className="text-[11px] font-semibold text-muted">{d.total || ""}</span>
            <div className="w-full rounded-t-lg bg-gradient-to-t from-brand to-[#2fa57f]" style={{ height: `${Math.max(3, (d.total / max) * 120)}px`, opacity: d.total ? 1 : 0.25 }} />
            <span className="whitespace-nowrap text-[11px] text-muted">{dayName(d.day)}</span>
          </div>
        ))}
      </div>
    </Card>
  );
}

export function QueueHourChart({ r }: { r: QueueReport }) {
  const hours = r.byHour.filter((h) => h.hour >= 6 && h.hour <= 22);
  const max = Math.max(...hours.map((h) => h.count), 1);
  const peak = [...r.byHour].sort((a, b) => b.count - a.count)[0];
  return (
    <Card className="p-5">
      <div className="mb-4 flex items-baseline justify-between gap-2">
        <p className="font-bold">Jam ramai</p>
        {peak?.count ? <p className="text-sm text-muted">Paling ramai pukul {String(peak.hour).padStart(2, "0")}.00</p> : null}
      </div>
      <div className="flex h-36 items-end gap-1">
        {hours.map((h) => (
          <div key={h.hour} className="flex flex-1 flex-col items-center gap-1" title={`${h.hour}.00: ${h.count} nomor`}>
            <div className={`w-full rounded-t ${h.count === peak?.count && h.count ? "bg-tag" : "bg-brand/70"}`} style={{ height: `${Math.max(2, (h.count / max) * 110)}px`, opacity: h.count ? 1 : 0.25 }} />
            <span className="text-[10px] text-muted">{h.hour}</span>
          </div>
        ))}
      </div>
    </Card>
  );
}

export function QueueTable({ title, rows, nameLabel }: { title: string; rows: QueueReport["byService"]; nameLabel: string }) {
  if (!rows.length) return null;
  return (
    <Card className="overflow-x-auto p-0">
      <p className="px-5 pt-4 font-bold">{title}</p>
      <table className="mt-2 w-full min-w-[480px] text-sm">
        <thead>
          <tr className="text-left text-xs text-muted">
            <th className="px-5 py-2 font-semibold">{nameLabel}</th>
            <th className="px-3 py-2 text-right font-semibold">Nomor</th>
            <th className="px-3 py-2 text-right font-semibold">Dilayani</th>
            <th className="px-3 py-2 text-right font-semibold">Tunggu</th>
            <th className="px-5 py-2 text-right font-semibold">Layanan</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((x) => (
            <tr key={x.name} className="border-t border-line">
              <td className="px-5 py-2 font-medium">{x.name}</td>
              <td className="px-3 py-2 text-right tabular-nums">{x.total}</td>
              <td className="px-3 py-2 text-right tabular-nums">{x.served}</td>
              <td className="px-3 py-2 text-right tabular-nums">{mins(x.avgWait)}</td>
              <td className="px-5 py-2 text-right tabular-nums">{mins(x.avgService)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  );
}

export function QueueLongest({ r }: { r: QueueReport }) {
  if (!r.longest.length) return null;
  return (
    <Card className="p-5">
      <p className="mb-3 font-bold">Menunggu paling lama</p>
      <ul className="divide-y divide-line text-sm">
        {r.longest.map((t) => (
          <li key={t.id} className="flex items-center gap-3 py-2">
            <b className="w-16">{t.label}</b>
            <span className="flex-1 text-muted">{[t.service, t.name, t.day].filter(Boolean).join(" · ")}</span>
            <span className="font-semibold">{mins(t.wait)}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}
