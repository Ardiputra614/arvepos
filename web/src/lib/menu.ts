import { can, type Permission } from "@/lib/roles";
import { isMenuVisible, isQueueOnly } from "@/lib/business-types";
import { defaultFeatures, termsFor, type Features } from "@/lib/features";

// Daftar menu yang dipakai bersama oleh web (sidebar) dan aplikasi APK (/api/v1/me),
// supaya fitur yang tampil selalu sama untuk role dan jenis usaha yang sama.
// `key` dipakai aplikasi untuk memetakan menu ke layar, `href` dipakai web.
export const MENU: { key: string; href: string; label: string; permission: Permission }[] = [
  { key: "admin", href: "/admin", label: "Kelola toko", permission: "platform.manage" },
  { key: "plans", href: "/admin/paket", label: "Paket & harga", permission: "platform.manage" },
  { key: "landing", href: "/admin/landing", label: "Halaman utama", permission: "platform.manage" },
  { key: "contact-admin", href: "/admin/kontak", label: "Kontak", permission: "platform.manage" },
  { key: "beta-admin", href: "/admin/penguji", label: "Penguji Android", permission: "platform.manage" },
  { key: "guide-editor", href: "/admin/guide", label: "Editor panduan", permission: "platform.manage" },
  { key: "whatsapp", href: "/admin/whatsapp", label: "WhatsApp", permission: "platform.manage" },
  { key: "topup-admin", href: "/admin/topup", label: "Topup & saldo", permission: "platform.manage" },
  { key: "ai-admin", href: "/admin/ai", label: "Chat AI", permission: "platform.manage" },
  { key: "social-upload", href: "/admin/sosmed", label: "Upload media sosial", permission: "platform.manage" },
  { key: "dashboard", href: "/dashboard", label: "Dashboard", permission: "dashboard.view" },
  { key: "notifications", href: "/notifications", label: "Notifikasi", permission: "dashboard.view" },
  { key: "pos", href: "/pos", label: "Kasir", permission: "pos.use" },
  { key: "sales", href: "/sales", label: "Penjualan", permission: "sales.view" },
  // Hanya web dulu: aplikasi HP belum punya layarnya, jadi tidak ada di MenuFor (server). Gudang juga boleh (lihat menuFor).
  { key: "deliveries", href: "/pengiriman", label: "Pengiriman", permission: "sales.view" },
  { key: "receivables", href: "/receivables", label: "Piutang", permission: "sales.view" },
  { key: "reports", href: "/reports", label: "Laporan", permission: "dashboard.view" },
  { key: "products", href: "/products", label: "Produk", permission: "products.view" },
  { key: "categories", href: "/categories", label: "Kategori", permission: "products.manage" },
  { key: "stock", href: "/stock", label: "Stok", permission: "stock.manage" },
  { key: "purchases", href: "/purchases", label: "Pembelian & hutang", permission: "stock.manage" },
  { key: "expiry", href: "/expiry", label: "Kedaluwarsa", permission: "stock.manage" },
  { key: "rx", href: "/rx", label: "Buku resep", permission: "sales.view" },
  { key: "materials", href: "/materials", label: "Bahan & Produksi", permission: "stock.manage" },
  { key: "operations", href: "/operations", label: "Operasional", permission: "dashboard.view" },
  { key: "customers", href: "/customers", label: "Pelanggan", permission: "customers.manage" },
  { key: "users", href: "/users", label: "Pengguna", permission: "users.manage" },
  { key: "audit", href: "/audit", label: "Riwayat perubahan", permission: "users.manage" },
  { key: "settings", href: "/settings", label: "Pengaturan", permission: "settings.manage" },
  // Hanya web: aplikasi HP punya menu Langganan sendiri, jadi tidak ada di MenuFor (server).
  { key: "subscription", href: "/langganan", label: "Langganan", permission: "settings.manage" },
];

export function menuFor(role: string, businessType: string, opts: { queue?: boolean; features?: Features; topup?: boolean; ai?: boolean } = {}) {
  const features = opts.features ?? defaultFeatures(businessType);
  const terms = termsFor(businessType);
  const items = MENU.filter((m) => {
    // Kasir boleh atur stok bila Owner menyalakannya (sama dengan core.UserCan di server).
    if (!can(role, m.permission) && !(m.key === "deliveries" && can(role, "stock.manage")) && !(m.permission === "stock.manage" && role === "CASHIER" && features.cashierStock)) return false;
    // Bahan & Produksi mengikuti fitur "bahan baku" (bisa dinyalakan sendiri di Pengaturan).
    if (m.key === "materials") return features.materials;
    return isMenuVisible(businessType, m.href);
  }).map(({ key, href, label }) => ({ key, href, label: key === "products" ? terms.products : label }));
  const queueOnly = isQueueOnly(businessType);
  // Antrean tampil setelah Kasir bila diaktifkan untuk usaha ini (usaha antrean saja: setelah Dashboard).
  if ((opts.queue || queueOnly) && can(role, "pos.use")) {
    const pos = items.findIndex((i) => i.key === "pos");
    const at = pos >= 0 ? pos + 1 : items.findIndex((i) => i.key === "dashboard") + 1;
    items.splice(at, 0, { key: "queue", href: "/queue", label: "Antrean" });
    if (queueOnly) items.splice(at + 1, 0, { key: "kiosk", href: "/kios-antrean", label: "Kios ambil nomor" });
  }
  // Laporan antrean untuk yang boleh melihat laporan.
  if ((opts.queue || queueOnly) && can(role, "dashboard.view")) {
    const at = items.findIndex((i) => i.key === "reports");
    const entry = { key: "queue-report", href: "/queue/report", label: "Laporan antrean" };
    if (at >= 0) items.splice(at + 1, 0, entry);
    else {
      const q = items.findIndex((i) => i.key === "queue");
      if (q >= 0) items.splice(q + (queueOnly ? 2 : 1), 0, entry);
      else items.push(entry);
    }
  }
  // Topup & tagihan (pulsa, token PLN, voucher game) bila dinyalakan Super Admin. Usaha antrean saja tidak berjualan.
  if (opts.topup && can(role, "pos.use") && !queueOnly) {
    const pos = items.findIndex((i) => i.key === "pos");
    items.splice(pos >= 0 ? pos + 1 : items.length, 0, { key: "topup", href: "/topup", label: "Topup & Tagihan" });
  }
  // Kasir tidak punya akses Operasional, tapi tetap perlu membuka dan menutup shift-nya sendiri.
  if (can(role, "pos.use") && !can(role, "dashboard.view") && !queueOnly) items.push({ key: "shift", href: "/operations", label: "Shift kasir" });
  // "Usaha saya" hanya untuk Owner: tempat menambah usaha/cabang dan melihat ringkasan gabungan.
  if (role === "OWNER") items.push({ key: "stores", href: "/stores", label: "Usaha saya" });
  // Catatan untuk semua peran dan jenis usaha.
  items.push({ key: "notes", href: "/notes", label: "Catatan" });
  // Panduan untuk semua peran. Halamannya publik dan menyaring artikel sesuai peran dan jenis usaha.
  items.push({ key: "guide", href: "/panduan", label: "Panduan" });
  // Asisten AI untuk semua peran dan paket. Di web tampil sebagai tombol mengambang, jadi hanya untuk aplikasi.
  if (opts.ai) items.push({ key: "ai", href: "/panduan", label: "Asisten AI" });
  return items;
}
