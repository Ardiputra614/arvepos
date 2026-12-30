import { useState } from "react";
import { ActionForm } from "@/components/action-form";
import { Button, Card } from "@/components/ui";
import { ORDER_SOURCES } from "@/lib/order-source";
import { callAction } from "@/runtime/actions";

export type PosSettings = {
  cashRounding: number;
  allowNegativeStock: boolean;
  pinVoid: boolean;
  pinDiscount: boolean;
  pinRemoveItem: boolean;
  pointsOff?: boolean;
  pointEarnEvery?: number;
  pointValue?: number;
  pointMinRedeem?: number;
  cashierMaxDiscount?: number;
  /** Asal pesanan yang tampil di kasir; kosong = tidak ditanyakan. */
  orderSources?: string[];
};

function Section({ title, hint }: { title: string; hint: string }) {
  return (
    <div className="sm:col-span-2 border-t border-line pt-3 first:border-t-0 first:pt-0">
      <h3 className="font-semibold">{title}</h3>
      <p className="text-xs text-muted">{hint}</p>
    </div>
  );
}

/** Aturan poin pelanggan toko (server lama: 1 poin per Rp10.000, 1 poin = Rp100). */
export function pointRules(pos?: Partial<PosSettings> | null) {
  return {
    enabled: !pos?.pointsOff,
    earnEvery: pos?.pointEarnEvery && pos.pointEarnEvery > 0 ? pos.pointEarnEvery : 10000,
    value: pos?.pointValue && pos.pointValue > 0 ? pos.pointValue : 100,
    minRedeem: pos?.pointMinRedeem && pos.pointMinRedeem > 0 ? pos.pointMinRedeem : 0,
  };
}

/* eslint-disable @typescript-eslint/no-explicit-any */
const savePos = (...args: any[]): Promise<any> => callAction("settings.savePos", args);
const setPin = (...args: any[]): Promise<any> => callAction("profile.setPin", args);
/* eslint-enable @typescript-eslint/no-explicit-any */

const sel = "w-full rounded-md border border-line bg-surface px-2 py-2 text-sm";

function YesNo({ name, label, hint, value }: { name: string; label: string; hint: string; value: boolean }) {
  return (
    <label className="block text-sm">
      <span className="mb-1 block font-medium">{label}</span>
      <select name={name} defaultValue={value ? "1" : "0"} className={sel}>
        <option value="1">Ya</option>
        <option value="0">Tidak</option>
      </select>
      <span className="mt-1 block text-xs text-muted">{hint}</span>
    </label>
  );
}

// Asal pesanan yang dicentang tampil sebagai tombol di kasir.
function OrderSourcePicker({ value }: { value: string[] }) {
  const [on, setOn] = useState(value);
  return (
    <fieldset className="text-sm sm:col-span-2" data-testid="order-sources">
      <legend className="mb-1 font-medium">Tanyakan asal pesanan di kasir</legend>
      <input type="hidden" name="orderSources" value={on.join(",")} />
      <div className="flex flex-wrap gap-x-5 gap-y-2">
        {ORDER_SOURCES.map(([k, label]) => (
          <label key={k} className="flex items-center gap-2">
            <input type="checkbox" checked={on.includes(k)} onChange={(e) => setOn((v) => (e.target.checked ? [...v, k] : v.filter((x) => x !== k)))} />
            {label}
          </label>
        ))}
      </div>
      <span className="mt-1 block text-xs text-muted">Yang dicentang tampil di kasir di samping &quot;Di toko&quot;, dan dirinci di Laporan. Kosongkan semua bila tidak dipakai. Hanya catatan, tidak tersambung ke aplikasi GoFood atau GrabFood.</span>
    </fieldset>
  );
}

