import { useSearchParams } from "react-router";
import { WithPage, useTitle } from "@/runtime/page";
import { Card, Empty, INPUT_BASE, PageHeader } from "@/components/ui";
import { DeliveryCard, type Delivery } from "@/components/delivery-card";

type Data = { items: Delivery[]; counts: { today: number; later: number; onWay: number; doneToday: number }; drivers: string[]; today: string };

const TABS = [["", "Hari ini"], ["later", "Nanti"], ["done", "Sudah sampai"]] as const;
const EMPTY = { "": "Tidak ada yang perlu diantar hari ini", later: "Belum ada kiriman yang dijadwalkan", done: "Belum ada kiriman yang sampai" };

export default function DeliveriesPage() {
  useTitle("Pengiriman");
  const [sp, setSp] = useSearchParams();
  const raw = sp.get("status") ?? "";
  const status = raw === "later" || raw === "done" ? raw : "";
  const q = sp.get("q") ?? "";
  const driver = sp.get("driver") ?? "";
  const go = (x: { status?: string; q?: string; driver?: string }) =>
    setSp(Object.fromEntries(Object.entries({ status, q, driver, ...x }).filter(([, v]) => v)));
  return (
    <WithPage<Data> name="deliveries" query={`status=${status}&q=${encodeURIComponent(q)}&driver=${encodeURIComponent(driver)}`}>
      {({ items, counts, drivers }) => (
        <>
          <PageHeader title="Pengiriman" subtitle={`${counts.today} perlu diantar · ${counts.onWay} di jalan · ${counts.doneToday} sampai hari ini`} />
          <div className="mb-4 flex flex-wrap items-center gap-2">
            {TABS.map(([v, label]) => (
              <button key={v} type="button" aria-pressed={status === v} onClick={() => go({ status: v })} className={`rounded-full border px-3 py-1.5 text-sm font-semibold ${status === v ? "border-brand bg-brand text-brand-ink" : "border-line bg-surface hover:border-brand/50"}`}>
                {label}{v === "" && counts.today ? ` (${counts.today})` : v === "later" && counts.later ? ` (${counts.later})` : ""}
              </button>
            ))}
            <div className="flex w-full gap-2 sm:ml-auto sm:w-auto">
              {drivers.length > 1 || driver ? (
                <select aria-label="Sopir" value={driver} onChange={(e) => go({ driver: e.target.value })} className={`${INPUT_BASE} !w-auto`}>
                  <option value="">Semua sopir</option>
                  {[...new Set([...drivers, ...(driver ? [driver] : [])])].map((d) => <option key={d} value={d}>{d}</option>)}
                </select>
              ) : null}
              <form className="flex-1" onSubmit={(e) => { e.preventDefault(); go({ q: String(new FormData(e.currentTarget).get("q") ?? "").trim() }); }}>
                <input key={q} name="q" defaultValue={q} placeholder="Cari nama, alamat, nota" aria-label="Cari kiriman" className={INPUT_BASE} />
              </form>
            </div>
          </div>
          {items.length === 0 ? (
            <Card>
              <Empty title={q || driver ? "Tidak ada kiriman yang cocok" : EMPTY[status]}>Kiriman dibuat dari Kasir: pilih &quot;Diantar&quot;, lalu isi alamatnya.</Empty>
            </Card>
          ) : (
            <div className="grid items-start gap-3 lg:grid-cols-2">
              {items.map((d) => <DeliveryCard key={d.id} d={d} drivers={drivers} />)}
            </div>
          )}
        </>
      )}
    </WithPage>
  );
}
