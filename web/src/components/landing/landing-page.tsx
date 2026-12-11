import Link from "next/link";
import { planLines, type PlanView } from "@/lib/plan-price";
import type { ReactNode } from "react";
import type { LandingContent, SectionKey, ThemeId } from "@/lib/landing-content";
import { BrandLogo } from "@/components/brand-logo";
import { BusinessTypePicker } from "@/components/landing/business-type-picker";
import { StoreButtons } from "@/components/store-buttons";
import { THEME_TOKENS, themeStyle } from "@/components/landing/themes";

export type LandingProps = {
  content: LandingContent;
  theme: ThemeId;
  brand: { name: string; logoUrl: string | null };
  /** Harga Pro per cabang per bulan, sudah diformat (mis. "Rp 99.000"), atau null jika belum diatur. */
  /** Paket yang dijual (dari Super Admin › Paket). */
  plans: PlanView[];
  /** Tujuan tombol untuk pengguna yang sudah login, mis. /dashboard. */
  appHref: string | null;
  /** Halaman unduh aplikasi (/unduh) bila ada Play Store, App Store, atau APK; atau null. */
  androidHref?: string | null;
  /** Tautan toko aplikasi resmi (tombol di hero). */
  stores?: { play: string | null; appStore: string | null };
  /** Situs produk antrean terpisah (klinik, bank, kantor layanan). */
  queueProductUrl?: string | null;
  /** Fungsi pengubah URL gambar (memperkecil gambar Cloudinary). */
  image: (url: string, width: number) => string;
};

