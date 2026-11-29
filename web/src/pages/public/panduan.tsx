import { useSearchParams } from "react-router";
import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import {
  GUIDE_ROLE_LABEL,
  GUIDE_TYPE_LABEL,
  relevantFor,
  visibleTo,
  type GuideRole,
  type GuideType,
} from "@/lib/guide-content";
import { parseBody } from "@/components/guide/article-body";
import { GuideIndex } from "@/components/guide/guide-index";

// Daftar panduan. Pengguna yang login melihat panduan untuk peran dan jenis usahanya,
// dengan pilihan untuk menampilkan semua. Pengunjung dan Super Admin melihat semua.

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function GuidePage() {
  const [params] = useSearchParams();
  return (
    <WithPage<any> name="panduan">
      {(data) => {
        const brand = data.brand;
        const fill = (s: string) => s.replaceAll("{brand}", brand.name);
        const guide = data.guide;
        // eslint-disable-next-line react-hooks/rules-of-hooks
        useTitle(fill(guide.title));
        const user = data.user;
        const sp = { semua: params.get("semua") ?? undefined };
        const filterable = Boolean(user && user.role !== "SUPERADMIN");
        const showAll = !filterable || sp.semua === "1";
        const articles = guide.articles.filter(
          (a: any) =>
            visibleTo(a, user?.role ?? null) &&
            (showAll || relevantFor(a, user!.role, user!.businessType)),
        );

        const items = articles.map((a: any) => {
          const plain = parseBody(fill(a.body))
            .map((b) => ("text" in b ? b.text : b.items.join(" ")))
            .join(" ");
          return {
            slug: a.slug,
            title: fill(a.title),
            summary: fill(a.summary),
            category: fill(a.category),
            search: `${a.title} ${a.summary} ${a.category} ${plain}`
              .toLowerCase()
              .replaceAll("**", ""),
          };
        });

        return (
          <>
            <h1 className="lp-h2">{fill(guide.title)}</h1>
            {guide.intro ? (
              <p className="mt-4 max-w-2xl text-lg text-[var(--lp-muted)]">
                {fill(guide.intro)}
              </p>
            ) : null}
            {filterable ? (
              <p className="mt-4 text-sm text-[var(--lp-muted)]">
                {showAll ? (
                  <>
                    Menampilkan semua panduan.{" "}
                    <Link
                      href="/panduan"
                      className="font-semibold text-[var(--lp-ink)] underline"
                    >
                      Hanya untuk saya
                    </Link>
                  </>
                ) : (
                  <>
                    Disaring untuk peran{" "}
                    {GUIDE_ROLE_LABEL[user!.role as GuideRole] ?? user!.role} di
                    usaha{" "}
                    {GUIDE_TYPE_LABEL[user!.businessType as GuideType] ??
                      user!.businessType}
                    .{" "}
                    <Link
                      href="/panduan?semua=1"
                      className="font-semibold text-[var(--lp-ink)] underline"
                    >
                      Tampilkan semua
                    </Link>
                  </>
                )}
              </p>
            ) : null}
            <div className="mt-8">
              <GuideIndex items={items} />
            </div>
          </>
        );
      }}
    </WithPage>
  );
}
