// Dibuat otomatis dari app/actions/operations.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type OperationState = { error?: string; ok?: string } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const addSupplier = (...args: any[]): Promise<any> => callAction("operations.addSupplier", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const addExpense = (...args: any[]): Promise<any> => callAction("operations.addExpense", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const openShift = (...args: any[]): Promise<any> => callAction("operations.openShift", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const closeShift = (...args: any[]): Promise<any> => callAction("operations.closeShift", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const returnSale = (...args: any[]): Promise<any> => callAction("operations.returnSale", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const cashMove = (...args: any[]): Promise<any> => callAction("operations.cashMove", args);
