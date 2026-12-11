import type { ComponentProps, ReactNode } from "react";

export function Field({
  label,
  hint,
  kbd,
  children,
}: {
  label: string;
  hint?: string;
  /** Tombol pintas keyboard (tampil kecil di layar komputer). */
  kbd?: string;
  children: ReactNode;
}) {
  return (
    <label className="block">
      <span className="mb-1 block text-sm font-medium">
        {label}
        {kbd ? <KeyHint k={kbd} /> : null}
      </span>
      {children}
      {hint ? <span className="mt-1 block text-xs text-muted">{hint}</span> : null}
    </label>
  );
}

export const INPUT_BASE = "w-full rounded-lg border border-line bg-surface px-3 py-2 text-sm shadow-[inset_0_1px_2px_rgba(15,27,23,0.04)] transition placeholder:text-muted/70 focus:border-brand focus:ring-2 focus:ring-brand/15 focus:outline-none";

export function Input(props: ComponentProps<"input">) {
  return (
    <input
      {...props}
      className={`${INPUT_BASE} ${props.className ?? ""}`}
    />
  );
}

export function Select(props: ComponentProps<"select">) {
  return (
    <select
      {...props}
      className={`w-full rounded-lg border border-line bg-surface px-3 py-2 text-sm transition focus:border-brand focus:ring-2 focus:ring-brand/15 focus:outline-none ${props.className ?? ""}`}
    />
  );
}

type ButtonProps = ComponentProps<"button"> & { variant?: "primary" | "secondary" | "danger" | "tag" };

export function Button({ variant = "primary", className = "", ...props }: ButtonProps) {
  const styles = {
    primary: "bg-brand text-brand-ink shadow-sm shadow-brand/30 hover:bg-brand/90 hover:shadow-md",
    secondary: "border border-line bg-surface hover:bg-paper",
    danger: "bg-danger text-white hover:bg-danger/90",
    tag: "bg-tag text-ink hover:brightness-95",
  }[variant];
  return (
    <button
      {...props}
      className={`inline-flex items-center justify-center gap-2 rounded-lg px-4 py-2 text-sm font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-50 ${styles} ${className}`}
    />
  );
}

/** Penanda tombol pintas kecil, hanya di layar lebar (komputer/laptop). */
export function KeyHint({ k, className = "" }: { k: string; className?: string }) {
  return <span className={`ml-1.5 hidden rounded border border-current/30 px-1 align-middle text-[10px] font-semibold opacity-70 lg:inline ${className}`}>{k}</span>;
}

export function Card({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-2xl border border-line/80 bg-surface shadow-[0_1px_2px_rgba(15,27,23,0.04),0_8px_24px_-12px_rgba(15,27,23,0.12)] ${className}`}>{children}</section>;
}

export function PageHeader({ title, subtitle, children }: { title: string; subtitle?: ReactNode; children?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">{title}</h1>
        {subtitle ? <p className="mt-0.5 text-sm text-muted">{subtitle}</p> : null}
      </div>
      {children ? <div className="flex flex-wrap items-center gap-2">{children}</div> : null}
    </div>
  );
}

const TONES = {
  green: "bg-brand-soft text-brand",
  yellow: "bg-tag/30 text-[#6b4f00]",
  red: "bg-danger-soft text-danger",
  blue: "bg-[#e4ecfb] text-[#2b4b8c]",
  purple: "bg-[#efe6fa] text-[#5b3a8c]",
  gray: "bg-paper text-muted",
} as const;
export type Tone = keyof typeof TONES;

/** Label status kecil berwarna. */
export function Badge({ tone = "gray", children, className = "" }: { tone?: Tone; children: ReactNode; className?: string }) {
  return <span className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-semibold ${TONES[tone]} ${className}`}>{children}</span>;
}

const STAT_STYLES = {
  green: "from-[#1f6fe0] to-[#0b223d] text-white",
  yellow: "from-[#ffd84d] to-[#f2b705] text-ink",
  blue: "from-[#3d6fd8] to-[#23468f] text-white",
  purple: "from-[#8a5cd1] to-[#5b3a8c] text-white",
  coral: "from-[#f07a5f] to-[#c2452b] text-white",
  white: "from-surface to-surface text-ink border border-line",
} as const;

/** Kartu angka utama di dashboard, berwarna dengan ikon. */
export function StatCard({ label, value, hint, icon, tone = "white", children }: { label: string; value: ReactNode; hint?: ReactNode; icon?: ReactNode; tone?: keyof typeof STAT_STYLES; children?: ReactNode }) {
  const light = tone === "white" || tone === "yellow";
  return (
    <section className={`relative overflow-hidden rounded-2xl bg-gradient-to-br p-4 shadow-[0_10px_30px_-14px_rgba(15,27,23,0.45)] ${STAT_STYLES[tone]}`}>
      <span aria-hidden className={`pointer-events-none absolute -right-6 -top-6 size-24 rounded-full ${light ? "bg-ink/5" : "bg-white/10"}`} />
      <div className="relative flex items-start justify-between gap-3">
        <p className={`text-sm font-medium ${light ? "text-ink/70" : "text-white/80"}`}>{label}</p>
        {icon ? <span className={`grid size-9 shrink-0 place-items-center rounded-xl ${light ? "bg-ink/10" : "bg-white/15"}`}>{icon}</span> : null}
      </div>
      <p className="relative mt-2 text-2xl font-black tracking-tight">{value}</p>
      {hint ? <p className={`relative mt-0.5 text-xs ${light ? "text-ink/60" : "text-white/70"}`}>{hint}</p> : null}
      {children ? <div className="relative mt-2">{children}</div> : null}
    </section>
  );
}

export function ErrorText({ children }: { children?: ReactNode }) {
  if (!children) return null;
  return (
    <p role="alert" className="rounded-md bg-danger-soft px-3 py-2 text-sm text-danger">
      {children}
    </p>
  );
}

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="px-6 py-12 text-center">
      <p className="font-semibold">{title}</p>
      {children ? <p className="mt-1 text-sm text-muted">{children}</p> : null}
    </div>
  );
}
