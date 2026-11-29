import { api } from "@/runtime/http";
import { navigate, refreshData } from "@/runtime/nav";

// Padanan server action Next.js: argumen dikirim ke POST /api/web/action, FormData diubah menjadi
// { "$form": { kunci: [nilai...] } }. Server membalas hasil, alamat tujuan (redirect), atau error.
function serialize(arg: unknown): unknown {
  if (typeof FormData !== "undefined" && arg instanceof FormData) {
    const form: Record<string, string[]> = {};
    for (const [k, v] of arg.entries()) {
      if (typeof v !== "string") continue; // file tidak dikirim lewat aksi (upload memakai endpoint sendiri)
      (form[k] ??= []).push(v);
    }
    return { $form: form };
  }
  return arg === undefined ? null : arg;
}

export class ActionError extends Error {}

export async function callAction(name: string, args: unknown[]): Promise<unknown> {
  const { status, data } = await api<{ result?: unknown; redirect?: string; thrown?: string }>("/api/web/action", {
    method: "POST",
    json: { name, args: args.map(serialize) },
  });
  if (status === 401) {
    navigate("/login");
    throw new ActionError(data?.thrown ?? "Sesi berakhir, silakan login kembali.");
  }
  if (data?.redirect) {
    navigate(data.redirect);
    refreshData();
    return undefined;
  }
  if (status >= 400 || data?.thrown) throw new ActionError(data?.thrown ?? "Aksi gagal dijalankan. Coba lagi.");
  refreshData();
  return data?.result ?? undefined;
}
