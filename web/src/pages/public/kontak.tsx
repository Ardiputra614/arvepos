import { WithPage, useTitle } from "@/runtime/page";
import { ContactList, type Contact } from "@/components/contact-card";

// Halaman kontak publik. Isinya diatur Super Admin (Super Admin › Kontak, sama dengan bagian Kontak di halaman utama).
type Data = { brand: { name: string }; contact: Contact; title: string; subtitle: string };

export default function ContactPage() {
  return (
    <WithPage<Data> name="kontak">
      {(d) => <Body d={d} />}
    </WithPage>
  );
}

function Body({ d }: { d: Data }) {
  useTitle(`Kontak · ${d.brand.name}`);
  const fill = (s: string) => s.replaceAll("{brand}", d.brand.name);
  return (
    <div className="mx-auto max-w-2xl py-6">
      <h1 className="text-3xl font-black tracking-tight md:text-4xl">{d.title ? fill(d.title) : `Hubungi ${d.brand.name}`}</h1>
      <p className="mt-3 text-lg text-[var(--lp-muted)]">{d.subtitle ? fill(d.subtitle) : "Ada pertanyaan soal aplikasi, langganan, atau butuh bantuan? Hubungi kami lewat salah satu kontak di bawah."}</p>
      <div className="mt-8">
        <ContactList contact={d.contact} />
      </div>
    </div>
  );
}
