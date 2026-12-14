import Link from "next/link";
import type { ReactNode } from "react";
import { BrandLogo } from "@/components/brand-logo";
import type { LegalInfo } from "@/lib/legal";

// Kerangka halaman hukum: judul, tanggal berlaku, daftar isi, isi, dan kontak.
export function LegalPage({ title, info, logoUrl, sections, children, meta }: { title: string; info: LegalInfo; logoUrl: string | null; sections: { id: string; title: string }[]; children: ReactNode; meta?: ReactNode }) {
  return (
    <main className="min-h-screen bg-paper text-ink">
      <header className="mx-auto flex max-w-3xl items-center justify-between px-4 py-5">
        <Link href="/" aria-label={info.brand}>
          <BrandLogo name={info.brand} logoUrl={logoUrl} size="sm" />
        </Link>
        <nav className="flex flex-wrap justify-end gap-x-4 gap-y-1 text-sm font-semibold">
          <Link href="/privasi" className="hover:underline">Privasi</Link>
          <Link href="/syarat" className="hover:underline">Syarat</Link>
          <Link href="/refund" className="hover:underline">Refund</Link>
          <Link href="/faq" className="hover:underline">FAQ</Link>
        </nav>
      </header>
      <article className="mx-auto max-w-3xl px-4 pb-20">
        <h1 className="text-3xl font-black tracking-tight sm:text-4xl">{title}</h1>
        <p className="mt-2 text-sm text-muted">{meta ?? <>Berlaku sejak {info.effectiveDate} · {info.company}</>}</p>
        <nav aria-label="Daftar isi" className="mt-6 rounded-2xl border border-line bg-surface p-4 text-sm">
          <p className="mb-2 font-bold">Daftar isi</p>
          <ol className="list-decimal space-y-1 pl-5">
            {sections.map((s) => (
              <li key={s.id}>
                <a href={`#${s.id}`} className="text-brand hover:underline">{s.title}</a>
              </li>
            ))}
          </ol>
        </nav>
        <div className="legal mt-8 space-y-4 leading-relaxed">{children}</div>
        <section className="mt-10 rounded-2xl border border-line bg-surface p-5 text-sm">
          <p className="font-bold">Kontak</p>
          <p className="mt-1">{info.company}{info.address ? `, ${info.address}` : ""}</p>
          {info.email ? <p>Email: <a className="text-brand underline" href={`mailto:${info.email}`}>{info.email}</a></p> : null}
          {info.whatsapp ? <p>WhatsApp: {info.whatsapp}</p> : null}
          {!info.email && !info.whatsapp ? <p className="text-muted">Hubungi kami lewat bagian Kontak di halaman utama.</p> : null}
        </section>
      </article>
    </main>
  );
}

export function H2({ id, children }: { id: string; children: ReactNode }) {
  return <h2 id={id} className="scroll-mt-6 pt-4 text-xl font-extrabold">{children}</h2>;
}
