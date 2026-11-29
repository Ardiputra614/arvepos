// Dibuat otomatis dari app/actions/materials.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type MaterialState = { error?: string; ok?: string } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const addMaterial = (...args: any[]): Promise<any> => callAction("materials.addMaterial", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const purchaseMaterial = (...args: any[]): Promise<any> => callAction("materials.purchaseMaterial", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveRecipe = (...args: any[]): Promise<any> => callAction("materials.saveRecipe", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const produce = (...args: any[]): Promise<any> => callAction("materials.produce", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const recordMaterialWaste = (...args: any[]): Promise<any> => callAction("materials.recordMaterialWaste", args);
