import { api, errorText } from "@/runtime/http";
import { navigate, refreshData } from "@/runtime/nav";

// Masuk, daftar, keluar, akun, dan pindah usaha memakai endpoint /api/web/* (sesi cookie dibuat atau diganti di server).
type State = { error?: string; ok?: string; values?: Record<string, string> } | undefined;

function form(fd: FormData): Record<string, string> {
  const o: Record<string, string> = {};
  for (const [k, v] of fd.entries()) if (typeof v === "string" && !(k in o)) o[k] = v;
  return o;
}

async function post(path: string, fd: FormData | Record<string, string>) {
  return api<{ ok?: unknown; home?: string; verify?: boolean; error?: unknown }>(path, { method: "POST", json: fd instanceof FormData ? form(fd) : fd });
}

export async function login(_prev: State, fd: FormData): Promise<State> {
  const { status, data } = await post("/api/web/login", fd);
  if (status >= 400) return { error: errorText(data) };
  // ?next=/hapus-akun dan sejenisnya: hanya jalur di situs ini (bukan //domain-lain).
  const next = new URLSearchParams(window.location.search).get("next") ?? "";
  window.location.assign(next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/\\") ? next : (data?.home ?? "/"));
  return undefined;
}

export async function registerStore(_prev: State, fd: FormData): Promise<State> {
  const { status, data } = await post("/api/web/register", fd);
  if (status >= 400) {
    const v = (k: string) => String(fd.get(k) ?? "").slice(0, 120);
    return { error: errorText(data), values: { storeName: v("storeName"), name: v("name"), email: v("email"), businessType: v("businessType"), sample: fd.get("sample") === "on" ? "on" : "",
      address: v("address"), phone: v("phone"), provinceCode: v("provinceCode"), regencyCode: v("regencyCode"), districtCode: v("districtCode") } };
  }
  window.location.assign(data?.verify ? "/verify-email?sent=1" : (data?.home ?? "/"));
  return undefined;
}

export async function logout() {
  await post("/api/web/logout", {});
  window.location.assign("/login");
}

async function simple(path: string, fd: FormData): Promise<State> {
  const { status, data } = await post(path, fd);
  if (status >= 400) return { error: errorText(data) };
  return { ok: typeof data?.ok === "string" ? data.ok : undefined };
}

export const requestPasswordReset = (_p: State, fd: FormData) => simple("/api/web/forgot-password", fd);
export const resetPassword = (_p: State, fd: FormData) => simple("/api/web/reset-password", fd);
export const resendVerification = (_p: State, fd: FormData) => simple("/api/web/resend-verification", fd);

export async function verifyEmailToken(token: string): Promise<{ ok: boolean; message: string }> {
  const { status, data } = await post("/api/web/verify-email", { token });
  return status >= 400 ? { ok: false, message: errorText(data) } : { ok: true, message: String(data?.ok ?? "") };
}

export async function changeOwnPassword(fd: FormData): Promise<State> {
  const r = await simple("/api/web/password", fd);
  refreshData();
  return r;
}

export async function switchStore(fd: FormData) {
  const { status, data } = await post("/api/web/switch", fd);
  if (status >= 400) return;
  window.location.assign(data?.home ?? "/");
}

export { navigate };
