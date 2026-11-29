import { useParams, useSearchParams } from "react-router";
import { WithPage, useTitle, d } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import Link from "next/link";
import { can } from "@/lib/roles";
import { voidSale } from "@/app/actions/sales";
import { ReturnForm } from "@/components/return-form";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { PrintButton } from "@/components/print-button";
import { ReceiptHotkeys } from "@/components/receipt-hotkeys";
import { SendReceiptWa } from "@/components/wa-widgets";
import { Button, PageHeader } from "@/components/ui";
import { statusLabel, ticketLabel } from "@/lib/queue-shared";
import { ActionForm } from "@/components/action-form";
import { updateOrderStatus, updateServiceInfo } from "@/app/actions/sales";
import { ORDER_STATUS_LABEL, ORDER_STATUS_TYPES, ORDER_STATUSES, type BusinessType } from "@/lib/business-types";
const METHOD_LABEL: Record<string, string> = { CASH: "Tunai", QRIS: "QRIS", CARD: "Kartu", TRANSFER: "Transfer" };

/* eslint-disable @typescript-eslint/no-explicit-any */
type Data = { sale: any; items: any[]; cashier: { name: string } | null; customer: { name: string; phone: string | null } | null; tenant: any; branding: string | null; logo: any; returnItems: any[]; returns: any[]; ticket: any };
const DINE_LABEL: Record<string, string> = { DINE_IN: "Makan di sini", TAKE_AWAY: "Bawa pulang" };
const formatTime = (d: Date) => new Intl.DateTimeFormat("id-ID", { hour: "2-digit", minute: "2-digit", hour12: false, timeZone: "Asia/Jakarta" }).format(d);

