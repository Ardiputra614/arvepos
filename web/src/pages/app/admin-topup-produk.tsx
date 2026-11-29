import { useSearchParams } from "react-router";
import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { ActionForm } from "@/components/action-form";
import { Badge, Button, Card, Field, Input, PageHeader, Select } from "@/components/ui";
import { refreshCatalogNow, saveServiceInput, saveTopupProducts } from "@/app/actions/topup";
// Super Admin: layanan & produk VIP-Reseller yang dijual ke toko, harga modal toko, dan isian nomor tujuan.

/* eslint-disable @typescript-eslint/no-explicit-any */
function platformCost(p: { sku: string; price: number }, serviceSlug: string, s: any): number {
  const o = s.skuOverrides[p.sku];
  if (o?.cost) return Math.max(o.cost, p.price);
  return p.price + (s.marginByService[serviceSlug] ?? s.marginFlat);
}
function isSold(p: { sku: string }, svc: { slug: string; active: boolean }, s: any): boolean {
  return svc.active && !s.disabledServices.includes(svc.slug) && s.skuOverrides[p.sku]?.enabled !== false;
}

export default function AdminTopupProductsPage() {
  const [sp] = useSearchParams();
  useTitle("Produk topup");
  return (
    <WithPage<any> name="admin-topup-produk">
      {(data) => {
  const s = data.s;
  const error: string | null = data.error;
  const catalog: any[] = [...data.catalog].sort((a: any, b: any) => (a.category ?? "").localeCompare(b.category ?? "") || a.name.localeCompare(b.name));
  const q = (sp.get("q") ?? "").trim().toLowerCase();
  const services = catalog.filter((c: any) => !q || c.name.toLowerCase().includes(q) || (c.category ?? "").toLowerCase().includes(q));
  const open = services.find((c: any) => c.slug === sp.get("layanan")) ?? null;
  const synced = error || !data.synced ? null : new Date(data.synced);

  return (
    <div className="max-w-6xl space-y-5">
      <PageHeader title="Produk & harga topup" subtitle="Harga modal toko = harga VIP-Reseller + untung platform. Produk yang dimatikan tidak tampil di kasir toko.">
        <div className="flex gap-2">
          <ActionForm action={refreshCatalogNow}><Button type="submit" variant="secondary">Sinkron sekarang</Button></ActionForm>
          <Link href="/admin/topup" className="rounded-md border border-line px-4 py-2 text-sm font-semibold hover:bg-paper">Kembali</Link>
        </div>
      </PageHeader>
      {error ? <p role="alert" className="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p> : null}
      {!error ? (
        <p className="text-sm text-muted">
          {synced ? `Katalog VIP-Reseller terakhir disinkronkan ${formatDateTime(synced)} (otomatis tiap 10 menit). ` : "Katalog belum pernah disinkronkan. Tekan Sinkron sekarang. "}
          {catalog.length} layanan, {catalog.reduce((n, c) => n + c.products.length, 0)} produk.
        </p>
      ) : null}

      <form className="flex gap-2">
        <Input name="q" defaultValue={sp.get("q") ?? ""} placeholder="Cari layanan atau kategori" className="max-w-sm" />
        <Button type="submit" variant="secondary">Cari</Button>
      </form>

      <Card className="p-0">
        <ActionForm action={saveTopupProducts} className="divide-y divide-line">
          <div className="grid grid-cols-[auto_1fr_auto_auto] items-center gap-3 bg-paper px-4 py-2 text-xs font-semibold text-muted">
            <span>Jual</span>
            <span>Layanan</span>
            <span>Untung platform (Rp)</span>
            <span />
          </div>
          {services.map((c: any) => {
            const on = !s.disabledServices.includes(c.slug);
            return (
              <div key={c.slug} className="grid grid-cols-[auto_1fr_auto_auto] items-center gap-3 px-4 py-2 text-sm">
                <input type="hidden" name="service" value={c.slug} />
                <input type="checkbox" name={`svc_on:${c.slug}`} defaultChecked={on} className="size-5" aria-label={`Jual ${c.name}`} />
                <span>
                  <b>{c.name}</b> <span className="text-xs text-muted">{c.category} · {c.products.length} produk</span> {c.input.format === "two" ? <Badge tone="gray">2 isian</Badge> : null}
                </span>
                <div className="w-28"><Input name={`svc_margin:${c.slug}`} type="number" min={0} defaultValue={s.marginByService[c.slug] ?? ""} placeholder={String(s.marginFlat)} /></div>
                <Link href={`/admin/topup/produk?${new URLSearchParams({ ...(sp.get("q") ? { q: sp.get("q")! } : {}), layanan: c.slug })}`} className="text-xs font-semibold text-brand underline">Produk</Link>
              </div>
            );
          })}
          {open ? (
            <div className="space-y-2 bg-paper/60 px-4 py-3">
              <h3 className="font-semibold">Produk {open.name}</h3>
              <div className="overflow-x-auto">
                <table className="w-full min-w-[720px] text-sm">
                  <thead className="text-left text-xs text-muted">
                    <tr>
                      <th className="py-1">Jual</th>
                      <th>Produk</th>
                      <th className="text-right">Harga VIP</th>
                      <th className="text-right">Modal toko sekarang</th>
                      <th className="text-right">Harga modal tetap (opsional)</th>
                      <th className="pl-3">Status</th>
                    </tr>
                  </thead>
                  <tbody>
                    {open.products.map((p: any) => {
                      const o = s.skuOverrides[p.sku];
                      return (
                        <tr key={p.sku} className="border-t border-line">
                          <td className="py-1.5">
                            <input type="hidden" name="sku" value={p.sku} />
                            <input type="checkbox" name={`sku_on:${p.sku}`} defaultChecked={o?.enabled !== false} className="size-4" aria-label={`Jual ${p.name}`} />
                          </td>
                          <td>{p.name} <span className="font-mono text-xs text-muted">{p.sku}</span></td>
                          <td className="text-right">{formatRupiah(p.price)}</td>
                          <td className="text-right font-semibold">{isSold(p, open, s) ? formatRupiah(platformCost(p, open.slug, s)) : "-"}</td>
                          <td className="text-right"><div className="ml-auto w-32"><Input name={`sku_cost:${p.sku}`} type="number" min={p.price} defaultValue={o?.cost ?? ""} placeholder="otomatis" /></div></td>
                          <td className="pl-3">{p.available ? <Badge tone="green">tersedia</Badge> : <Badge tone="red">{p.reason ?? "gangguan"}</Badge>}{p.cut_off ? <span className="ml-1 text-xs text-muted">cut-off {p.cut_off}</span> : null}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              <p className="text-xs text-muted">Harga modal tetap tidak boleh di bawah harga VIP (otomatis dinaikkan supaya platform tidak rugi).</p>
            </div>
          ) : null}
          <div className="px-4 py-3">
            <Button type="submit">Simpan</Button>
          </div>
        </ActionForm>
      </Card>

      {open ? (
        <Card className="space-y-3 p-5">
          <h2 className="font-semibold">Isian nomor tujuan: {open.name}</h2>
          <p className="text-xs text-muted">Contoh: Mobile Legends butuh dua isian (User ID dan Zone ID). Isian kedua dikirim ke VIP sebagai data_zone.{s.serviceInputs[open.slug] ? " Sedang memakai pengaturan manual." : " Sedang memakai tebakan otomatis."}</p>
          <ActionForm action={saveServiceInput} className="grid gap-3 sm:grid-cols-2">
            <input type="hidden" name="slug" value={open.slug} />
            <Field label="Jumlah isian">
              <Select name="format" defaultValue={open.input.format}>
                <option value="one">Satu (nomor HP / ID)</option>
                <option value="two">Dua (ID + Zone/Server)</option>
              </Select>
            </Field>
            <span />
            <Field label="Nama isian 1"><Input name="field1" defaultValue={open.input.field1} maxLength={40} required /></Field>
            <Field label="Contoh isian 1"><Input name="field1_placeholder" defaultValue={open.input.field1_placeholder} maxLength={60} /></Field>
            <Field label="Nama isian 2 (bila dua isian)"><Input name="field2" defaultValue={open.input.field2 ?? ""} maxLength={40} /></Field>
            <Field label="Contoh isian 2"><Input name="field2_placeholder" defaultValue={open.input.field2_placeholder ?? ""} maxLength={60} /></Field>
            <div className="flex gap-2 sm:col-span-2">
              <Button type="submit">Simpan isian</Button>
              {s.serviceInputs[open.slug] ? <Button type="submit" name="reset" value="1" variant="secondary">Kembali ke otomatis</Button> : null}
            </div>
          </ActionForm>
        </Card>
      ) : null}
    </div>
  );
      }}
    </WithPage>
  );
}
