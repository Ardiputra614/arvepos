// Dibuat otomatis dari app/actions/ai.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type AiActionState = { ok?: string; error?: string };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveAiSettings = (...args: any[]): Promise<any> => callAction("ai.saveAiSettings", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const testAiAction = (...args: any[]): Promise<any> => callAction("ai.testAiAction", args);
