import Link from "next/link";
import { planLines, type PlanView } from "@/lib/plan-price";
import type { ReactNode } from "react";
import type { LandingContent, SectionKey, ThemeId } from "@/lib/landing-content";
import { BrandLogo } from "@/components/brand-logo";
import { BusinessTypePicker } from "@/components/landing/business-type-picker";
import { StoreButtons } from "@/components/store-buttons";
import { themeStyle } from "@/components/landing/themes";

export type LandingProps = {
  content: LandingContent;
  theme: ThemeId;
  brand: { name: string; logoUrl: string | null };
  /** Paket yang dijual (dari Super Admin › Paket). */
  plans: PlanView[];
  /** Lama trial usaha baru (Super Admin › Paket). */
  trialDays: number;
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

// Tangkapan layar asli menu Kasir (layar lebar dan HP, dengan data contoh bawaan pendaftaran), dipakai bila
// Super Admin belum mengunggah gambar hero sendiri. Isi struk di editor (hero.receipt*) tidak ditampilkan lagi.
const HERO_SHOT = {
  wide: { src: "/landing/kasir.webp", width: 1600, height: 1000 },
  phone: { src: "/landing/kasir-hp.webp", width: 780, height: 1560 },
  alt: "Menu Kasir ARVEPoS dengan daftar produk, jumlah di keranjang, dan total belanja",
};

// Baris produk di bagian Fitur: tangkapan layar asli (data contoh) dengan isi yang ada di aplikasi.
type ProductRowData = { label: string; title: string; body: string; points: string[]; shot: { src: string; alt: string } };
const PRODUCT_ROWS: ProductRowData[] = [
  {
    label: "Dashboard",
    title: "Ringkasan usaha hari ini dalam satu layar",
    body: "Begitu masuk, pemilik langsung melihat omzet bersih, jumlah transaksi, dan laba hari ini.",
    points: ["Omzet bersih 7 hari terakhir per hari", "Pembagian metode bayar 30 hari", "Peringatan stok menipis dan stok habis"],
    shot: { src: "/landing/dashboard.webp", alt: "Dashboard ARVEPoS dengan omzet bersih, jumlah transaksi, laba, dan stok menipis" },
  },
  {
    label: "Produk & stok",
    title: "Varian, tiga harga jual, dan stok per varian",
    body: "Satu produk bisa punya varian ukuran dan warna, masing-masing dengan harga dan stoknya sendiri.",
    points: ["Harga umum, member, dan grosir", "Pencatatan pembelian, hutang, dan tanggal kedaluwarsa", "Daftar produk bisa diunduh sebagai CSV"],
    shot: { src: "/landing/produk.webp", alt: "Daftar produk ARVEPoS dengan varian, harga umum, member, grosir, dan stok" },
  },
  {
    label: "Laporan",
    title: "Laporan penjualan yang bisa dipilah",
    body: "Pilih periode, kasir, atau metode bayar, lalu lihat omzet, laba kotor, retur, pajak, dan transaksi batal.",
    points: ["Rekap per hari, per kasir, dan per metode bayar", "Produk terlaris di periode yang dipilih", "Unduh laporan sebagai CSV"],
    shot: { src: "/landing/laporan.webp", alt: "Laporan penjualan ARVEPoS dengan omzet, laba kotor, dan rekap per hari" },
  },
];

// Panel berwarna di belakang tangkapan layar, bergantian per baris: biru tua, kuning lembut, biru lembut.
const PANEL_TONES = [
  { panel: "bg-[var(--lp-band)]", shape: "bg-[var(--lp-tag)]" },
  { panel: "bg-[color-mix(in_srgb,var(--lp-tag)_28%,var(--lp-bg))]", shape: "bg-[var(--lp-band)]" },
  { panel: "bg-[color-mix(in_srgb,var(--lp-accent)_10%,var(--lp-bg))]", shape: "bg-[var(--lp-tag)]" },
];

function ProductRow({ row, index }: { row: ProductRowData; index: number }) {
  const flip = index % 2 === 1;
  const tone = PANEL_TONES[index % PANEL_TONES.length];
  return (
    <div className="grid items-center gap-10 lg:grid-cols-2 lg:gap-16">
      <div className={flip ? "lg:order-2" : ""}>
        <p className="inline-flex items-center gap-2 rounded-full bg-[color-mix(in_srgb,var(--lp-tag)_30%,var(--lp-bg))] px-3 py-1 text-xs font-semibold uppercase tracking-wider">
          <span aria-hidden className="size-1.5 rounded-full bg-[var(--lp-accent)]" />
          {row.label}
        </p>
        <h3 className="mt-4 text-2xl font-bold leading-tight tracking-tight md:text-[2rem]">{row.title}</h3>
        <p className="mt-4 text-lg leading-relaxed text-[var(--lp-muted)]">{row.body}</p>
        <ul className="mt-7 space-y-3">
          {row.points.map((pt) => (
            <li key={pt} className="flex items-center gap-3 rounded-xl border border-[var(--lp-line)] bg-[var(--lp-bg)] px-4 py-3 shadow-[0_1px_2px_rgb(11_26_46/0.04)]">
              <span aria-hidden className="grid size-7 shrink-0 place-items-center rounded-full bg-[var(--lp-accent)] text-[var(--lp-accent-ink)]">
                <svg viewBox="0 0 16 16" className="size-3.5" fill="none" stroke="currentColor" strokeWidth={2.25} strokeLinecap="round" strokeLinejoin="round">
                  <path d="M3.5 8.5l3 3 6-7" />
                </svg>
              </span>
              <span className="font-medium">{pt}</span>
            </li>
          ))}
        </ul>
      </div>
      <div className={`relative isolate overflow-hidden rounded-3xl ${tone.panel} px-5 pt-8 sm:px-10 sm:pt-12 ${flip ? "lg:order-1" : ""}`}>
        <span aria-hidden className={`absolute -right-16 -top-16 -z-10 size-56 rounded-full opacity-90 ${tone.shape} sm:size-72`} />
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={row.shot.src} width={1600} height={1000} alt={row.shot.alt} loading="lazy" className="block h-auto w-full rounded-t-xl shadow-[0_24px_48px_-20px_rgb(11_26_46/0.5)] ring-1 ring-black/5" />
      </div>
    </div>
  );
}

// Ikon kecil untuk kartu fitur, dipilih dari kata di judul fitur (isi judul dari editor).
const FEATURE_ICONS: [RegExp, string][] = [
  [/kasir|jual/i, "M3 5h18v11H3zM8 20h8M12 16v4"],
  [/stok|gudang|barang/i, "M21 8l-9-5-9 5 9 5 9-5zM3 8v8l9 5 9-5V8M12 13v8"],
  [/struk|nota|cetak|printer/i, "M7 3h10v18l-2.5-1.5L12 21l-2.5-1.5L7 21zM10 8h4M10 12h4"],
  [/laporan|omzet|laba/i, "M4 20V4M4 20h16M8 16l4-5 3 3 5-6"],
  [/cabang|toko|outlet/i, "M3 9l1.5-5h15L21 9M4 9v11h16V9M3 9h18M9 20v-6h6v6"],
  [/akses|peran|aman/i, "M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"],
  [/shift|kas\b|uang/i, "M3 7h18v12H3zM3 11h18M7 15h3"],
  [/retur|kembali/i, "M4 9h11a5 5 0 010 10H9M4 9l4-4M4 9l4 4"],
  [/pelanggan|member/i, "M9 11a4 4 0 100-8 4 4 0 000 8zM2 21a7 7 0 0114 0M16 4a4 4 0 010 7M22 21a7 7 0 00-5-6.7"],
  [/piutang|hutang|tempo/i, "M12 3v18M17 7H9.5a3 3 0 000 6h5a3 3 0 010 6H6"],
  [/kedaluwarsa|batch|tanggal/i, "M12 7v5l3 2M12 21a9 9 0 100-18 9 9 0 000 18z"],
  [/offline|internet|sinkron/i, "M2 9a15 15 0 0120 0M5 12.5a10 10 0 0114 0M8.5 16a5 5 0 017 0M12 20h.01"],
];
function FeatureIcon({ title }: { title: string }) {
  const d = FEATURE_ICONS.find(([re]) => re.test(title))?.[1] ?? "M3.5 12.5l5 5 12-12";
  return (
    <span aria-hidden className="grid size-11 place-items-center rounded-xl bg-[var(--lp-band)] text-[var(--lp-tag)]">
      <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth={1.75} strokeLinecap="round" strokeLinejoin="round">
        <path d={d} />
      </svg>
    </span>
  );
}

// Halaman utama publik. Semua teks dan gambar dari database, urutan bagian mengikuti pengaturan.
export function LandingPage({ content: c, theme, brand, plans, trialDays, appHref, image, androidHref = null, stores = { play: null, appStore: null }, queueProductUrl = null }: LandingProps) {
  const fill = (s: string) => s.replaceAll("{brand}", brand.name);
  const visible = (k: SectionKey) => isVisible(c, k);
  const trialLabel = `Coba gratis ${trialDays} hari`;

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
      <Section id="usaha" tone="surface" title={fill(c.businessTypes.title)} subtitle={fill(c.businessTypes.subtitle)}>
        <BusinessTypePicker
          items={c.businessTypes.items.map((i) => ({ ...i, name: fill(i.name), description: fill(i.description), points: i.points.map(fill), image: i.image ? image(i.image, 720) : "" }))}
        />
      </Section>
    ),
    features: () => (
      <>
        <Section id="fitur" title={fill(c.features.title)} subtitle={fill(c.features.subtitle)}>
          <div className="space-y-20 md:space-y-28">
            {PRODUCT_ROWS.map((r, i) => (
              <ProductRow key={r.label} row={r} index={i} />
            ))}
          </div>
        </Section>
        <section aria-labelledby="fitur-lain" className="bg-[var(--lp-surface)] px-4 py-16 md:px-8 md:py-24">
          <div className="mx-auto max-w-6xl">
            <h2 id="fitur-lain" className="lp-h2 max-w-2xl">Fitur lain yang sudah termasuk</h2>
            <div className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {c.features.items.map((f, i) => (
                <div key={i} className="rounded-2xl border border-[var(--lp-line)] bg-[var(--lp-bg)] p-6 shadow-[0_1px_2px_rgb(11_26_46/0.04)] transition-shadow hover:shadow-[0_12px_28px_-16px_rgb(11_26_46/0.35)]">
                  <FeatureIcon title={f.title} />
                  <h3 className="mt-5 font-semibold tracking-tight">{fill(f.title)}</h3>
                  <p className="mt-2 text-sm leading-relaxed text-[var(--lp-muted)]">{fill(f.description)}</p>
                </div>
              ))}
            </div>
          </div>
        </section>
      </>
    ),
    showcase: () => (
      <Section id="tampilan" title={fill(c.showcase.title)} subtitle={fill(c.showcase.subtitle)}>
        <div className="-mx-4 flex snap-x snap-mandatory gap-5 overflow-x-auto px-4 pb-4 md:-mx-8 md:px-8">
          {c.showcase.items.map((s, i) => (
            <figure key={i} className="w-[85%] shrink-0 snap-start sm:w-[60%] lg:w-[46%]">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={image(s.image, 1200)} alt={s.caption || `Tampilan aplikasi ${i + 1}`} loading="lazy" className="block w-full rounded-lg border border-[var(--lp-line)] bg-[var(--lp-surface)]" />
              {s.caption ? <figcaption className="mt-3 text-sm text-[var(--lp-muted)]">{fill(s.caption)}</figcaption> : null}
            </figure>
          ))}
        </div>
      </Section>
    ),
    steps: () => (
      <Section id="cara-mulai" title={fill(c.steps.title)}>
        <ol className="grid gap-4 md:grid-cols-3">
          {c.steps.items.map((s, i) => (
            <li key={i} className="relative rounded-2xl border border-[var(--lp-line)] bg-[var(--lp-bg)] p-6">
              <span className="grid size-10 place-items-center rounded-full bg-[var(--lp-tag)] text-sm font-bold text-[#0b1a2e] tabular-nums">{i + 1}</span>
              <h3 className="mt-5 text-lg font-semibold tracking-tight">{fill(s.title)}</h3>
              <p className="mt-1.5 leading-relaxed text-[var(--lp-muted)]">{fill(s.description)}</p>
            </li>
          ))}
        </ol>
      </Section>
    ),
    about: () => (
      <Section id="tentang" title={fill(c.about.title)} aside>
        <div className="space-y-8">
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
          {c.about.image ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={image(c.about.image, 960)} alt={fill(c.about.title)} loading="lazy" className="aspect-[16/9] w-full rounded-lg object-cover" />
          ) : null}
          {c.about.points.length ? (
            <dl className="grid gap-4 sm:grid-cols-2">
              {c.about.points.map((p, i) => (
                <div key={i} className="rounded-2xl border-l-4 border-[var(--lp-tag)] bg-[var(--lp-surface)] p-5">
                  <dt className="font-semibold">{fill(p.title)}</dt>
                  <dd className="mt-1.5 leading-relaxed text-[var(--lp-muted)]">{fill(p.description)}</dd>
                </div>
              ))}
            </dl>
          ) : null}
        </div>
      </Section>
    ),
    pricing: () => <Pricing c={c} fill={fill} plans={plans} trialDays={trialDays} />,
    testimonials: () => (
      <Section id="testimoni" tone="surface" title={fill(c.testimonials.title)}>
        <div className="grid gap-x-12 md:grid-cols-2 lg:grid-cols-3">
          {c.testimonials.items.map((t, i) => (
            <figure key={i} className="border-t border-[var(--lp-line)] py-6">
              <blockquote className="leading-relaxed">“{fill(t.quote)}”</blockquote>
              <figcaption className="mt-4 flex items-center gap-3 text-sm">
                {t.photo ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img src={image(t.photo, 96)} alt="" loading="lazy" className="h-9 w-9 rounded-full object-cover" />
                ) : null}
                <span>
                  <span className="block font-semibold">{t.name}</span>
                  {t.role ? <span className="block text-[var(--lp-muted)]">{t.role}</span> : null}
                </span>
              </figcaption>
            </figure>
          ))}
        </div>
      </Section>
    ),
    faq: () => (
      <Section id="faq" title={fill(c.faq.title)} aside>
        <div className="lp-faq divide-y divide-[var(--lp-line)] border-y border-[var(--lp-line)]">
          {c.faq.items.map((f, i) => (
            <details key={i} className="group">
              <summary className="flex cursor-pointer list-none items-start justify-between gap-6 py-5 font-semibold">
                {fill(f.q)}
                <svg aria-hidden viewBox="0 0 20 20" className="lp-faq-icon mt-0.5 size-5 shrink-0 text-[var(--lp-muted)] transition-transform" fill="none" stroke="currentColor" strokeWidth={1.75} strokeLinecap="round" strokeLinejoin="round">
                  <path d="M5 8l5 5 5-5" />
                </svg>
              </summary>
              <p className="max-w-prose whitespace-pre-line pb-6 leading-relaxed text-[var(--lp-muted)]">{fill(f.a)}</p>
            </details>
          ))}
        </div>
      </Section>
    ),
    contact: () => <Contact c={c} fill={fill} />,
    cta: () => (
      <section className="lp-band px-4 py-20 text-center md:px-8 md:py-24">
        <div className="mx-auto max-w-2xl">
          <h2 className="lp-h2">{fill(c.cta.title)}</h2>
          {c.cta.subtitle ? <p className="lp-band-muted mt-4 text-lg leading-relaxed">{fill(c.cta.subtitle)}</p> : null}
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <Link href={appHref ?? "/register"} className="lp-btn lp-btn-tag">
              {appHref ? "Buka aplikasi" : fill(c.cta.label) || trialLabel}
            </Link>
            {appHref ? null : (
              <Link href="/login" className="lp-btn lp-btn-onband">
                Sudah punya akun? Masuk
              </Link>
            )}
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
      <header className="sticky top-0 z-40 border-b border-[var(--lp-line)] bg-[color-mix(in_srgb,var(--lp-bg)_92%,transparent)] backdrop-blur">
        <div className="mx-auto flex h-16 max-w-6xl items-center gap-8 px-4 md:px-8">
          <Link href="/" className="shrink-0">
            <BrandLogo name={brand.name} logoUrl={brand.logoUrl} />
          </Link>
          <nav aria-label="Bagian halaman" className="hidden flex-1 items-center gap-6 text-sm text-[var(--lp-muted)] lg:flex">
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
          <div className="ml-auto flex items-center gap-1 lg:ml-0">
            {appHref ? (
              <Link href={appHref} className="lp-btn lp-btn-sm lp-btn-primary">
                Buka aplikasi
              </Link>
            ) : (
              <>
                <Link href="/login" className="rounded-md px-3 py-2 text-sm font-medium hover:bg-[var(--lp-surface)]">
                  {fill(c.nav.loginLabel) || "Masuk"}
                </Link>
                <Link href="/register" className="lp-btn lp-btn-sm lp-btn-primary">
                  {fill(c.nav.ctaLabel) || "Daftar"}
                </Link>
              </>
            )}
          </div>
        </div>
      </header>

      <main id="isi" className="flex-1">
        <Hero c={c} fill={fill} plans={plans} trialDays={trialDays} trialLabel={trialLabel} appHref={appHref} image={image} androidHref={androidHref} stores={stores} />
        {c.order.filter(visible).map((k) => (
          <div key={k}>{sections[k]()}</div>
        ))}
      </main>

      <footer className="border-t border-[var(--lp-line)] px-4 pb-10 pt-14 md:px-8">
        <div className="mx-auto grid max-w-6xl gap-10 md:grid-cols-[minmax(0,1.4fr)_repeat(3,minmax(0,1fr))]">
          <div className="max-w-sm">
            <BrandLogo name={brand.name} logoUrl={brand.logoUrl} />
            {c.footer.text ? <p className="mt-4 text-sm leading-relaxed text-[var(--lp-muted)]">{fill(c.footer.text)}</p> : null}
            {stores.play || stores.appStore ? (
              <div className="mt-5">
                <StoreButtons play={stores.play} appStore={stores.appStore} />
              </div>
            ) : null}
          </div>
          <FooterCol title="Produk">
            {navLinks.filter((n) => n.key !== "contact" && n.key !== "faq").map((n) => (
              <a key={n.href} href={n.href}>{n.label}</a>
            ))}
            <Link href="/harga">Daftar harga</Link>
            {androidHref ? <Link href={androidHref}>Unduh aplikasi</Link> : null}
          </FooterCol>
          <FooterCol title="Bantuan">
            <Link href="/panduan">Panduan</Link>
            <Link href="/faq">FAQ</Link>
            <Link href="/kontak">Kontak</Link>
            <Link href="/login">Masuk</Link>
          </FooterCol>
          <FooterCol title="Legal">
            <Link href="/privasi">Kebijakan Privasi</Link>
            <Link href="/syarat">Syarat Layanan</Link>
            <Link href="/refund">Kebijakan Refund</Link>
          </FooterCol>
        </div>
        <div className="mx-auto mt-12 flex max-w-6xl flex-wrap justify-between gap-x-6 gap-y-2 border-t border-[var(--lp-line)] pt-6 text-xs text-[var(--lp-muted)]">
          <span>© {new Date().getFullYear()} {brand.name}</span>
          {queueProductUrl ? (
            <a href={queueProductUrl} className="hover:text-[var(--lp-ink)] hover:underline">
              Butuh antrean saja (klinik, bank, kantor)? Lihat aplikasi antrean kami
            </a>
          ) : null}
        </div>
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

function FooterCol({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div>
      <h2 className="text-sm font-semibold">{title}</h2>
      <nav aria-label={title} className="mt-4 flex flex-col gap-2.5 text-sm text-[var(--lp-muted)] [&_a:hover]:text-[var(--lp-ink)]">
        {children}
      </nav>
    </div>
  );
}

// Judul bagian. aside: judul di kolom kiri dan isi di kanan (layar lebar), supaya halaman tidak terasa seragam.
function Section({ id, title, subtitle, aside = false, tone, children }: { id: string; title: string; subtitle?: string; aside?: boolean; tone?: "surface"; children: ReactNode }) {
  const head = (
    <div className={aside ? "lg:sticky lg:top-24" : "mb-12 max-w-2xl"}>
      <h2 className="lp-h2">{title}</h2>
      {subtitle ? <p className="mt-3 text-lg leading-relaxed text-[var(--lp-muted)]">{subtitle}</p> : null}
    </div>
  );
  return (
    <section id={id} className={`scroll-mt-20 px-4 py-16 md:px-8 md:py-24 ${tone === "surface" ? "bg-[var(--lp-surface)]" : ""}`}>
      <div className="mx-auto max-w-6xl">
        {aside ? (
          <div className="grid gap-8 lg:grid-cols-[minmax(0,20rem)_1fr] lg:gap-16">
            <div>{head}</div>
            <div>{children}</div>
          </div>
        ) : (
          <>
            {head}
            {children}
          </>
        )}
      </div>
    </section>
  );
}

function Hero({ c, fill, plans, trialDays, trialLabel, appHref, image, androidHref, stores }: { c: LandingContent; fill: Fill; plans: PlanView[]; trialDays: number; trialLabel: string; appHref: string | null; image: LandingProps["image"]; androidHref: string | null; stores: { play: string | null; appStore: string | null } }) {
  const h = c.hero;
  const secondaryHref = isVisible(c, "features") ? "#fitur" : isVisible(c, "businessTypes") ? "#usaha" : "#kontak";
  const free = plans.find((p) => p.isFree);
  return (
    <section className="lp-band overflow-hidden px-4 md:px-8">
      <div className="mx-auto grid max-w-6xl items-center gap-10 pt-14 md:pt-20 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)] lg:gap-12 lg:py-24">
        <div className="max-w-xl">
          <h1 className="lp-display">{fill(h.title)}</h1>
          {h.subtitle ? <p className="lp-band-muted mt-5 text-lg leading-relaxed">{fill(h.subtitle)}</p> : null}
          <div className="mt-8 flex flex-wrap gap-3">
            <Link href={appHref ?? "/register"} className="lp-btn lp-btn-tag">
              {appHref ? "Buka aplikasi" : fill(h.primaryLabel) || trialLabel}
            </Link>
            {h.secondaryLabel ? (
              <a href={secondaryHref} className="lp-btn lp-btn-onband">
                {fill(h.secondaryLabel)}
              </a>
            ) : null}
          </div>
          {appHref ? null : (
            <p className="lp-band-muted mt-4 text-sm">
              Trial {trialDays} hari dengan semua fitur.{free ? ` Setelah itu bisa lanjut dengan paket ${free.name}.` : ""}
            </p>
          )}
          {stores.play || stores.appStore ? (
            <div className="mt-6">
              <StoreButtons play={stores.play} appStore={stores.appStore} />
            </div>
          ) : androidHref ? (
            <Link href={androidHref} className="mt-5 inline-flex items-center gap-2 text-sm font-semibold underline decoration-current/40 underline-offset-4 hover:decoration-current">
              <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden><path d="M12 3v12M7 10l5 5 5-5M5 21h14" /></svg>
              Unduh aplikasi Android (bisa offline)
            </Link>
          ) : null}
        </div>

        {/* Layar lebar: tangkapan layar menjorok ke kanan. HP: tangkapan layar HP terpotong di bawah pita. */}
        <div className="relative lg:-mr-40 xl:-mr-56">
          {h.image ? (
            <div className="lp-shot overflow-hidden rounded-t-xl border border-b-0 border-white/15 bg-[var(--lp-surface)] lg:rounded-xl lg:border-b">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={image(h.image, 1600)} alt="" fetchPriority="high" className="block h-auto w-full" />
            </div>
          ) : (
            <div className="lp-shot mx-auto max-w-[19rem] overflow-hidden rounded-t-[1.75rem] border-[6px] border-b-0 border-white/15 bg-[var(--lp-surface)] sm:max-w-none sm:rounded-t-xl sm:border sm:border-b-0 lg:rounded-xl lg:border-b">
              <picture>
                <source media="(max-width: 639px)" srcSet={HERO_SHOT.phone.src} width={HERO_SHOT.phone.width} height={HERO_SHOT.phone.height} />
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={HERO_SHOT.wide.src} width={HERO_SHOT.wide.width} height={HERO_SHOT.wide.height} alt={HERO_SHOT.alt} fetchPriority="high" className="block h-auto max-h-[26rem] w-full object-cover object-top sm:max-h-none" />
              </picture>
            </div>
          )}
        </div>
      </div>
    </section>
  );
}

function Stats({ c, fill }: { c: LandingContent; fill: Fill }) {
  return (
    <section aria-label="Fakta singkat" className="border-b border-[var(--lp-line)] px-4 md:px-8">
      <dl className="mx-auto grid max-w-6xl grid-cols-2 gap-y-6 py-8 md:flex md:divide-x md:divide-[var(--lp-line)]">
        {c.stats.items.map((s, i) => (
          <div key={i} className="flex flex-col-reverse justify-end gap-1 pr-4 md:flex-1 md:px-6 md:first:pl-0">
            <dt className="text-sm text-[var(--lp-muted)]">{fill(s.label)}</dt>
            <dd className="text-xl font-semibold tracking-tight tabular-nums md:text-2xl">{fill(s.value)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

const rupiahLp = (n: number) => new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(n);

// Kartu trial dari editor landing, lalu paket dari Super Admin › Paket (harga sama dengan yang ditagihkan).
// Jika belum ada paket yang dijual, kartu Pro lama dari editor ditampilkan.
function Pricing({ c, fill, plans, trialDays }: { c: LandingContent; fill: Fill; plans: PlanView[]; trialDays: number }) {
  const p = c.pricing;
  const cards = plans.length ? plans : null;
  // Ada paket Gratis: kartu trial diganti kartu Gratis (trial tetap berlaku untuk semua pendaftar).
  const hasFree = Boolean(cards?.some((x) => x.isFree));
  const count = (cards?.length ?? 1) + (hasFree ? 0 : 1);
  return (
    <Section id="harga" tone="surface" title={fill(p.title)} subtitle={fill(p.subtitle)}>
      <div className={`grid gap-4 md:grid-cols-2 ${count >= 4 ? "xl:grid-cols-4" : count === 3 ? "lg:grid-cols-3" : "lg:max-w-4xl"}`}>
        {hasFree ? null : <PlanCard name={fill(p.freeName)} price="Rp 0" items={p.freeFeatures.map(fill)} cta={`Coba gratis ${trialDays} hari`} />}
        {cards ? (
          cards.map((plan) => (
            <PlanCard
              key={plan.code}
              name={plan.name}
              tagline={plan.tagline}
              highlight={plan.highlight}
              price={plan.isFree ? "Rp 0" : rupiahLp(plan.priceMonthly)}
              unit={plan.isFree ? "selamanya" : "per usaha / bulan"}
              note={plan.isFree ? `Termasuk trial ${trialDays} hari semua fitur` : plan.yearlyDiscount > 0 ? `Hemat ${plan.yearlyDiscount}% bila bayar 12 bulan` : ""}
              items={planLines(plan)}
              cta={plan.isFree ? "Mulai gratis" : "Mulai sekarang"}
            />
          ))
        ) : (
          <PlanCard name={fill(p.proName)} price={fill(p.proPriceFallback)} items={p.proFeatures.map(fill)} cta="Mulai sekarang" highlight />
        )}
      </div>
      {p.note ? <p className="mt-6 max-w-2xl text-sm leading-relaxed text-[var(--lp-muted)]">{fill(p.note)}</p> : null}
    </Section>
  );
}

function PlanCard({ name, tagline, price, unit, note, items, cta, highlight = false }: { name: string; tagline?: string; price: string; unit?: string; note?: string; items: string[]; cta: string; highlight?: boolean }) {
  return (
    <div className={`flex flex-col rounded-xl bg-[var(--lp-bg)] p-6 ${highlight ? "border-2 border-[var(--lp-accent)]" : "border border-[var(--lp-line)]"}`}>
      <h3 className="flex items-center justify-between gap-2 font-semibold">
        {name}
        {highlight ? <span className="rounded bg-[var(--lp-accent)] px-2 py-0.5 text-xs font-medium text-[var(--lp-accent-ink)]">Disarankan</span> : null}
      </h3>
      {tagline ? <p className="mt-1 text-sm text-[var(--lp-muted)]">{tagline}</p> : null}
      <p className="mt-5 flex flex-wrap items-baseline gap-x-2">
        <span className="text-3xl font-semibold tracking-tight tabular-nums">{price}</span>
        {unit ? <span className="text-sm text-[var(--lp-muted)]">{unit}</span> : null}
      </p>
      {note ? <p className="mt-1.5 text-sm text-[var(--lp-muted)]">{note}</p> : null}
      <ul className="mt-6 flex-1 space-y-2.5 border-t border-[var(--lp-line)] pt-5 text-sm">
        {items.map((f) => (
          <li key={f} className="flex gap-2.5">
            <svg aria-hidden viewBox="0 0 16 16" className="mt-0.5 size-4 shrink-0" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round">
              <path d="M3.5 8.5l3 3 6-7" />
            </svg>
            <span>{f}</span>
          </li>
        ))}
      </ul>
      <Link href="/register" className={`lp-btn mt-7 w-full ${highlight ? "lp-btn-primary" : "lp-btn-ghost"}`}>
        {cta}
      </Link>
    </div>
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
    <Section id="kontak" title={fill(k.title)} subtitle={fill(k.subtitle)} aside>
      {k.whatsapp ? (
        <a href={`https://wa.me/${k.whatsapp}`} target="_blank" rel="noopener noreferrer" className="lp-btn lp-btn-primary mb-8">
          Chat lewat WhatsApp
        </a>
      ) : null}
      {rows.length ? (
        <dl className="divide-y divide-[var(--lp-line)] border-y border-[var(--lp-line)]">
          {rows.map((r) => (
            <div key={r.label} className="grid gap-1 py-4 sm:grid-cols-[9rem_1fr]">
              <dt className="text-sm text-[var(--lp-muted)]">{r.label}</dt>
              <dd className="whitespace-pre-line font-medium">
                {r.href ? (
                  <a href={r.href} className="underline decoration-[var(--lp-line)] underline-offset-4 hover:decoration-[var(--lp-ink)]" {...(r.href.startsWith("http") ? { target: "_blank", rel: "noopener noreferrer" } : {})}>
                    {r.value}
                  </a>
                ) : (
                  r.value
                )}
              </dd>
            </div>
          ))}
        </dl>
      ) : null}
      {socials.length ? (
        <ul className="mt-6 flex flex-wrap gap-x-6 gap-y-2 text-sm font-medium">
          {socials.map((s) => (
            <li key={s.label}>
              <a href={s.href} target="_blank" rel="noopener noreferrer" className="underline decoration-[var(--lp-line)] underline-offset-4 hover:decoration-[var(--lp-ink)]">
                {s.label}
              </a>
            </li>
          ))}
        </ul>
      ) : null}
    </Section>
  );
}
