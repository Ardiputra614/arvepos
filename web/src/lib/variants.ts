import { z } from "zod";

// Varian produk (mis. ukuran × warna). Dipakai form produk (browser) dan server.

export const MAX_VARIANT_ATTRS = 3;
export const MAX_VARIANTS = 100;

export type VariantAttr = { name: string; values: string[] };

const variantValue = z.string().trim().min(1).max(30).regex(/^[^/]+$/, "Nilai varian tidak boleh memakai garis miring (/)");
const money = z.coerce.number().int().min(0).max(1_000_000_000);

export const variantAttrSchema = z.object({
  name: z.string().trim().min(1, "Nama pilihan varian wajib diisi").max(30),
  values: z.array(variantValue).min(1, "Isi minimal satu nilai varian").max(30),
});

export const variantRowSchema = z.object({
  id: z.string().optional(),
  values: z.array(variantValue).min(1),
  sku: z.string().trim().min(1, "SKU varian wajib diisi").max(40),
  barcode: z.string().trim().max(80).optional().default(""),
  price: money,
  memberPrice: money.optional().default(0),
  wholesalePrice: money.optional().default(0),
  cost: money.optional().default(0),
  stock: z.coerce.number().min(0).max(1_000_000).optional().default(0),
  active: z.boolean().optional().default(true),
});

export const variantsPayloadSchema = z.object({
  attrs: z.array(variantAttrSchema).max(MAX_VARIANT_ATTRS, `Maksimal ${MAX_VARIANT_ATTRS} jenis pilihan varian`),
  rows: z.array(variantRowSchema).max(MAX_VARIANTS, `Maksimal ${MAX_VARIANTS} varian per produk`),
});

export type VariantRow = z.input<typeof variantRowSchema>;
export type VariantsPayload = z.output<typeof variantsPayloadSchema>;

export const variantLabel = (values: string[]) => values.join(" / ");
export const variantKey = (values: string[]) => values.map((v) => v.trim().toLowerCase()).join("\u0001");
export const variantName = (productName: string, label: string) => `${productName} - ${label}`;

/** Semua kombinasi nilai, mis. [S,M] × [Merah,Hitam] → [[S,Merah],[S,Hitam],[M,Merah],[M,Hitam]]. */
export function combinations(attrs: VariantAttr[]): string[][] {
  const usable = attrs.filter((a) => a.values.length);
  if (!usable.length) return [];
  return usable.reduce<string[][]>((acc, a) => acc.flatMap((prev) => a.values.map((v) => [...prev, v])), [[]]);
}

/** Saran SKU varian, mis. KAOS-M-MERAH. */
export function suggestSku(baseSku: string, values: string[]): string {
  const part = values.map((v) => v.toUpperCase().replace(/[^A-Z0-9]+/g, "")).filter(Boolean).join("-");
  return `${baseSku || "SKU"}-${part}`.slice(0, 40);
}

export function parseVariantOptions(json: string | null | undefined): VariantAttr[] {
  if (!json) return [];
  try {
    const r = z.array(variantAttrSchema).safeParse(JSON.parse(json));
    return r.success ? r.data : [];
  } catch {
    return [];
  }
}

/** Nilai varian dari label tersimpan ("M / Merah" → ["M","Merah"]). */
export const valuesOfLabel = (label: string | null | undefined) => (label ? label.split(" / ") : []);
