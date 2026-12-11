import { useState } from "react";
import { callAction } from "@/runtime/actions";
import { Button, ErrorText } from "@/components/ui";

/* eslint-disable-next-line @typescript-eslint/no-explicit-any */
const verifyPin = (...args: any[]): Promise<any> => callAction("pin.verify", args);

export type Supervisor = { id: string; name: string; role: string };

// Persetujuan supervisor di kasir web: pilih Owner/Admin/Manager, masukkan PIN, diperiksa server.
export function SupervisorPinDialog({
  supervisors,
  reason,
  onCancel,
  onOk,
}: {
  supervisors: Supervisor[];
  reason: string;
  onCancel: () => void;
  onOk: (a: { by: string; pin: string }) => void;
}) {
  const [by, setBy] = useState(supervisors[0]?.id ?? "");
  const [pin, setPin] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  async function submit() {
    setBusy(true);
    setError(undefined);
    const fd = new FormData();
    fd.set("approvalBy", by);
    fd.set("approvalPin", pin);
    const r = await verifyPin(fd);
    setBusy(false);
    if (r?.error) {
      setError(r.error);
      setPin("");
      return;
    }
    onOk({ by, pin });
  }
  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-black/40 p-4 sm:items-center" role="dialog" aria-modal aria-label="PIN supervisor">
      <div className="w-full max-w-sm rounded-2xl bg-surface p-5 shadow-xl">
        <h2 className="text-lg font-bold">PIN supervisor</h2>
        <p className="mt-1 text-sm text-muted">{reason}. Minta Owner, Admin, atau Manager memasukkan PIN.</p>
        {supervisors.length === 0 ? (
          <p className="mt-3 rounded-md bg-warn-soft p-3 text-sm">Belum ada Owner/Admin/Manager yang mengatur PIN. Atur di menu Akun saya › PIN saya.</p>
        ) : (
          <form
            className="mt-3 space-y-3"
            onSubmit={(e) => {
              e.preventDefault();
              if (!busy && pin.length >= 4) void submit();
            }}
          >
            <label className="block text-sm">
              <span className="mb-1 block font-medium">Supervisor</span>
              <select value={by} onChange={(e) => setBy(e.target.value)} className="w-full rounded-md border border-line bg-surface px-2 py-2 text-sm">
                {supervisors.map((s) => (
                  <option key={s.id} value={s.id}>{s.name}</option>
                ))}
              </select>
            </label>
            <label className="block text-sm">
              <span className="mb-1 block font-medium">PIN</span>
              <input
                autoFocus
                type="password"
                inputMode="numeric"
                maxLength={6}
                value={pin}
                onChange={(e) => setPin(e.target.value.replace(/\D/g, ""))}
                className="w-full rounded-md border border-line bg-surface px-2 py-2 text-center text-xl tracking-[0.5em]"
                aria-label="PIN supervisor"
                data-testid="supervisor-pin"
              />
            </label>
            {error ? <ErrorText>{error}</ErrorText> : null}
            <div className="flex gap-2">
              <Button type="button" variant="secondary" className="flex-1" onClick={onCancel}>Batal</Button>
              <Button type="submit" className="flex-1" disabled={busy || pin.length < 4} data-testid="supervisor-pin-ok">Setujui</Button>
            </div>
          </form>
        )}
        {supervisors.length === 0 ? <Button type="button" variant="secondary" className="mt-3 w-full" onClick={onCancel}>Tutup</Button> : null}
      </div>
    </div>
  );
}
