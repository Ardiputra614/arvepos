// Dibuat otomatis dari app/actions/billing.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const startCheckout = (...args: any[]): Promise<any> => callAction("billing.startCheckout", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const checkPaymentNow = (...args: any[]): Promise<any> => callAction("billing.checkPaymentNow", args);
