// Dibuat otomatis dari app/actions/queue.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
import { api } from "@/runtime/http";
export type QueueState = { error?: string; ok?: string; ticket?: { id: string; label: string; token: string } } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const takeTicket = (...args: any[]): Promise<any> => callAction("queue.takeTicket", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const ticketAction = (...args: any[]): Promise<any> => callAction("queue.ticketAction", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const callNext = (...args: any[]): Promise<any> => callAction("queue.callNext", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveQueueSettings = (...args: any[]): Promise<any> => callAction("queue.saveQueueSettings", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const resetQueueKey = (...args: any[]): Promise<any> => callAction("queue.resetQueueKey", args);
// Halaman publik (tanpa login): endpoint /api/queue/<kunci>/take dan /api/queue/tiket/<token>/cancel.
export async function takeTicketPublic(key: string, _prev: QueueState, fd: FormData): Promise<QueueState> {
  const form: Record<string, string> = {};
  for (const [k, v] of fd.entries()) if (typeof v === "string" && !(k in form)) form[k] = v;
  const { data } = await api<{ ok?: string; error?: string; ticket?: { id: string; label: string; token: string } }>(`/api/queue/${encodeURIComponent(key)}/take`, { method: "POST", json: form });
  return data?.error ? { error: data.error } : { ok: data?.ok, ticket: data?.ticket };
}
export async function cancelTicketPublic(token: string): Promise<QueueState> {
  const { data } = await api<{ ok?: string; error?: string }>(`/api/queue/tiket/${encodeURIComponent(token)}/cancel`, { method: "POST", json: {} });
  return data?.error ? { error: data.error } : { ok: data?.ok };
}
