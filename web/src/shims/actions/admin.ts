// Dibuat otomatis dari app/actions/admin.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const setTenantPlan = (...args: any[]): Promise<any> => callAction("admin.setTenantPlan", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const setTenantBusinessType = (...args: any[]): Promise<any> => callAction("admin.setTenantBusinessType", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const setTenantTrial = (...args: any[]): Promise<any> => callAction("admin.setTenantTrial", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const setTenantStatus = (...args: any[]): Promise<any> => callAction("admin.setTenantStatus", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveBrand = (...args: any[]): Promise<any> => callAction("admin.saveBrand", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const checkPaymentAction = (...args: any[]): Promise<any> => callAction("admin.checkPaymentAction", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const markPaymentPaidAction = (...args: any[]): Promise<any> => callAction("admin.markPaymentPaidAction", args);
