import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import { homeFor } from "@/lib/roles";
import { switchStore, setBranchActive } from "@/app/actions/stores";
import { isBusinessType, profileOf, type BusinessType } from "@/lib/business-types";
import { formatRupiah } from "@/lib/format";
import { StoreForm } from "@/components/store-form";
import { Button, Card, PageHeader } from "@/components/ui";
import { Link } from "react-router";


type Data = {
  rows: { id: string; name: string; businessType: string; status: string; todayTotal: number; todayCount: number; monthTotal: number; allowed: boolean; isBranch: boolean }[];
  totals: { todayTotal: number; todayCount: number; monthTotal: number };
  company: { name: string; businessType: string } | null;
  quota: number; used: number; groupReport: boolean; groupPlan: string | null; maxStores: number;
};

export default function StoresPage() {
  useTitle("Usaha saya");
  const user = useUser();
  return (
    <WithPage<Data> name="stores">
      {(data) => {
  const { rows, totals, company, quota, used, groupReport, groupPlan } = data;
  const MAX_STORES_PER_OWNER = data.maxStores;

  return (
    <>
      <PageHeader title="Usaha saya" />
      <p className="mb-4 text-sm text-muted">
        Setiap usaha atau cabang punya data sendiri yang terpisah (produk, stok, penjualan, karyawan). Akunmu bisa berpindah di antaranya.
      </p>

      <Card className="mb-6">
        <h2 className="border-b border-line px-4 py-3 font-semibold">Ringkasan semua usaha</h2>
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-line">
                <th className="p-2 text-left">Usaha</th>
                <th className="p-2 text-left">Jenis</th>
                <th className="p-2 text-right">Hari ini</th>
                <th className="p-2 text-right">Transaksi</th>
                <th className="p-2 text-right">30 hari</th>
                <th className="p-2" />
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.id} className="border-b border-line">
                  <td className="p-2 font-medium">
                    {r.name}
                    {r.id === user.tenantId ? <span className="ml-2 text-xs text-muted">(sedang dibuka)</span> : null}
                    {r.status !== "active" ? <span className="ml-2 rounded-full bg-danger-soft px-2.5 py-0.5 text-xs font-semibold text-danger">Ditangguhkan</span> : null}
                    {r.status === "active" && !r.allowed ? <span className="ml-2 rounded-full bg-danger-soft px-2.5 py-0.5 text-xs font-semibold text-danger">Di luar kuota</span> : null}
                  </td>
                  <td className="p-2">{profileOf(r.businessType).label}</td>
                  <td className="p-2 text-right">{formatRupiah(r.todayTotal)}</td>
                  <td className="p-2 text-right">{r.todayCount}</td>
                  <td className="p-2 text-right">{formatRupiah(r.monthTotal)}</td>
                  <td className="p-2 text-right">
                    {r.id !== user.tenantId && r.status === "active" ? (
                      <form action={switchStore}>
                        <input type="hidden" name="tenantId" value={r.id} />
                        <Button type="submit" variant="secondary">
                          Buka
                        </Button>
                      </form>
                    ) : null}
                    {r.isBranch && !(r.id === user.tenantId && r.status === "active") ? (
                      <form
                        action={setBranchActive}
                        className="mt-1"
                        onSubmit={(e) => {
                          const msg = r.status === "active"
                            ? `Nonaktifkan cabang ${r.name}? Datanya tetap disimpan. Kuota yang sudah dibayar tidak berubah sampai berlangganan ulang.`
                            : `Aktifkan lagi cabang ${r.name}?`;
                          if (!window.confirm(msg)) e.preventDefault();
                        }}
                      >
                        <input type="hidden" name="branchId" value={r.id} />
                        <input type="hidden" name="active" value={r.status === "active" ? "0" : "1"} />
                        <Button type="submit" variant="secondary">
                          {r.status === "active" ? "Nonaktifkan" : "Aktifkan"}
                        </Button>
                      </form>
                    ) : null}
                  </td>
                </tr>
              ))}
              {groupReport ? (
                <tr className="font-semibold">
                  <td className="p-2" colSpan={2}>
                    Total
                  </td>
                  <td className="p-2 text-right">{formatRupiah(totals.todayTotal)}</td>
                  <td className="p-2 text-right">{totals.todayCount}</td>
                  <td className="p-2 text-right">{formatRupiah(totals.monthTotal)}</td>
                  <td />
                </tr>
              ) : rows.length > 1 ? (
                <tr>
                  <td className="p-2 text-sm text-muted" colSpan={6}>
                    Total gabungan semua cabang tersedia di paket {groupPlan ?? "yang lebih tinggi"}. Naikkan paket di Pengaturan › Langganan.
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>
      </Card>

      <Card>
        <h2 className="border-b border-line px-4 py-3 font-semibold">Tambah usaha atau cabang</h2>
        <p className="px-4 pt-3 text-sm text-muted">
          Kuota cabang: {used} dipakai dari {quota}. Setiap cabang tambahan menambah biaya langganan, dan kuota dibeli di Pengaturan {company?.name}. Maksimal {MAX_STORES_PER_OWNER} usaha per Owner.
        </p>
        {used >= quota && used < MAX_STORES_PER_OWNER ? (
          <p className="px-4 pt-3 text-sm">
            Kuota penuh. Untuk menambah usaha atau cabang, naikkan kuota menjadi <b>{used + 1}</b> dalam <b>satu langganan</b> yang sama.
            Usaha yang sudah ada ikut tercakup, jadi tidak ada langganan terpisah.{" "}
            <Link className="font-semibold text-brand underline" to={`/settings?langganan=1&cabang=${used + 1}#langganan`}>
              Naikkan kuota ke {used + 1} cabang
            </Link>
          </p>
        ) : null}
        <StoreForm
          currentStore={user.tenantName}
          companyName={company?.name ?? user.tenantName}
          defaultType={(isBusinessType(company?.businessType) ? company!.businessType : "UMUM") as BusinessType}
        />
      </Card>
    </>
  );
      }}
    </WithPage>
  );
}
