"use client";

import { useActionState } from "react";
import { saveSettings } from "@/app/actions/settings";
import { Button, ErrorText, Field, Input } from "@/components/ui";
import { BUSINESS_TYPE_INFO, isQueueOnly, type BusinessType } from "@/lib/business-types";
import { RegionPicker } from "@/components/region-picker";

export function SettingsForm({
  initial,
}: {
  initial: { name: string; address: string | null; phone: string | null; taxRate: number; serviceRate?: number; serviceLabel?: string | null; businessType: string; receiptFooter: string | null;
    provinceCode?: string | null; regencyCode?: string | null; districtCode?: string | null };
}) {
  const [state, action, pending] = useActionState(saveSettings, undefined);
  // Usaha antrean saja tidak memakai struk dan pajak.
  const queueOnly = isQueueOnly(initial.businessType);

  return (
    <form action={action} className="grid max-w-xl gap-4 p-4">
      <ErrorText>{state?.error}</ErrorText>
      {state?.ok ? (
        <p role="status" className="rounded-md bg-brand-soft px-3 py-2 text-sm text-brand">
          {state.ok}
        </p>
      ) : null}
      <Field label="Nama toko">
        <Input name="name" defaultValue={initial.name} required />
      </Field>
      <Field label="Alamat toko" hint="Nama jalan, nomor, RT/RW. Tampil di struk.">
        <Input name="address" required minLength={5} maxLength={200} defaultValue={initial.address ?? ""} />
      </Field>
      <RegionPicker initial={initial} />
      <Field label="Nomor HP / WhatsApp toko" hint="Tampil di struk.">
        <Input name="phone" type="tel" inputMode="tel" required placeholder="081234567890" maxLength={20} defaultValue={initial.phone ?? ""} />
      </Field>
      {queueOnly ? (
        <input type="hidden" name="receiptFooter" value={initial.receiptFooter ?? ""} />
      ) : (
        <Field label="Teks bawah struk" hint="Contoh: Terima kasih, barang yang sudah dibeli tidak bisa ditukar.">
          <Input name="receiptFooter" defaultValue={initial.receiptFooter ?? ""} maxLength={120} />
        </Field>
      )}
      <Field label="Jenis usaha" hint="Dipilih saat daftar dan tidak bisa diubah. Hubungi pengelola platform jika perlu diganti.">
        <Input value={BUSINESS_TYPE_INFO[initial.businessType as BusinessType]?.label ?? initial.businessType} readOnly disabled />
      </Field>
      {queueOnly ? (
        <input type="hidden" name="taxRate" value={initial.taxRate} />
      ) : (
        <>
          <Field label="Pajak penjualan (%)" hint="Isi 0 jika tidak memungut pajak. Contoh PPN: 11.">
            <Input name="taxRate" type="number" min={0} max={100} step="0.01" defaultValue={initial.taxRate} required />
          </Field>
          <Field label="Biaya layanan / service (%)" hint="Isi 0 jika tidak ada. Dihitung dari harga setelah diskon, sebelum pajak. Contoh: 5.">
            <Input name="serviceRate" type="number" min={0} max={50} step="0.01" defaultValue={initial.serviceRate ?? 0} />
          </Field>
          <Field label="Nama biaya layanan di struk" hint="Contoh: Service, Gratuity, Biaya kemasan.">
            <Input name="serviceLabel" defaultValue={initial.serviceLabel ?? ""} placeholder="Biaya layanan" maxLength={30} />
          </Field>
        </>
      )}
      <div>
        <Button type="submit" disabled={pending}>
          {pending ? "Menyimpan..." : "Simpan pengaturan"}
        </Button>
      </div>
    </form>
  );
}