export default function SaleDetailPage() {
  useTitle("Struk");
  const user = useUser();
  const { id = "" } = useParams();
  const [sp] = useSearchParams();
  return (
    <WithPage<Data> name="sale" query={`id=${encodeURIComponent(id)}`}>
      {(data) => {
  const isNew = sp.get("baru") === "1";
  const sale = { ...data.sale, createdAt: d(data.sale.createdAt) };
  const { items, cashier, customer, tenant, branding, logo, returnItems } = data;
  const returns = data.returns.map((r) => ({ ...r, createdAt: d(r.createdAt) }));
  const ticket = data.ticket ? { ...data.ticket, createdAt: d(data.ticket.createdAt) } : null;
  const voided = sale.status === "VOID";

  return (
    <>
      <PageHeader title={sale.number}>
        <div className="flex flex-wrap gap-2">
          {can(user.role, "pos.use") && isNew ? (
            <Link href="/pos" className="rounded-md bg-tag px-4 py-2 text-sm font-semibold hover:brightness-95">
              Transaksi baru
            </Link>
          ) : null}
          <PrintButton hotkeys saleId={sale.id} />
          <ReceiptHotkeys newSaleHref={can(user.role, "pos.use") ? "/pos" : null} ticketPrintHref={ticket ? `/queue/${ticket.id}/print` : null} />
          <SendReceiptWa saleId={sale.id} defaultPhone={customer?.phone ?? null} />
          {can(user.role, "sales.void") && !voided ? (
            <ActionForm action={voidSale}>
              <input type="hidden" name="saleId" value={sale.id} />
              <Button variant="danger" type="submit">
                Batalkan transaksi
              </Button>
            </ActionForm>
          ) : null}
        </div>
      </PageHeader>

      {isNew ? (
        <p role="status" className="mb-4 max-w-sm rounded-md bg-brand-soft px-3 py-2 text-sm text-brand">
          Pembayaran berhasil dicatat.
        </p>
      ) : null}

      {ticket ? (
        <div className="mb-4 flex max-w-xl flex-wrap items-center gap-3 rounded-2xl border border-line bg-surface p-3">
          <span className="rounded-xl bg-brand px-3 py-1.5 text-2xl font-black text-brand-ink">{ticketLabel(ticket)}</span>
          <div className="flex-1 text-sm">
            <p className="font-semibold">Nomor antrean</p>
            <p className="text-muted">Status: {statusLabel(user.businessType, ticket.status)}</p>
          </div>
          <a href={`/queue/${ticket.id}/print`} target="_blank" rel="noreferrer" className="rounded-lg border border-line px-3 py-1.5 text-sm font-semibold">Cetak tiket</a>
          <Link href="/queue" className="rounded-lg border border-line px-3 py-1.5 text-sm font-semibold">Papan antrean</Link>
        </div>
      ) : null}

      {can(user.role, "sales.void") && !voided && returnItems.length > 0 ? (
        <details className="mb-4 rounded-md border border-line bg-surface p-3 text-sm">
          <summary className="cursor-pointer font-medium">Retur sebagian (pelanggan mengembalikan sebagian barang)</summary>
          <div className="mt-3">
            <ReturnForm saleId={sale.id} items={returnItems} />
          </div>
        </details>
      ) : null}

      {returns.length > 0 ? (
        <div className="mb-4 rounded-md border border-line bg-surface p-3 text-sm">
          <p className="mb-2 font-medium">Riwayat retur</p>
          <ul className="space-y-1">
            {returns.map((r) => (
              <li key={r.id} className="flex flex-wrap justify-between gap-2">
                <span>
                  {formatDateTime(r.createdAt)}
                  {r.reason ? ` · ${r.reason}` : ""}
                </span>
                <span className="font-medium">{formatRupiah(r.amount)}</span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {!voided && user.businessType === "BENGKEL" ? (
        <ActionForm action={updateServiceInfo} className="mb-4 grid gap-3 rounded-md border border-line bg-surface p-3 text-sm sm:grid-cols-[1fr_1fr_auto] sm:items-end">
          <input type="hidden" name="saleId" value={sale.id} />
          <label>
            <span className="mb-1 block font-medium">Nomor polisi</span>
            <input name="vehiclePlate" defaultValue={sale.vehiclePlate ?? ""} placeholder="B 1234 XYZ" maxLength={15} className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm" />
          </label>
          <label>
            <span className="mb-1 block font-medium">Mekanik</span>
            <input name="serviceWorker" defaultValue={sale.serviceWorker ?? ""} maxLength={80} className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm" />
          </label>
          <Button type="submit" variant="secondary">
            Simpan data kendaraan
          </Button>
        </ActionForm>
      ) : null}

      {!voided && sale.orderStatus && ORDER_STATUS_TYPES.includes(user.businessType as BusinessType) ? (
        <div className="mb-4 flex flex-wrap items-center gap-3 rounded-md border border-line bg-surface p-3 text-sm">
          <span className="font-medium">Status pesanan: {ORDER_STATUS_LABEL[sale.orderStatus as keyof typeof ORDER_STATUS_LABEL] ?? sale.orderStatus}</span>
          <ActionForm action={updateOrderStatus} className="flex items-center gap-2">
            <input type="hidden" name="saleId" value={sale.id} />
            <select name="status" defaultValue={sale.orderStatus} className="rounded-md border border-line bg-surface px-2 py-2 text-sm">
              {ORDER_STATUSES.map((s) => (
                <option key={s} value={s}>
                  {ORDER_STATUS_LABEL[s]}
                </option>
              ))}
            </select>
            <Button type="submit" variant="secondary">
              Ubah status
            </Button>
          </ActionForm>
        </div>
      ) : null}

      <div className="receipt">
        {logo ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={logo.png} alt="" className="mx-auto mb-1 max-h-24 w-auto" style={{ width: `${Math.round(logo.w / 384 * 100)}%`, maxWidth: "100%" }} />
        ) : null}
        <p className="text-center font-bold">{tenant?.name}</p>
        {tenant?.address ? <p className="text-center">{tenant.address}</p> : null}
        {tenant?.phone ? <p className="text-center">{tenant.phone}</p> : null}
        <hr />
        <p>{sale.number}</p>
        <p>{formatDateTime(sale.createdAt)}</p>
        <p>Kasir: {cashier?.name}</p>
        {customer ? <p>Pelanggan: {customer.name}</p> : null}
        {sale.dineOption ? <p className="my-1 text-center font-bold">** {(DINE_LABEL[sale.dineOption] ?? sale.dineOption).toUpperCase()} **</p> : null}
        {voided ? <p className="my-1 text-center font-bold">** DIBATALKAN **</p> : null}
        {sale.paymentBank ? <p>Bank: {sale.paymentBank}</p> : null}
        {sale.paymentRef ? <p>Ref: {sale.paymentRef}</p> : null}
        {sale.vehiclePlate ? <p>Nopol: {sale.vehiclePlate}</p> : null}
        {sale.serviceWorker ? <p>Mekanik: {sale.serviceWorker}</p> : null}
        {sale.orderStatus ? <p>Status: {ORDER_STATUS_LABEL[sale.orderStatus as keyof typeof ORDER_STATUS_LABEL] ?? sale.orderStatus}</p> : null}
        <hr />
        {items.map((it) => (
          <div key={it.id} className="mb-1">
            <p>{it.name}</p>
            {it.options ? <p className="pl-2 text-xs">+ {it.options}</p> : null}
            <p className="flex justify-between">
              <span>
                {it.qty} x {formatRupiah(it.price)}
              </span>
              <span>{formatRupiah(it.subtotal)}</span>
            </p>
          </div>
        ))}
        <hr />
        <p className="flex justify-between">
          <span>Subtotal</span>
          <span>{formatRupiah(sale.subtotal)}</span>
        </p>
        {sale.discount > 0 ? (
          <p className="flex justify-between">
            <span>Diskon</span>
            <span>-{formatRupiah(sale.discount)}</span>
          </p>
        ) : null}
        {sale.serviceCharge > 0 ? (
          <p className="flex justify-between">
            <span>{tenant?.serviceLabel ?? "Biaya layanan"}</span>
            <span>{formatRupiah(sale.serviceCharge)}</span>
          </p>
        ) : null}
        {sale.tax > 0 ? (
          <p className="flex justify-between">
            <span>Pajak</span>
            <span>{formatRupiah(sale.tax)}</span>
          </p>
        ) : null}
        <p className="flex justify-between font-bold">
          <span>TOTAL</span>
          <span>{formatRupiah(sale.total)}</span>
        </p>
        <p className="flex justify-between">
          <span>{METHOD_LABEL[sale.paymentMethod] ?? sale.paymentMethod}</span>
          <span>{formatRupiah(sale.paid)}</span>
        </p>
        <p className="flex justify-between">
          <span>Kembalian</span>
          <span>{formatRupiah(sale.change)}</span>
        </p>
        <hr />
        {ticket ? (
          // Struk sekaligus tiket antrean: nomor besar di bawah, lalu perkiraan siap (kafe).
          <>
            <p className="text-center text-xs">No. Antrean</p>
            <p className="text-center text-4xl font-black leading-tight">{ticketLabel(ticket)}</p>
            {ticket.etaMinutes ? (
              <>
                <p className="text-center">Estimasi {ticket.etaMinutes} menit</p>
                <p className="text-center font-bold">Siap sekitar {formatTime(new Date(ticket.createdAt.getTime() + ticket.etaMinutes * 60000))}</p>
              </>
            ) : null}
            <hr />
          </>
        ) : null}
        <p className="text-center">Terima kasih sudah berbelanja</p>
        {branding ? <p className="text-center text-[10px] text-muted">{branding}</p> : null}
      </div>
      {/* Informasi internal toko, tidak ikut tercetak di struk pelanggan */}
      {can(user.role, "dashboard.view") ? <p className="mt-3 text-xs text-muted">HPP transaksi: {formatRupiah(sale.cogs)} · Laba kotor: {formatRupiah(sale.grossProfit)}</p> : null}
    </>
  );
      }}
    </WithPage>
  );
}
