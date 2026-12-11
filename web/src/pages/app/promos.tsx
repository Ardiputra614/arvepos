import { useState } from "react";
import { WithPage, useTitle } from "@/runtime/page";
import { callAction } from "@/runtime/actions";
import { ActionForm } from "@/components/action-form";
import { Badge, Button, Card, Empty, PageHeader } from "@/components/ui";
import { ProductPicker, type PickProduct } from "@/components/product-picker";
import { formatRupiah } from "@/lib/format";
import { PROMO_KIND_LABEL, promoActiveAt, promoSummary, type Promo, type PromoKind } from "@/lib/promo";

type Product = PickProduct & { price: number };
type Usage = { promoId: string; name: string; kind: PromoKind; sales: number; amount: number; qty: number };
type Data = { promos: Promo[]; products: Product[]; usage: Usage[]; monthLabel: string };

/* eslint-disable @typescript-eslint/no-explicit-any */
const savePromo = (...args: any[]): Promise<any> => callAction("promos.save", args);
const togglePromo = (...args: any[]): Promise<any> => callAction("promos.toggle", args);
const deletePromo = (...args: any[]): Promise<any> => callAction("promos.delete", args);
/* eslint-enable @typescript-eslint/no-explicit-any */

const DAYS: [string, string][] = [["1", "Sen"], ["2", "Sel"], ["3", "Rab"], ["4", "Kam"], ["5", "Jum"], ["6", "Sab"], ["7", "Min"]];
const KIND_HELP: Record<PromoKind, string> = {
  PRICE: "Harga coret satu produk selama periode tertentu. Otomatis di kasir.",
  BXGY: "Beli sekian, gratis sekian (produk sama atau produk lain). Otomatis di kasir bila produknya ada di keranjang.",
  TEBUS: "Belanja minimal tertentu boleh membeli satu produk dengan harga spesial. Kasir mendapat tawaran untuk ditambahkan.",
  MIN_SPEND: "Belanja minimal tertentu dapat potongan rupiah atau persen. Bila ada beberapa, dipakai yang potongannya terbesar.",
};

export default function PromosPage() {
  return <WithPage<Data> name="promos">{(d) => <Body d={d} />}</WithPage>;
}

const inputCls = "w-full rounded-md border border-line bg-surface px-2 py-2 text-sm";

function Num({ name, label, value, hint, min = 0, max }: { name: string; label: string; value?: number; hint?: string; min?: number; max?: number }) {
  return (
    <label className="block text-sm">
      <span className="mb-1 block font-medium">{label}</span>
      <input name={name} type="number" inputMode="numeric" min={min} max={max} defaultValue={value ?? ""} className={inputCls} />
      {hint ? <span className="mt-1 block text-xs text-muted">{hint}</span> : null}
    </label>
  );
}

