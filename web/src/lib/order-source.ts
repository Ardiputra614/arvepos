// Asal pesanan selain di toko. Kunci dan urutannya sama dengan server (core.OrderSources).
export const ORDER_SOURCES = [
  ["WHATSAPP", "WhatsApp"],
  ["GOFOOD", "GoFood"],
  ["GRABFOOD", "GrabFood"],
  ["SHOPEEFOOD", "ShopeeFood"],
] as const;

export const ORDER_SOURCE_LABEL: Record<string, string> = Object.fromEntries(ORDER_SOURCES);
