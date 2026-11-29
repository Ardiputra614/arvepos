import Link from "next/link";
import { Outlet } from "react-router";
import { WithPage } from "@/runtime/page";
import { BrandLogo } from "@/components/brand-logo";
import { themeStyle } from "@/components/landing/themes";
import type { ThemeId } from "@/lib/landing-content";
import { AiChat } from "@/components/ai-chat";

type LayoutData = {
  brand: { name: string; logoUrl: string | null };
  theme: ThemeId;
  accent: string;
  landingEnabled: boolean;
  user: { home: string } | null;
  ai: { mode: "app" | "public"; name: string } | null;
  year: number;
};

// Kerangka halaman Panduan: publik, dengan warna mengikuti tema halaman utama (sama dengan app/panduan/layout.tsx).
export default function GuideLayout() {
  return (
    <WithPage<LayoutData> name="panduan-layout">
      {(data) => {
        const brand = data.brand;
        const appHref = data.user ? data.user.home : null;
        return (
          <div className="lp flex min-h-screen flex-col" style={themeStyle(data.theme, data.accent)} data-theme={data.theme}>
            <header className="sticky top-0 z-40 border-b border-[var(--lp-line)] bg-[color-mix(in_srgb,var(--lp-bg)_88%,transparent)] backdrop-blur">
              <div className="mx-auto flex h-16 max-w-6xl items-center gap-5 px-4 md:px-8">
                <Link href={data.landingEnabled ? "/" : "/panduan"} className="shrink-0">
                  <BrandLogo name={brand.name} logoUrl={brand.logoUrl} />
                </Link>
                <Link href="/panduan" className="hidden text-sm font-semibold sm:inline">
                  Panduan
                </Link>
                <div className="ml-auto flex items-center gap-2">
                  {appHref ? (
                    <Link href={appHref} className="rounded-full bg-[var(--lp-accent)] px-4 py-2 text-sm font-semibold text-[var(--lp-accent-ink)]">
                      Kembali ke aplikasi
                    </Link>
                  ) : (
                    <>
                      <Link href="/login" className="rounded-full px-3 py-2 text-sm font-semibold hover:bg-[var(--lp-surface)]">
                        Masuk
                      </Link>
                      <Link href="/register" className="rounded-full bg-[var(--lp-accent)] px-4 py-2 text-sm font-semibold text-[var(--lp-accent-ink)]">
                        Daftar
                      </Link>
                    </>
                  )}
                </div>
              </div>
            </header>
            <main className="flex-1 px-4 py-10 md:px-8 md:py-14">
              <div className="mx-auto max-w-6xl">
                <Outlet />
              </div>
            </main>
            <footer className="border-t border-[var(--lp-line)] px-4 py-8 text-sm text-[var(--lp-muted)] md:px-8">
              <div className="mx-auto flex max-w-6xl flex-wrap justify-between gap-3 pr-16 md:pr-0">
                <span>
                  © {data.year} {brand.name}
                </span>
                <span className="flex gap-5">
                  {data.landingEnabled ? <Link href="/">Beranda</Link> : null}
                  <Link href="/panduan">Panduan</Link>
                  <Link href="/kontak">Kontak</Link>
                  <Link href="/hapus-akun">Hapus akun</Link>
                </span>
              </div>
            </footer>
            {data.ai ? <AiChat mode={data.ai.mode} name={data.ai.name} /> : null}
          </div>
        );
      }}
    </WithPage>
  );
}
