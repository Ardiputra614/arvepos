// Mesin promo kasir web. SAMA PERSIS dengan server (internal/core/promo.go) dan aplikasi HP (lib/core/promo.dart);
// kasus uji bersama: internal/core/testdata/promo_cases.json. Server tetap menghitung ulang saat transaksi disimpan.

export type PromoKind = "PRICE" | "BXGY" | "TEBUS" | "MIN_SPEND";

export type Promo = {
  id: string;
  name: string;
  kind: PromoKind;
  active: boolean;
  startDate?: string;
  endDate?: string;
  days?: string;
  timeFrom?: string;
  timeTo?: string;
  productId?: string;
  getProductId?: string;
  promoPrice?: number;
  minSpend?: number;
  discountType?: "AMOUNT" | "PERCENT" | string;
  discountValue?: number;
  maxDiscount?: number;
  buyQty?: number;
  getQty?: number;
  limitPerSale?: number;
};

export type PromoLine = {
  productId: string;
  parentId?: string;
  qty: number;
  price: number; // harga satuan sebelum promo (termasuk pilihan tambahan)
  extra?: number;
  baseUnit: boolean;
  promoId?: string;
};

export type AppliedPromo = { promoId: string; name: string; kind: PromoKind; amount: number; qty: number };
export type TebusOffer = { promoId: string; name: string; productId: string; price: number; minSpend: number; limit: number; used: number; eligible: boolean };
export type PromoResult = { prices: number[]; applied: AppliedPromo[]; promoDiscount: number; spend: number; offers: TebusOffer[]; errors: string[] };

export const PROMO_KIND_LABEL: Record<PromoKind, string> = {
  PRICE: "Harga promo",
  BXGY: "Beli X gratis Y",
  TEBUS: "Tebus murah",
  MIN_SPEND: "Diskon minimal belanja",
};

const n = (v: number | undefined) => v ?? 0;
const jsRound = (x: number) => Math.floor(x + 0.5);
const rupiah = (v: number) => "Rp " + Math.round(v).toLocaleString("id-ID");

/** Tanggal, hari (1=Senin … 7=Minggu), dan jam dalam WIB. */
function wibParts(at: Date) {
  const w = new Date(at.getTime() + 7 * 3600 * 1000);
  const pad = (x: number) => String(x).padStart(2, "0");
  const date = `${w.getUTCFullYear()}-${pad(w.getUTCMonth() + 1)}-${pad(w.getUTCDate())}`;
  const wd = w.getUTCDay() === 0 ? 7 : w.getUTCDay();
  return { date, wd, hm: `${pad(w.getUTCHours())}:${pad(w.getUTCMinutes())}` };
}

export function promoActiveAt(p: Promo, at: Date): boolean {
  if (!p.active) return false;
  const { date, wd, hm } = wibParts(at);
  if (p.startDate && date < p.startDate) return false;
  if (p.endDate && date > p.endDate) return false;
  if (p.days && !p.days.split(",").some((d) => d.trim() === String(wd))) return false;
  if (p.timeFrom && hm < p.timeFrom) return false;
  if (p.timeTo && hm >= p.timeTo) return false;
  return true;
}

const matches = (pid: string | undefined, l: PromoLine) => !!pid && (l.productId === pid || l.parentId === pid);
const byId = (a: { id: string }, b: { id: string }) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

