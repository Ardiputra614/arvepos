import Link from "next/link";
import { useParams, useSearchParams } from "react-router";
import { formatDateTime } from "@/lib/format";
import { statusLabel, ticketLabel, queueWords, QUEUE_FROM_SALES, type QueueSettings } from "@/lib/queue-shared";
import { isQueueOnly } from "@/lib/business-types";
import { PrintButton } from "@/components/print-button";
import { PosterPrint } from "@/components/poster-print";
import { Card, PageHeader } from "@/components/ui";
import { ExportLink } from "@/components/export-panel";
import { QueueDayChart, QueueHourChart, QueueLongest, QueueStats, QueueTable } from "@/components/queue-report-view";
import { QueueSettingsForm, ResetKeyButton } from "@/components/queue-settings-form";
import type { QueueReport } from "@/lib/queue-report";
import { WithPage, useTitle, d } from "@/runtime/page";
import { useQr } from "@/runtime/qr";

// Padanan app/(app)/queue/{[id]/print,poster,report,settings}.
/* eslint-disable @typescript-eslint/no-explicit-any */

export function PrintTicketPage() {
  useTitle("Cetak tiket antrean");
  const { id = "" } = useParams();
  return <WithPage<{ ticket: any; tenant: { name: string; businessType: string }; base: string }> name="queue-print" query={`id=${encodeURIComponent(id)}`}>{(x) => <PrintTicket {...x} />}</WithPage>;
}

function PrintTicket({ ticket: t, tenant, base }: { ticket: any; tenant: { name: string; businessType: string }; base: string }) {
  const url = `${base}/antrean/tiket/${t.publicToken}`;
  const qr = useQr(url, { margin: 0, width: 150 });
  if (!qr) return null;
  return (
    <div className="space-y-4">
      <PrintButton label="Cetak tiket" autoPrint />
      <div className="receipt text-center">
        <p className="font-bold">{tenant.name}</p>
        <p>Nomor antrean</p>
        {t.service ? <p className="font-bold">{t.service}</p> : null}
        <p style={{ fontSize: "48px", lineHeight: 1.1, fontWeight: 900, margin: "8px 0" }}>{ticketLabel(t)}</p>
        {t.customerName ? <p>{t.customerName}</p> : null}
        {t.vehiclePlate ? <p>{t.vehiclePlate}</p> : null}
        {t.staff ? <p>{t.staff}</p> : null}
        <p>{formatDateTime(d(t.createdAt))}</p>
        <p>Status: {statusLabel(tenant.businessType, t.status)}</p>
        <hr />
        <div className="mx-auto w-[120px]" dangerouslySetInnerHTML={{ __html: qr }} data-qr />
        <p style={{ fontSize: "11px" }}>Scan untuk pantau antrean</p>
        <hr />
        <p style={{ fontSize: "11px" }}>Mohon tunggu sampai nomor dipanggil.</p>
      </div>
    </div>
  );
}

export function QueuePosterPage() {
  useTitle("Poster QR antrean");
  return <WithPage<{ name: string; key: string; base: string }> name="queue-poster">{(x) => <Poster name={x.name} queueKey={x.key} base={x.base} />}</WithPage>;
}

function Poster({ name, queueKey: k, base }: { name: string; queueKey: string; base: string }) {
  const qr = useQr(`${base}/antrean/${k}`, { margin: 1, width: 420 });
  if (!qr) return null;
  return (
    <div className="space-y-4">
      <PosterPrint />
      <div className="queue-poster mx-auto flex max-w-[148mm] flex-col items-center gap-5 rounded-3xl border-4 border-brand bg-white p-10 text-center text-ink">
        <p className="text-sm font-bold uppercase tracking-[0.3em] text-brand">Antrean online</p>
        <h1 className="text-4xl font-black leading-tight">{name}</h1>
        <p className="text-xl">Scan untuk ambil nomor antrean.<br />Tidak perlu menunggu di sini, kami kabari lewat WhatsApp.</p>
        <div className="w-[300px] rounded-2xl border-2 border-line p-3" dangerouslySetInnerHTML={{ __html: qr }} data-qr />
        <ol className="space-y-1 text-left text-lg">
          <li>1. Buka kamera HP, arahkan ke QR</li>
          <li>2. Isi nama dan nomor WhatsApp</li>
          <li>3. Datang saat giliranmu hampir tiba</li>
        </ol>
      </div>
    </div>
  );
}

const PRESETS = [{ key: "1", label: "Hari ini" }, { key: "7", label: "7 hari" }, { key: "30", label: "30 hari" }];

export function QueueReportPage() {
  useTitle("Laporan antrean");
  const [sp] = useSearchParams();
  void sp;
  return (
    <WithPage<{ range: { from: string; to: string; key: string }; r: QueueReport; businessType?: string }> name="queue-report">
      {({ range, r }) => <QueueReportView range={range} r={r} />}
    </WithPage>
  );
}

import { useUser } from "@/pages/app/shell";

