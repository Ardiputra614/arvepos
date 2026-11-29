// Dibuat otomatis dari app/actions/guide.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
import type { GuideContent } from "@/lib/guide-content";
export type GuideResult = { ok?: string; error?: string; content?: GuideContent };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveGuide = (...args: any[]): Promise<any> => callAction("guide.saveGuide", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const resetGuide = (...args: any[]): Promise<any> => callAction("guide.resetGuide", args);
