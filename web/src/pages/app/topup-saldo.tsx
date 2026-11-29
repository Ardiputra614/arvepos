import { useSearchParams } from "react-router";
import { UntilExpired, validUntilText } from "@/lib/payment-expiry";
import { WithPage, useTitle, d as toDate } from "@/runtime/page";
import type { TopupService } from "@/lib/services/topup";
import Link from "next/link";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { ActionForm } from "@/components/action-form";
import { Badge, Button, Card, Field, Input, PageHeader } from "@/components/ui";
import { cancelMyWithdrawal, checkDeposits, saveMarkup, startDeposit } from "@/app/actions/topup";
import { WithdrawForm } from "@/components/withdraw-form";
const KIND: Record<string, string> = {
  TOPUP: "Isi saldo",
  PURCHASE: "Transaksi",
  REFUND: "Transaksi gagal, dikembalikan",
  WITHDRAW: "Penarikan (ditahan)",
  WITHDRAW_RETURN: "Penarikan ditolak, dikembalikan",
  ADJUST: "Koreksi admin",
};
const W_STATUS: Record<string, { label: string; tone: "yellow" | "green" | "red" | "gray" }> = {
  REQUESTED: { label: "Menunggu transfer", tone: "yellow" },
  PAID: { label: "Sudah ditransfer", tone: "green" },
  REJECTED: { label: "Ditolak", tone: "red" },
  CANCELLED: { label: "Dibatalkan", tone: "gray" },
};

/* eslint-disable @typescript-eslint/no-explicit-any */
const withdrawalDueAt = (c: string | Date) => new Date(toDate(c).getTime() + 3 * 24 * 60 * 60 * 1000);

