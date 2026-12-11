// Fitur yang tampil per jenis usaha. Setiap usaha bisa menyalakan/mematikannya sendiri di Pengaturan.
// Mematikan fitur hanya menyembunyikan tampilannya; data lama tetap ada dan tetap dihitung.

export const FEATURE_KEYS = ["barcode", "priceTiers", "variants", "options", "materials", "cashierStock"] as const;
export type FeatureKey = (typeof FEATURE_KEYS)[number];
export type Features = Record<FeatureKey, boolean>;

export const FEATURE_INFO: Record<FeatureKey, { label: string; description: string }> = {
  barcode: { label: "Barcode & scan", description: "Kolom barcode di produk dan tombol scan di kasir." },
  priceTiers: { label: "Harga member & grosir", description: "Harga berbeda untuk pelanggan member dan grosir." },
  variants: { label: "Varian produk", description: "Satu produk dengan banyak ukuran/warna, masing-masing punya stok sendiri." },
  options: { label: "Pilihan tambahan", description: "Pilihan saat menjual, mis. tingkat gula, es, express, extra." },
  materials: { label: "Bahan baku & produksi", description: "Resep, stok bahan, dan modal dari bahan (HPP)." },
  cashierStock: { label: "Kasir boleh atur stok", description: "Kasir bisa mencatat barang masuk, koreksi stok, dan stock opname. Semua perubahan tercatat atas namanya." },
};

const ALL: Features = { barcode: true, priceTiers: true, variants: true, options: true, materials: true, cashierStock: false };

export const DEFAULT_FEATURES: Record<string, Features> = {
  UMUM: ALL,
  RETAIL: { barcode: true, priceTiers: true, variants: true, options: false, materials: false, cashierStock: false },
  GROSIR: { barcode: true, priceTiers: true, variants: true, options: false, materials: false, cashierStock: false },
  CAFE: { barcode: false, priceTiers: false, variants: true, options: true, materials: true, cashierStock: false },
  LAUNDRY: { barcode: false, priceTiers: false, variants: false, options: true, materials: false, cashierStock: false },
  BENGKEL: { barcode: true, priceTiers: false, variants: false, options: false, materials: false, cashierStock: false },
  SALON: { barcode: false, priceTiers: false, variants: false, options: true, materials: false, cashierStock: false },
  ANTREAN: { barcode: false, priceTiers: false, variants: false, options: false, materials: false, cashierStock: false },
};

export function defaultFeatures(businessType: string): Features {
  return DEFAULT_FEATURES[businessType] ?? ALL;
}

/** Nilai awal jenis usaha digabung dengan pilihan usaha (hanya kunci yang dikenal). */
export function parseFeatures(json: string | null | undefined, businessType: string): Features {
  const base = { ...defaultFeatures(businessType) };
  if (!json) return base;
  try {
    const data: unknown = JSON.parse(json);
    if (!data || typeof data !== "object") return base;
    // Hanya nilai benar/salah untuk kunci yang dikenal yang dipakai.
    for (const k of FEATURE_KEYS) {
      const v = (data as Record<string, unknown>)[k];
      if (typeof v === "boolean") base[k] = v;
    }
    return base;
  } catch {
    return base;
  }
}

/** Fitur untuk pengguna yang sedang login (nilai awal jenis usaha bila belum dimuat). */
export function featuresOf(user: { businessType: string; features?: Features }): Features {
  return user.features ?? defaultFeatures(user.businessType);
}

// Istilah yang dipakai di menu dan judul halaman sesuai jenis usaha.
export type Terms = { products: string; product: string; productNew: string; customers: string };

const TERMS: Record<string, Partial<Terms>> = {
  CAFE: { products: "Menu", product: "menu", productNew: "Tambah menu" },
  LAUNDRY: { products: "Layanan", product: "layanan", productNew: "Tambah layanan" },
  SALON: { products: "Layanan & produk", product: "layanan", productNew: "Tambah layanan" },
  BENGKEL: { products: "Jasa & suku cadang", product: "jasa/barang", productNew: "Tambah jasa/barang" },
};

export function termsFor(businessType: string): Terms {
  return { products: "Produk", product: "produk", productNew: "Tambah produk", customers: "Pelanggan", ...TERMS[businessType] };
}
