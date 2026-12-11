"use client";

import Link from "next/link";
import { useActionState, useState } from "react";
import { registerStore } from "@/app/actions/auth";
import { Button, ErrorText, Field, Input, Select } from "@/components/ui";
import { SELECTABLE_TYPES, BUSINESS_TYPE_INFO } from "@/lib/business-types";
import { RegionPicker } from "@/components/region-picker";

export function RegisterForm({ initialType = "UMUM", betaOpen = false }: { initialType?: string; betaOpen?: boolean }) {
  const [state, action, pending] = useActionState(registerStore, undefined);
  const v = state?.values;

  return (
    // key: setelah gagal, form dibuat ulang dengan isian sebelumnya (React mengosongkan form setelah submit).
    <form key={v ? JSON.stringify(v) : "baru"} action={action} className="space-y-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Daftarkan toko</h1>
        <p className="mt-1 text-sm text-muted">Kamu otomatis menjadi Owner. Karyawan bisa ditambahkan setelah masuk.</p>
      </div>
      <ErrorText>{state?.error}</ErrorText>
      <Field label="Nama toko">
        <Input name="storeName" required autoFocus maxLength={80} defaultValue={v?.storeName} />
      </Field>
      <Field label="Jenis usaha">
        <BusinessTypeSelect initial={v?.businessType || initialType} />
      </Field>
      <Field label="Alamat toko" hint="Nama jalan, nomor, RT/RW, patokan.">
        <Input name="address" required minLength={5} maxLength={200} defaultValue={v?.address} autoComplete="street-address" />
      </Field>
      <RegionPicker initial={{ provinceCode: v?.provinceCode, regencyCode: v?.regencyCode, districtCode: v?.districtCode }} />
      <Field label="Nomor HP / WhatsApp toko">
        <Input name="phone" type="tel" inputMode="tel" required placeholder="081234567890" maxLength={20} defaultValue={v?.phone} autoComplete="tel" />
      </Field>
      <Field label="Nama kamu">
        <Input name="name" autoComplete="name" required maxLength={80} defaultValue={v?.name} />
      </Field>
      <Field label="Email">
        <Input name="email" type="email" autoComplete="email" required defaultValue={v?.email} />
      </Field>
      <Field label="Password" hint="Minimal 8 karakter, maksimal 72.">
        <Input name="password" type="password" autoComplete="new-password" minLength={8} maxLength={72} required />
      </Field>
      {betaOpen ? (
        <div className="rounded-md border border-line p-3 text-sm">
          <p className="font-semibold">Ikut uji coba aplikasi Android (opsional)</p>
          <p className="mb-2 text-xs text-muted">Aplikasi Android kami sedang diuji sebelum tampil untuk umum di Play Store. Isi email Google yang dipakai di Play Store HP-mu untuk mendapat aksesnya.</p>
          <Input name="testerEmail" type="email" maxLength={100} placeholder="namamu@gmail.com" aria-label="Email Google di HP" defaultValue={v?.testerEmail} />
          <label className="mt-2 flex items-start gap-2 text-xs text-muted">
            <input type="checkbox" name="testerConsent" className="mt-0.5 size-4 accent-brand" />
            <span>Saya setuju email ini dimasukkan ke daftar penguji aplikasi di Google Play. Bisa ditarik kapan saja dari dashboard.</span>
          </label>
        </div>
      ) : null}
      <label className="flex items-start gap-3 rounded-md border border-line p-3 text-sm">
        <input type="checkbox" name="sample" defaultChecked={v ? v.sample === "on" : true} className="mt-0.5 size-4 accent-brand" />
        <span>
          <b>Isi data contoh</b>
          <span className="block text-xs text-muted">Produk/layanan contoh sesuai jenis usaha supaya bisa langsung mencoba kasir. Bisa dihapus sekali klik di Pengaturan.</span>
        </span>
      </label>
      <p className="rounded-md bg-brand-soft px-3 py-2 text-xs">
        Kamu mendapat <strong>trial Pro 14 hari</strong>, semua fitur aktif. Setelah trial, bila belum berlangganan, usaha otomatis turun ke paket Gratis; data tetap aman.
      </p>
      <p className="text-xs text-muted">
        Dengan mendaftar, kamu menyetujui{" "}
        <Link href="/syarat" target="_blank" className="font-semibold text-brand underline">Syarat Layanan</Link> dan{" "}
        <Link href="/privasi" target="_blank" className="font-semibold text-brand underline">Kebijakan Privasi</Link>.
      </p>
      <Button type="submit" disabled={pending} className="w-full">
        {pending ? "Membuat toko..." : "Mulai trial 14 hari"}
      </Button>
      <p className="text-center text-sm text-muted">
        Sudah punya akun?{" "}
        <Link href="/login" className="font-semibold text-brand underline">
          Masuk
        </Link>
      </p>
    </form>
  );
}

// Pilihan jenis usaha. Keterangan di bawah pilihan berubah sesuai pilihan.
function BusinessTypeSelect({ initial }: { initial: string }) {
  const [type, setType] = useState<keyof typeof BUSINESS_TYPE_INFO>((initial in BUSINESS_TYPE_INFO && initial !== "ANTREAN" ? initial : "UMUM") as keyof typeof BUSINESS_TYPE_INFO);
  return (
    <>
      <Select name="businessType" value={type} onChange={(e) => setType(e.target.value as keyof typeof BUSINESS_TYPE_INFO)}>
        {SELECTABLE_TYPES.map((t) => (
          <option key={t} value={t}>
            {BUSINESS_TYPE_INFO[t].label}
          </option>
        ))}
      </Select>
      <p className="mt-1 text-xs text-muted">{BUSINESS_TYPE_INFO[type].description}</p>
    </>
  );
}
