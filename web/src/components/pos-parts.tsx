import type { ReactNode } from "react";

// Bagian kecil layar kasir: tombol pilihan, judul baris, dan kotak isian berlabel di dalam.

export function Label({ children }: { children: ReactNode }) {
  return <p className="text-xs font-bold text-muted">{children}</p>;
}

/** Tombol pilihan bulat (satu ketukan). `square` untuk cara bayar dan pecahan uang. */
export function Chip({ on, onClick, square = false, children }: { on: boolean; onClick: () => void; square?: boolean; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={`border font-semibold transition ${square ? "min-h-11 rounded-xl px-1 text-center text-[13px]" : "rounded-full px-3.5 py-2 text-[13px]"} ${
        on ? "border-brand bg-brand text-brand-ink" : "border-line bg-surface hover:border-brand/50"
      }`}
    >
      {children}
    </button>
  );
}

export const BOX_INPUT = "w-full bg-transparent text-sm font-semibold placeholder:font-normal placeholder:text-muted/70 focus:outline-none";

export function Box({ label, wide = false, children }: { label: string; wide?: boolean; children: ReactNode }) {
  return (
    <label className={`block min-w-0 rounded-xl border border-line bg-surface px-3 py-1.5 focus-within:border-brand focus-within:ring-2 focus-within:ring-brand/15 ${wide ? "col-span-2" : ""}`}>
      <span className="block text-[11px] text-muted">{label}</span>
      {children}
    </label>
  );
}