function PromoForm({ d, edit, onDone }: { d: Data; edit: Promo | null; onDone: () => void }) {
  const [kind, setKind] = useState<PromoKind>(edit?.kind ?? "PRICE");
  const [productId, setProductId] = useState(edit?.productId ?? "");
  const [getProductId, setGetProductId] = useState(edit?.getProductId ?? "");
  const [discountType, setDiscountType] = useState(edit?.discountType ?? "AMOUNT");
  const days = new Set((edit?.days ?? "").split(",").filter(Boolean));
  const product = d.products.find((p) => p.id === productId);
  return (
    <Card className="p-4">
      <ActionForm
        action={async (fd) => {
          const r = await savePromo(fd);
          if (!r?.error) onDone();
          return r;
        }}
        className="grid gap-4"
      >
        <input type="hidden" name="id" value={edit?.id ?? ""} />
        <input type="hidden" name="kind" value={kind} />
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-bold">{edit ? "Ubah promo" : "Promo baru"}</h2>
          <Button type="button" variant="secondary" onClick={onDone}>Tutup</Button>
        </div>
        <div className="grid grid-cols-2 gap-2 md:grid-cols-4" role="radiogroup" aria-label="Jenis promo">
          {(Object.keys(PROMO_KIND_LABEL) as PromoKind[]).map((k) => (
            <button
              key={k}
              type="button"
              role="radio"
              aria-checked={kind === k}
              data-testid={`promo-kind-${k}`}
              disabled={!!edit && edit.kind !== k}
              onClick={() => setKind(k)}
              className={`rounded-lg border px-3 py-2 text-left text-sm font-semibold disabled:opacity-40 ${kind === k ? "border-brand bg-brand-soft text-brand" : "border-line bg-surface"}`}
            >
              {PROMO_KIND_LABEL[k]}
            </button>
          ))}
        </div>
        <p className="text-xs text-muted">{KIND_HELP[kind]}</p>
        <label className="block text-sm">
          <span className="mb-1 block font-medium">Nama promo (tampil di struk)</span>
          <input name="name" required minLength={2} maxLength={60} defaultValue={edit?.name ?? ""} placeholder="mis. Minyak hemat akhir pekan" className={inputCls} />
        </label>

        {kind !== "MIN_SPEND" ? (
          <div className="grid gap-3 md:grid-cols-2">
            <div className="text-sm">
              <span className="mb-1 block font-medium">{kind === "BXGY" ? "Produk yang dibeli" : kind === "TEBUS" ? "Produk yang bisa ditebus" : "Produk"}</span>
              <ProductPicker products={d.products} value={productId} onChange={(id) => setProductId(id)} name="productId" ariaLabel="Produk promo" />
              {product ? <span className="mt-1 block text-xs text-muted">Harga normal {formatRupiah(product.price)}</span> : null}
            </div>
            {kind === "BXGY" ? (
              <div className="text-sm">
                <span className="mb-1 block font-medium">Produk gratis (kosongkan = produk yang sama)</span>
                <ProductPicker products={d.products} value={getProductId} onChange={(id) => setGetProductId(id)} name="getProductId" ariaLabel="Produk gratis" />
              </div>
            ) : null}
          </div>
        ) : null}

        <div className="grid gap-3 sm:grid-cols-2 md:grid-cols-4">
          {kind === "PRICE" ? <Num name="promoPrice" label="Harga promo (Rp)" value={edit?.promoPrice} hint="Berlaku per satuan dasar, bukan dus/pak." /> : null}
          {kind === "BXGY" ? (
            <>
              <Num name="buyQty" label="Beli (jumlah)" value={edit?.buyQty ?? 2} min={1} max={100} />
              <Num name="getQty" label="Gratis (jumlah)" value={edit?.getQty ?? 1} min={1} max={100} />
              <Num name="limitPerSale" label="Maks. gratis per struk" value={edit?.limitPerSale} hint="0 = tanpa batas" max={1000} />
            </>
          ) : null}
          {kind === "TEBUS" ? (
            <>
              <Num name="minSpend" label="Minimal belanja (Rp)" value={edit?.minSpend} min={1} />
              <Num name="promoPrice" label="Harga tebus (Rp)" value={edit?.promoPrice} />
              <Num name="limitPerSale" label="Maks. tebus per struk" value={edit?.limitPerSale || 1} min={1} max={100} />
            </>
          ) : null}
          {kind === "MIN_SPEND" ? (
            <>
              <Num name="minSpend" label="Minimal belanja (Rp)" value={edit?.minSpend} min={1} />
              <label className="block text-sm">
                <span className="mb-1 block font-medium">Jenis potongan</span>
                <select name="discountType" value={discountType} onChange={(e) => setDiscountType(e.target.value)} className={inputCls}>
                  <option value="AMOUNT">Rupiah</option>
                  <option value="PERCENT">Persen</option>
                </select>
              </label>
              <Num name="discountValue" label={discountType === "PERCENT" ? "Potongan (%)" : "Potongan (Rp)"} value={edit?.discountValue} min={1} max={discountType === "PERCENT" ? 100 : undefined} />
              {discountType === "PERCENT" ? <Num name="maxDiscount" label="Maks. potongan (Rp)" value={edit?.maxDiscount} hint="0 = tanpa batas" /> : null}
            </>
          ) : null}
        </div>

        <fieldset className="grid gap-3 rounded-lg border border-line p-3">
          <legend className="px-1 text-sm font-semibold">Waktu berlaku (kosongkan = selalu)</legend>
          <div className="grid gap-3 sm:grid-cols-2 md:grid-cols-4">
            <label className="block text-sm">
              <span className="mb-1 block font-medium">Mulai tanggal</span>
              <input name="startDate" type="date" defaultValue={edit?.startDate ?? ""} className={inputCls} />
            </label>
            <label className="block text-sm">
              <span className="mb-1 block font-medium">Sampai tanggal</span>
              <input name="endDate" type="date" defaultValue={edit?.endDate ?? ""} className={inputCls} />
            </label>
            <label className="block text-sm">
              <span className="mb-1 block font-medium">Dari jam</span>
              <input name="timeFrom" type="time" defaultValue={edit?.timeFrom ?? ""} className={inputCls} />
            </label>
            <label className="block text-sm">
              <span className="mb-1 block font-medium">Sampai jam</span>
              <input name="timeTo" type="time" defaultValue={edit?.timeTo ?? ""} className={inputCls} />
            </label>
          </div>
          <div className="flex flex-wrap gap-2 text-sm" aria-label="Hari berlaku">
            {DAYS.map(([v, l]) => (
              <label key={v} className="flex items-center gap-1 rounded-md border border-line px-2 py-1">
                <input type="checkbox" name="days" value={v} defaultChecked={days.has(v)} /> {l}
              </label>
            ))}
            <span className="self-center text-xs text-muted">Tidak dicentang = setiap hari. Jam memakai WIB.</span>
          </div>
        </fieldset>
        {edit ? (
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" name="active" defaultChecked={edit.active} /> Aktif
          </label>
        ) : null}
        <div>
          <Button type="submit" data-testid="promo-save">Simpan promo</Button>
        </div>
      </ActionForm>
    </Card>
  );
}

