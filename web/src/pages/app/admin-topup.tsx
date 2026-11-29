import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { ActionForm } from "@/components/action-form";
import { Badge, Button, Card, Field, Input, PageHeader } from "@/components/ui";
import { adjustDepositAction, decideWithdrawal, resolveTopup, saveTopupSettings } from "@/app/actions/topup";
// Super Admin: menu Topup on/off, untung platform, batas saldo, saldo VIP-Reseller, penarikan saldo toko.

/* eslint-disable @typescript-eslint/no-explicit-any */
function displayCustomerNo(customerNo: string): string {
  const i = customerNo.indexOf("|");
  const [no, zone] = i < 0 ? [customerNo, ""] : [customerNo.slice(0, i), customerNo.slice(i + 1)];
  return zone ? `${no} (${zone})` : no;
}

export default function AdminTopupPage() {
  useTitle("Topup & saldo");
  return (
    <WithPage<any> name="admin-topup">
      {(data) => {
  const { s, configured, bal, o } = data;
  const checkedAt = new Date(data.checkedAt);
  const balError = bal?.error ?? null;
  const vip = bal?.balance ?? null;
  const shortfall = vip !== null ? o.totalBalance - vip : null;
  const requested = o.withdrawals.filter((w: any) => w.status === "REQUESTED");

  return (
    <div className="max-w-6xl space-y-5">
      <PageHeader title="Topup & saldo" subtitle="Pulsa, paket data, token PLN, e-money, voucher game langsung ke VIP-Reseller. Toko membayar dari saldo deposit.">
        <Link href="/admin/topup/produk" className="rounded-md border border-line px-4 py-2 text-sm font-semibold hover:bg-paper">Atur produk & harga</Link>
      </PageHeader>

      {!configured ? (
        <p role="alert" className="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">
          Akun VIP-Reseller belum diatur. Isi <code>VIP_RESELLER_API_ID</code> dan <code>VIP_RESELLER_API_KEY</code> di <code>.env</code> server POS lalu restart (lihat docs/TOPUP.md).
        </p>
      ) : null}

      <div className="grid gap-4 md:grid-cols-4">
        <Card className="p-4">
          <p className="text-xs text-muted">Saldo VIP-Reseller</p>
          <p className="text-2xl font-black">{vip !== null ? formatRupiah(vip) : "-"}</p>
          {balError ? <p className="text-xs text-danger">{balError}</p> : null}
          {vip !== null && vip < s.vipMinBalance ? (
            <p className="text-xs font-semibold text-danger">
              Di bawah batas {formatRupiah(s.vipMinBalance)}. {s.vipBlockAllBelowMin ? "Semua produk topup dimatikan sementara." : "Produk di atas saldo tidak dijual."}
            </p>
          ) : null}
          {bal ? <p className="text-xs text-muted">Dicek {formatDateTime(checkedAt)}{bal.pendingCount ? ` · ${bal.pendingCount} transaksi diproses (${formatRupiah(bal.pendingCost)})` : ""}</p> : null}
        </Card>
        <Card className="p-4">
          <p className="text-xs text-muted">Total saldo semua toko</p>
          <p className="text-2xl font-black">{formatRupiah(o.totalBalance)}</p>
          {shortfall !== null && shortfall > 0 ? <p className="text-xs font-semibold text-danger">Saldo VIP kurang {formatRupiah(shortfall)}. Isi saldo VIP-Reseller.</p> : shortfall !== null ? <p className="text-xs text-brand">Saldo VIP cukup.</p> : null}
        </Card>
        <Card className="p-4">
          <p className="text-xs text-muted">30 hari: transaksi / penjualan</p>
          <p className="text-2xl font-black">{o.last30.count}</p>
          <p className="text-xs text-muted">{formatRupiah(o.last30.revenue)} · {o.last30.failed} gagal</p>
        </Card>
        <Card className="p-4">
          <p className="text-xs text-muted">30 hari: untung platform</p>
          <p className="text-2xl font-black text-brand">{formatRupiah(o.last30.platformProfit)}</p>
          <p className="text-xs text-muted">Untung toko {formatRupiah(o.last30.storeProfit)}</p>
        </Card>
      </div>

      <Card className="space-y-3 p-5">
        <h2 className="font-semibold">Pengaturan</h2>
        <ActionForm action={saveTopupSettings} className="grid gap-3 sm:grid-cols-3">
          <label className="flex items-center gap-2 text-sm font-semibold sm:col-span-3">
            <input type="checkbox" name="enabled" defaultChecked={s.enabled} className="size-5 accent-[var(--color-brand)]" />
            Tampilkan menu Topup & Tagihan di semua usaha
          </label>
          <Field label="Untung platform per transaksi (Rp)"><Input name="marginFlat" type="number" min={0} defaultValue={s.marginFlat} /></Field>
          <Field label="Untung toko bawaan (Rp)"><Input name="defaultMarkup" type="number" min={0} defaultValue={s.defaultMarkup} /></Field>
          <Field label="Saldo maksimal per usaha"><Input name="maxBalance" type="number" min={0} defaultValue={s.maxBalance} /></Field>
          <Field label="Minimal isi saldo"><Input name="minDeposit" type="number" min={10000} defaultValue={s.minDeposit} /></Field>
          <Field label="Maksimal sekali isi"><Input name="maxDeposit" type="number" min={10000} defaultValue={s.maxDeposit} /></Field>
          <span />
          <Field label="Minimal penarikan"><Input name="withdrawMin" type="number" min={0} defaultValue={s.withdrawMin} /></Field>
          <Field label="Biaya penarikan tetap (Rp)"><Input name="withdrawFee" type="number" min={0} defaultValue={s.withdrawFee} /></Field>
          <Field label="Biaya penarikan (%)"><Input name="withdrawFeePercent" type="number" min={0} max={50} step={0.1} defaultValue={s.withdrawFeePercent} /></Field>
          <Field label="Jeda antar penarikan (hari, 0 = tanpa jeda)"><Input name="withdrawCooldownDays" type="number" min={0} max={90} defaultValue={s.withdrawCooldownDays} /></Field>
          <Field label="Saldo VIP minimal (peringatan)"><Input name="vipMinBalance" type="number" min={0} defaultValue={s.vipMinBalance} /></Field>
          <label className="flex items-center gap-2 text-sm sm:col-span-2">
            <input type="checkbox" name="vipBlockAllBelowMin" defaultChecked={s.vipBlockAllBelowMin} className="size-5 accent-[var(--color-brand)]" />
            Matikan semua produk topup bila saldo VIP di bawah batas (bila tidak dicentang: hanya produk yang lebih mahal dari saldo)
          </label>
          <div className="sm:col-span-3"><Button type="submit">Simpan</Button></div>
        </ActionForm>
        <p className="text-xs text-muted">Harga modal toko = harga VIP-Reseller + untung platform (bisa diatur per layanan/produk di halaman produk). Harga jual = harga modal toko + untung toko.</p>
      </Card>

      <Card className="space-y-3 p-5">
        <h2 className="flex items-center gap-2 font-semibold">Penarikan saldo {requested.length ? <Badge tone="yellow">{requested.length} menunggu</Badge> : null}</h2>
        {!o.withdrawals.length ? <p className="text-sm text-muted">Belum ada permintaan.</p> : null}
        <div className="divide-y divide-line">
          {o.withdrawals.map((w: any) => (
            <div key={w.id} className="grid gap-2 py-3 text-sm md:grid-cols-[1fr_auto]">
              <div>
                <p className="font-semibold">{w.tenantName} · {formatRupiah(w.amount)}{w.fee ? ` (transfer ${formatRupiah(w.amount - w.fee)}, biaya ${formatRupiah(w.fee)})` : ""}</p>
                <p className="font-mono">{w.bankName} {w.accountNo} a.n. {w.accountName}</p>
                <p className="text-xs text-muted">Diajukan {formatDateTime(w.createdAt)}{w.processedAt ? ` · diproses ${formatDateTime(w.processedAt)}` : ""}{w.adminNote ? ` · ${w.adminNote}` : ""}</p>
                {w.status === "REQUESTED" ? (
                  w.late ? (
                    <p className="text-xs font-bold text-danger">TERLAMBAT · batas {formatDateTime(w.dueAt)}</p>
                  ) : (
                    <p className="text-xs font-semibold text-[#6b4f00]">Transfer paling lambat {formatDateTime(w.dueAt)}</p>
                  )
                ) : null}
              </div>
              {w.status === "REQUESTED" ? (
                <ActionForm action={decideWithdrawal} className="flex flex-wrap items-center gap-2">
                  <input type="hidden" name="id" value={w.id} />
                  <Input name="note" placeholder="Catatan / no. ref transfer / alasan tolak" className="w-64" maxLength={200} />
                  <Button type="submit" name="decision" value="PAID">Sudah ditransfer</Button>
                  <Button type="submit" name="decision" value="REJECTED" variant="secondary">Tolak</Button>
                </ActionForm>
              ) : (
                <Badge tone={w.status === "PAID" ? "green" : w.status === "CANCELLED" ? "gray" : "red"}>{w.status === "PAID" ? "Sudah ditransfer" : w.status === "CANCELLED" ? "Dibatalkan toko" : "Ditolak"}</Badge>
              )}
            </div>
          ))}
        </div>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card className="space-y-3 p-5">
          <h2 className="font-semibold">Saldo per usaha</h2>
          {!o.balances.length ? <p className="text-sm text-muted">Belum ada usaha yang punya saldo.</p> : null}
          <ul className="max-h-96 divide-y divide-line overflow-y-auto text-sm">
            {o.balances.map((b: any) => (
              <li key={b.id} className="py-1.5">
                <div className="flex justify-between"><span>{b.name}</span><b>{formatRupiah(b.balance)}</b></div>
                <details className="mt-1">
                  <summary className="cursor-pointer text-xs text-muted">Koreksi saldo</summary>
                  <ActionForm action={adjustDepositAction} className="mt-2 flex flex-wrap items-end gap-2">
                    <input type="hidden" name="tenantId" value={b.id} />
                    <div className="w-36"><Field label="Nominal (+/−)"><Input name="amount" type="number" required /></Field></div>
                    <div className="min-w-48 flex-1"><Field label="Alasan"><Input name="note" required maxLength={200} /></Field></div>
                    <Button type="submit" variant="secondary">Koreksi</Button>
                  </ActionForm>
                </details>
              </li>
            ))}
          </ul>
        </Card>
        <Card className="space-y-3 p-5">
          <h2 className="font-semibold">Transaksi masih diproses ({o.pendingOrders.length})</h2>
          <ul className="max-h-96 divide-y divide-line overflow-y-auto text-sm">
            {o.pendingOrders.map((p: any) => (
              <li key={p.id} className="py-2">
                <p className="font-semibold">{p.productName} → <span className="font-mono">{displayCustomerNo(p.customerNoRaw ?? p.customerNo)}</span> {p.needsReview ? <Badge tone="red">perlu dicek</Badge> : null}</p>
                <p className="text-xs text-muted">{p.tenantName} · {formatDateTime(p.createdAt)} · {formatRupiah(p.price)} · {p.providerOrderId ? `trx VIP ${p.providerOrderId}` : "belum ada nomor trx VIP"}</p>
                {p.message ? <p className="text-xs text-muted">{p.message}</p> : null}
                {p.needsReview ? (
                  <ActionForm action={resolveTopup} className="mt-1 flex flex-wrap items-center gap-2">
                    <input type="hidden" name="id" value={p.id} />
                    <Input name="note" placeholder="Hasil cek di riwayat VIP / SN" className="w-56" maxLength={200} required />
                    <Button type="submit" name="decision" value="SUCCESS">Berhasil</Button>
                    <Button type="submit" name="decision" value="FAILED" variant="secondary">Gagal (kembalikan saldo)</Button>
                  </ActionForm>
                ) : null}
              </li>
            ))}
            {!o.pendingOrders.length ? <li className="py-2 text-muted">Tidak ada.</li> : null}
          </ul>
          <p className="text-xs text-muted">Status masuk lewat callback VIP-Reseller dan dicek otomatis tiap 30 detik. Transaksi gagal otomatis mengembalikan saldo toko. Bila koneksi ke VIP putus saat mengirim, transaksi dicocokkan dengan riwayat VIP; yang tidak ketemu dalam 10 menit ditandai &quot;perlu dicek&quot; dan diputuskan di sini (tidak dikembalikan otomatis supaya tidak rugi bila ternyata sudah terkirim).</p>
        </Card>
      </div>
    </div>
  );
      }}
    </WithPage>
  );
}
