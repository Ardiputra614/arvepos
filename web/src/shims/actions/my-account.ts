// Dibuat otomatis dari app/actions/my-account.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export async function minPasswordLength(role: string): Promise<number> { return role === "SUPERADMIN" ? 12 : 8; }
export { changeOwnPassword } from "@/runtime/auth-actions";
