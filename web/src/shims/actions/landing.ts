// Dibuat otomatis dari app/actions/landing.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
import type { LandingContent } from "@/lib/landing-content";
export type LandingResult = { ok?: string; error?: string; content?: LandingContent };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveLanding = (...args: any[]): Promise<any> => callAction("landing.saveLanding", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const resetLanding = (...args: any[]): Promise<any> => callAction("landing.resetLanding", args);
// Khusus versi Go: simpan bagian kontak saja (Super Admin › Kontak).
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveContact = (...args: any[]): Promise<any> => callAction("landing.saveContact", args);
