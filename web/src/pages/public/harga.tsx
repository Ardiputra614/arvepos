import { WithPage } from "@/runtime/page";
import { useEffect } from "react";
import Link from "next/link";
import { planLines, type PlanView } from "@/lib/plan-price";
import { homeFor } from "@/lib/roles";
import { BrandLogo } from "@/components/brand-logo";
// Halaman harga publik (SEO). Semua angka dibaca dari paket yang diatur Super Admin › Paket & harga,
// jadi selalu sama dengan yang ditagihkan. Tidak ada klaim harga pesaing (sulit dijaga tetap benar).

const rupiah = (n: number) =>
  new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(n);

function priceRange(plans: PlanView[]): string {
  const paid = plans
    .filter((p) => !p.isFree && p.priceMonthly > 0)
    .map((p) => p.priceMonthly);
  if (!paid.length) return "";
  const min = Math.min(...paid);
  const max = Math.max(...paid);
  return min === max ? rupiah(min) : `${rupiah(min)}–${rupiah(max)}`;
}

function faqs(plans: PlanView[], trialDays: number): { q: string; a: string }[] {
  const free = plans.find((p) => p.isFree);
  const yearly = plans.filter((p) => !p.isFree && p.yearlyDiscount > 0);
  const out = [
    {
      q: "Apakah ada masa coba?",
      a: `Ya. Setiap usaha baru mendapat trial ${trialDays} hari dengan semua fitur paket tertinggi, tanpa perlu membayar di depan.`,
    },
    {
      q: "Apa yang terjadi setelah trial selesai?",
      a: free
        ? `Kalau belum berlangganan, usaha otomatis pindah ke paket ${free.name} dan tetap bisa berjualan dengan batas paket itu. Data tidak dihapus.`
        : "Pilih paket di Pengaturan › Langganan untuk tetap memakai semua fitur.",
    },
    {
      q: "Harga dihitung per apa?",
      a: "Harga paket berlaku per usaha (toko atau cabang) per bulan. Punya beberapa cabang? Pilih jumlah cabang saat membayar; totalnya harga paket dikali jumlah cabang.",
    },
    {
      q: "Kalau memperpanjang, apakah jumlah pengguna bertambah?",
      a: "Tidak. Memperpanjang menambah masa aktif saja. Jumlah pengguna dan produk mengikuti batas paket yang dipilih; naikkan paket bila butuh lebih banyak.",
    },
    {
      q: "Bagaimana cara membayar?",
      a: "Owner atau Admin membayar dari menu Pengaturan › Langganan. Paket langsung aktif setelah pembayaran diterima.",
    },
  ];
  if (yearly.length) {
    const pct = [...new Set(yearly.map((p) => p.yearlyDiscount))].sort(
      (a, b) => a - b,
    );
    out.splice(3, 0, {
      q: "Ada potongan untuk bayar tahunan?",
      a: `Ada. Bayar 12 bulan sekaligus hemat ${pct.length === 1 ? `${pct[0]}%` : `${pct[0]}–${pct[pct.length - 1]}%`} (tergantung paket).`,
    });
  }
  return out;
}

/* eslint-disable @typescript-eslint/no-explicit-any, react-hooks/rules-of-hooks */
function useHargaTitle(brand: string, plans: PlanView[]) {
  useEffect(() => {
    const range = priceRange(plans);
    document.title = `Harga aplikasi kasir ${brand}${range ? `: mulai ${rupiah(Math.min(...plans.filter((p) => !p.isFree && p.priceMonthly > 0).map((p) => p.priceMonthly)))}/bulan` : ""}`;
  }, [brand, plans]);
}

