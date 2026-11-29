import { PosTerminal, type PosOptionGroup, type PosProduct } from "@/components/pos-terminal";
import { ActiveOrders } from "@/components/active-orders";
import { PageHeader } from "@/components/ui";
import { featuresOf, termsFor } from "@/lib/features";
import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";

// Padanan app/(app)/pos/page.tsx.
type Data = {
  products: PosProduct[];
  optionGroups: PosOptionGroup[];
  productGroups: Record<string, string[]>;
  customers: { id: string; name: string; customerType: string; points: number }[];
  queueTicket: { id: string; label: string; customerName: string | null; customerId: string | null; vehiclePlate: string | null; staff: string | null } | null;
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
            customers={d.customers as never}
            taxRate={user.taxRate}
            serviceRate={user.serviceRate ?? 0}
            serviceLabel={user.serviceLabel || "Biaya layanan"}
            businessType={user.businessType}
            queueTicket={d.queueTicket}
            showScan={featuresOf(user as never).barcode}
            terms={termsFor(user.businessType).product}
          />
        </>
      )}
    </WithPage>
  );
}