// Halaman utama publik. Semua teks dan gambar dari database, urutan bagian mengikuti pengaturan.
export function LandingPage({ content: c, theme, brand, plans, appHref, image, androidHref = null, stores = { play: null, appStore: null }, queueProductUrl = null }: LandingProps) {
  const fill = (s: string) => s.replaceAll("{brand}", brand.name);
  const tokens = THEME_TOKENS[theme] ?? THEME_TOKENS.segar;
  const visible = (k: SectionKey) => isVisible(c, k);

  const nav: { href: string; label: string; key: SectionKey }[] = [
    { href: "#usaha", label: "Jenis usaha", key: "businessTypes" },
    { href: "#fitur", label: "Fitur", key: "features" },
    { href: "#harga", label: "Harga", key: "pricing" },
    { href: "#faq", label: "FAQ", key: "faq" },
    { href: "#kontak", label: "Kontak", key: "contact" },
  ];
  const navLinks = nav.filter((n) => visible(n.key));

  const sections: Record<SectionKey, () => ReactNode> = {
    stats: () => <Stats c={c} fill={fill} />,
    businessTypes: () => (
      <Section id="usaha" title={fill(c.businessTypes.title)} subtitle={fill(c.businessTypes.subtitle)}>
        <BusinessTypePicker
          items={c.businessTypes.items.map((i) => ({ ...i, name: fill(i.name), description: fill(i.description), points: i.points.map(fill), image: i.image ? image(i.image, 720) : "" }))}
        />
      </Section>
    ),
    features: () => (
      <Section id="fitur" title={fill(c.features.title)} subtitle={fill(c.features.subtitle)}>
        <ul className="grid gap-x-10 gap-y-9 sm:grid-cols-2 lg:grid-cols-3">
          {c.features.items.map((f, i) => (
            <li key={i} className="border-t-2 border-[var(--lp-line)] pt-5">
              <h3 className="text-lg font-bold tracking-tight">{fill(f.title)}</h3>
              <p className="mt-2 text-[var(--lp-muted)]">{fill(f.description)}</p>
            </li>
          ))}
        </ul>
      </Section>
    ),
    showcase: () => (
      <Section id="tampilan" title={fill(c.showcase.title)} subtitle={fill(c.showcase.subtitle)}>
        <div className="-mx-4 flex snap-x snap-mandatory gap-5 overflow-x-auto px-4 pb-4 md:-mx-8 md:px-8">
          {c.showcase.items.map((s, i) => (
            <figure key={i} className="w-[85%] shrink-0 snap-start sm:w-[60%] lg:w-[46%]">
              <div className="overflow-hidden rounded-xl border border-[var(--lp-line)] bg-[var(--lp-surface)]">
                <div aria-hidden className="flex gap-1.5 border-b border-[var(--lp-line)] px-3 py-2">
                  <span className="h-2.5 w-2.5 rounded-full bg-[var(--lp-line)]" />
                  <span className="h-2.5 w-2.5 rounded-full bg-[var(--lp-line)]" />
                  <span className="h-2.5 w-2.5 rounded-full bg-[var(--lp-line)]" />
                </div>
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={image(s.image, 1200)} alt={s.caption || `Tampilan aplikasi ${i + 1}`} loading="lazy" className="block w-full" />
              </div>
              {s.caption ? <figcaption className="mt-3 text-sm text-[var(--lp-muted)]">{fill(s.caption)}</figcaption> : null}
            </figure>
          ))}
        </div>
      </Section>
    ),
    steps: () => (
      <Section id="cara-mulai" title={fill(c.steps.title)}>
        <ol className="grid gap-8 md:grid-cols-3 md:gap-6">
          {c.steps.items.map((s, i) => (
            <li key={i} className="relative">
              <div className="flex items-center gap-4">
                <span className="grid h-11 w-11 shrink-0 place-items-center rounded-full bg-[var(--lp-accent)] text-lg font-extrabold text-[var(--lp-accent-ink)]">{i + 1}</span>
                {i < c.steps.items.length - 1 ? <span aria-hidden className="hidden h-0.5 flex-1 bg-[var(--lp-line)] md:block" /> : null}
              </div>
              <h3 className="mt-4 text-lg font-bold tracking-tight">{fill(s.title)}</h3>
              <p className="mt-2 max-w-sm text-[var(--lp-muted)]">{fill(s.description)}</p>
            </li>
          ))}
        </ol>
      </Section>
    ),
    about: () => (
      <Section id="tentang" title={fill(c.about.title)}>
        <div className={`grid gap-10 ${c.about.image ? "lg:grid-cols-2" : "lg:grid-cols-[1.3fr_1fr]"}`}>
          <div className="max-w-prose space-y-4 text-lg leading-relaxed">
            {fill(c.about.body)
              .split(/\n{2,}/)
              .filter(Boolean)
              .map((p, i) => (
                <p key={i} className="whitespace-pre-line">
                  {p}
                </p>
              ))}
          </div>
          <div className="space-y-6">
            {c.about.image ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={image(c.about.image, 960)} alt={fill(c.about.title)} loading="lazy" className="aspect-[4/3] w-full rounded-2xl object-cover" />
            ) : null}
            {c.about.points.length ? (
              <dl className="grid gap-5 sm:grid-cols-2 lg:grid-cols-1">
                {c.about.points.map((p, i) => (
                  <div key={i} className="rounded-xl bg-[var(--lp-surface)] p-5">
                    <dt className="font-bold">{fill(p.title)}</dt>
                    <dd className="mt-1 text-[var(--lp-muted)]">{fill(p.description)}</dd>
                  </div>
                ))}
              </dl>
            ) : null}
          </div>
        </div>
      </Section>
    ),
    pricing: () => <Pricing c={c} fill={fill} plans={plans} />,
    testimonials: () => (
      <Section id="testimoni" title={fill(c.testimonials.title)}>
        <div className="columns-1 gap-6 md:columns-2 lg:columns-3">
          {c.testimonials.items.map((t, i) => (
            <figure key={i} className="mb-6 break-inside-avoid rounded-2xl bg-[var(--lp-surface)] p-6">
              <blockquote className="text-lg leading-relaxed">“{fill(t.quote)}”</blockquote>
              <figcaption className="mt-5 flex items-center gap-3">
                {t.photo ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img src={image(t.photo, 96)} alt="" loading="lazy" className="h-10 w-10 rounded-full object-cover" />
                ) : (
                  <span aria-hidden className="grid h-10 w-10 place-items-center rounded-full bg-[var(--lp-accent)] font-bold text-[var(--lp-accent-ink)]">
                    {t.name.slice(0, 1).toUpperCase()}
                  </span>
                )}
                <span>
                  <span className="block font-semibold">{t.name}</span>
                  {t.role ? <span className="block text-sm text-[var(--lp-muted)]">{t.role}</span> : null}
                </span>
              </figcaption>
            </figure>
          ))}
        </div>
      </Section>
    ),
    faq: () => (
      <section id="faq" className="scroll-mt-20 px-4 py-16 md:px-8 md:py-24">
        <div className="mx-auto grid max-w-6xl gap-8 lg:grid-cols-[1fr_1.6fr] lg:gap-16">
          <h2 className="lp-h2">{fill(c.faq.title)}</h2>
          <div className="lp-faq divide-y divide-[var(--lp-line)] border-y border-[var(--lp-line)]">
            {c.faq.items.map((f, i) => (
              <details key={i} className="group">
                <summary className="flex cursor-pointer list-none items-start justify-between gap-6 py-5 text-lg font-semibold">
                  {fill(f.q)}
                  <span aria-hidden className="lp-faq-icon mt-0.5 text-2xl leading-none text-[var(--lp-accent)] transition-transform">
                    +
                  </span>
                </summary>
                <p className="max-w-prose whitespace-pre-line pb-6 text-[var(--lp-muted)]">{fill(f.a)}</p>
              </details>
            ))}
          </div>
        </div>
      </section>
    ),
    contact: () => <Contact c={c} fill={fill} />,
    cta: () => (
      <section className="px-4 py-16 md:px-8 md:py-24">
        <div className="mx-auto max-w-6xl rounded-3xl bg-[var(--lp-band)] px-6 py-12 text-[var(--lp-band-ink)] md:px-14 md:py-16">
          <div className="grid items-end gap-8 md:grid-cols-[1fr_auto]">
            <div>
              <h2 className="lp-h2">{fill(c.cta.title)}</h2>
              {c.cta.subtitle ? <p className="mt-4 max-w-xl text-lg opacity-85">{fill(c.cta.subtitle)}</p> : null}
            </div>
            <Link href={appHref ?? "/register"} className="lp-tag inline-block text-lg font-extrabold">
              {appHref ? "Buka aplikasi" : fill(c.cta.label) || "Coba gratis 14 hari"}
            </Link>
          </div>
        </div>
      </section>
    ),
  };

  return (
    <div className="lp flex min-h-screen flex-col" style={themeStyle(theme, c.accent)} data-theme={theme}>
      <a href="#isi" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded focus:bg-[var(--lp-tag)] focus:px-3 focus:py-2 focus:text-[#0f1b17]">
        Langsung ke isi
      </a>
      <header className="sticky top-0 z-40 border-b border-[var(--lp-line)] bg-[color-mix(in_srgb,var(--lp-bg)_88%,transparent)] backdrop-blur">
        <div className="mx-auto flex h-16 max-w-6xl items-center gap-6 px-4 md:px-8">
          <Link href="/" className="shrink-0">
            <BrandLogo name={brand.name} logoUrl={brand.logoUrl} />
          </Link>
          <nav aria-label="Bagian halaman" className="hidden flex-1 items-center gap-6 text-sm font-medium text-[var(--lp-muted)] lg:flex">
            {navLinks.map((n) => (
              <a key={n.href} href={n.href} className="hover:text-[var(--lp-ink)]">
                {n.label}
              </a>
            ))}
            <Link href="/panduan" className="hover:text-[var(--lp-ink)]">
              Panduan
            </Link>
            {androidHref ? (
              <Link href={androidHref} className="hover:text-[var(--lp-ink)]">
                Aplikasi
              </Link>
            ) : null}
          </nav>
          <div className="ml-auto flex items-center gap-2 lg:ml-0">
            {appHref ? (
              <Link href={appHref} className="rounded-full bg-[var(--lp-accent)] px-4 py-2 text-sm font-semibold text-[var(--lp-accent-ink)]">
                Buka aplikasi
              </Link>
            ) : (
              <>
                <Link href="/login" className="rounded-full px-3 py-2 text-sm font-semibold hover:bg-[var(--lp-surface)]">
                  {fill(c.nav.loginLabel) || "Masuk"}
                </Link>
                <Link href="/register" className="rounded-full bg-[var(--lp-accent)] px-4 py-2 text-sm font-semibold text-[var(--lp-accent-ink)]">
                  {fill(c.nav.ctaLabel) || "Daftar"}
                </Link>
              </>
            )}
          </div>
        </div>
      </header>

      <main id="isi" className="flex-1">
        <Hero c={c} fill={fill} variant={tokens.hero} appHref={appHref} image={image} androidHref={androidHref} stores={stores} />
        {c.order.filter(visible).map((k) => (
          <div key={k}>{sections[k]()}</div>
        ))}
      </main>

      <footer className="border-t border-[var(--lp-line)] px-4 py-10 md:px-8">
        <div className="mx-auto flex max-w-6xl flex-col gap-6 md:flex-row md:items-start md:justify-between">
          <div className="max-w-sm">
            <BrandLogo name={brand.name} logoUrl={brand.logoUrl} />
            {c.footer.text ? <p className="mt-3 text-sm text-[var(--lp-muted)]">{fill(c.footer.text)}</p> : null}
          </div>
          <nav aria-label="Tautan bawah" className="flex flex-wrap gap-x-6 gap-y-2 text-sm text-[var(--lp-muted)]">
            {navLinks.map((n) => (
              <a key={n.href} href={n.href} className="hover:text-[var(--lp-ink)]">
                {n.label}
              </a>
            ))}
            <Link href="/panduan" className="hover:text-[var(--lp-ink)]">
              Panduan
            </Link>
            <Link href="/login" className="hover:text-[var(--lp-ink)]">
              Masuk
            </Link>
            {androidHref ? (
              <Link href={androidHref} className="font-semibold text-[var(--lp-ink)] hover:underline">
                Unduh aplikasi
              </Link>
            ) : null}
          </nav>
        </div>
        <p className="mx-auto mt-8 flex max-w-6xl flex-wrap gap-x-4 gap-y-1 text-xs text-[var(--lp-muted)]">
          <span>© {new Date().getFullYear()} {brand.name}</span>
          <Link href="/harga" className="hover:text-[var(--lp-ink)] hover:underline">Harga</Link>
          <Link href="/panduan" className="hover:text-[var(--lp-ink)] hover:underline">Panduan</Link>
          <Link href="/kontak" className="hover:text-[var(--lp-ink)] hover:underline">Kontak</Link>
          <Link href="/privasi" className="hover:text-[var(--lp-ink)] hover:underline">Kebijakan Privasi</Link>
          <Link href="/syarat" className="hover:text-[var(--lp-ink)] hover:underline">Syarat Layanan</Link>
          {queueProductUrl ? (
            <a href={queueProductUrl} className="hover:text-[var(--lp-ink)] hover:underline">
              Butuh antrean saja (klinik, bank, kantor)? Lihat aplikasi antrean kami
            </a>
          ) : null}
        </p>
      </footer>
    </div>
  );
}

