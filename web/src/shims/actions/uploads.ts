// Dibuat otomatis dari app/actions/uploads.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type UploadSignature =
  | { ok: true; mode?: "cloudinary"; cloudName: string; apiKey: string; folder: string; timestamp: number; signature: string; allowedFormats: string }
  | { ok: true; mode: "local"; uploadUrl: string; ticket: string; folder: string }
  | { ok: false; error: string };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const getImageUploadSignature = (...args: any[]): Promise<any> => callAction("uploads.getImageUploadSignature", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const getBrandUploadSignature = (...args: any[]): Promise<any> => callAction("uploads.getBrandUploadSignature", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const getLandingUploadSignature = (...args: any[]): Promise<any> => callAction("uploads.getLandingUploadSignature", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const getGuideUploadSignature = (...args: any[]): Promise<any> => callAction("uploads.getGuideUploadSignature", args);
