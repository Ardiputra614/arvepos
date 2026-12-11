// Dibuat otomatis dari app/actions/stores.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type StoreState = { error?: string; ok?: string } | undefined;

export { switchStore } from "@/runtime/auth-actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const setBranchActive = (...args: any[]): Promise<any> => callAction("stores.setBranchActive", args);
export const createStore = (...args: any[]): Promise<any> => callAction("stores.createStore", args);
