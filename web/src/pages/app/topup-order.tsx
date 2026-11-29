import { useParams } from "react-router";
import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { PageHeader } from "@/components/ui";
import { PrintButton } from "@/components/print-button";
import { TopupAutoRefresh } from "@/components/topup-auto-refresh";
import { TopupStatus } from "@/components/topup-terminal";
// Struk topup: dicetak setelah berhasil (berisi SN / token PLN).

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function TopupReceiptPage() {
  useTitle("Struk topup");
  const { id = "" } = useParams();
  return (
    <WithPage<any> name="topup-order" query={`id=${encodeURIComponent(id)}`}>
      {(data) => {
  const o = data.order;
  const shop = data.shop;

  return (
    <>
      <PageHeader title="Struk topup">
        <div className="flex flex-wrap items-center gap-2">
          <TopupStatus status={o.status} />
          <PrintButton hotkeys />
          <Link href="/topup" className="rounded-md bg-tag px-4 py-2 text-sm font-semibold hover:brightness-95">Transaksi baru</Link>
        </div>
      </PageHeader>
      <TopupAutoRefresh id={o.id} active={o.status === "PENDING"} />
      {o.status === "PENDING" ? <p className="mb-3 max-w-sm rounded-md bg-tag/25 px-3 py-2 text-sm">Sedang diproses. SN muncul otomatis setelah berhasil.</p> : null}
      {o.status === "FAILED" ? <p className="mb-3 max-w-sm rounded-md bg-danger-soft px-3 py-2 text-sm text-danger">Transaksi gagal: {o.message}. Saldo sudah dikembalikan, kembalikan uang pembeli.</p> : null}
      <div className="receipt w-full max-w-[320px] bg-white p-4 font-mono text-xs leading-relaxed text-black shadow-sm print:shadow-none">
        <p className="text-center font-bold">{shop?.name}</p>
        {shop?.address ? <p className="text-center">{shop.address}</p> : null}
        {shop?.phone ? <p className="text-center">{shop.phone}</p> : null}
        <p className="my-2 border-t border-dashed border-black" />
        <p>{formatDateTime(o.createdAt)}</p>
        <p className="mt-1 font-bold">{o.productName}</p>
        <p>Nomor: {o.customerNo}</p>
        <div className="mt-1 flex justify-between"><span>Harga</span><span>{formatRupiah(o.price)}</span></div>
        <div className="flex justify-between"><span>Status</span><span>{o.status === "SUCCESS" ? "BERHASIL" : o.status === "PENDING" ? "DIPROSES" : "GAGAL"}</span></div>
        {o.sn ? (
          <>
            <p className="my-2 border-t border-dashed border-black" />
            <p>SN / Token:</p>
            <p className="break-all text-sm font-bold">{o.sn}</p>
          </>
        ) : null}
        <p className="my-2 border-t border-dashed border-black" />
        <p className="text-center">Simpan struk ini sebagai bukti.</p>
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
