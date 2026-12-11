export type ProductUnit = {
  id: string;
  name: string;
  factor: number;
  barcode: string;
  price: number | null;
  memberPrice: number | null;
  wholesalePrice: number | null;
};

type Prices = { price: number; memberPrice: number; wholesalePrice: number };

export function unitPrice(base: Prices, type = "GENERAL", unit?: ProductUnit): number {
  if (!unit) {
    if (type === "WHOLESALE" && base.wholesalePrice > 0) return base.wholesalePrice;
    if (type === "MEMBER" && base.memberPrice > 0) return base.memberPrice;
    return base.price;
  }
  const memberBase = base.memberPrice || base.price;
  const wholesaleBase = base.wholesalePrice || memberBase;
  const general = unit.price ?? base.price * unit.factor;
  const member = unit.memberPrice ?? (memberBase !== base.price ? memberBase * unit.factor : general);
  if (type === "WHOLESALE") {
    return unit.wholesalePrice ?? (wholesaleBase !== memberBase ? wholesaleBase * unit.factor : member);
  }
  return type === "MEMBER" ? member : general;
}
