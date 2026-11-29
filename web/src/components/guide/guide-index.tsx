"use client";

import Link from "next/link";
import { useMemo, useState } from "react";

export type GuideListItem = { slug: string; title: string; summary: string; category: string; search: string };

// Daftar artikel per kategori dengan kolom cari. Pencarian juga membaca isi artikel.
export function GuideIndex({ items }: { items: GuideListItem[] }) {
  const [q, setQ] = useState("");
  const words = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const shown = useMemo(() => (words.length ? items.filter((it) => words.every((w) => it.search.includes(w))) : items), [items, words]);

  const groups: { category: string; items: GuideListItem[] }[] = [];
  for (const it of shown) {
    const g = groups.find((x) => x.category === it.category);
    if (g) g.items.push(it);
    else groups.push({ category: it.category, items: [it] });
  }

  return (
    <div>
      <div className="relative max-w-xl">
        <label htmlFor="guide-q" className="sr-only">
          Cari panduan
        </label>
        <input
          id="guide-q"
          type="search"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Cari, mis. retur, printer, cabang"
          className="w-full rounded-full border border-[var(--lp-line)] bg-[var(--lp-surface)] px-5 py-3 text-base text-[var(--lp-ink)] placeholder:text-[var(--lp-muted)]"
        />
      </div>

      {!words.length && groups.length > 1 ? (
        <nav aria-label="Kategori" className="mt-6 flex flex-wrap gap-2">
          {groups.map((g) => (
            <a key={g.category} href={`#${anchor(g.category)}`} className="rounded-full border border-[var(--lp-line)] px-3 py-1.5 text-sm font-medium hover:border-[var(--lp-accent)]">
              {g.category}
            </a>
          ))}
        </nav>
      ) : null}

      {shown.length === 0 ? (
        <p className="mt-10 text-[var(--lp-muted)]">Tidak ada panduan yang cocok dengan &ldquo;{q}&rdquo;. Coba kata lain, mis. &ldquo;stok&rdquo; atau &ldquo;struk&rdquo;.</p>
      ) : null}

      <div className="mt-10 space-y-12">
        {groups.map((g) => (
          <section key={g.category} id={anchor(g.category)} className="scroll-mt-24">
            <h2 className="text-2xl font-extrabold tracking-tight">{g.category}</h2>
            <ul className="mt-4 grid gap-x-8 sm:grid-cols-2 lg:grid-cols-3">
              {g.items.map((it) => (
                <li key={it.slug} className="border-t border-[var(--lp-line)]">
                  <Link href={`/panduan/${it.slug}`} className="group block py-4">
                    <span className="font-semibold group-hover:text-[var(--lp-accent)] group-hover:underline">{it.title}</span>
                    {it.summary ? <span className="mt-1 block text-sm text-[var(--lp-muted)]">{it.summary}</span> : null}
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </div>
  );
}

function anchor(category: string) {
  return `kategori-${category.toLowerCase().replace(/[^a-z0-9]+/g, "-")}`;
}