export function applyPromos(promos: Promo[], lines: PromoLine[], customTotal: number, at: Date): PromoResult {
  const res: PromoResult = { prices: lines.map((l) => l.price), applied: [], promoDiscount: 0, spend: 0, offers: [], errors: [] };
  const act = promos.filter((p) => promoActiveAt(p, at)).sort(byId);
  // 1. Harga promo.
  const saving: Record<string, number> = {};
  const savingQty: Record<string, number> = {};
  lines.forEach((l, i) => {
    if (l.promoId || !l.baseUnit) return;
    let best = l.price;
    let bestId = "";
    for (const p of act) {
      if (p.kind !== "PRICE" || !matches(p.productId, l)) continue;
      const c = Math.max(0, n(p.promoPrice) + n(l.extra));
      if (c < best) {
        best = c;
        bestId = p.id;
      }
    }
    if (bestId) {
      res.prices[i] = best;
      saving[bestId] = (saving[bestId] ?? 0) + (l.price - best) * l.qty;
      savingQty[bestId] = (savingQty[bestId] ?? 0) + l.qty;
    }
  });
  const byID: Record<string, Promo> = {};
  for (const p of act) byID[p.id] = p;
  for (const p of act) {
    if (p.kind === "PRICE" && p.id in saving) res.applied.push({ promoId: p.id, name: p.name, kind: p.kind, amount: jsRound(saving[p.id]), qty: savingQty[p.id] });
  }
  // 2. Beli X gratis Y.
  type Cand = { p: Promo; amount: number; free: number };
  const cands: Cand[] = [];
  for (const p of act) {
    if (p.kind !== "BXGY" || n(p.buyQty) < 1 || n(p.getQty) < 1 || !p.productId) continue;
    const y = p.getProductId || p.productId;
    let xQty = 0;
    let yQty = 0;
    const yIdx: number[] = [];
    lines.forEach((l, i) => {
      if (l.promoId || !l.baseUnit) return;
      if (matches(p.productId, l)) xQty += l.qty;
      if (matches(y, l)) {
        yQty += l.qty;
        yIdx.push(i);
      }
    });
    const B = n(p.buyQty);
    const G = n(p.getQty);
    let free =
      y === p.productId
        ? Math.floor(Math.floor(xQty + 1e-9) / (B + G)) * G
        : Math.min(Math.floor(Math.floor(xQty + 1e-9) / B) * G, Math.floor(yQty + 1e-9));
    if (n(p.limitPerSale) > 0) free = Math.min(free, n(p.limitPerSale));
    if (free <= 0) continue;
    yIdx.sort((a, b) => res.prices[a] - res.prices[b]); // stabil (ES2019)
    let left = free;
    let amount = 0;
    for (const i of yIdx) {
      if (left <= 0) break;
      const take = Math.min(left, Math.floor(lines[i].qty + 1e-9));
      amount += take * res.prices[i];
      left -= take;
    }
    if (amount > 0) cands.push({ p, amount, free: free - left });
  }
  cands.sort((a, b) => (a.amount !== b.amount ? b.amount - a.amount : byId(a.p, b.p)));
  const used = new Set<string>();
  let bxgy = 0;
  for (const c of cands) {
    const y = c.p.getProductId || c.p.productId!;
    if (used.has(c.p.productId!) || used.has(y)) continue;
    used.add(c.p.productId!);
    used.add(y);
    bxgy += c.amount;
    res.applied.push({ promoId: c.p.id, name: c.p.name, kind: c.p.kind, amount: c.amount, qty: c.free });
  }
  // 3. Belanja.
  let spend = customTotal - bxgy;
  lines.forEach((l, i) => {
    if (!l.promoId) spend += res.prices[i] * l.qty;
  });
  res.spend = jsRound(Math.max(0, spend));
  // 4. Tebus murah.
  const usedTebus: Record<string, number> = {};
  const tebusSave: Record<string, number> = {};
  lines.forEach((l, i) => {
    if (!l.promoId) return;
    const p = byID[l.promoId];
    if (!p || p.kind !== "TEBUS") return void res.errors.push("Promo tebus murah sudah tidak berlaku");
    if (!matches(p.productId, l) || !l.baseUnit) return void res.errors.push("Produk tidak sesuai promo " + p.name);
    if (res.spend < n(p.minSpend)) return void res.errors.push("Belanja belum mencapai " + rupiah(n(p.minSpend)) + " untuk " + p.name);
    const limit = n(p.limitPerSale) > 0 ? n(p.limitPerSale) : 1;
    if ((usedTebus[p.id] ?? 0) + l.qty > limit + 1e-9) return void res.errors.push(`${p.name} maksimal ${limit} per struk`);
    usedTebus[p.id] = (usedTebus[p.id] ?? 0) + l.qty;
    const price = Math.max(0, n(p.promoPrice) + n(l.extra));
    if (price < l.price) tebusSave[p.id] = (tebusSave[p.id] ?? 0) + (l.price - price) * l.qty;
    res.prices[i] = price;
  });
  for (const p of act) {
    if (p.kind !== "TEBUS") continue;
    const limit = n(p.limitPerSale) > 0 ? n(p.limitPerSale) : 1;
    res.offers.push({
      promoId: p.id,
      name: p.name,
      productId: p.productId ?? "",
      price: n(p.promoPrice),
      minSpend: n(p.minSpend),
      limit,
      used: Math.ceil((usedTebus[p.id] ?? 0) - 1e-9),
      eligible: res.spend >= n(p.minSpend),
    });
    if (p.id in usedTebus) res.applied.push({ promoId: p.id, name: p.name, kind: p.kind, amount: jsRound(tebusSave[p.id] ?? 0), qty: usedTebus[p.id] });
  }
  // 5. Minimal belanja.
  let best: Promo | null = null;
  let bestAmt = 0;
  for (const p of act) {
    if (p.kind !== "MIN_SPEND" || res.spend < n(p.minSpend) || res.spend <= 0) continue;
    let amt = p.discountType === "PERCENT" ? Math.floor((res.spend * n(p.discountValue)) / 100) : n(p.discountValue);
    if (p.discountType === "PERCENT" && n(p.maxDiscount) > 0) amt = Math.min(amt, n(p.maxDiscount));
    amt = Math.min(Math.max(amt, 0), res.spend);
    if (amt > bestAmt) {
      best = p;
      bestAmt = amt;
    }
  }
  res.promoDiscount = bxgy;
  if (best) {
    res.promoDiscount += bestAmt;
    res.applied.push({ promoId: best.id, name: best.name, kind: best.kind, amount: bestAmt, qty: 0 });
  }
  return res;
}

/** Pembulatan tunai ke bawah (rupiah yang dipotong). */
export function cashRounding(total: number, step: number): number {
  if (step <= 0 || total <= 0) return 0;
  return Math.trunc(total) % step;
}

/** Ringkas aturan promo untuk ditampilkan. */
export function promoSummary(p: Promo, productName: (id?: string) => string): string {
  const rp = (v?: number) => rupiah(n(v));
  switch (p.kind) {
    case "PRICE":
      return `${productName(p.productId)} jadi ${rp(p.promoPrice)}`;
    case "BXGY":
      return `Beli ${p.buyQty} ${productName(p.productId)} gratis ${p.getQty} ${productName(p.getProductId || p.productId)}${n(p.limitPerSale) > 0 ? `, maks ${p.limitPerSale} gratis/struk` : ""}`;
    case "TEBUS":
      return `Belanja ≥ ${rp(p.minSpend)}: tebus ${productName(p.productId)} ${rp(p.promoPrice)} (maks ${n(p.limitPerSale) || 1}/struk)`;
    case "MIN_SPEND":
      return `Belanja ≥ ${rp(p.minSpend)}: potong ${p.discountType === "PERCENT" ? `${p.discountValue}%${n(p.maxDiscount) > 0 ? ` (maks ${rp(p.maxDiscount)})` : ""}` : rp(p.discountValue)}`;
  }
}
