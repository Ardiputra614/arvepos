// Dibuat otomatis dari app/actions/stock.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type StockState = { error?: string; ok?: string } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const changeStock = (...args: any[]): Promise<any> => callAction("stock.changeStock", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const stockOpname = (...args: any[]): Promise<any> => callAction("stock.stockOpname", args);