// Pengaturan kasir per toko/cabang: pembulatan tunai, stok minus, dan kapan kasir perlu PIN supervisor.
export function PosSettingsCard({ pos, canEdit, supervisorCount }: { pos: PosSettings; canEdit: boolean; supervisorCount: number }) {
  return (
    <Card className="max-w-3xl space-y-3 p-4">
      <div>
        <h2 className="font-semibold">Aturan kasir</h2>
        <p className="text-sm text-muted">Semua opsional. Bawaannya sudah langsung jalan; ubah hanya bila perlu. Berlaku untuk toko/cabang ini, di kasir web dan aplikasi HP.</p>
      </div>
      {canEdit ? (
        <ActionForm action={savePos} className="grid gap-4 sm:grid-cols-2">
          <Section title="Pembayaran dan stok" hint="Pembulatan uang tunai dan penjualan saat stok habis." />
          <label className="block text-sm">
            <span className="mb-1 block font-medium">Pembulatan tunai</span>
            <select name="cashRounding" defaultValue={String(pos.cashRounding)} className={sel}>
              <option value="0">Tidak dibulatkan</option>
              <option value="100">Ke bawah Rp100</option>
              <option value="500">Ke bawah Rp500</option>
            </select>
            <span className="mt-1 block text-xs text-muted">Hanya pembayaran tunai. Contoh Rp23.450 menjadi Rp23.400. Struk menampilkan baris Pembulatan.</span>
          </label>
          <YesNo name="allowNegativeStock" label="Tetap bisa jual walau stok habis (stok boleh minus)" value={pos.allowNegativeStock}
            hint="Cocok bila barang datang belum diinput. Produk minus ditandai di Stok. Barang dengan batch kedaluwarsa (apotek) tetap tidak boleh minus." />
          <OrderSourcePicker value={pos.orderSources ?? []} />
          <Section title="Diskon dan keamanan kasir" hint="Hanya untuk pengguna berperan Kasir. Owner, Admin, dan Manager tidak pernah dimintai PIN." />
          <label className="block text-sm">
            <span className="mb-1 block font-medium">Batas diskon kasir tanpa persetujuan</span>
            <select name="cashierMaxDiscount" defaultValue={String(pos.cashierMaxDiscount ?? 10)} className={sel} data-testid="cashier-max-discount">
              {[0, 5, 10, 15, 20, 25, 30, 50, 100].map((v) => (
                <option key={v} value={v}>{v === 100 ? "100% (bebas, tanpa batas)" : v === 0 ? "0% (semua diskon perlu persetujuan)" : `${v}% dari subtotal`}</option>
              ))}
            </select>
            <span className="mt-1 block text-xs text-muted">Pilih 100% bila kasir dipercaya memberi diskon berapa saja.</span>
          </label>
          <YesNo name="pinDiscount" label="Diskon di atas batas boleh dengan PIN supervisor" value={pos.pinDiscount}
            hint="Bila Tidak, kasir tidak bisa memberi diskon di atas batas." />
          <YesNo name="pinVoid" label="Kasir boleh batal/retur dengan PIN supervisor" value={pos.pinVoid}
            hint="Bila Tidak, hanya Owner, Admin, dan Manager yang bisa batal/retur." />
          <YesNo name="pinRemoveItem" label="Hapus barang di keranjang perlu PIN supervisor" value={pos.pinRemoveItem}
            hint="Mencegah barang dihapus diam-diam setelah discan. Biarkan Tidak untuk toko kecil." />
          <Section title="Poin pelanggan" hint="Pelanggan yang dipilih di kasir mendapat poin dari total belanja, dan bisa menukar poin sebagai potongan." />
          <YesNo name="pointsEnabled" label="Poin pelanggan aktif" value={!pos.pointsOff} hint="Bila tidak, transaksi tidak menambah poin dan poin tidak bisa ditukar." />
          <label className="block text-sm">
            <span className="mb-1 block font-medium">Dapat 1 poin setiap belanja (Rp)</span>
            <input name="pointEarnEvery" type="number" min={1000} max={10000000} step={1} required defaultValue={pointRules(pos).earnEvery} className={sel} data-testid="point-earn-every" />
            <span className="mt-1 block text-xs text-muted">Contoh 10.000: belanja Rp47.500 dapat 4 poin (dibulatkan ke bawah).</span>
          </label>
          <label className="block text-sm">
            <span className="mb-1 block font-medium">Nilai 1 poin saat ditukar (Rp)</span>
            <input name="pointValue" type="number" min={1} max={1000000} step={1} required defaultValue={pointRules(pos).value} className={sel} data-testid="point-value" />
            <span className="mt-1 block text-xs text-muted">Contoh 100: 50 poin = potongan Rp5.000.</span>
          </label>
          <label className="block text-sm">
            <span className="mb-1 block font-medium">Minimal poin sekali tukar</span>
            <input name="pointMinRedeem" type="number" min={0} max={1000000} step={1} defaultValue={pointRules(pos).minRedeem} className={sel} />
            <span className="mt-1 block text-xs text-muted">0 = boleh tukar berapa saja.</span>
          </label>
          <div className="sm:col-span-2 flex flex-wrap items-center gap-3">
            <Button type="submit" data-testid="pos-settings-save">Simpan pengaturan kasir</Button>
            {(pos.pinVoid || pos.pinDiscount || pos.pinRemoveItem) && supervisorCount === 0 ? (
              <span className="text-xs text-muted">Belum ada Owner/Admin/Manager yang mengatur PIN. Atur di menu Akun saya › PIN saya.</span>
            ) : null}
          </div>
        </ActionForm>
      ) : (
        <p className="text-sm text-muted">Hanya Owner dan Admin yang bisa mengubah pengaturan ini.</p>
      )}
    </Card>
  );
}

// PIN pribadi (6 angka): ganti kasir cepat (kasir, staf gudang) atau menyetujui tindakan kasir (Owner/Admin/Manager).
export function MyPinCard({ hasPin }: { hasPin?: boolean }) {
  return (
    <Card className="max-w-3xl space-y-3 p-4">
      <div>
        <h2 className="font-semibold">PIN saya</h2>
        <p className="text-sm text-muted">
          {hasPin === undefined ? "" : hasPin ? "PIN sudah diatur. " : "Belum ada PIN. "}PIN 6 angka. Kasir dan staf gudang memakainya untuk ganti kasir cepat di aplikasi HP. Owner, Admin, dan Manager memakainya hanya untuk menyetujui batal, retur, atau diskon besar di perangkat kasir, dan tetap masuk dengan password. Salah 5 kali, PIN dikunci 15 menit.
        </p>
      </div>
      <ActionForm action={setPin} className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
        <label className="block text-sm">
          <span className="mb-1 block font-medium">PIN baru (kosongkan untuk menghapus)</span>
          <input name="pin" type="password" inputMode="numeric" pattern="[0-9]{6}" minLength={6} maxLength={6} autoComplete="new-password" className={sel} data-testid="my-pin" />
        </label>
        <label className="block text-sm">
          <span className="mb-1 block font-medium">Password akun (konfirmasi)</span>
          <input name="password" type="password" required autoComplete="current-password" className={sel} />
        </label>
        <Button type="submit" data-testid="my-pin-save">Simpan PIN</Button>
      </ActionForm>
    </Card>
  );
}
