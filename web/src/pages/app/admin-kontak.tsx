import { WithPage, useTitle } from "@/runtime/page";
import { saveContact } from "@/app/actions/landing";
import { ActionForm } from "@/components/action-form";
import { Button, Card, Field, Input, PageHeader } from "@/components/ui";
import Link from "next/link";
import type { Contact } from "@/components/contact-card";

// Super Admin › Kontak: WhatsApp, alamat, email, dan media sosial. Tampil di /kontak, bagian Kontak halaman utama,
// menu Bantuan di aplikasi web, dan menu "Hubungi kami" di aplikasi HP.
type Data = { contact: Contact };

const FIELDS: { k: keyof Contact; label: string; hint?: string; placeholder?: string; type?: string; max: number; area?: boolean }[] = [
  { k: "whatsapp", label: "Nomor WhatsApp", hint: "Mis. 0812xxxx. Tombol chat WhatsApp ikut tampil.", placeholder: "0812…", max: 20 },
  { k: "phone", label: "Telepon (opsional)", max: 24 },
  { k: "email", label: "Email", type: "email", max: 100, placeholder: "halo@…" },
  { k: "address", label: "Alamat", max: 240, area: true },
  { k: "mapsUrl", label: "Tautan Google Maps (opsional)", hint: "Alamat menjadi tautan ke peta.", placeholder: "https://maps.app.goo.gl/…", max: 300 },
  { k: "hours", label: "Jam layanan (opsional)", placeholder: "Senin–Sabtu 08.00–20.00 WIB", max: 80 },
  { k: "instagram", label: "Instagram", placeholder: "https://instagram.com/…", max: 300 },
  { k: "tiktok", label: "TikTok", placeholder: "https://tiktok.com/@…", max: 300 },
  { k: "youtube", label: "YouTube", placeholder: "https://youtube.com/@…", max: 300 },
  { k: "facebook", label: "Facebook (opsional)", placeholder: "https://facebook.com/…", max: 300 },
];

export default function AdminContactPage() {
  useTitle("Kontak");
  return (
    <WithPage<Data> name="kontak">
      {(d) => (
        <div className="max-w-2xl">
          <PageHeader title="Kontak" />
          <Card className="p-4">
            <p className="mb-4 text-sm text-muted">
              Tampil di halaman <Link href="/kontak" className="font-semibold text-brand underline">/kontak</Link>, bagian Kontak di halaman utama, menu
              Hubungi kami di aplikasi web, dan aplikasi HP. Kosongkan isian yang tidak dipakai.
            </p>
            {/* key: setelah disimpan, form dibuat ulang dengan isi terbaru dari server. */}
            <ActionForm key={JSON.stringify(d.contact)} action={(fd) => saveContact(fd)} className="grid gap-4">
              {FIELDS.map((f) => (
                <Field key={f.k} label={f.label} hint={f.hint}>
                  {f.area ? (
                    <textarea name={f.k} defaultValue={d.contact[f.k] ?? ""} maxLength={f.max} rows={3} className="w-full rounded-xl border border-line bg-surface px-3 py-2" />
                  ) : (
                    <Input name={f.k} type={f.type ?? "text"} defaultValue={d.contact[f.k] ?? ""} maxLength={f.max} placeholder={f.placeholder} />
                  )}
                </Field>
              ))}
              <div>
                <Button type="submit">Simpan kontak</Button>
              </div>
            </ActionForm>
          </Card>
        </div>
      )}
    </WithPage>
  );
}