export default function PricingPage() {
  return (
    <WithPage<any> name="harga">
      {(data) => {
        const brand = data.brand;
        const user = data.user;
        const plans: PlanView[] = data.plans;
        const base = data.base;
        const trialDays: number = data.trialDays ?? 14;
        const list = faqs(plans, trialDays);
        const cta = user
          ? { href: user.home, label: "Buka aplikasi" }
          : { href: "/register", label: `Coba gratis ${trialDays} hari` };
        useHargaTitle(brand.name, plans);
        const product = {
          "@context": "https://schema.org",
          "@type": "SoftwareApplication",
          name: brand.name,
          applicationCategory: "BusinessApplication",
          operatingSystem: "Web, Android",
          url: `${base}/harga`,
          offers: plans.map((p) => ({
            "@type": "Offer",
            name: p.name,
            price: String(p.isFree ? 0 : p.priceMonthly),
            priceCurrency: "IDR",
            url: `${base}/harga`,
            ...(p.isFree
              ? {}
              : {
                  priceSpecification: {
                    "@type": "UnitPriceSpecification",
                    price: p.priceMonthly,
                    priceCurrency: "IDR",
                    unitText: "bulan per usaha",
                  },
                }),
          })),
        };
        const faqLd = {
          "@context": "https://schema.org",
          "@type": "FAQPage",
          mainEntity: list.map((f) => ({
            "@type": "Question",
            name: f.q,
            acceptedAnswer: { "@type": "Answer", text: f.a },
          })),
        };
        const ld = (o: object) => JSON.stringify(o).replace(/</g, "\\u003c");

        return (
          <main className="min-h-screen bg-paper text-ink">
            <script
              type="application/ld+json"
              dangerouslySetInnerHTML={{ __html: ld(product) }}
            />
            <script
              type="application/ld+json"
              dangerouslySetInnerHTML={{ __html: ld(faqLd) }}
            />
            <header className="mx-auto flex max-w-6xl items-center justify-between px-4 py-5">
              <Link href="/" aria-label={brand.name}>
                <BrandLogo
                  name={brand.name}
                  logoUrl={brand.logoUrl}
                  size="sm"
                />
              </Link>
              <nav className="flex items-center gap-1 text-sm">
                <Link
                  href="/panduan"
                  className="rounded-lg px-3 py-2 font-semibold hover:bg-surface"
                >
                  Panduan
                </Link>
                {user ? null : (
                  <Link
                    href="/login"
                    className="rounded-lg px-3 py-2 font-semibold hover:bg-surface"
                  >
                    Masuk
                  </Link>
                )}
              </nav>
            </header>

            <section className="mx-auto max-w-6xl px-4 pb-10 pt-4">
              <p className="inline-flex rounded-full bg-brand-soft px-3 py-1 text-xs font-bold uppercase tracking-wider text-brand">
                Harga
              </p>
              <h1 className="mt-3 max-w-3xl text-4xl font-black leading-tight tracking-tight sm:text-5xl">
                Harga aplikasi kasir {brand.name}
              </h1>
              <p className="mt-4 max-w-2xl text-lg text-muted">
                Bayar per usaha per bulan, tanpa biaya pasang. Semua usaha baru
                bisa mencoba semua fitur {trialDays} hari dulu.
              </p>
              <Link
                href={cta.href}
                className="mt-6 inline-flex rounded-2xl bg-brand px-6 py-3 text-base font-bold text-brand-ink shadow-lg shadow-brand/30"
              >
                {cta.label}
              </Link>
            </section>

            <section
              className="mx-auto max-w-6xl px-4 pb-14"
              aria-label="Paket"
            >
              {plans.length ? (
                <div
                  className={`grid gap-5 md:grid-cols-2 ${plans.length >= 4 ? "xl:grid-cols-4" : plans.length === 3 ? "lg:grid-cols-3" : ""}`}
                >
                  {plans.map((p) => (
                    <article
                      key={p.code}
                      className={`flex flex-col rounded-3xl p-6 ${p.highlight ? "bg-brand text-brand-ink shadow-xl shadow-brand/30" : "border border-line bg-surface"}`}
                    >
                      <h2 className="flex items-center justify-between gap-2 text-xl font-bold">
                        {p.name}
                        {p.highlight ? (
                          <span className="rounded-full bg-brand-ink px-2.5 py-0.5 text-xs text-brand">
                            Paling populer
                          </span>
                        ) : null}
                      </h2>
                      {p.tagline ? (
                        <p className="mt-1 text-sm opacity-80">{p.tagline}</p>
                      ) : null}
                      <p className="mt-5">
                        <span className="text-3xl font-black">
                          {p.isFree ? "Rp 0" : rupiah(p.priceMonthly)}
                        </span>
                        <span className="ml-2 text-sm opacity-80">
                          {p.isFree ? "selamanya" : "per usaha / bulan"}
                        </span>
                      </p>
                      {!p.isFree && p.yearlyDiscount > 0 ? (
                        <p className="mt-1 text-sm font-semibold">
                          Hemat {p.yearlyDiscount}% bayar 12 bulan
                        </p>
                      ) : null}
                      <ul className="mt-5 flex-1 space-y-2 text-sm">
                        {planLines(p).map((line) => (
                          <li key={line} className="flex gap-2">
                            <span aria-hidden className="font-black">
                              ✓
                            </span>
                            <span>{line}</span>
                          </li>
                        ))}
                      </ul>
                      <Link
                        href={cta.href}
                        className={`mt-6 rounded-full px-5 py-3 text-center font-bold ${p.highlight ? "bg-brand-ink text-brand" : "border border-line hover:border-ink"}`}
                      >
                        {user
                          ? "Buka aplikasi"
                          : p.isFree
                            ? "Mulai gratis"
                            : "Coba dulu gratis"}
                      </Link>
                    </article>
                  ))}
                </div>
              ) : (
                <p className="rounded-2xl border border-line bg-surface p-6 text-muted">
                  Daftar paket sedang disiapkan. Hubungi kami untuk informasi
                  harga.
                </p>
              )}
            </section>

            <section className="mx-auto max-w-3xl px-4 pb-16">
              <h2 className="text-2xl font-black tracking-tight">
                Pertanyaan tentang harga
              </h2>
              <div className="mt-5 divide-y divide-line rounded-3xl border border-line bg-surface">
                {list.map((f) => (
                  <details key={f.q} className="group p-5">
                    <summary className="cursor-pointer list-none font-semibold">
                      {f.q}
                      <span
                        aria-hidden
                        className="float-right text-muted group-open:rotate-45"
                      >
                        +
                      </span>
                    </summary>
                    <p className="mt-2 text-muted">{f.a}</p>
                  </details>
                ))}
              </div>
            </section>

            <footer className="mx-auto flex max-w-6xl gap-4 px-4 pb-10 text-xs text-muted">
              <Link href="/unduh" className="hover:underline">
                Unduh aplikasi
              </Link>
              <Link href="/kontak" className="hover:underline">
                Kontak
              </Link>
              <Link href="/privasi" className="hover:underline">
                Kebijakan Privasi
              </Link>
              <Link href="/syarat" className="hover:underline">
                Syarat Layanan
              </Link>
            </footer>
          </main>
        );
      }}
    </WithPage>
  );
}