// Bagian yang ditampilkan: dicentang tampil, dan punya isi (bagian kosong tidak ditampilkan).
export function isVisible(c: LandingContent, k: SectionKey): boolean {
  switch (k) {
    case "stats":
      return c.stats.show && c.stats.items.length > 0;
    case "businessTypes":
      return c.businessTypes.show && c.businessTypes.items.length > 0;
    case "features":
      return c.features.show && c.features.items.length > 0;
    case "showcase":
      return c.showcase.show && c.showcase.items.length > 0;
    case "steps":
      return c.steps.show && c.steps.items.length > 0;
    case "about":
      return c.about.show && Boolean(c.about.body || c.about.points.length);
    case "pricing":
      return c.pricing.show;
    case "testimonials":
      return c.testimonials.show && c.testimonials.items.length > 0;
    case "faq":
      return c.faq.show && c.faq.items.length > 0;
    case "contact": {
      const k = c.contact;
      return k.show && Boolean(k.whatsapp || k.email || k.phone || k.address || k.instagram || k.facebook || k.tiktok || k.youtube);
    }
    case "cta":
      return c.cta.show;
  }
}

type Fill = (s: string) => string;

function Section({ id, title, subtitle, children }: { id: string; title: string; subtitle?: string; children: ReactNode }) {
  return (
    <section id={id} className="scroll-mt-20 px-4 py-16 md:px-8 md:py-24">
      <div className="mx-auto max-w-6xl">
        <div className="mb-10 max-w-2xl md:mb-14">
          <h2 className="lp-h2">{title}</h2>
          {subtitle ? <p className="mt-4 text-lg text-[var(--lp-muted)]">{subtitle}</p> : null}
        </div>
        {children}
      </div>
    </section>
  );
}

