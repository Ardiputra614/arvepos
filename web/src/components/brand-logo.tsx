// Logo dan nama brand aplikasi. Tanpa logo dari Super Admin, tanda "A" ARVEPoS yang tampil.
export function BrandLogo({ name, logoUrl, size = "md", showName = true }: { name: string; logoUrl: string | null; size?: "sm" | "md"; showName?: boolean }) {
  const img = size === "sm" ? "h-6 w-6" : "h-9 w-9";
  return (
    <span className="inline-flex items-center gap-2">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src={logoUrl || "/brand/arvepos-mark.png"} alt={showName ? "" : name} className={`${img} shrink-0 object-contain ${logoUrl ? "rounded" : "rounded-md bg-white p-1"}`} />
      {showName ? <span className={size === "sm" ? "text-sm font-semibold" : "text-lg font-bold tracking-tight"}>{name}</span> : null}
    </span>
  );
}