function Body({ d }: { d: Data }) {
  useTitle("Promo");
  const [editing, setEditing] = useState<Promo | null | "new">(null);
  const name = (id?: string) => d.products.find((p) => p.id === id)?.name ?? "produk";
  const now = new Date();
  return (
    <div className="grid gap-5">
      <PageHeader title="Promo" subtitle="Harga promo, beli X gratis Y, tebus murah, dan diskon minimal belanja. Berlaku untuk toko/cabang ini, otomatis di kasir web dan aplikasi HP (juga saat offline).">
        {editing === null ? <Button onClick={() => setEditing("new")} data-testid="promo-new">+ Promo baru</Button> : null}
      </PageHeader>
      {editing !== null ? <PromoForm key={editing === "new" ? "new" : editing.id} d={d} edit={editing === "new" ? null : editing} onDone={() => setEditing(null)} /> : null}
      {d.promos.length === 0 ? (
        <Empty title="Belum ada promo">Buat promo pertama, misalnya harga coret produk terlaris atau tebus murah untuk belanja di atas Rp50.000.</Empty>
      ) : (
        <div className="grid gap-3 lg:grid-cols-2" data-testid="promo-list">
          {d.promos.map((p) => {
            const live = promoActiveAt(p, now);
            return (
              <Card key={p.id} className="p-4">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0">
                    <p className="font-bold">{p.name}</p>
                    <p className="text-sm text-muted">{promoSummary(p, name)}</p>
                    <p className="mt-1 text-xs text-muted">
                      {[p.startDate || p.endDate ? `${p.startDate || "…"} s/d ${p.endDate || "…"}` : "", p.days ? "Hari: " + p.days.split(",").map((x) => DAYS[Number(x) - 1]?.[1]).join(", ") : "", p.timeFrom || p.timeTo ? `Jam ${p.timeFrom || "00:00"}–${p.timeTo || "24:00"} WIB` : ""].filter(Boolean).join(" · ") || "Berlaku setiap saat"}
                    </p>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone="blue">{PROMO_KIND_LABEL[p.kind]}</Badge>
                    {!p.active ? <Badge tone="gray">Mati</Badge> : live ? <Badge tone="green">Berlaku sekarang</Badge> : <Badge tone="yellow">Di luar jadwal</Badge>}
                  </div>
                </div>
                <div className="mt-3 flex flex-wrap gap-2">
                  <Button variant="secondary" onClick={() => setEditing(p)}>Ubah</Button>
                  <ActionForm action={togglePromo}>
                    <input type="hidden" name="id" value={p.id} />
                    <input type="hidden" name="active" value={p.active ? "0" : "1"} />
                    <Button type="submit" variant="secondary">{p.active ? "Matikan" : "Aktifkan"}</Button>
                  </ActionForm>
                  <ActionForm action={(fd) => (window.confirm(`Hapus promo "${p.name}"?`) ? deletePromo(fd) : Promise.resolve(undefined))}>
                    <input type="hidden" name="id" value={p.id} />
                    <Button type="submit" variant="danger">Hapus</Button>
                  </ActionForm>
                </div>
              </Card>
            );
          })}
        </div>
      )}
      <Card className="p-4">
        <h2 className="text-base font-bold">Pemakaian promo {d.monthLabel}</h2>
        {d.usage.length === 0 ? (
          <p className="mt-2 text-sm text-muted">Belum ada transaksi dengan promo bulan ini.</p>
        ) : (
          <div className="mt-2 overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-muted">
                  <th className="py-1 pr-3">Promo</th>
                  <th className="py-1 pr-3">Jenis</th>
                  <th className="py-1 pr-3 text-right">Transaksi</th>
                  <th className="py-1 text-right">Hemat pembeli</th>
                </tr>
              </thead>
              <tbody>
                {d.usage.map((u) => (
                  <tr key={u.promoId} className="border-t border-line">
                    <td className="py-1 pr-3">{u.name}</td>
                    <td className="py-1 pr-3">{PROMO_KIND_LABEL[u.kind] ?? u.kind}</td>
                    <td className="py-1 pr-3 text-right">{u.sales}</td>
                    <td className="py-1 text-right">{formatRupiah(u.amount)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
