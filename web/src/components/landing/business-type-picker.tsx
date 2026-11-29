"use client";

import { useId, useState } from "react";

export type BusinessTypeItem = { name: string; description: string; image: string; points: string[] };

// Pilih jenis usaha untuk melihat fitur yang tampil. Tombol panah kiri/kanan berpindah antar jenis.
export function BusinessTypePicker({ items }: { items: BusinessTypeItem[] }) {
  const [active, setActive] = useState(0);
  const base = useId();
  const current = items[Math.min(active, items.length - 1)];
  if (!current) return null;

  function onKey(e: React.KeyboardEvent<HTMLButtonElement>, i: number) {
    const delta = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
    if (!delta) return;
    e.preventDefault();
    const next = (i + delta + items.length) % items.length;
    setActive(next);
    document.getElementById(`${base}-tab-${next}`)?.focus();
  }

  return (
    <div className="grid gap-6 md:grid-cols-[minmax(0,15rem)_1fr] md:gap-10">
      <div role="tablist" aria-orientation="vertical" className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-1 md:mx-0 md:flex-col md:overflow-visible md:px-0">
        {items.map((it, i) => {
          const selected = i === active;
          return (
            <button
              key={`${it.name}-${i}`}
              id={`${base}-tab-${i}`}
              role="tab"
              type="button"
              aria-selected={selected}
              aria-controls={`${base}-panel`}
              tabIndex={selected ? 0 : -1}
              onClick={() => setActive(i)}
              onKeyDown={(e) => onKey(e, i)}
              className={`shrink-0 rounded-full border px-4 py-2 text-left text-sm font-semibold transition-colors md:rounded-lg md:px-4 md:py-3 md:text-base ${
                selected
                  ? "border-[var(--lp-accent)] bg-[var(--lp-accent)] text-[var(--lp-accent-ink)]"
                  : "border-[var(--lp-line)] text-[var(--lp-ink)] hover:border-[var(--lp-accent)]"
              }`}
            >
              {it.name}
            </button>
          );
        })}
      </div>

      <div
        id={`${base}-panel`}
        role="tabpanel"
        aria-labelledby={`${base}-tab-${active}`}
        className="grid gap-6 rounded-2xl border border-[var(--lp-line)] bg-[var(--lp-surface)] p-6 md:p-8 lg:grid-cols-[1fr_minmax(0,18rem)]"
      >
        <div>
          <h3 className="text-2xl font-extrabold tracking-tight md:text-3xl">{current.name}</h3>
          {current.description ? <p className="mt-2 max-w-prose text-[var(--lp-muted)]">{current.description}</p> : null}
          {current.points.length ? (
            <ul className="mt-6 grid gap-3 sm:grid-cols-2">
              {current.points.map((p) => (
                <li key={p} className="flex gap-3">
                  <span aria-hidden className="mt-0.5 grid h-5 w-5 shrink-0 place-items-center rounded-[4px] bg-[var(--lp-tag)] text-xs font-black text-[#0f1b17]">
                    ✓
                  </span>
                  <span>{p}</span>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
        {current.image ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={current.image} alt={current.name} loading="lazy" className="aspect-[4/3] w-full rounded-xl object-cover lg:aspect-auto lg:h-full" />
        ) : null}
      </div>
    </div>
  );
}
