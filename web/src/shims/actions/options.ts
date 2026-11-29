// Dibuat otomatis dari app/actions/options.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type OptionState = { error?: string; ok?: string } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveOptionGroup = (...args: any[]): Promise<any> => callAction("options.saveOptionGroup", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const deleteOptionGroup = (...args: any[]): Promise<any> => callAction("options.deleteOptionGroup", args);
