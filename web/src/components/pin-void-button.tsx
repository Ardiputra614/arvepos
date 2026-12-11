import { useState, useTransition } from "react";
import { voidSale } from "@/app/actions/sales";
import { Button, ErrorText } from "@/components/ui";
import { SupervisorPinDialog, type Supervisor } from "@/components/supervisor-pin";

// Kasir membatalkan transaksi dengan PIN supervisor (bila toko mengizinkan).
export function PinVoidButton({ saleId, supervisors }: { saleId: string; supervisors: Supervisor[] }) {
  const [ask, setAsk] = useState(false);
  const [error, setError] = useState<string>();
  const [pending, start] = useTransition();
  return (
    <>
      <Button variant="danger" type="button" disabled={pending} onClick={() => setAsk(true)} data-testid="pin-void">
        Batalkan (PIN supervisor)
      </Button>
      {error ? <ErrorText>{error}</ErrorText> : null}
      {ask ? (
        <SupervisorPinDialog
          supervisors={supervisors}
          reason="Batalkan transaksi ini"
          onCancel={() => setAsk(false)}
          onOk={(a) => {
            setAsk(false);
            start(async () => {
              const fd = new FormData();
              fd.set("saleId", saleId);
              fd.set("approvalBy", a.by);
              fd.set("approvalPin", a.pin);
              const r = await voidSale(fd);
              if (r?.error) setError(r.error);
            });
          }}
        />
      ) : null}
    </>
  );
}
