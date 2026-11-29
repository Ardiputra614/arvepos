// Dibuat otomatis dari app/actions/customers.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const addCustomer = (...args: any[]): Promise<any> => callAction("customers.addCustomer", args);
