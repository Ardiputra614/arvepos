"use client";

import { useRouter } from "next/navigation";
import { ShortcutHelp, useHotkeys } from "@/components/hotkeys";
import { RECEIPT_SHORTCUTS } from "@/lib/shortcuts";

// Tombol pintas di halaman struk: Enter/F2 transaksi baru, T cetak tiket antrean. Cetak struk (Ctrl+P / P) ada di PrintButton.
export function ReceiptHotkeys({ newSaleHref, ticketPrintHref }: { newSaleHref?: string | null; ticketPrintHref?: string | null }) {
  const router = useRouter();
  const toNew = () => (newSaleHref ? router.push(newSaleHref) : false);
  useHotkeys({
    Enter: toNew,
    F2: toNew,
    T: () => (ticketPrintHref ? void window.open(ticketPrintHref, "_blank", "noopener") : false),
  });
  return <ShortcutHelp sections={RECEIPT_SHORTCUTS} />;
}
