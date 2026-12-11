// ARVEPoS Cetak: program bantu di komputer kasir Windows (cmd/cetak-windows) yang meneruskan data cetak mentah ke
// printer Windows. Browser di Windows tidak bisa mengirim langsung ke printer USB, jadi jalurnya lewat program ini.
const HELPER = "http://127.0.0.1:17777";
const KEY = "arvepos.winPrinter";

export type HelperStatus = { printers: string[]; default: string; version: string };

/** null = program belum dijalankan (atau browser menolak akses ke komputer ini). */
export async function helperStatus(): Promise<HelperStatus | null> {
  try {
    const ctl = new AbortController();
    const t = setTimeout(() => ctl.abort(), 2500);
    const res = await fetch(`${HELPER}/status`, { signal: ctl.signal, cache: "no-store" });
    clearTimeout(t);
    if (!res.ok) return null;
    const d = await res.json();
    return d?.ok ? { printers: d.printers ?? [], default: d.default ?? "", version: d.version ?? "" } : null;
  } catch {
    return null;
  }
}

export function savedPrinter(kind: "struk" | "nota"): string {
  try {
    return localStorage.getItem(`${KEY}.${kind}`) ?? "";
  } catch {
    return "";
  }
}

export function savePrinter(kind: "struk" | "nota", name: string) {
  try {
    localStorage.setItem(`${KEY}.${kind}`, name);
  } catch {
    /* penyimpanan browser dimatikan: pilihan tidak diingat */
  }
}

export async function helperPrint(printer: string, title: string, data: Uint8Array): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`${HELPER}/print?printer=${encodeURIComponent(printer)}&title=${encodeURIComponent(title)}`, { method: "POST", body: data as BodyInit, headers: { "Content-Type": "application/octet-stream" } });
  } catch {
    throw new Error("ARVEPoS Cetak tidak menjawab. Pastikan programnya masih terbuka di komputer ini.");
  }
  const d = await res.json().catch(() => null);
  if (!res.ok || !d?.ok) throw new Error(d?.error ?? "Gagal mengirim ke printer.");
}
