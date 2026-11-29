// Dibuat otomatis dari app/actions/settings.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type SettingsState = { error?: string; ok?: string } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveSettings = (...args: any[]): Promise<any> => callAction("settings.saveSettings", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveFeatures = (...args: any[]): Promise<any> => callAction("settings.saveFeatures", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const clearSampleData = (...args: any[]): Promise<any> => callAction("settings.clearSampleData", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveReceiptLogo = (...args: any[]): Promise<any> => callAction("settings.saveReceiptLogo", args);
