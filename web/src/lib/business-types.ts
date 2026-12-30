// Profil tipe usaha. Tipe mengatur menu yang tampil dan nilai awal produk baru.
// Data tidak pernah dihapus karena tipe, dan izin per role tetap berlaku. Halaman yang disembunyikan
// dari menu masih bisa dibuka lewat alamatnya, sehingga perubahan tipe tidak mengunci data.

export const BUSINESS_TYPES = ["UMUM", "RETAIL", "GROSIR", "APOTEK", "CAFE", "BENGKEL", "LAUNDRY", "SALON", "ANTREAN"] as const;
export type BusinessType = (typeof BUSINESS_TYPES)[number];

// Tipe yang memakai alur status pesanan (diterima, diproses, selesai, diambil).
export const ORDER_STATUS_TYPES: readonly BusinessType[] = ["LAUNDRY", "BENGKEL"];
export const ORDER_STATUSES = ["DITERIMA", "DIPROSES", "SELESAI", "DIAMBIL"] as const;
export type OrderStatus = (typeof ORDER_STATUSES)[number];
export const ORDER_STATUS_LABEL: Record<OrderStatus, string> = {
  DITERIMA: "Diterima",
  DIPROSES: "Diproses",
  SELESAI: "Selesai",
  DIAMBIL: "Sudah diambil",
};

type Profile = {
  label: string;
  description: string;
  hiddenMenu: string[]; // href menu yang disembunyikan dari navigasi
  defaultProductType: "PRODUCT" | "SERVICE";
};

export const BUSINESS_TYPE_INFO: Record<BusinessType, Profile> = {
  UMUM: {
    label: "Lainnya / Umum (semua fitur)",
    description: "Semua menu tampil. Pilih ini bila jenis usahamu tidak ada di daftar.",
    hiddenMenu: ["/rx"],
    defaultProductType: "PRODUCT",
  },
  APOTEK: {
    label: "Apotek / toko obat",
    description: "Obat dengan nomor batch dan tanggal kedaluwarsa (yang paling dulu kedaluwarsa keluar dulu), golongan obat, dan buku resep. Menu bahan baku disembunyikan.",
    hiddenMenu: ["/pengiriman", "/materials"],
    defaultProductType: "PRODUCT",
  },
  RETAIL: {
    label: "Retail / toko kelontong",
    description: "Jual barang per satuan. Menu bahan baku dan produksi disembunyikan.",
    hiddenMenu: ["/materials", "/rx"],
    defaultProductType: "PRODUCT",
  },
  GROSIR: {
    label: "Grosir / distributor",
    description: "Barang dalam jumlah besar dengan harga member dan grosir. Menu bahan baku disembunyikan.",
    hiddenMenu: ["/materials", "/rx"],
    defaultProductType: "PRODUCT",
  },
  CAFE: {
    label: "Kafe / restoran",
    description: "Menu dibuat dari resep dan bahan baku, jadi menu Bahan & Produksi tetap tampil.",
    hiddenMenu: ["/pengiriman", "/rx"],
    defaultProductType: "PRODUCT",
  },
  LAUNDRY: {
    label: "Laundry",
    description: "Layanan cuci dan setrika, dihitung per kilo atau per potong. Produk baru otomatis berjenis Layanan. Menu bahan baku disembunyikan.",
    hiddenMenu: ["/pengiriman", "/materials", "/expiry", "/rx"],
    defaultProductType: "SERVICE",
  },
  BENGKEL: {
    label: "Bengkel / jasa servis",
    description: "Jasa servis dan suku cadang. Produk baru otomatis berjenis Layanan. Menu bahan baku disembunyikan.",
    hiddenMenu: ["/pengiriman", "/materials", "/expiry", "/rx"],
    defaultProductType: "SERVICE",
  },
  SALON: {
    label: "Barbershop / salon",
    description: "Layanan potong rambut, perawatan, dan produk. Antrean walk-in dengan pilihan kapster aktif otomatis. Menu bahan baku disembunyikan.",
    hiddenMenu: ["/pengiriman", "/materials", "/expiry", "/rx"],
    defaultProductType: "SERVICE",
  },
  ANTREAN: {
    label: "Layanan antrean saja (lama)",
    description: "Tanpa kasir dan stok. Nomor antrean per layanan (A, B, C), loket, layar TV bersuara, kios ambil nomor, QR, dan laporan waktu tunggu.",
    hiddenMenu: ["/pengiriman", "/pos", "/sales", "/receivables", "/reports", "/products", "/categories", "/stock", "/materials", "/operations", "/customers", "/purchases", "/expiry", "/rx"],
    defaultProductType: "SERVICE",
  },
};

// Jenis yang bisa dipilih untuk usaha baru. "Antrean saja" sudah jadi produk terpisah (ANTREAN_PRODUCT_URL):
// tidak bisa dipilih lagi, tetapi usaha lama yang sudah memakainya tetap berjalan seperti biasa.
// "Lainnya / Umum" ditaruh paling bawah supaya jenis yang spesifik dipilih lebih dulu.
export const SELECTABLE_TYPES = [...BUSINESS_TYPES.filter((t) => t !== "ANTREAN" && t !== "UMUM"), "UMUM" as const];

/** Jenis untuk usaha/cabang baru: ANTREAN dan nilai tak dikenal menjadi UMUM. */
export function newBusinessType(v: unknown): BusinessType {
  return isBusinessType(v) && v !== "ANTREAN" ? v : "UMUM";
}

/** Alamat produk antrean terpisah (mis. https://antrean.contoh.id), atau null bila belum diisi. */
export function antreanProductUrl(): string | null {
  const u = process.env.ANTREAN_PRODUCT_URL?.trim().replace(/\/+$/, "");
  return u && /^https?:\/\//.test(u) ? u : null;
}

/** Jenis usaha yang hanya memakai antrean (tanpa kasir). */
export const isQueueOnly = (type: string | null | undefined) => type === "ANTREAN";

export function isOrderStatus(v: unknown): v is OrderStatus {
  return typeof v === "string" && (ORDER_STATUSES as readonly string[]).includes(v);
}

export function isBusinessType(v: unknown): v is BusinessType {
  return typeof v === "string" && (BUSINESS_TYPES as readonly string[]).includes(v);
}

// Tipe yang tidak dikenal (mis. data lama) diperlakukan sebagai UMUM.
export function profileOf(type: string | null | undefined): Profile {
  return BUSINESS_TYPE_INFO[isBusinessType(type) ? type : "UMUM"];
}

export function isMenuVisible(type: string | null | undefined, href: string): boolean {
  return !profileOf(type).hiddenMenu.includes(href);
}
