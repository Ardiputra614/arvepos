"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { checkTopup } from "@/app/actions/topup";

// Selama transaksi masih diproses, cek status ke server lalu muat ulang halaman otomatis.
export function TopupAutoRefresh({ id, active }: { id: string; active: boolean }) {
  const router = useRouter();
  useEffect(() => {
    if (!active) return;
    const t = setInterval(async () => {
      if (document.visibilityState !== "visible") return;
      await checkTopup(id).catch(() => null);
      router.refresh();
    }, 4000);
    return () => clearInterval(t);
  }, [id, active, router]);
  return null;
}
