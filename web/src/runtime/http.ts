// Semua permintaan ke server Go: cookie sesi (HttpOnly) ikut otomatis, dan header X-Requested-With
// wajib untuk permintaan yang mengubah data (server menolaknya tanpa header ini: perlindungan CSRF).
export async function api<T = unknown>(path: string, init: RequestInit & { json?: unknown } = {}): Promise<{ status: number; data: T }> {
  const headers = new Headers(init.headers);
  headers.set("X-Requested-With", "fetch");
  let body = init.body;
  if (init.json !== undefined) {
    headers.set("Content-Type", "application/json");
    body = JSON.stringify(init.json);
  }
  const res = await fetch(path, { ...init, body, headers, credentials: "same-origin" });
  let data: unknown = null;
  const type = res.headers.get("content-type") ?? "";
  if (type.includes("application/json")) data = await res.json().catch(() => null);
  return { status: res.status, data: data as T };
}

/** Pesan error dari balasan Go ({ error: { message } } atau { error: "..." }). */
export function errorText(data: unknown, fallback = "Terjadi kesalahan. Coba lagi."): string {
  const e = (data as { error?: unknown } | null)?.error;
  if (typeof e === "string") return e;
  if (e && typeof e === "object" && typeof (e as { message?: unknown }).message === "string") return (e as { message: string }).message;
  return fallback;
}