function Receipt({ c, fill, compact = false }: { c: LandingContent; fill: Fill; compact?: boolean }) {
  const h = c.hero;
  return (
    <div className={`relative ${compact ? "w-[17rem]" : "w-full max-w-[21rem]"}`}>
      <div aria-hidden className="lp-printer" />
      <div className="lp-slot">
        <div className="lp-paper" role="img" aria-label={`Struk: ${h.receiptLines.map((l) => fill(l.label)).join(", ")}`}>
          <p className="text-center text-base font-bold">{fill(h.receiptTitle)}</p>
          <p className="text-center text-[11px] text-[#5d6b66]">STRUK #0001</p>
          <div className="my-3 border-t border-dashed border-[#9aa7a1]" />
          <ul className="space-y-1">
            {h.receiptLines.map((l, i) => (
              <li key={i} className="flex justify-between gap-3">
                <span>{fill(l.label)}</span>
                <span className="shrink-0 font-bold">{fill(l.value)}</span>
              </li>
            ))}
          </ul>
          <div className="my-3 border-t border-dashed border-[#9aa7a1]" />
          <p className="flex justify-between font-bold">
            <span>{fill(h.receiptTotalLabel)}</span>
            <span>{fill(h.receiptTotalValue)}</span>
          </p>
          <p className="mt-4 text-center text-[11px] text-[#5d6b66]">Terima kasih</p>
        </div>
      </div>
      {h.receiptTotalValue ? (
        <p aria-hidden className="lp-tag lp-tag-in absolute -right-3 bottom-2 w-max text-xl font-black tracking-tight md:-right-8">
          {fill(h.receiptTotalValue)}
        </p>
      ) : null}
    </div>
  );
}

