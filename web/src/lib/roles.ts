export const ROLES = ["SUPERADMIN", "OWNER", "ADMIN", "MANAGER", "CASHIER", "WAREHOUSE"] as const;
export type Role = (typeof ROLES)[number];

export const ROLE_LABEL: Record<Role, string> = {
  SUPERADMIN: "Super Admin",
  OWNER: "Owner",
  ADMIN: "Admin",
  MANAGER: "Manager",
  CASHIER: "Kasir",
  WAREHOUSE: "Gudang",
};

export const ROLE_DESC: Record<Role, string> = {
  SUPERADMIN: "Pengelola platform: melihat semua toko, mengatur paket langganan, menangguhkan toko",
  OWNER: "Akses penuh ke toko, termasuk pengaturan toko dan pengguna",
  ADMIN: "Kelola pengguna, produk, stok, laporan, dan pengaturan",
  MANAGER: "Laporan, produk, stok, void transaksi, dan kasir",
  CASHIER: "Transaksi kasir, riwayat penjualan, dan pelanggan",
  WAREHOUSE: "Kelola produk dan stok barang",
};

// Izin di dalam sebuah toko.
export const TENANT_PERMISSIONS = [
  "dashboard.view",
  "pos.use",
  "sales.view",
  "sales.void",
  "products.view",
  "products.manage",
  "stock.manage",
  "customers.manage",
  "users.manage",
  "settings.manage",
] as const;

// Izin tingkat platform. Hanya Super Admin, tidak pernah ikut dimiliki Owner toko.
export const PLATFORM_PERMISSIONS = ["platform.manage"] as const;

export const PERMISSIONS = [...TENANT_PERMISSIONS, ...PLATFORM_PERMISSIONS] as const;
export type Permission = (typeof PERMISSIONS)[number];

const MATRIX: Record<Role, readonly Permission[]> = {
  SUPERADMIN: PLATFORM_PERMISSIONS,
  OWNER: TENANT_PERMISSIONS,
  ADMIN: [
    "dashboard.view",
    "pos.use",
    "sales.view",
    "sales.void",
    "products.view",
    "products.manage",
    "stock.manage",
    "customers.manage",
    "users.manage",
    "settings.manage",
  ],
  MANAGER: [
    "dashboard.view",
    "pos.use",
    "sales.view",
    "sales.void",
    "products.view",
    "products.manage",
    "stock.manage",
    "customers.manage",
  ],
  CASHIER: ["pos.use", "sales.view", "products.view", "customers.manage"],
  WAREHOUSE: ["products.view", "products.manage", "stock.manage"],
};

export function can(role: string, permission: Permission): boolean {
  return (MATRIX[role as Role] ?? []).includes(permission);
}

// Halaman awal setelah login, sesuai role.
export function homeFor(role: string): string {
  if (can(role, "platform.manage")) return "/admin";
  if (can(role, "dashboard.view")) return "/dashboard";
  if (can(role, "pos.use")) return "/pos";
  return "/products";
}

// Role yang boleh dibuat oleh role tertentu. OWNER hanya dibuat saat registrasi toko,
// SUPERADMIN hanya lewat skrip `npm run superadmin`.
export function assignableRoles(role: string): Role[] {
  if (role === "OWNER") return ["ADMIN", "MANAGER", "CASHIER", "WAREHOUSE"];
  if (role === "ADMIN") return ["MANAGER", "CASHIER", "WAREHOUSE"];
  return [];
}
