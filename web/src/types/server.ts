// Tipe data dari server (versi Next.js mengimpornya dari modul server). Hanya untuk pemeriksaan tipe.
/* eslint-disable @typescript-eslint/no-explicit-any */
export type AiSettings = { enabled: boolean; freeTopics: boolean; dailyFree: number; dailyPaid: number; dailyPublic: number; assistantName: string; extraInfo: string };
export type LegalInfo = { brand: string; company: string; address: string | null; email: string | null; whatsapp: string | null; effectiveDate: string; backupDays: number };
export type CurrentUser = {
  id: string; tenantId: string; tenantName: string; name: string; email: string; role: string; businessType: string; planName: string; locked: boolean;
  features: Record<string, boolean>; [k: string]: any;
};
export type QueueSummary = { total: number; served: number; skipped: number; cancelled: number; online: number; avgWait: number | null; maxWait: number | null; avgService: number | null };
export type QueueGroup = QueueSummary & { name: string };
export type QueueReport = {
  range: { from: string; to: string; key?: string };
  summary: QueueSummary;
  byDay: (QueueSummary & { day: string })[];
  byHour: { hour: number; count: number }[];
  byService: QueueGroup[];
  byCounter: QueueGroup[];
  byStaff: QueueGroup[];
  bySource: QueueGroup[];
  longest: { id: string; label: string; day: string; service: string | null; name: string | null; wait: number }[];
};
export type TopupOrderView = {
  id: string; ref: string; productName: string; serviceName: string; customerNo: string; price: number; cost: number | null; profit: number | null;
  status: "PENDING" | "SUCCESS" | "FAILED"; sn: string | null; message: string | null; needsReview: boolean; refunded: boolean; saleId: string | null; createdAt: string | Date;
};
export type TopupService = { slug: string; name: string; category: string; logo: string | null; kind: any; input: any; items: any[] };
export type CheckoutInput = any;
export type CheckoutResult =
  | { ok: true; saleId: string; number: string; total: number; replayed?: boolean; queue?: { label: string; token: string; etaMinutes?: number | null } | null }
  | { ok: false; error: string };