function Hero({ c, fill, variant, appHref, image, androidHref, stores }: { c: LandingContent; fill: Fill; variant: "plain" | "panel"; appHref: string | null; image: LandingProps["image"]; androidHref: string | null; stores: { play: string | null; appStore: string | null } }) {
  const h = c.hero;
  const secondaryHref = isVisible(c, "features") ? "#fitur" : isVisible(c, "businessTypes") ? "#usaha" : "#kontak";
  return (
    <section className="px-4 pb-10 pt-10 md:px-8 md:pb-16 md:pt-16">
      <div className="mx-auto grid max-w-6xl items-center gap-12 lg:grid-cols-[1.15fr_1fr]">
        <div>
          <h1 className="lp-display">{fill(h.title)}</h1>
          {h.subtitle ? <p className="mt-6 max-w-xl text-lg leading-relaxed text-[var(--lp-muted)] md:text-xl">{fill(h.subtitle)}</p> : null}
          <div className="mt-8 flex flex-wrap gap-3">
            <Link href={appHref ?? "/register"} className="rounded-full bg-[var(--lp-accent)] px-6 py-3 text-base font-bold text-[var(--lp-accent-ink)]">
              {appHref ? "Buka aplikasi" : fill(h.primaryLabel) || "Coba gratis 14 hari"}
            </Link>
            {h.secondaryLabel ? (
              <a href={secondaryHref} className="rounded-full border border-[var(--lp-line)] px-6 py-3 text-base font-semibold hover:border-[var(--lp-ink)]">
                {fill(h.secondaryLabel)}
              </a>
            ) : null}
          </div>
          {stores.play || stores.appStore ? (
            <div className="mt-5">
              <StoreButtons play={stores.play} appStore={stores.appStore} />
            </div>
          ) : androidHref ? (
            <Link href={androidHref} className="mt-4 inline-flex items-center gap-2 text-sm font-semibold text-[var(--lp-muted)] hover:text-[var(--lp-ink)]">
              <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden><path d="M12 3v12M7 10l5 5 5-5M5 21h14" /></svg>
              Unduh aplikasi Android (bisa offline)
            </Link>
          ) : null}
        </div>

        {h.image ? (
          <div className="relative pb-10 lg:pb-0">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={image(h.image, 1200)} alt="" fetchPriority="high" className="aspect-[4/3] w-full rounded-3xl object-cover" />
            <div className="absolute -bottom-6 left-4 hidden sm:block md:-left-8">
              <Receipt c={c} fill={fill} compact />
            </div>
          </div>
        ) : (
          <div className={`flex justify-center rounded-3xl px-6 pb-4 pt-10 lg:justify-end lg:px-14 ${variant === "panel" ? "bg-[var(--lp-accent)]" : ""}`}>
            <Receipt c={c} fill={fill} />
          </div>
        )}
      </div>
    </section>
  );
}

