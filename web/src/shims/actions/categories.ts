// Dibuat otomatis dari app/actions/categories.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveCategory = (...args: any[]): Promise<any> => callAction("categories.saveCategory", args);
