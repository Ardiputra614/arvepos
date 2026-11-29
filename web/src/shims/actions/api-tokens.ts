// Dibuat otomatis dari app/actions/api-tokens.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const revokeApiToken = (...args: any[]): Promise<any> => callAction("api-tokens.revokeApiToken", args);
