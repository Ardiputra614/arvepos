// Dibuat otomatis dari app/actions/users.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type UserActionState = { error?: string; ok?: string } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const addUser = (...args: any[]): Promise<any> => callAction("users.addUser", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const updateUser = (...args: any[]): Promise<any> => callAction("users.updateUser", args);
