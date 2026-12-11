import { useParams } from "react-router";
import { cldImage } from "@/lib/cld-image";
import { WithPage } from "@/runtime/page";
import NotFoundView from "@/pages/not-found";
import { useEffect } from "react";
import Link from "next/link";
import { GUIDE_ROLE_LABEL, GUIDE_TYPE_LABEL } from "@/lib/guide-content";
import { ArticleBody } from "@/components/guide/article-body";

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function GuideArticlePage() {
  const { slug = "" } = useParams();
  return (
    <WithPage<any> name="panduan">
      {(data) => {
        const brand = data.brand;
        const fill = (s: string) => s.replaceAll("{brand}", brand.name);
        const guide = data.guide;
        // eslint-disable-next-line react-hooks/rules-of-hooks
        useArticleTitle(guide, slug, brand.name);
        const index = guide.articles.findIndex((a: any) => a.slug === slug);
        if (index < 0) return <NotFoundView />;
        const art = guide.articles[index];
        const sameCategory = guide.articles.filter(
          (a: any) => a.category === art.category,
        );
        const prev = guide.articles[index - 1];
        const next = guide.articles[index + 1];
        const audience = [
          ...art.roles.map((r: any) => GUIDE_ROLE_LABEL[r as keyof typeof GUIDE_ROLE_LABEL]),
          ...art.businessTypes.map((t: any) => `usaha ${GUIDE_TYPE_LABEL[t as keyof typeof GUIDE_TYPE_LABEL]}`),
        ];

        return (
          <div className="grid gap-10 lg:grid-cols-[15rem_1fr] lg:gap-14">
            <aside className="order-2 lg:order-1">
              <Link
                href="/panduan"
                className="text-sm font-semibold text-[var(--lp-muted)] hover:text-[var(--lp-ink)]"
              >
                ← Semua panduan
              </Link>
              <p className="mt-6 text-sm font-bold">{fill(art.category)}</p>
              <ul className="mt-2 space-y-1 border-l border-[var(--lp-line)]">
                {sameCategory.map((a: any) => (
                  <li key={a.slug}>
                    <Link
                      href={`/panduan/${a.slug}`}
                      aria-current={a.slug === art.slug ? "page" : undefined}
                      className={`-ml-px block border-l-2 py-1 pl-3 text-sm ${a.slug === art.slug ? "border-[var(--lp-accent)] font-semibold" : "border-transparent text-[var(--lp-muted)] hover:text-[var(--lp-ink)]"}`}
                    >
                      {fill(a.title)}
                    </Link>
                  </li>
                ))}
              </ul>
            </aside>

            <article className="order-1 min-w-0 lg:order-2">
              <Link
                href="/panduan"
                className="text-sm font-semibold text-[var(--lp-muted)] hover:text-[var(--lp-ink)] lg:hidden"
              >
                ← Semua panduan
              </Link>
              <h1 className="mt-3 text-3xl font-extrabold leading-tight tracking-tight md:text-4xl lg:mt-0">
                {fill(art.title)}
              </h1>
              {art.summary ? (
                <p className="mt-3 max-w-prose text-lg text-[var(--lp-muted)]">
                  {fill(art.summary)}
                </p>
              ) : null}
              {audience.length ? (
                <p className="mt-3 text-sm text-[var(--lp-muted)]">
                  Untuk {audience.join(", ")}
                </p>
              ) : null}
              {art.image ? (
                <img
                  src={cldImage(art.image, 1400)}
                  alt={fill(art.title)}
                  className="mt-8 w-full max-w-3xl rounded-xl border border-[var(--lp-line)]"
                />
              ) : null}
              <div className="mt-8">
                <ArticleBody body={art.body} fill={fill} />
              </div>

              <nav
                aria-label="Artikel lain"
                className="mt-14 grid max-w-3xl gap-3 border-t border-[var(--lp-line)] pt-6 sm:grid-cols-2"
              >
                {prev ? (
                  <Link
                    href={`/panduan/${prev.slug}`}
                    className="rounded-lg border border-[var(--lp-line)] p-4 hover:border-[var(--lp-accent)]"
                  >
                    <span className="block text-xs text-[var(--lp-muted)]">
                      Sebelumnya
                    </span>
                    <span className="font-semibold">{fill(prev.title)}</span>
                  </Link>
                ) : (
                  <span />
                )}
                {next ? (
                  <Link
                    href={`/panduan/${next.slug}`}
                    className="rounded-lg border border-[var(--lp-line)] p-4 text-right hover:border-[var(--lp-accent)]"
                  >
                    <span className="block text-xs text-[var(--lp-muted)]">
                      Berikutnya
                    </span>
                    <span className="font-semibold">{fill(next.title)}</span>
                  </Link>
                ) : null}
              </nav>
            </article>
          </div>
        );
      }}
    </WithPage>
  );
}

function useArticleTitle(guide: any, slug: string, brand: string) {
  useEffect(() => {
    const art = guide.articles.find((a: any) => a.slug === slug);
    // Sama dengan guideArticleTitle di internal/server/seo_pages.go.
    const t = Array.from(art ? art.title.replaceAll("{brand}", brand) : "");
    document.title = art
      ? `${t.length > 70 ? `${t.slice(0, 69).join("")}…` : t.join("")} · Panduan ${brand}`
      : `Panduan tidak ditemukan | ${brand}`;
  }, [guide, slug, brand]);
}
