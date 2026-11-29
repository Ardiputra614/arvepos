// Dibuat otomatis dari app/actions/account.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type AccountState = { error?: string; ok?: string } | undefined;

export { requestPasswordReset } from "@/runtime/auth-actions";
export { resetPassword } from "@/runtime/auth-actions";
export { resendVerification } from "@/runtime/auth-actions";
export { verifyEmailToken } from "@/runtime/auth-actions";
