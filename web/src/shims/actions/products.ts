// Dibuat otomatis dari app/actions/products.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveProduct = (...args: any[]): Promise<any> => callAction("products.saveProduct", args);
