// Dibuat otomatis dari app/actions/sales.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type { CheckoutInput, CheckoutResult } from "@/types/server";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const checkout = (...args: any[]): Promise<any> => callAction("sales.checkout", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const voidSale = (...args: any[]): Promise<any> => callAction("sales.voidSale", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const updateServiceInfo = (...args: any[]): Promise<any> => callAction("sales.updateServiceInfo", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const updateOrderStatus = (...args: any[]): Promise<any> => callAction("sales.updateOrderStatus", args);
