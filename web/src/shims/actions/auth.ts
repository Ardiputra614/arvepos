// Dibuat otomatis dari app/actions/auth.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type FormState = { error?: string; values?: Record<string, string> } | undefined;

export { login } from "@/runtime/auth-actions";
export { registerStore } from "@/runtime/auth-actions";
export { logout } from "@/runtime/auth-actions";
