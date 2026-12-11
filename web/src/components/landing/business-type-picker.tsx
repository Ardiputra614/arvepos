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
    <div>
      <div role="tablist" aria-orientation="horizontal" className="-mx-4 flex gap-1 overflow-x-auto border-b border-[var(--lp-line)] px-4 md:mx-0 md:px-0">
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
              className={`-mb-px shrink-0 border-b-2 px-3 py-3 text-sm font-medium transition-colors md:px-4 ${
                selected ? "border-[var(--lp-ink)] text-[var(--lp-ink)]" : "border-transparent text-[var(--lp-muted)] hover:text-[var(--lp-ink)]"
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
        className={`mt-8 grid gap-8 rounded-3xl border border-[var(--lp-line)] bg-[var(--lp-bg)] p-6 shadow-[0_16px_40px_-28px_rgb(11_26_46/0.35)] md:p-10 ${current.image ? "lg:grid-cols-[1fr_minmax(0,22rem)]" : ""}`}
      >
        <div className="grid gap-8 lg:grid-cols-[minmax(0,20rem)_1fr] lg:gap-16">
          <div>
            <h3 className="text-2xl font-bold tracking-tight">{current.name}</h3>
            {current.description ? <p className="mt-2 leading-relaxed text-[var(--lp-muted)]">{current.description}</p> : null}
          </div>
          {current.points.length ? (
            <ul className="grid gap-3 sm:grid-cols-2">
              {current.points.map((p) => (
                <li key={p} className="flex items-center gap-3 rounded-xl bg-[var(--lp-surface)] px-4 py-3">
                  <span aria-hidden className="grid size-7 shrink-0 place-items-center rounded-full bg-[var(--lp-tag)] text-[#0b1a2e]">
                    <svg viewBox="0 0 16 16" className="size-3.5" fill="none" stroke="currentColor" strokeWidth={2.25} strokeLinecap="round" strokeLinejoin="round">
                      <path d="M3.5 8.5l3 3 6-7" />
                    </svg>
                  </span>
                  <span className="font-medium">{p}</span>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
        {current.image ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={current.image} alt={current.name} loading="lazy" className="aspect-[4/3] w-full rounded-lg object-cover" />
        ) : null}
      </div>
    </div>
  );
}
