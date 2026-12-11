"use client";
import Link from "next/link";
import { startTransition, useActionState, useEffect, useRef, useState } from "react";
import { saveProduct } from "@/app/actions/products";
import { Button, ErrorText, Field, Input, Select } from "@/components/ui";
import { ImageUpload } from "@/components/image-upload";
import { CategoryPicker } from "@/components/category-picker";
import { VariantEditor, type VariantRowState } from "@/components/variant-editor";
import type { VariantAttr } from "@/lib/variants";
import { ProductUnitEditor } from "@/components/product-unit-editor";
import type { ProductUnit } from "@/lib/product-units";
import type { Features } from "@/lib/features";

const DEFAULT_ALL: Features = { barcode: true, priceTiers: true, variants: true, options: true, materials: true, cashierStock: false };

export type OptionGroupSummary = { id: string; name: string; rule: string; items: string; active: boolean };

const DEFAULT_UNIT: Record<string, string> = { PRODUCT: "pcs", SERVICE: "jasa" };
const UNITS = {
  PRODUCT: ["pcs", "kg", "gram", "liter", "ml", "pack", "dus", "botol", "lembar", "meter"],
  SERVICE: ["jasa", "kali", "jam", "kg", "potong", "paket", "unit", "pasang"],
};

type Initial = { id?:string; sku?:string; name?:string; category?:string; barcode?:string|null; description?:string|null; productType?:string; unit?:string; price?:number; memberPrice?:number; wholesalePrice?:number; cost?:number; stock?:number; minStock?:number; decimalStock?:boolean; active?:boolean; imageUrl?:string|null; units?:ProductUnit[]|null; drugClass?:string|null };
export function ProductForm({initial={},categories,imageUploadEnabled=false,variantAttrs=[],variantRows=[],optionGroups=[],selectedGroups=[],features=DEFAULT_ALL}:{features?:Features;initial?:Initial;categories:string[];imageUploadEnabled?:boolean;variantAttrs?:VariantAttr[];variantRows?:VariantRowState[];optionGroups?:OptionGroupSummary[];selectedGroups?:string[]}) {
 const [state,action,pending]=useActionState<{ error?: string } | undefined, FormData>((prev, fd) => saveProduct(prev, fd), undefined); // Kirim lewat onSubmit (bukan action=) supaya isian tidak dikosongkan React saat simpan gagal.
 const errorRef=useRef<HTMLParagraphElement>(null); useEffect(()=>{ if(state?.error) errorRef.current?.scrollIntoView({block:"center",behavior:"smooth"}); },[state]); const editing=Boolean(initial.id);
 // Jenis produk menentukan saran satuan dan apakah kolom stok tampil. Layanan tidak memakai stok.
 const [type,setType]=useState(initial.productType ?? "PRODUCT");
 const [unit,setUnit]=useState(initial.unit ?? (initial.productType === "SERVICE" ? "jasa" : "pcs"));
 const isService=type==="SERVICE";
 const [withVariants,setWithVariants]=useState(variantAttrs.length>0);
 const [prices,setPrices]=useState({price:initial.price ?? 0,memberPrice:initial.memberPrice ?? 0,wholesalePrice:initial.wholesalePrice ?? 0});
 const autoPrices={price:prices.price,memberPrice:prices.memberPrice || prices.price,wholesalePrice:prices.wholesalePrice || prices.memberPrice || prices.price};
 const [decimal,setDecimal]=useState(initial.decimalStock ?? false);
 function changeType(next:string){setType(next);const fromDefault=DEFAULT_UNIT[type];if(!unit.trim()||unit===fromDefault)setUnit(DEFAULT_UNIT[next]??"pcs");}
 return <form onSubmit={(e)=>{ e.preventDefault(); const fd=new FormData(e.currentTarget); startTransition(()=>action(fd)); }} data-product-form noValidate className="grid max-w-4xl gap-4 sm:grid-cols-2">
  {initial.id?<input type="hidden" name="id" value={initial.id}/>:null}
  <div className="sm:col-span-2"><Field label="Gambar produk"><ImageUpload name="imageUrl" initialUrl={initial.imageUrl} enabled={imageUploadEnabled}/></Field></div>
  <Field label="Nama"><Input name="name" defaultValue={initial.name} required autoFocus/></Field><Field label="SKU"><Input name="sku" defaultValue={initial.sku} required/></Field>
  {features.barcode?<Field label="Barcode"><Input name="barcode" defaultValue={initial.barcode ?? ""} placeholder="Scan / ketik barcode"/></Field>:<input type="hidden" name="barcode" value={initial.barcode ?? ""}/>}
  <Field label="Kategori"><CategoryPicker categories={categories} initial={initial.category}/></Field>
  <Field label="Jenis"><select name="productType" value={type} onChange={e=>changeType(e.target.value)} className="w-full rounded-md border border-line bg-surface px-3 py-2 text-sm"><option value="PRODUCT">Barang</option><option value="SERVICE">Layanan / Jasa</option></select></Field>
  <Field label={isService?"Satuan":"Satuan dasar"} hint={isService?"Sesuai cara menagih, mis. jasa, kali, jam, kg (laundry), potong.":"Mis. pcs, kg, liter, pack, dus."}><Input name="unit" value={unit} onChange={e=>setUnit(e.target.value)} list={isService?"unit-service":"unit-product"} required maxLength={20}/><datalist id="unit-product">{UNITS.PRODUCT.map(u=><option key={u} value={u}/>)}</datalist><datalist id="unit-service">{UNITS.SERVICE.map(u=><option key={u} value={u}/>)}</datalist></Field>
  {withVariants?<p className="rounded-md bg-brand-soft px-3 py-2 text-sm sm:col-span-2">Harga di bawah dipakai sebagai harga awal varian baru. Harga tiap varian diatur di tabel varian.</p>:null}
  <Field label="Harga umum (Rp)"><Input name="price" type="number" min={0} step={1} defaultValue={initial.price ?? 0} onChange={e=>setPrices(p=>({...p,price:Number(e.target.value)}))} required/></Field>
  {features.priceTiers?<><Field label="Harga member (Rp)"><Input name="memberPrice" type="number" min={0} step={1} defaultValue={initial.memberPrice ?? initial.price ?? 0} onChange={e=>setPrices(p=>({...p,memberPrice:Number(e.target.value)}))}/></Field>
  <Field label="Harga grosir (Rp)"><Input name="wholesalePrice" type="number" min={0} step={1} defaultValue={initial.wholesalePrice ?? initial.memberPrice ?? initial.price ?? 0} onChange={e=>setPrices(p=>({...p,wholesalePrice:Number(e.target.value)}))}/></Field></>:<><input type="hidden" name="memberPrice" value="0"/><input type="hidden" name="wholesalePrice" value="0"/></>}
  <Field label="Harga modal (Rp)"><Input name="cost" type="number" min={0} step={1} defaultValue={initial.cost ?? 0}/></Field>
  <Field label="Keterangan"><textarea name="description" defaultValue={initial.description ?? ""} className="min-h-24 w-full rounded-md border border-line bg-surface px-3 py-2 text-sm"/></Field>
  {!isService?<Field label="Batas stok menipis"><Input name="minStock" type="number" min={0} step="any" defaultValue={initial.minStock ?? 5}/></Field>:null}
  {!editing&&!isService&&!withVariants?<Field label="Stok awal"><Input name="stock" type="number" min={0} step="any" defaultValue={initial.stock ?? 0}/></Field>:null}
  <label className="flex items-center gap-2 text-sm"><input type="checkbox" name="decimalStock" checked={decimal} onChange={e=>setDecimal(e.target.checked)} className="size-4 accent-brand"/>{isService?"Izinkan qty desimal (contoh laundry 2,5 kg)":"Izinkan qty/stok desimal (contoh 1,5 kg)"}</label>
  {isService?<p className="text-sm text-muted sm:col-span-2">Layanan tidak memakai stok, jadi bisa dijual tanpa batas jumlah.</p>:null}
  {/* Golongan obat: hanya tampil untuk apotek (halaman mengirim initial.drugClass). */}
  {initial.drugClass!==undefined&&!isService?<Field label="Golongan obat"><Select name="drugClass" defaultValue={initial.drugClass ?? ""}><option value="">Bukan obat / tidak diatur</option><option value="BEBAS">Obat bebas</option><option value="BEBAS_TERBATAS">Bebas terbatas</option><option value="KERAS">Obat keras (wajib resep)</option><option value="PSIKOTROPIKA">Psikotropika (wajib resep)</option><option value="NARKOTIKA">Narkotika (wajib resep)</option></Select></Field>:null}
  {editing?<label className="flex items-center gap-2 text-sm"><input type="checkbox" name="active" defaultChecked={initial.active ?? true} className="size-4 accent-brand"/>Produk aktif</label>:null}
  {features.variants || variantAttrs.length ? <VariantEditor initialAttrs={variantAttrs} initialRows={variantRows} isService={isService} decimal={decimal} onEnabledChange={setWithVariants}/> : null}
  <ProductUnitEditor enabled={!isService&&!withVariants} initial={initial.units ?? []} base={unit} prices={autoPrices} barcode={features.barcode} tiers={features.priceTiers}/>
  {(isService||withVariants)&&initial.units?.length?<p className="text-sm text-danger sm:col-span-2">Hapus satuan tambahan dan simpan sebelum mengubah jenis produk atau memakai varian.</p>:null}
  {features.options || selectedGroups.length ? <section className="rounded-xl border border-line bg-paper/60 p-4 sm:col-span-2"><input type="hidden" name="optionGroupsSent" value="1"/>
   <div className="flex flex-wrap items-center justify-between gap-2"><div><p className="font-semibold">Pilihan tambahan</p><p className="text-sm text-muted">Ditanyakan di kasir setiap produk ini dipilih, mis. tingkat gula, es, level pedas, atau extra shot.</p></div><Link href="/products/options" className="text-sm font-medium text-brand underline">Kelola pilihan</Link></div>
   {optionGroups.length?<div className="mt-3 grid gap-2 sm:grid-cols-2">{optionGroups.map(g=><label key={g.id} className={`flex items-start gap-3 rounded-lg border border-line bg-surface p-3 text-sm ${g.active?"":"opacity-60"}`}><input type="checkbox" name="optionGroup" value={g.id} defaultChecked={selectedGroups.includes(g.id)} className="mt-0.5 size-4 accent-brand"/><span><span className="block font-medium">{g.name} <span className="font-normal text-muted">({g.rule}{g.active?"":", nonaktif"})</span></span><span className="block text-xs text-muted">{g.items}</span></span></label>)}</div>:<p className="mt-3 text-sm text-muted">Belum ada pilihan tambahan. <Link href="/products/options" className="text-brand underline">Buat dulu</Link>, mis. &quot;Tingkat gula&quot;: Normal, Less, Tanpa gula.</p>}
  </section> : null}
  <div className="flex flex-wrap items-center gap-2 sm:col-span-2"><Button type="submit" disabled={pending}>{pending?"Menyimpan...":"Simpan produk"}</Button><Link href="/products" className="rounded-md border border-line bg-surface px-4 py-2 text-sm font-semibold">Batal</Link>{state?.error ? <p ref={errorRef} role="alert" className="w-full rounded-md bg-danger-soft px-3 py-2 text-sm font-semibold text-danger sm:w-auto">{state.error}</p> : null}</div>
 </form>
}