function QueueReportView({ range, r }: { range: { from: string; to: string; key: string }; r: QueueReport }) {
  const user = useUser();
  const words = queueWords(user.businessType);
  const query = range.key === "custom" ? `from=${range.from}&to=${range.to}` : `range=${range.key}`;
  return (
    <>
      <PageHeader title="Laporan antrean" subtitle={range.from === range.to ? `Tanggal ${range.from}` : `${range.from} s.d. ${range.to}`}>
        <Link href="/queue" className="rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold">Papan antrean</Link>
        <ExportLink kind="queue" label="Unduh CSV" query={query} />
      </PageHeader>
      <div className="mb-5 flex flex-wrap items-end gap-3">
        <div className="flex rounded-xl border border-line bg-surface p-1">
          {PRESETS.map((p) => (
            <Link key={p.key} href={`/queue/report?range=${p.key}`} className={`rounded-lg px-4 py-1.5 text-sm font-semibold ${range.key === p.key ? "bg-ink text-surface" : "text-muted hover:text-ink"}`}>{p.label}</Link>
          ))}
        </div>
        <form className="flex flex-wrap items-end gap-2 text-sm" method="get" action="/queue/report">
          <label className="block"><span className="mb-1 block text-xs font-semibold text-muted">Dari</span><input type="date" name="from" defaultValue={range.from} className="rounded-lg border border-line bg-surface px-3 py-1.5" /></label>
          <label className="block"><span className="mb-1 block text-xs font-semibold text-muted">Sampai</span><input type="date" name="to" defaultValue={range.to} className="rounded-lg border border-line bg-surface px-3 py-1.5" /></label>
          <button className="rounded-lg border border-line bg-surface px-4 py-1.5 font-semibold hover:border-brand">Tampilkan</button>
        </form>
      </div>
      <div className="space-y-5">
        <QueueStats r={r} />
        <div className="grid gap-5 lg:grid-cols-2">
          {r.byDay.length > 1 ? <QueueDayChart r={r} /> : null}
          <QueueHourChart r={r} />
        </div>
        <div className="grid gap-5 xl:grid-cols-2">
          <QueueTable title="Per layanan" nameLabel="Layanan" rows={r.byService} />
          <QueueTable title={`Per ${words.counter.toLowerCase()}`} nameLabel={words.counter} rows={r.byCounter} />
          <QueueTable title={`Per ${words.staff.toLowerCase()}`} nameLabel={words.staff} rows={r.byStaff} />
          <QueueTable title="Sumber nomor" nameLabel="Sumber" rows={r.bySource} />
          <QueueLongest r={r} />
        </div>
        <p className="text-xs text-muted">Waktu tunggu dihitung dari ambil nomor sampai dipanggil. Lama layanan dari dipanggil sampai selesai. Pesanan dari kasir (Laundry, Kafe) tidak dihitung waktunya.</p>
      </div>
    </>
  );
}

export function QueueSettingsPage() {
  useTitle("Pengaturan antrean");
  return <WithPage<{ settings: QueueSettings; key: string; base: string; businessType: string }> name="queue-settings">{(x) => <QueueSettingsView settings={x.settings} queueKey={x.key} base={x.base} businessType={x.businessType} />}</WithPage>;
}

function QueueSettingsView({ settings: s, queueKey: k, base, businessType }: { settings: QueueSettings; queueKey: string; base: string; businessType: string }) {
  const takeUrl = `${base}/antrean/${k}`;
  const tvUrl = `${base}/antrean/${k}/tv`;
  const qr = useQr(takeUrl, { margin: 1, width: 220, color: { dark: "#0f1b17", light: "#ffffff" } });
  const words = queueWords(businessType);
  return (
    <>
      <PageHeader title="Pengaturan antrean" subtitle="Nomor antrean, layar TV, QR ambil nomor, dan WhatsApp.">
        <Link href="/queue" className="rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold">Kembali ke antrean</Link>
      </PageHeader>
      <div className="grid gap-6 lg:grid-cols-[1fr_340px]">
        <Card className="p-5">
          <QueueSettingsForm key={JSON.stringify(s)} s={s} words={words} queueOnly={isQueueOnly(businessType)} showFromSales={QUEUE_FROM_SALES.includes(businessType)} />
        </Card>
        <div className="space-y-4">
          <Card className="p-5 text-center">
            <p className="font-bold">QR ambil nomor</p>
            <p className="mb-3 text-xs text-muted">{s.online ? "Tempel di meja depan atau pintu masuk." : "Aktifkan \"Pelanggan bisa ambil nomor sendiri\" supaya QR ini bisa dipakai."}</p>
            <div className="mx-auto w-[220px] rounded-xl border border-line p-2" dangerouslySetInnerHTML={{ __html: qr ?? "" }} data-qr />
            <p className="mt-2 break-all text-xs text-muted">{takeUrl}</p>
            <a href="/queue/poster" target="_blank" rel="noreferrer" className="mt-3 inline-flex rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink">Cetak poster QR</a>
          </Card>
          <Card className="p-5">
            <p className="font-bold">Layar TV</p>
            <p className="text-sm text-muted">Buka tautan ini di TV/monitor (browser TV, Android TV, atau laptop ke TV), lalu tekan layar penuh. Ketuk sekali untuk menyalakan suara panggilan.</p>
            <p className="mt-2 break-all rounded-lg bg-paper px-3 py-2 font-mono text-xs">{tvUrl}</p>
            <a href={tvUrl} target="_blank" rel="noreferrer" className="mt-3 inline-flex rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-surface">Buka layar TV</a>
          </Card>
          <Card className="p-5">
            <p className="font-bold">Kios ambil nomor</p>
            <p className="text-sm text-muted">Tablet/HP di pintu masuk: pelanggan menekan layanan, nomor tampil besar dan bisa dicetak. Login dengan akun petugas, lalu buka halaman kios.</p>
            <a href="/kios-antrean" target="_blank" rel="noreferrer" className="mt-3 inline-flex rounded-lg border border-line px-4 py-2 text-sm font-semibold">Buka kios</a>
          </Card>
          <Card className="p-5">
            <p className="text-sm text-muted">Tautan bocor atau QR lama ingin dinonaktifkan?</p>
            <ResetKeyButton />
          </Card>
        </div>
      </div>
    </>
  );
}
