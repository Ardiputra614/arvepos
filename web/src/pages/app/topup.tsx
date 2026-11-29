import { WithPage, useTitle } from "@/runtime/page";
import { can } from "@/lib/roles";
import { Card, PageHeader } from "@/components/ui";
import { TopupTerminal } from "@/components/topup-terminal";


/* eslint-disable @typescript-eslint/no-explicit-any */
export default function TopupPage() {
  useTitle("Topup & Tagihan");
  return (
    <WithPage<any> name="topup">
      {(data) => {
  if (!data.enabled) {
    return (
      <div className="max-w-xl">
        <PageHeader title="Topup & Tagihan" />
        <Card className="p-5 text-sm text-muted">Menu Topup sedang tidak aktif.</Card>
      </div>
    );
  }
  const services = data.services;
  const catalogError = data.catalogError;
  const h = { showCost: data.showCost, orders: data.history, summary: data.summary };

  return (
    <>
      <PageHeader title="Topup & Tagihan" subtitle="Pulsa, paket data, token PLN, voucher game, dan e-money. Pembeli bayar tunai, saldo topup dipotong harga modal." />
      <TopupTerminal
        services={services}
        catalogError={catalogError}
        balance={data.balance}
        showCost={h.showCost}
        canManage={data.canManage}
        history={h.orders}
        summary={h.summary}
      />
    </>
  );
      }}
    </WithPage>
  );
}
