// Dibuat otomatis dari app/actions/plans.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type PlanFormState = { error?: string; ok?: string } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const savePlan = (...args: any[]): Promise<any> => callAction("plans.savePlan", args);
