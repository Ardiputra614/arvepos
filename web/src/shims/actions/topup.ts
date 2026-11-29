// Dibuat otomatis dari app/actions/topup.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const submitTopup = (...args: any[]): Promise<any> => callAction("topup.submitTopup", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const checkTopup = (...args: any[]): Promise<any> => callAction("topup.checkTopup", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const startDeposit = (...args: any[]): Promise<any> => callAction("topup.startDeposit", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const checkDeposits = (...args: any[]): Promise<any> => callAction("topup.checkDeposits", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const submitWithdrawal = (...args: any[]): Promise<any> => callAction("topup.submitWithdrawal", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const cancelMyWithdrawal = (...args: any[]): Promise<any> => callAction("topup.cancelMyWithdrawal", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveMarkup = (...args: any[]): Promise<any> => callAction("topup.saveMarkup", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveTopupSettings = (...args: any[]): Promise<any> => callAction("topup.saveTopupSettings", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveTopupProducts = (...args: any[]): Promise<any> => callAction("topup.saveTopupProducts", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const refreshCatalogNow = (...args: any[]): Promise<any> => callAction("topup.refreshCatalogNow", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveServiceInput = (...args: any[]): Promise<any> => callAction("topup.saveServiceInput", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const resolveTopup = (...args: any[]): Promise<any> => callAction("topup.resolveTopup", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const decideWithdrawal = (...args: any[]): Promise<any> => callAction("topup.decideWithdrawal", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const adjustDepositAction = (...args: any[]): Promise<any> => callAction("topup.adjustDepositAction", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const providerBalance = (...args: any[]): Promise<any> => callAction("topup.providerBalance", args);
