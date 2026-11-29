import { useSearchParams } from "react-router";
import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import Link from "next/link";
import { Fragment } from "react";
import { can } from "@/lib/roles";
import { formatRupiah } from "@/lib/format";
import { Card, Empty, PageHeader } from "@/components/ui";
import { ExportLink } from "@/components/export-panel";
import { ProductThumb } from "@/components/product-thumb";
import { parseVariantOptions, valuesOfLabel } from "@/lib/variants";
import { featuresOf, termsFor } from "@/lib/features";
import { ProductDelete } from "@/components/product-delete";


/* eslint-disable @typescript-eslint/no-explicit-any */
type Row = { id: string; sku: string; barcode: string | null; name: string; price: number; memberPrice: number; wholesalePrice: number; stock: number; minStock: number; active: boolean; imageUrl: string | null; category: string | null; parentId: string | null; variantLabel: string | null; hasVariants: boolean; variantOptions: string | null; productType: string };
type Data = { rows: Row[]; extra: any[]; hasOptionGroups: boolean };

export default function ProductsPage() {
  const user = useUser();
  const [sp] = useSearchParams();
  const q = String(sp.get("q") ?? "").trim();
  const manage = can(user.role as never, "products.manage");
  const f = featuresOf(user as never);
  const terms = termsFor(user.businessType);
  useTitle("Produk");
  return (
    <WithPage<Data> name="products">
      {(data) => {
  const rows = data.rows;
  const hasOptionGroups = data.hasOptionGroups;
  // Varian ditampilkan di bawah produk induknya. Varian yang cocok dengan pencarian tanpa induknya tampil sendiri.
  type Row = (typeof rows)[number];
  const ids = new Set(rows.map((r) => r.id));
  const childrenOf = new Map<string, Row[]>();
  for (const r of rows) if (r.parentId && ids.has(r.parentId)) childrenOf.set(r.parentId, [...(childrenOf.get(r.parentId) ?? []), r]);
  const top = rows.filter((r) => !r.parentId || !ids.has(r.parentId));
  // Saat mencari, varian dari induk yang cocok tetap perlu ditampilkan.
  if (q) {
    const parents = top.filter((r) => r.hasVariants && !childrenOf.has(r.id)).map((r) => r.id);
    if (parents.length) {
      const extra = data.extra;
      for (const r of extra) childrenOf.set(r.parentId!, [...(childrenOf.get(r.parentId!) ?? []), { ...r, barcode: null, imageUrl: null, category: null, hasVariants: false, variantOptions: null, productType: "PRODUCT" }]);
    }
  }
  // Varian diurutkan sesuai urutan nilai di pengaturan (S, M, L, XL), bukan abjad.
  for (const p of top) {
    const attrs = parseVariantOptions(p.variantOptions);
    const kids = childrenOf.get(p.id);
    if (!attrs.length || !kids) continue;
    const rank = (label: string | null) => valuesOfLabel(label).map((v, i) => attrs[i]?.values.indexOf(v) ?? 99);
    kids.sort((a, b) => {
      const x = rank(a.variantLabel), y = rank(b.variantLabel);
      for (let i = 0; i < x.length; i++) if (x[i] !== y[i]) return x[i] - y[i];
      return 0;
    });
  }
  const rangeOf = (list: Row[], key: "price" | "memberPrice" | "wholesalePrice") => {
    const vals = list.filter((c) => c.active).map((c) => c[key]);
    if (!vals.length) return "-";
    const lo = Math.min(...vals), hi = Math.max(...vals);
    return lo === hi ? formatRupiah(lo) : `${formatRupiah(lo)} – ${formatRupiah(hi)}`;
  };


  return (
    <>
      <PageHeader title={terms.products}>
        <ExportLink kind="products" label="Unduh CSV produk" />
        {manage ? (
          <Link href="/products/new" className="rounded-md bg-brand px-4 py-2 text-sm font-semibold text-brand-ink hover:bg-brand/90">
            {terms.productNew}
          </Link>
        ) : null}
      </PageHeader>

      <div className="mb-4 flex gap-2"><form className="max-w-sm flex-1">
        <input
          name="q"
          defaultValue={q}
          placeholder="Cari nama atau SKU"
          aria-label="Cari produk"
          className="w-full rounded-md border border-line bg-surface px-3 py-2 text-sm"
        />
      </form><Link href="/categories" className="rounded-md border border-line bg-surface px-4 py-2 text-sm font-semibold">Kategori</Link>{manage && (f.options || hasOptionGroups) ? <Link href="/products/options" className="rounded-md border border-line bg-surface px-4 py-2 text-sm font-semibold">Pilihan tambahan</Link> : null}</div>

      <Card className="overflow-x-auto">
        {rows.length === 0 ? (
          <Empty title={q ? `${terms.products} tidak ditemukan` : `Belum ada ${terms.product}`}>
            {q ? "Coba kata kunci lain." : manage ? "Tambahkan produk pertamamu agar bisa dijual di kasir." : "Minta admin menambahkan produk."}
          </Empty>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-line text-left text-muted">
                <th className="w-12 px-4 py-3 text-right font-medium">No</th>
                <th className="px-4 py-3 font-medium">Nama</th>
                <th className="px-4 py-3 font-medium">Kategori</th>
                <th className="px-4 py-3 text-right font-medium">{f.priceTiers ? "Umum" : "Harga"}</th>{f.priceTiers ? <><th className="px-4 py-3 text-right font-medium">Member</th><th className="px-4 py-3 text-right font-medium">Grosir</th></> : null}
                <th className="px-4 py-3 text-right font-medium">Stok</th>
                {manage ? <th className="px-4 py-3" /> : null}
              </tr>
            </thead>
            <tbody>
              {top.map((p, idx) => {
                const kids = childrenOf.get(p.id) ?? [];
                const activeKids = kids.filter((k) => k.active);
                const stock = p.hasVariants ? activeKids.reduce((s, k) => s + k.stock, 0) : p.stock;
                const service = p.productType === "SERVICE";
                const low = !service && (p.hasVariants ? activeKids.some((k) => k.stock <= k.minStock) : p.stock <= p.minStock);
                return (
                  <Fragment key={p.id}>
                  <tr className="border-b border-line last:border-0">
                    <td className="px-4 py-3 text-right tabular-nums text-muted">{idx + 1}</td>
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-3">
                      {p.imageUrl ? <ProductThumb src={p.imageUrl} className="h-10 w-10 shrink-0 rounded object-cover" /> : null}
                      <div>
                      <p className="font-medium">
                        {p.name}
                        {!p.active ? <span className="ml-2 rounded-full bg-paper px-2.5 py-0.5 text-xs text-muted">Nonaktif</span> : null}
                      </p>
                      <p className="text-xs text-muted">{p.sku}{p.hasVariants ? <span className="ml-2 rounded-full bg-brand-soft px-2 py-0.5 font-semibold text-brand">{activeKids.length} varian</span> : null}</p>
                      </div>
                      </div>
                    </td>
                    <td className="px-4 py-3 text-muted">{p.category ?? "-"}</td>
                    <td className="px-4 py-3 text-right">{p.hasVariants ? rangeOf(kids, "price") : formatRupiah(p.price)}</td>{f.priceTiers ? <><td className="px-4 py-3 text-right">{p.hasVariants ? rangeOf(kids, "memberPrice") : formatRupiah(p.memberPrice)}</td><td className="px-4 py-3 text-right">{p.hasVariants ? rangeOf(kids, "wholesalePrice") : formatRupiah(p.wholesalePrice)}</td></> : null}
                    <td className="px-4 py-3 text-right">
                      {service ? <span className="text-muted">–</span> : <span className={low ? "rounded-full bg-warn-soft px-2.5 py-0.5 font-semibold text-[#6b4f00]" : ""}>{stock}</span>}
                    </td>
                    {manage ? (
                      <td className="px-4 py-3 text-right">
                        <div className="flex flex-wrap items-start justify-end gap-x-3 gap-y-1">
                          <Link href={`/products/${p.id}`} className="font-medium text-brand underline">
                            Ubah
                          </Link>
                          <ProductDelete id={p.id} name={p.name} variants={p.hasVariants ? kids.length : 0} compact />
                        </div>
                      </td>
                    ) : null}
                  </tr>
                  {kids.map((k) => (
                    <tr key={k.id} className={`border-b border-line bg-paper/60 text-xs last:border-0 ${k.active ? "" : "opacity-60"}`}>
                      <td />
                      <td className="py-2 pl-10 pr-4">
                        <p className="font-medium">↳ {k.variantLabel}{!k.active ? <span className="ml-2 text-muted">(nonaktif)</span> : null}</p>
                        <p className="text-muted">{k.sku}</p>
                      </td>
                      <td />
                      <td className="px-4 py-2 text-right">{formatRupiah(k.price)}</td>{f.priceTiers ? <><td className="px-4 py-2 text-right">{formatRupiah(k.memberPrice)}</td><td className="px-4 py-2 text-right">{formatRupiah(k.wholesalePrice)}</td></> : null}
                      <td className="px-4 py-2 text-right"><span className={k.active && k.stock <= k.minStock ? "rounded-full bg-warn-soft px-2.5 py-0.5 font-semibold text-[#6b4f00]" : ""}>{k.stock}</span></td>
                      {manage ? <td /> : null}
                    </tr>
                  ))}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        )}
      </Card>
    </>
  );
      }}
    </WithPage>
  );
}
