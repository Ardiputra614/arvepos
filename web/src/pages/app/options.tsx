import { WithPage, useTitle } from "@/runtime/page";
import { ruleText, type OptionGroupData } from "@/lib/option-summary";
import Link from "next/link";
import { PageHeader } from "@/components/ui";
import { DeleteOptionGroup, NewOptionGroup, OptionGroupForm } from "@/components/option-group-form";


export default function OptionGroupsPage() {
  useTitle("Pilihan tambahan");
  return (
    <WithPage<{ groups: OptionGroupData[]; usage: Record<string, number> }> name="options">
      {(data) => {
  const groups = data.groups;
  const usage = new Map(Object.entries(data.usage));

  return (
    <>
      <PageHeader title="Pilihan tambahan">
        <Link href="/products" className="rounded-md border border-line bg-surface px-4 py-2 text-sm font-semibold">Kembali ke produk</Link>
      </PageHeader>
      <p className="mb-5 max-w-2xl text-sm text-muted">
        Pilihan yang ditanyakan kasir saat produk dipilih, mis. tingkat gula, es, level pedas, atau extra shot. Pilihan bisa menambah harga dan tidak memakai stok.
        Setelah dibuat, pasang ke produk lewat form produk. Untuk ukuran atau warna yang punya stok sendiri, pakai <b>varian</b> di form produk.
      </p>
      <div className="grid items-start gap-4 lg:grid-cols-2">
        <NewOptionGroup />
        {groups.map((g) => (
          <details key={g.id} className="group rounded-xl border border-line bg-surface p-4 shadow-sm open:ring-2 open:ring-brand/30">
            <summary className="flex cursor-pointer list-none items-start justify-between gap-3">
              <div>
                <p className="font-semibold">
                  {g.name}
                  {!g.active ? <span className="ml-2 rounded-full bg-paper px-2.5 py-0.5 text-xs font-normal text-muted">Nonaktif</span> : null}
                </p>
                <p className="text-xs text-muted">{ruleText(g)} · dipakai {usage.get(g.id) ?? 0} produk</p>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {g.items.map((i) => (
                    <span key={i.id} className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${i.active ? "bg-brand-soft" : "bg-paper text-muted line-through"}`}>
                      {i.name}
                      {i.price ? ` ${i.price > 0 ? "+" : ""}${i.price.toLocaleString("id-ID")}` : ""}
                    </span>
                  ))}
                </div>
              </div>
              <span className="shrink-0 text-sm font-medium text-brand group-open:hidden">Ubah</span>
            </summary>
            <div className="mt-4 border-t border-line pt-4">
              <OptionGroupForm initial={{ id: g.id, name: g.name, required: g.minSelect > 0, maxSelect: g.maxSelect, active: g.active, items: g.items }} />
              <div className="mt-3 text-right"><DeleteOptionGroup id={g.id} name={g.name} /></div>
            </div>
          </details>
        ))}
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