function Stats({ c, fill }: { c: LandingContent; fill: Fill }) {
  return (
    <section aria-label="Fakta singkat" className="px-4 md:px-8">
      <dl className="mx-auto grid max-w-6xl grid-cols-2 gap-y-6 border-y border-[var(--lp-line)] py-8 md:flex md:divide-x md:divide-[var(--lp-line)]">
        {c.stats.items.map((s, i) => (
          <div key={i} className="flex flex-col-reverse justify-end gap-1 pr-4 md:flex-1 md:px-6 md:first:pl-0">
            <dt className="text-sm text-[var(--lp-muted)]">{fill(s.label)}</dt>
            <dd className="text-2xl font-extrabold tracking-tight md:text-3xl">{fill(s.value)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

const rupiahLp = (n: number) => new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(n);

// Kartu trial dari editor landing, lalu paket dari Super Admin › Paket (harga sama dengan yang ditagihkan).
// Jika belum ada paket yang dijual, kartu Pro lama dari editor ditampilkan.
function Pricing({ c, fill, plans }: { c: LandingContent; fill: Fill; plans: PlanView[] }) {
  const p = c.pricing;
  const cards = plans.length ? plans : null;
  // Ada paket Gratis: kartu trial diganti kartu Gratis (trial 14 hari tetap berlaku untuk semua pendaftar).
  const hasFree = Boolean(cards?.some((x) => x.isFree));
  return (
    <Section id="harga" title={fill(p.title)} subtitle={fill(p.subtitle)}>
      <div className={`grid gap-6 md:grid-cols-2 ${cards && cards.length >= 3 ? "lg:grid-cols-2 xl:grid-cols-4" : "lg:max-w-4xl"}`}>
        {hasFree ? null : (
        <div className="flex flex-col rounded-2xl border border-[var(--lp-line)] bg-[var(--lp-surface)] p-7">
          <h3 className="text-xl font-bold">{fill(p.freeName)}</h3>
          <p className="mt-5">
            <span className="lp-tag inline-block text-2xl font-black">Rp 0</span>
          </p>
          <PlanList items={p.freeFeatures.map(fill)} />
          <Link href="/register" className="mt-8 rounded-full border border-[var(--lp-line)] px-5 py-3 text-center font-semibold hover:border-[var(--lp-ink)]">
            Coba gratis 14 hari
          </Link>
        </div>
        )}
        {cards ? (
          cards.map((plan) => (
            <div
              key={plan.code}
              className={
                plan.highlight
                  ? "flex flex-col rounded-2xl bg-[var(--lp-accent)] p-7 text-[var(--lp-accent-ink)]"
                  : "flex flex-col rounded-2xl border border-[var(--lp-line)] bg-[var(--lp-surface)] p-7"
              }
            >
              <h3 className="flex items-center justify-between gap-2 text-xl font-bold">
                {plan.name}
                {plan.highlight ? <span className="rounded-full bg-[var(--lp-accent-ink)] px-2.5 py-0.5 text-xs text-[var(--lp-accent)]">Paling populer</span> : null}
              </h3>
              {plan.tagline ? <p className="mt-1 text-sm opacity-80">{plan.tagline}</p> : null}
              <p className="mt-5 flex flex-wrap items-center gap-3">
                <span className={`lp-tag ${plan.highlight ? "lp-tag-pro" : ""} inline-block text-2xl font-black`}>{plan.isFree ? "Rp 0" : rupiahLp(plan.priceMonthly)}</span>
                <span className="text-sm opacity-85">{plan.isFree ? "selamanya" : "per usaha / bulan"}</span>
              </p>
              {plan.isFree ? (
                <p className="mt-2 text-sm font-semibold">Termasuk trial 14 hari semua fitur</p>
              ) : plan.yearlyDiscount > 0 ? (
                <p className="mt-2 text-sm font-semibold">Hemat {plan.yearlyDiscount}% bayar 12 bulan</p>
              ) : null}
              <PlanList items={planLines(plan)} />
              <Link
                href="/register"
                className={
                  plan.highlight
                    ? "mt-8 rounded-full bg-[var(--lp-accent-ink)] px-5 py-3 text-center font-bold text-[var(--lp-accent)]"
                    : "mt-8 rounded-full border border-[var(--lp-line)] px-5 py-3 text-center font-semibold hover:border-[var(--lp-ink)]"
                }
              >
                {plan.isFree ? "Mulai gratis" : "Mulai sekarang"}
              </Link>
            </div>
          ))
        ) : (
          <div className="flex flex-col rounded-2xl bg-[var(--lp-accent)] p-7 text-[var(--lp-accent-ink)]">
            <h3 className="text-xl font-bold">{fill(p.proName)}</h3>
            <p className="mt-5 flex flex-wrap items-center gap-3">
              <span className="lp-tag lp-tag-pro inline-block text-2xl font-black">{fill(p.proPriceFallback)}</span>
            </p>
            <PlanList items={p.proFeatures.map(fill)} />
            <Link href="/register" className="mt-8 rounded-full bg-[var(--lp-accent-ink)] px-5 py-3 text-center font-bold text-[var(--lp-accent)]">
              Mulai sekarang
            </Link>
          </div>
        )}
      </div>
      {p.note ? <p className="mt-6 max-w-2xl text-sm text-[var(--lp-muted)]">{fill(p.note)}</p> : null}
    </Section>
  );
}

function PlanList({ items }: { items: string[] }) {
  return (
    <ul className="mt-6 flex-1 space-y-2.5">
      {items.map((f) => (
        <li key={f} className="flex gap-3">
          <span aria-hidden className="font-black">
            ✓
          </span>
          <span>{f}</span>
        </li>
      ))}
    </ul>
  );
}

function Contact({ c, fill }: { c: LandingContent; fill: Fill }) {
  const k = c.contact;
  const rows: { label: string; value: string; href?: string }[] = [];
  if (k.whatsapp) rows.push({ label: "WhatsApp", value: `+${k.whatsapp}`, href: `https://wa.me/${k.whatsapp}` });
  if (k.phone) rows.push({ label: "Telepon", value: k.phone, href: `tel:${k.phone.replace(/[^\d+]/g, "")}` });
  if (k.email) rows.push({ label: "Email", value: k.email, href: `mailto:${k.email}` });
  if (k.address) rows.push({ label: "Alamat", value: k.address, href: k.mapsUrl || undefined });
  if (k.hours) rows.push({ label: "Jam layanan", value: k.hours });
  const socials = [
    { label: "Instagram", href: k.instagram },
    { label: "Facebook", href: k.facebook },
    { label: "TikTok", href: k.tiktok },
    { label: "YouTube", href: k.youtube },
  ].filter((s) => s.href);

  return (
    <section id="kontak" className="scroll-mt-20 px-4 py-16 md:px-8 md:py-24">
      <div className="mx-auto grid max-w-6xl gap-10 lg:grid-cols-[1fr_1.3fr] lg:gap-16">
        <div>
          <h2 className="lp-h2">{fill(k.title)}</h2>
          {k.subtitle ? <p className="mt-4 max-w-md text-lg text-[var(--lp-muted)]">{fill(k.subtitle)}</p> : null}
          {k.whatsapp ? (
            <a href={`https://wa.me/${k.whatsapp}`} target="_blank" rel="noopener noreferrer" className="mt-8 inline-block rounded-full bg-[var(--lp-accent)] px-6 py-3 font-bold text-[var(--lp-accent-ink)]">
              Chat lewat WhatsApp
            </a>
          ) : null}
        </div>
        <div>
          <dl className="divide-y divide-[var(--lp-line)] border-y border-[var(--lp-line)]">
            {rows.map((r) => (
              <div key={r.label} className="grid gap-1 py-4 sm:grid-cols-[9rem_1fr]">
                <dt className="text-sm text-[var(--lp-muted)]">{r.label}</dt>
                <dd className="whitespace-pre-line font-medium">
                  {r.href ? (
                    <a href={r.href} className="underline decoration-[var(--lp-line)] underline-offset-4 hover:decoration-[var(--lp-accent)]" {...(r.href.startsWith("http") ? { target: "_blank", rel: "noopener noreferrer" } : {})}>
                      {r.value}
                    </a>
                  ) : (
                    r.value
                  )}
                </dd>
              </div>
            ))}
          </dl>
          {socials.length ? (
            <ul className="mt-6 flex flex-wrap gap-2">
              {socials.map((s) => (
                <li key={s.label}>
                  <a href={s.href} target="_blank" rel="noopener noreferrer" className="inline-block rounded-full border border-[var(--lp-line)] px-4 py-2 text-sm font-semibold hover:border-[var(--lp-accent)]">
                    {s.label}
                  </a>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      </div>
    </section>
  );
}