export default function TopupSaldoPage() {
  const [sp] = useSearchParams();
  useTitle("Saldo topup");
  return (
    <WithPage<any> name="topup-saldo">
      {(data) => {
  if (!data.enabled) {
    return (
      <div className="max-w-xl">
        <PageHeader title="Saldo topup" />
        <Card className="p-5 text-sm text-muted">Menu Topup sedang tidak aktif.</Card>
      </div>
    );
  }
  const d = data.d;
  if (!d.isCompany) {
    return (
      <div className="max-w-xl">
        <PageHeader title="Saldo topup" />
        <Card className="p-5 text-sm">Saldo topup dipakai bersama semua cabang dan dikelola di usaha induk: <b>{d.companyName}</b>. Saldo sekarang {formatRupiah(d.balance)}.</Card>
      </div>
    );
  }
  const services: TopupService[] = data.services;
  const p = d.platform;
  const openWithdrawal = d.withdrawals.find((w: any) => w.status === "REQUESTED");
  const pendingTopup = d.topups.find((t: any) => t.status === "PENDING");
  const WITHDRAW_SLA_DAYS = data.slaDays;

  return (
    <div className="max-w-5xl space-y-5">
      <PageHeader title="Saldo topup" subtitle="Satu saldo untuk semua cabang. Dipotong harga modal setiap transaksi topup; untung toko diterima tunai di kasir.">
        <Link href="/topup" className="rounded-md border border-line px-4 py-2 text-sm font-semibold hover:bg-paper">Ke kasir topup</Link>
      </PageHeader>
      {sp.get("bayar") === "selesai" ? <p role="status" className="rounded-xl bg-brand-soft px-4 py-3 text-sm text-brand">Terima kasih. Saldo bertambah otomatis begitu pembayaran diterima iPaymu (biasanya kurang dari 2 menit).</p> : null}

      <div className="grid gap-4 md:grid-cols-3">
        <Card className="p-5">
          <p className="text-sm text-muted">Saldo sekarang</p>
          <p className="text-3xl font-black">{formatRupiah(d.balance)}</p>
          {openWithdrawal ? <p className="mt-1 text-xs text-muted">{formatRupiah(openWithdrawal.amount)} sedang ditahan untuk penarikan.</p> : null}
        </Card>
        <Card className="space-y-3 p-5 md:col-span-2">
          <h2 className="font-semibold">Isi saldo</h2>
          <ActionForm action={startDeposit} className="flex flex-wrap items-end gap-2">
            <Field label={`Nominal (min. ${formatRupiah(p.minDeposit)}, maks. ${formatRupiah(p.maxDeposit)})`}>
              <Input name="amount" type="number" min={p.minDeposit} max={p.maxDeposit} step={1000} required placeholder="100000" className="w-56" />
            </Field>
            <Button type="submit">Bayar lewat iPaymu</Button>
          </ActionForm>
          <p className="text-xs text-muted">QRIS, virtual account, dan lainnya. Saldo maksimal {formatRupiah(p.maxBalance)} per usaha.</p>
          {pendingTopup ? (
            <UntilExpired expiresAt={pendingTopup.expiresAt}>
            <ActionForm action={checkDeposits} className="flex flex-wrap items-center gap-2 text-sm">
              <span>Menunggu pembayaran {formatRupiah(pendingTopup.amount)}{validUntilText(pendingTopup.expiresAt) ? <span className="text-muted"> ({validUntilText(pendingTopup.expiresAt)})</span> : null}.</span>
              {pendingTopup.paymentUrl ? <a href={pendingTopup.paymentUrl} className="font-semibold text-brand underline">Lanjutkan bayar</a> : null}
              <Button type="submit" variant="secondary">Sudah bayar? Cek status</Button>
            </ActionForm>
            </UntilExpired>
          ) : null}
        </Card>
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <Card className="space-y-3 p-5">
          <h2 className="font-semibold">Untung toko per transaksi</h2>
          <p className="text-sm text-muted">Harga jual ke pembeli = harga modal + untung ini. Kosongkan kolom layanan untuk memakai untung umum.</p>
          <ActionForm action={saveMarkup} className="space-y-3">
            <Field label="Untung umum (Rp)">
              <Input name="markup" type="number" min={0} step={100} defaultValue={d.settings.markup ?? p.defaultMarkup} className="w-40" />
            </Field>
            {services.length ? (
              <details className="rounded-lg border border-line p-3 text-sm">
                <summary className="cursor-pointer font-semibold">Untung per layanan ({services.length})</summary>
                <div className="mt-3 grid max-h-80 gap-2 overflow-y-auto sm:grid-cols-2">
                  {services.map((s) => (
                    <label key={s.slug} className="flex items-center justify-between gap-2">
                      <span className="truncate">{s.name}</span>
                      <Input name={`svc:${s.slug}`} type="number" min={0} step={100} defaultValue={d.settings.markupByService[s.slug] ?? ""} placeholder="umum" className="w-28" />
                    </label>
                  ))}
                </div>
              </details>
            ) : null}
            <Button type="submit">Simpan</Button>
          </ActionForm>
        </Card>

        <Card className="space-y-3 p-5">
          <h2 className="font-semibold">Tarik saldo</h2>
          <p className="text-sm text-muted">
            Ditransfer manual oleh pengelola aplikasi paling lambat 3 hari. Minimal {formatRupiah(p.withdrawMin)}
            {p.withdrawFeePercent || p.withdrawFee ? `, biaya ${[p.withdrawFeePercent ? `${p.withdrawFeePercent}%` : "", p.withdrawFee ? formatRupiah(p.withdrawFee) : ""].filter(Boolean).join(" + ")}` : ""}
            {p.withdrawCooldownDays ? `, jeda ${p.withdrawCooldownDays} hari antar penarikan` : ""}. Saldo langsung ditahan sampai ditransfer.
          </p>
          {openWithdrawal ? (
            <ActionForm action={cancelMyWithdrawal} className="space-y-2 rounded-lg bg-tag/25 px-3 py-2 text-sm">
              <p>
                Penarikan {formatRupiah(openWithdrawal.amount)} ke {openWithdrawal.bankName} {openWithdrawal.accountNo} menunggu transfer, paling lambat{" "}
                <b>{formatDateTime(withdrawalDueAt(openWithdrawal.createdAt))}</b>.
              </p>
              <input type="hidden" name="id" value={openWithdrawal.id} />
              <Button type="submit" variant="secondary">Batalkan penarikan</Button>
            </ActionForm>
          ) : d.nextWithdrawalAt ? (
            <p className="rounded-lg bg-paper px-3 py-2 text-sm">Penarikan berikutnya bisa diajukan mulai <b>{formatDateTime(d.nextWithdrawalAt)}</b> (jeda {p.withdrawCooldownDays} hari).</p>
          ) : (
            <WithdrawForm balance={d.balance} min={p.withdrawMin} feeFlat={p.withdrawFee} feePercent={p.withdrawFeePercent} slaDays={WITHDRAW_SLA_DAYS} />
          )}
          {d.withdrawals.length ? (
            <ul className="divide-y divide-line text-sm">
              {d.withdrawals.slice(0, 5).map((w: any) => (
                <li key={w.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
                  <span>{formatDateTime(w.createdAt)} · {formatRupiah(w.amount)} → {w.bankName}</span>
                  <Badge tone={W_STATUS[w.status]?.tone ?? "gray"}>{W_STATUS[w.status]?.label ?? w.status}</Badge>
                  {w.adminNote ? <span className="w-full text-xs text-muted">{w.adminNote}</span> : null}
                </li>
              ))}
            </ul>
          ) : null}
        </Card>
      </div>

      <Card className="overflow-x-auto p-0">
        <h2 className="px-5 pt-4 font-semibold">Riwayat saldo</h2>
        <table className="mt-2 w-full min-w-[600px] text-sm">
          <thead className="bg-paper text-left text-xs text-muted">
            <tr>
              <th className="px-5 py-2">Waktu</th>
              <th className="px-3 py-2">Jenis</th>
              <th className="px-3 py-2">Keterangan</th>
              <th className="px-3 py-2 text-right">Jumlah</th>
              <th className="px-5 py-2 text-right">Saldo</th>
            </tr>
          </thead>
          <tbody>
            {d.ledger.map((l: any) => (
              <tr key={l.id} className="border-t border-line">
                <td className="whitespace-nowrap px-5 py-2 text-muted">{formatDateTime(l.createdAt)}</td>
                <td className="px-3 py-2">{KIND[l.kind] ?? l.kind}</td>
                <td className="px-3 py-2 text-muted">{l.note}</td>
                <td className={`px-3 py-2 text-right font-semibold ${l.amount < 0 ? "text-danger" : "text-brand"}`}>{l.amount > 0 ? "+" : ""}{formatRupiah(l.amount)}</td>
                <td className="px-5 py-2 text-right">{formatRupiah(l.balanceAfter)}</td>
              </tr>
            ))}
            {!d.ledger.length ? (
              <tr>
                <td colSpan={5} className="px-5 py-8 text-center text-muted">Belum ada riwayat saldo.</td>
              </tr>
            ) : null}
          </tbody>
        </table>
      </Card>
    </div>
  );
      }}
    </WithPage>
  );
}
