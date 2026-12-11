import { PosTerminal, type PosOptionGroup, type PosProduct } from "@/components/pos-terminal";
import { ActiveOrders } from "@/components/active-orders";
import { PageHeader } from "@/components/ui";
import { featuresOf, termsFor } from "@/lib/features";
import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import type { Promo } from "@/lib/promo";
import type { PosSettings } from "@/components/pos-settings-card";

// Padanan app/(app)/pos/page.tsx.
type Data = {
  products: PosProduct[];
  optionGroups: PosOptionGroup[];
  productGroups: Record<string, string[]>;
  customers: { id: string; name: string; customerType: string; points: number }[];
  rxProductIds?: string[];
  queueTicket: { id: string; label: string; customerName: string | null; customerId: string | null; vehiclePlate: string | null; staff: string | null } | null;
  promos?: Promo[];
  pos?: PosSettings;
  supervisors?: { id: string; name: string; role: string }[];
  cashierMaxDiscount?: number;
};

export default function PosPage() {
  useTitle("Kasir");
  const user = useUser();
  return (
    <WithPage<Data> name="pos">
      {(d) => (
        <>
          <PageHeader title="Kasir" />
          <ActiveOrders />
          <PosTerminal
            key={d.queueTicket?.id ?? "pos"}
            products={d.products}
            optionGroups={d.optionGroups}
            productGroups={d.productGroups}
            customers={d.customers}
            taxRate={user.taxRate}
            serviceRate={user.serviceRate ?? 0}
            serviceLabel={user.serviceLabel || "Biaya layanan"}
            businessType={user.businessType}
            queueTicket={d.queueTicket}
            rxProductIds={d.rxProductIds ?? []}
            showScan={featuresOf(user as never).barcode}
            terms={termsFor(user.businessType).product}
            promos={d.promos ?? []}
            pos={d.pos}
            supervisors={d.supervisors ?? []}
            cashierMaxDiscount={d.cashierMaxDiscount ?? 10}
            role={user.role}
          />
        </>
      )}
    </WithPage>
  );
}
