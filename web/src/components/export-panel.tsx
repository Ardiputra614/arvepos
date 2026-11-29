// Tombol unduh CSV. Berupa form GET biasa, jadi tetap jalan tanpa JavaScript.
// Route /api/export/* memeriksa sesi dan izin sendiri.
const linkClass = "rounded-md border border-line bg-surface px-3 py-2 text-sm font-medium hover:bg-brand-soft";

export function SalesExport() {
  return (
    <form action="/api/export/sales" method="get" className="flex flex-wrap items-end gap-2">
      <label className="text-sm">
        <span className="mb-1 block text-muted">Dari</span>
        <input name="from" type="date" className="rounded-md border border-line bg-surface px-2 py-2 text-sm" />
      </label>
      <label className="text-sm">
        <span className="mb-1 block text-muted">Sampai</span>
        <input name="to" type="date" className="rounded-md border border-line bg-surface px-2 py-2 text-sm" />
      </label>
      <button type="submit" className={linkClass}>
        Unduh CSV penjualan
      </button>
    </form>
  );
}

export function ExportLink({ kind, label, query = "" }: { kind: "products" | "customers" | "sales" | "report" | "queue"; label: string; query?: string }) {
  return (
    <a href={`/api/export/${kind}${query ? `?${query}` : ""}`} className={linkClass}>
      {label}
    </a>
  );
}
