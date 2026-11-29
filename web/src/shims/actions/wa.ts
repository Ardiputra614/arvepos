// Dibuat otomatis dari app/actions/wa.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type WaResult = { ok?: string; error?: string; link?: string };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const sendReceiptWa = (...args: any[]): Promise<any> => callAction("wa.sendReceiptWa", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const connectWa = (...args: any[]): Promise<any> => callAction("wa.connectWa", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const logoutWa = (...args: any[]): Promise<any> => callAction("wa.logoutWa", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveWaSettings = (...args: any[]): Promise<any> => callAction("wa.saveWaSettings", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const testWa = (...args: any[]): Promise<any> => callAction("wa.testWa", args);
