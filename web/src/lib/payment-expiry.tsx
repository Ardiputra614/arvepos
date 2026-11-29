import type React from "react";
import { useEffect, useState } from "react";

// Tagihan iPaymu berlaku 24 jam. Peringatan "menunggu pembayaran" hilang sendiri tepat saat batasnya lewat,
// tanpa perlu memuat ulang halaman (server juga sudah tidak mengirim tagihan yang lewat batas).
export function useStillValid(expiresAt: string | null | undefined): boolean {
  const end = expiresAt ? new Date(expiresAt).getTime() : NaN;
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!Number.isFinite(end)) return;
    const left = end - Date.now();
    if (left <= 0) {
      setNow(Date.now());
      return;
    }
    // setTimeout dibatasi ±24,8 hari; batas bayar selalu jauh lebih pendek.
    const t = setTimeout(() => setNow(Date.now()), Math.min(left + 50, 2_000_000_000));
    return () => clearTimeout(t);
  }, [end]);
  return !Number.isFinite(end) || now < end;
}

const fmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" });

/** "berlaku sampai 4 Nov 19.33 WIB" */
export function validUntilText(expiresAt: string | null | undefined): string | null {
  if (!expiresAt) return null;
  const d = new Date(expiresAt);
  return Number.isNaN(d.getTime()) ? null : `berlaku sampai ${fmt.format(d)} WIB`;
}

/** Tampilkan isi hanya selama tagihan masih berlaku; setelah lewat batas tampilkan `expired` (bila ada). */
export function UntilExpired({ expiresAt, children, expired = null }: { expiresAt: string | null | undefined; children: React.ReactNode; expired?: React.ReactNode }) {
  return <>{useStillValid(expiresAt) ? children : expired}</>;
}
