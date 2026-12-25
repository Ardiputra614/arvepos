import { useSearchParams } from "react-router";
import { UntilExpired, validUntilText } from "@/lib/payment-expiry";
import { WithPage, useTitle, d } from "@/runtime/page";
import { checkPaymentNow } from "@/app/actions/billing";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { Card, PageHeader } from "@/components/ui";
import { SubscriptionPanel, type SubscriptionData } from "@/components/subscription-panel";

const PAYMENT_LABEL: Record<string, string> = { PENDING: "Menunggu pembayaran", PAID: "Lunas", EXPIRED: "Kedaluwarsa", FAILED: "Gagal" };

type Data = {
  isBranch: boolean; userCount: number; productCount: number;
  payments: { id: string; plan: string; planName: string; months: number; amount: number; status: string; createdAt: string; paymentUrl: string | null; expiresAt?: string | null }[];
  subscription: SubscriptionData;
};

export default function SubscriptionPage() {
  const [sp] = useSearchParams();
  const bayar = sp.get("bayar");
  useTitle("Langganan");
  return (
    <WithPage<Data> name="langganan">
      {(data) => {
  const { isBranch, userCount, productCount, payments } = data;

  return (
    <>
      <PageHeader title="Langganan" />
      <div className="space-y-6">
        <Card className="max-w-3xl space-y-3 p-4">
          <h2 className="font-semibold">Paket langganan</h2>

          {bayar === "selesai" ? (
            <p role="status" className="rounded-md bg-brand-soft px-3 py-2 text-sm text-brand">
              Terima kasih. Paket akan aktif otomatis begitu pembayaran dikonfirmasi (biasanya hitungan detik sampai menit). Muat ulang halaman ini untuk melihat statusnya.
            </p>
          ) : null}
          {bayar === "batal" ? <p className="rounded-md bg-paper px-3 py-2 text-sm text-muted">Pembayaran dibatalkan.</p> : null}
          <SubscriptionPanel data={data.subscription} initialBranches={Number(sp.get("cabang")) || undefined} />
          {!isBranch ? (
            <ul className="border-t border-line pt-3 text-sm text-muted">
              <li>Pengguna: {userCount}</li>
              <li>Produk: {productCount}</li>
            </ul>
          ) : null}
        </Card>

        {payments.length > 0 ? (
          <Card className="max-w-xl">
            <h2 className="border-b border-line px-4 py-3 font-semibold">Riwayat pembayaran</h2>
            <ul className="divide-y divide-line text-sm">
              {payments.map((p) => (
                <li key={p.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
                  <div>
                    <p className="font-medium">
                      {p.planName} {p.months} bulan · {formatRupiah(p.amount)}
                    </p>
                    <p className="text-xs text-muted">{formatDateTime(d(p.createdAt))}</p>
                  </div>
                  <div className="text-right">
                    <p className={p.status === "PAID" ? "font-medium text-brand" : "text-muted"}>{p.status === "PENDING" ? <UntilExpired expiresAt={p.expiresAt} expired={PAYMENT_LABEL.EXPIRED}>{PAYMENT_LABEL.PENDING}</UntilExpired> : PAYMENT_LABEL[p.status] ?? p.status}</p>
                    {p.status === "PENDING" ? (
                      <UntilExpired expiresAt={p.expiresAt} expired={<p className="text-xs text-muted">Buat tagihan baru bila ingin membayar.</p>}>
                        {validUntilText(p.expiresAt) ? <p className="mb-1 text-xs text-muted">{validUntilText(p.expiresAt)}</p> : null}
                      <div className="flex flex-wrap justify-end gap-3">
                        <form action={checkPaymentNow}>
                          <input type="hidden" name="paymentId" value={p.id} />
                          <button type="submit" className="text-xs font-medium text-brand underline">
                            Sudah bayar? Cek status
                          </button>
                        </form>
                        {p.paymentUrl ? (
                          <a href={p.paymentUrl} className="rounded-lg bg-brand px-3 py-1.5 text-xs font-semibold text-brand-ink">
                            Lanjutkan pembayaran
                          </a>
                        ) : null}
                      </div>
                      </UntilExpired>
                    ) : null}
                  </div>
                </li>
              ))}
            </ul>
          </Card>
        ) : null}
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
