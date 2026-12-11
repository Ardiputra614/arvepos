import { useSearchParams } from "react-router";
import Link from "next/link";
import { WithPage, d, useTitle } from "@/runtime/page";
import { Badge, Card, Empty, PageHeader } from "@/components/ui";
import { formatRupiah } from "@/lib/format";

type Row = { id: string; number: string; createdAt: string; rxNumber: string | null; rxDoctor: string | null; rxPatient: string | null; total: number; cashier: string; items: { name: string; qty: number; unit: string | null; drugClass: string | null }[] };
const CLASS: Record<string, string> = { KERAS: "Keras", PSIKOTROPIKA: "Psikotropika", NARKOTIKA: "Narkotika" };

export default function RxPage() {
  useTitle("Buku resep");
  const [sp, setSp] = useSearchParams();
  const q = sp.get("q") ?? "";
  return (
    <WithPage<{ items: Row[] }> name="rx" query={`q=${encodeURIComponent(q)}`}>
      {({ items }) => (
        <>
          <PageHeader title="Buku resep" subtitle="Penjualan dengan data resep, atau yang berisi obat keras, psikotropika, dan narkotika." />
          <form className="mb-4" onSubmit={(e) => { e.preventDefault(); const v = String(new FormData(e.currentTarget).get("q") ?? "").trim(); setSp(v ? { q: v } : {}); }}>
            <input name="q" defaultValue={q} placeholder="Cari pasien / dokter / no. resep / nota" aria-label="Cari resep" className="w-full max-w-md rounded-md border border-line bg-surface px-3 py-2 text-sm" />
          </form>
          {items.length === 0 ? (
            <Card><Empty title="Belum ada penjualan resep">Data resep diisi di Kasir saat keranjang berisi obat golongan resep.</Empty></Card>
          ) : (
            <Card className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="border-b border-line text-left text-muted">
                  <tr><th className="px-4 py-3 font-medium">Tanggal / nota</th><th className="px-4 py-3 font-medium">Resep</th><th className="px-4 py-3 font-medium">Obat</th><th className="px-4 py-3 text-right font-medium">Total</th></tr>
                </thead>
                <tbody>
                  {items.map((r) => (
                    <tr key={r.id} className="border-b border-line align-top last:border-0">
                      <td className="px-4 py-3">
                        {new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" }).format(d(r.createdAt))}
                        <span className="block"><Link href={`/sales/${r.id}`} className="underline">{r.number}</Link> · {r.cashier}</span>
                      </td>
                      <td className="px-4 py-3">
                        {r.rxNumber || r.rxDoctor || r.rxPatient ? (
                          <>
                            <span className="block">Pasien: <b>{r.rxPatient ?? "-"}</b></span>
                            <span className="block">Dokter: {r.rxDoctor ?? "-"}</span>
                            <span className="block">No. resep: {r.rxNumber ?? "-"}</span>
                          </>
                        ) : <Badge tone="red">Data resep kosong</Badge>}
                      </td>
                      <td className="px-4 py-3">
                        {r.items.map((i, n) => (
                          <span key={n} className="block">{i.qty} {i.unit ?? ""} {i.name} {i.drugClass && CLASS[i.drugClass] ? <Badge tone="gray">{CLASS[i.drugClass]}</Badge> : null}</span>
                        ))}
                      </td>
                      <td className="px-4 py-3 text-right">{formatRupiah(r.total)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </Card>
          )}
        </>
      )}
    </WithPage>
  );
}
