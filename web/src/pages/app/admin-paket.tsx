import { WithPage, useTitle } from "@/runtime/page";
import { PlanEditor } from "@/components/plan-editor";
import { ActionForm } from "@/components/action-form";
import { Button, Card, Field, Input, PageHeader } from "@/components/ui";
import { callAction } from "@/runtime/actions";

// Super Admin: tiga tingkat paket (harga, diskon tahunan, batas, fitur). Isi -1 untuk tanpa batas.

/* eslint-disable @typescript-eslint/no-explicit-any */
const saveTrialDays = (...args: any[]): Promise<any> => callAction("admin.saveTrialDays", args);
const savePlayPurchaseInfo = (...args: any[]): Promise<any> => callAction("admin.savePlayPurchaseInfo", args);
const savePlayBilling = (...args: any[]): Promise<any> => callAction("admin.savePlayBilling", args);
export default function PlansPage() {
  useTitle("Paket & harga");
  return (
    <WithPage<any> name="admin-paket">
      {(data) => {
  const plans = data.plans;
  const usage = new Map(Object.entries(data.usage as Record<string, number>));

  return (
    <>
      <PageHeader
        title="Paket & harga"
        subtitle="Isi -1 untuk tanpa batas. Perubahan langsung berlaku di halaman utama, halaman Langganan, dan batas usaha yang memakai paket itu. Tagihan yang sudah dibuat tidak berubah. Selama trial, usaha mendapat paket berbayar dengan urutan tertinggi; setelah trial atau langganan berakhir, usaha memakai paket Gratis."
      />
      <Card className="mb-5 p-5">
        <ActionForm action={saveTrialDays} className="flex flex-wrap items-end gap-3">
          <Field label="Lama trial usaha baru (hari)" hint={`${data.trialMin}–${data.trialMax} hari. Berlaku untuk usaha yang mendaftar sesudah disimpan; usaha yang sudah terdaftar tetap memakai tanggal akhir trial-nya (perpanjang per toko lewat Kelola toko › Atur trial). Halaman Harga, Syarat, halaman utama, dan Panduan bawaan ikut angka ini. Teks yang pernah kamu ubah di editor: tulis {trialDays} supaya ikut otomatis.`}>
            <Input name="days" type="number" min={data.trialMin} max={data.trialMax} defaultValue={data.trialDays} required className="w-32" />
          </Field>
          <Button type="submit">Simpan</Button>
        </ActionForm>
      </Card>
      <Card className="mb-5 space-y-3 p-5" data-testid="play-billing">
        <div>
          <h2 className="font-semibold">Jual paket di aplikasi Play Store (Google Play Billing)</h2>
          <p className="text-sm text-muted">
            Bila nyala, pemilik usaha bisa membeli paket di aplikasi versi Play Store dan membayar lewat Google Play. Bila mati,
            tempat tombol beli kosong; langganan yang sudah dibeli tetap diperpanjang dan bisa dikelola. Berlaku saat layar
            Langganan dibuka berikutnya, tanpa update aplikasi. Pembayaran web tidak terpengaruh.
            {data.playBillingReady ? "" : " Akun layanan Google Play belum diisi di server, jadi tombol beli belum akan tampil."}
          </p>
        </div>
        <ActionForm action={savePlayBilling} className="space-y-3">
          <div className="flex flex-wrap gap-3">
            {(data.playProducts as { code: string; name: string; productId: string; default: string }[]).map((x) => (
              <Field key={x.code} label={`ID produk ${x.name}`} hint={`Bawaan: ${x.default}`}>
                <Input name={`productId_${x.code}`} defaultValue={x.productId} placeholder={x.default} maxLength={40} pattern="[a-z0-9][a-z0-9_.]*" className="w-56" />
              </Field>
            ))}
          </div>
          <p className="text-sm text-muted">Harus sama persis dengan ID produk langganan di Play Console. Jangan diubah setelah ada pembeli.</p>
          <label className="flex items-center gap-2 text-sm font-medium">
            <input type="checkbox" name="enabled" defaultChecked={!!data.playBilling} className="h-4 w-4" />
            Jual paket di aplikasi Play Store
          </label>
          <Button type="submit">Simpan</Button>
        </ActionForm>
      </Card>
      <Card className="mb-5 space-y-3 p-5" data-testid="play-purchase-info">
        <div>
          <h2 className="font-semibold">Info pembelian di aplikasi Play Store</h2>
          <p className="text-sm text-muted">
            Bila nyala, halaman Langganan di aplikasi versi Play Store menampilkan daftar paket dan harga, serta tulisan
            "Lakukan pembelian paket melalui: {data.purchaseSite || "(APP_URL belum diisi)"}" tanpa tombol atau tautan.
            Notifikasi langganan di HP ikut menyebut situs itu. Aturan Google Play melarang mengarahkan pembelian ke luar
            Google Play; bila Google menegur atau rilis ditolak, matikan di sini. Aplikasi kembali netral saat dibuka berikutnya,
            tanpa perlu update. Aplikasi unduh langsung (bukan Play Store) selalu bisa membayar di aplikasi.
          </p>
        </div>
        <ActionForm action={savePlayPurchaseInfo} className="flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2 text-sm font-medium">
            <input type="checkbox" name="enabled" defaultChecked={!!data.playPurchaseInfo} className="h-4 w-4" />
            Tampilkan paket dan situs pembelian di aplikasi Play Store
          </label>
          <Button type="submit">Simpan</Button>
        </ActionForm>
      </Card>
      <div className="grid gap-5 lg:grid-cols-2 2xl:grid-cols-4">
        {plans.map((p: any) => (
          <Card key={p.code} className="p-5">
            <PlanEditor plan={p} users={usage.get(p.code) ?? 0} />
          </Card>
        ))}
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
