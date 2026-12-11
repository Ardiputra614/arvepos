"use client";

import { NumberInput } from "@/components/number-input";
import { useMemo, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { checkout } from "@/app/actions/sales";
import { unitPrice, type ProductUnit } from "@/lib/product-units";
import { applyPromos, cashRounding, type Promo } from "@/lib/promo";
import { SupervisorPinDialog } from "@/components/supervisor-pin";
import { pointRules, type PosSettings } from "@/components/pos-settings-card";
import { formatRupiah } from "@/lib/format";
import { variantKey, type VariantAttr } from "@/lib/variants";
import { KeyHint, Button, ErrorText, Field, Input } from "@/components/ui";
import { ProductThumb } from "@/components/product-thumb";
import { SearchSelect } from "@/components/search-select";
import { ShortcutHelp, useHotkeys } from "@/components/hotkeys";
import { POS_SHORTCUTS } from "@/lib/shortcuts";

type BarcodeDetectorCtor = new (opts: { formats: string[] }) => {
  detect: (source: HTMLVideoElement) => Promise<Array<{ rawValue: string }>>;
};

const CUSTOMER_TYPE_LABEL: Record<string, string> = { GENERAL: "Umum", MEMBER: "Member", WHOLESALE: "Grosir" };
const BANKS = ["BCA", "BRI", "BNI", "Mandiri", "BSI", "CIMB Niaga", "Permata", "Danamon", "BTN", "OCBC", "Bank Jago", "SeaBank"];

export type PosProduct = {
  id: string;
  name: string;
  sku: string;
  barcode: string | null;
  price: number;
  memberPrice: number;
  wholesalePrice: number;
  stock: number;
  category: string | null;
  unit: string;
  units?: ProductUnit[] | null;
  productType: string;
  decimalStock: boolean;
  imageUrl?: string | null;
  parentId?: string | null;
  variantLabel?: string | null;
  hasVariants?: boolean;
  variantAttrs?: VariantAttr[];
};
export type PosOptionGroup = { id: string; name: string; minSelect: number; maxSelect: number; items: { id: string; name: string; price: number }[] };
type Customer = { id: string; name: string; customerType: string; points: number };
type Method = "CASH" | "QRIS" | "CARD" | "TRANSFER";
type Line = { key: string; productId: string; options: string[]; qty: number; unit?: ProductUnit; promoId?: string };
type CustomItem = { name: string; description: string; price: number; qty: number };

const METHODS: [Method, string, string][] = [
  ["CASH", "Tunai", "💵"],
  ["QRIS", "QRIS", "▦"],
  ["CARD", "Kartu", "💳"],
  ["TRANSFER", "Transfer", "🏦"],
];

const lineKey = (productId: string, options: string[], unit?: ProductUnit, promoId = "") => JSON.stringify([productId, unit?.id ?? "", [...options].sort(), promoId]);

export function PosTerminal({
  products,
  optionGroups = [],
  productGroups = {},
  rxProductIds = [],
  customers,
  taxRate,
  serviceRate = 0,
  serviceLabel = "Biaya layanan",
  businessType,
  queueTicket,
  showScan = true,
  terms = "produk",
  promos = [],
  pos,
  supervisors = [],
  cashierMaxDiscount = 10,
  role,
}: {
  /** Promo otomatis toko ini (dihitung sama dengan server). */
  promos?: Promo[];
  /** Pengaturan kasir: pembulatan tunai, stok minus, PIN supervisor. */
  pos?: PosSettings;
  supervisors?: { id: string; name: string; role: string }[];
  cashierMaxDiscount?: number;
  role?: string;
  showScan?: boolean;
  terms?: string;
  queueTicket?: { id: string; label: string; customerName: string | null; customerId: string | null; vehiclePlate: string | null; staff: string | null } | null;
  products: PosProduct[];
  optionGroups?: PosOptionGroup[];
  productGroups?: Record<string, string[]>;
  /** Produk golongan resep (apotek): kasir wajib mengisi data resep. */
  rxProductIds?: string[];
  customers: Customer[];
  taxRate: number;
  /** Biaya layanan (service charge) %, dihitung sebelum pajak; sama dengan server (core.ServiceAndTax). */
  serviceRate?: number;
  serviceLabel?: string;
  businessType?: string;
}) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState("");
  const [lines, setLines] = useState<Line[]>([]);
  const [customItems, setCustomItems] = useState<CustomItem[]>([]);
  const [customerId, setCustomerId] = useState(queueTicket?.customerId ?? "");
  const [ticket, setTicket] = useState(queueTicket ?? null);
  const [discount, setDiscount] = useState(0);
  const [pointsRedeemed, setPointsRedeemed] = useState(0);
  const [method, setMethod] = useState<Method>("CASH");
  // Kafe: makan di sini / bawa pulang, tercetak di struk dan tampil di papan barista.
  const [dine, setDine] = useState<"DINE_IN" | "TAKE_AWAY">("DINE_IN");
  const [paid, setPaid] = useState(0);
  // Jual tempo (piutang): wajib pilih pelanggan; "paid" menjadi uang muka (boleh 0).
  const [credit, setCredit] = useState(false);
  const [dueDate, setDueDate] = useState("");
  const [deliveryAddress, setDeliveryAddress] = useState("");
  const [rxNumber, setRxNumber] = useState("");
  const [rxDoctor, setRxDoctor] = useState("");
  const [rxPatient, setRxPatient] = useState("");
  const [error, setError] = useState<string>();
  const [cartOpen, setCartOpen] = useState(false);
  const [serviceOpen, setServiceOpen] = useState(false);
  const [scanOpen, setScanOpen] = useState(false);
  const [scanCode, setScanCode] = useState("");
  const [vehiclePlate, setVehiclePlate] = useState(queueTicket?.vehiclePlate ?? "");
  const [payBank, setPayBank] = useState("");
  const [payRef, setPayRef] = useState("");
  const [serviceWorker, setServiceWorker] = useState(businessType === "BENGKEL" ? queueTicket?.staff ?? "" : "");
  const [picker, setPicker] = useState<{ parent: PosProduct; variantId?: string; unit?: ProductUnit } | null>(null);
  const videoRef = useRef<HTMLVideoElement>(null);

  const byId = useMemo(() => new Map(products.map((p) => [p.id, p])), [products]);
  const variantsOf = useMemo(() => {
    const m = new Map<string, PosProduct[]>();
    for (const p of products) if (p.parentId) m.set(p.parentId, [...(m.get(p.parentId) ?? []), p]);
    return m;
  }, [products]);
  const groupById = useMemo(() => new Map(optionGroups.map((g) => [g.id, g])), [optionGroups]);
  const optionById = useMemo(() => new Map(optionGroups.flatMap((g) => g.items.map((i) => [i.id, i] as const))), [optionGroups]);
  const groupsFor = (p: PosProduct) => (productGroups[p.parentId ?? p.id] ?? []).map((id) => groupById.get(id)).filter((g): g is PosOptionGroup => Boolean(g));
  const top = useMemo(() => products.filter((p) => !p.parentId), [products]);
  const cats = useMemo(() => [...new Set(top.map((p) => p.category).filter(Boolean))] as string[], [top]);
  const customer = customers.find((c) => c.id === customerId);

  const price = (p: PosProduct, unit?: ProductUnit) => unitPrice(p, customer?.customerType, unit);
  const extraOf = (options: string[]) => options.reduce((s, id) => s + (optionById.get(id)?.price ?? 0), 0);
  const linePrice = (l: Line) => Math.max(0, price(byId.get(l.productId)!, l.unit) + extraOf(l.options));
  const stockOf = (p: PosProduct) => (p.hasVariants ? (variantsOf.get(p.id) ?? []).reduce((s, v) => s + v.stock, 0) : p.stock);
  const priceLabel = (p: PosProduct) => {
    if (!p.hasVariants) return formatRupiah(price(p));
    const prices = (variantsOf.get(p.id) ?? []).map((v) => price(v));
    if (!prices.length) return "-";
    const lo = Math.min(...prices), hi = Math.max(...prices);
    return lo === hi ? formatRupiah(lo) : <><span className="text-xs font-medium text-muted">mulai </span>{formatRupiah(lo)}</>;
  };

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    const match = (p: PosProduct) => p.name.toLowerCase().includes(q) || p.sku.toLowerCase().includes(q) || (p.barcode ?? "").includes(q) || p.units?.some((u) => u.barcode.toLowerCase().includes(q));
    return top.filter((p) => (!category || p.category === category) && (!q || match(p) || (variantsOf.get(p.id) ?? []).some(match)));
  }, [top, variantsOf, query, category]);

  const validLines = lines.filter((l) => byId.has(l.productId));
  const customTotal = customItems.reduce((s, x) => s + x.price * x.qty, 0);
  // Promo otomatis: harga promo, beli X gratis Y, tebus murah, minimal belanja (sama dengan server).
  const promo = applyPromos(
    promos,
    validLines.map((l) => {
      const p = byId.get(l.productId)!;
      return { productId: l.productId, parentId: p.parentId ?? "", qty: l.qty, price: linePrice(l), extra: extraOf(l.options), baseUnit: !l.unit, promoId: l.promoId };
    }),
    customTotal,
    new Date(),
  );
  const finalPrice = (i: number) => promo.prices[i] ?? 0;
  const subtotal = validLines.reduce((s, l, i) => s + finalPrice(i) * l.qty, 0) + customTotal;
  const promoDiscount = Math.min(promo.promoDiscount, subtotal);
  const afterPromo = subtotal - promoDiscount;
  const disc = Math.min(Math.max(discount, 0), afterPromo);
  // Poin pelanggan: aturan toko (sama dengan server). Poin terpakai dibatasi saldo dan sisa belanja.
  const points = pointRules(pos);
  const pointsUsed = points.enabled && customer ? Math.max(0, Math.min(pointsRedeemed, customer.points, Math.floor((afterPromo - disc) / points.value))) : 0;
  const pointDiscount = pointsUsed * points.value;
  const taxable = afterPromo - disc - pointDiscount;
  const service = serviceRate > 0 ? Math.round((taxable * serviceRate) / 100) : 0;
  const tax = Math.round(((taxable + service) * taxRate) / 100);
  const gross = taxable + service + tax;
  const rounding = method === "CASH" && !credit ? cashRounding(gross, pos?.cashRounding ?? 0) : 0;
  const total = gross - rounding;
  const saved = promo.applied.reduce((s, a) => s + a.amount, 0);
  const deductedPromos = promo.applied.filter((a) => a.kind === "BXGY" || a.kind === "MIN_SPEND");
  // Diskon kasir di atas batas: perlu PIN supervisor (bila toko mengizinkan), selain itu ditolak.
  const isCashier = role === "CASHIER";
  const discountOverLimit = isCashier && disc * 100 > afterPromo * cashierMaxDiscount;
  const change = method === "CASH" && !credit ? paid - total : 0;
  const creditInvalid = credit && (!customerId || paid >= total || paid < 0);
  const cartCount = validLines.reduce((s, l) => s + l.qty, 0) + customItems.reduce((s, x) => s + x.qty, 0);
  // Kartu dan transfer: bank dan referensi wajib diisi (diperiksa lagi di server).
  const payInfoMissing = (method === "CARD" || method === "TRANSFER") && !(credit && paid <= 0) && (!payBank.trim() || !payRef.trim());
  const staleUnit = validLines.some((l) => l.unit && !byId.get(l.productId)?.units?.some((u) => u.id === l.unit?.id));
  const needsRx = validLines.some((l) => rxProductIds.includes(l.productId) || rxProductIds.includes(products.find((x) => x.id === l.productId)?.parentId ?? ""));
  const rxMissing = needsRx && (!rxDoctor.trim() || !rxPatient.trim());
  const canPay = promo.errors.length === 0 && !rxMissing && !staleUnit && cartCount > 0 && (credit ? !creditInvalid : method !== "CASH" || paid >= total) && !payInfoMissing;

  const qtyInCart = (productId: string, except?: string) => lines.filter((l) => l.productId === productId && l.key !== except).reduce((s, l) => s + l.qty * (l.unit?.factor ?? 1), 0);
  const overStock = (p: PosProduct, qty: number) => !pos?.allowNegativeStock && p.productType !== "SERVICE" && qty > p.stock;

  function addLine(p: PosProduct, options: string[] = [], qty = 1, unit?: ProductUnit, promoId?: string) {
    setError(undefined);
    if (overStock(p, qtyInCart(p.id) + qty * (unit?.factor ?? 1))) {
      setError(`Stok ${p.name} hanya ${p.stock}`);
      return false;
    }
    const key = lineKey(p.id, options, unit, promoId);
    setLines((ls) => (ls.some((l) => l.key === key) ? ls.map((l) => (l.key === key ? { ...l, qty: l.qty + qty } : l)) : [...ls, { key, productId: p.id, options: [...options].sort(), qty, unit, ...(promoId ? { promoId } : {}) }]));
    return true;
  }

  // PIN supervisor: aksi tertunda dijalankan setelah PIN benar.
  const [pinAsk, setPinAsk] = useState<{ reason: string; run: (a: { by: string; pin: string }) => void } | null>(null);
  const [approval, setApproval] = useState<{ by: string; pin: string } | null>(null);
  const needRemovePin = isCashier && !!pos?.pinRemoveItem;

  // Produk induk bervarian atau berpilihan tambahan membuka jendela pilihan dulu.
  // Varian tertentu (mis. hasil scan barcode varian) tanpa pilihan tambahan langsung masuk keranjang.
  function tap(p: PosProduct, unit?: ProductUnit, scanned = false) {
    const parent = p.parentId ? byId.get(p.parentId) : p;
    if (!parent) return;
    if ((parent.hasVariants && !p.parentId) || groupsFor(parent).length || (!scanned && p.units?.length)) setPicker({ parent, variantId: p.parentId ? p.id : undefined, unit });
    else addLine(p, [], 1, unit);
  }

  function setQty(l: Line, qty: number) {
    const p = byId.get(l.productId)!;
    if (l.unit && (!Number.isInteger(qty) || qty * l.unit.factor > 1000000)) {
      setError("Jumlah satuan tambahan harus bulat dan maksimal 1.000.000 dalam satuan dasar");
      return;
    }
    if (qty > 0 && overStock(p, qtyInCart(p.id, l.key) + qty * (l.unit?.factor ?? 1))) {
      setError(`Stok ${p.name} hanya ${p.stock}`);
      return;
    }
    const apply = () => setLines((ls) => (qty <= 0 ? ls.filter((x) => x.key !== l.key) : ls.map((x) => (x.key === l.key ? { ...x, qty } : x))));
    if (needRemovePin && qty < l.qty) {
      setPinAsk({ reason: `${qty <= 0 ? "Hapus" : "Kurangi"} ${p.name}`, run: () => apply() });
      return;
    }
    apply();
  }

  const productForCode = (code: string) => products.find((x) => x.barcode === code || x.sku === code || x.units?.some((u) => u.barcode && u.barcode === code));

  function findBarcode(code: string) {
    code = code.trim();
    if (!code) return;
    const p = productForCode(code);
    if (p) {
      tap(p, p.units?.find((u) => u.barcode === code), true);
      setScanCode("");
      setScanOpen(false);
      setQuery("");
    } else setError(`Barcode ${code} tidak ditemukan`);
  }

  async function startScanner() {
    setScanOpen(true);
    setTimeout(async () => {
      const video = videoRef.current;
      if (!video) return;
      try {
        const stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" } });
        video.srcObject = stream;
        await video.play();
        const Detector = (window as unknown as { BarcodeDetector?: BarcodeDetectorCtor }).BarcodeDetector;
        if (!Detector) {
          setError("Browser belum mendukung scanner otomatis. Masukkan barcode manual.");
          return;
        }
        const detector = new Detector({ formats: ["ean_13", "ean_8", "upc_a", "upc_e", "code_128", "code_39", "qr_code"] });
        const tick = async () => {
          if (!video.srcObject) return;
          try {
            const codes = await detector.detect(video);
            if (codes[0]?.rawValue) {
              findBarcode(codes[0].rawValue);
              return;
            }
          } catch {}
          requestAnimationFrame(tick);
        };
        tick();
      } catch {
        setError("Kamera tidak bisa dibuka. Pastikan izin kamera diberikan.");
      }
    }, 50);
  }

  function clearCart() {
    setApproval(null);
    setLines([]);
    setCustomItems([]);
    setDiscount(0);
    setPaid(0);
    setPointsRedeemed(0);
    setCredit(false);
    setDueDate("");
    setDeliveryAddress("");
    setRxNumber("");
    setRxDoctor("");
    setRxPatient("");
  }

  function pay(ap?: { by: string; pin: string }) {
    setError(undefined);
    if (pointsUsed > 0 && pointsUsed < points.minRedeem) {
      setError(`Minimal tukar ${points.minRedeem} poin`);
      return;
    }
    const useApproval = ap ?? approval;
    if (discountOverLimit && !useApproval) {
      if (!pos?.pinDiscount) {
        setError(`Diskon kasir maksimal ${cashierMaxDiscount}% dari subtotal. Minta Manager untuk diskon lebih besar.`);
        return;
      }
      setPinAsk({ reason: `Diskon ${formatRupiah(disc)} melebihi batas kasir ${cashierMaxDiscount}%`, run: (a) => { setApproval(a); pay(a); } });
      return;
    }
    startTransition(async () => {
      const r = await checkout({
        items: validLines.map((l) => ({ productId: l.productId, qty: l.qty, ...(l.unit ? { unitId: l.unit.id } : {}), ...(l.options.length ? { options: l.options } : {}), ...(l.promoId ? { promoId: l.promoId } : {}) })),
        ...(discountOverLimit && useApproval ? { approval: useApproval } : {}),
        customItems,
        customerId: customerId || null,
        discount: disc,
        vehiclePlate: businessType === "BENGKEL" ? vehiclePlate : undefined,
        serviceWorker: businessType === "BENGKEL" ? serviceWorker : undefined,
        ...(businessType === "CAFE" ? { dineOption: dine } : {}),
        pointsRedeemed: pointsUsed,
        paymentMethod: credit && paid <= 0 ? "CASH" : method,
        paid: credit ? Math.max(0, paid) : method === "CASH" ? paid : total,
        ...(credit ? { credit: true, ...(dueDate ? { dueDate } : {}) } : {}),
        ...(deliveryAddress.trim() ? { deliveryAddress: deliveryAddress.trim() } : {}),
        ...(needsRx || rxNumber.trim() || rxDoctor.trim() || rxPatient.trim() ? { rxNumber: rxNumber.trim(), rxDoctor: rxDoctor.trim(), rxPatient: rxPatient.trim() } : {}),
        ...(ticket ? { queueTicketId: ticket.id } : {}),
        ...((method === "CARD" || method === "TRANSFER") && !(credit && paid <= 0) ? { paymentBank: payBank, paymentRef: payRef } : {}),
      });
      if (r.ok) router.push(`/sales/${r.saleId}?baru=1`);
      else {
        if (/PIN/.test(r.error ?? "")) setApproval(null);
        setError(r.error);
      }
    });
  }

  // ---------- Tombol pintas keyboard (daftar lengkap: lib/shortcuts.ts, tekan F1 di Kasir) ----------
  const dialogOpen = Boolean(picker) || serviceOpen || scanOpen || Boolean(pinAsk);
  // Kotak isian dicari lewat id saat tombol ditekan (keranjang di HP baru tampil setelah dibuka).
  const focusField = (selector: string) => {
    setCartOpen(true);
    setTimeout(() => {
      const el = document.querySelector<HTMLInputElement>(selector);
      el?.focus();
      el?.select?.();
    }, 0);
  };
  const lastLine = validLines.at(-1);
  const choose = (m: Method) => {
    setMethod(m);
    if (m === "CASH") focusField("#pos-paid");
  };
  const guard = (fn: () => void) => () => {
    if (dialogOpen) return false;
    fn();
  };
  useHotkeys({
    F2: guard(() => focusField("#pos-search")),
    "/": guard(() => focusField("#pos-search")),
    F3: guard(() => document.querySelector<HTMLButtonElement>('button[aria-label="Scan barcode"]')?.click()),
    F4: guard(() => focusField('#pos-cart input[aria-label="Pelanggan"]')),
    F6: guard(() => focusField("#pos-discount")),
    F7: guard(() => {
      setMethod("CASH");
      focusField("#pos-paid");
    }),
    F8: guard(() => {
      setMethod("CASH");
      setPaid(total);
      focusField("#pos-paid"); // lalu Enter (atau F9) langsung bayar
    }),
    F9: guard(() => canPay && !pending && pay()),
    "Alt+1": guard(() => choose("CASH")),
    "Alt+2": guard(() => choose("QRIS")),
    "Alt+3": guard(() => choose("CARD")),
    "Alt+4": guard(() => choose("TRANSFER")),
    "Alt+L": guard(() => setServiceOpen(true)),
    "Alt+M": guard(() => businessType === "CAFE" && setDine((d) => (d === "DINE_IN" ? "TAKE_AWAY" : "DINE_IN"))),
    "Alt+X": guard(() => cartCount > 0 && confirm("Kosongkan keranjang?") && clearCart()),
    "Ctrl+Enter": guard(() => canPay && !pending && pay()),
    "+": guard(() => lastLine && setQty(lastLine, lastLine.qty + 1)),
    "-": guard(() => lastLine && setQty(lastLine, lastLine.qty - 1)),
    Delete: guard(() => lastLine && setQty(lastLine, 0)),
    Escape: () => {
      if (picker) setPicker(null);
      else if (serviceOpen) setServiceOpen(false);
      else if (scanOpen) setScanOpen(false);
      else if (query) setQuery("");
      else if (document.activeElement instanceof HTMLElement && document.activeElement !== document.body) document.activeElement.blur();
      else return false;
    },
  });

  const quickCash = [...new Set([total, Math.ceil(total / 10000) * 10000, Math.ceil(total / 50000) * 50000, Math.ceil(total / 100000) * 100000])].filter((v) => v > 0).slice(0, 4);

  return (
    <div className="relative grid gap-5 lg:grid-cols-[1fr_400px]">
      {ticket ? (
        <div className="flex flex-wrap items-center gap-3 rounded-2xl border-2 border-tag bg-warn-soft px-4 py-3 lg:col-span-2">
          <span className="rounded-xl bg-tag px-3 py-1 text-xl font-black">{ticket.label}</span>
          <p className="flex-1 text-sm">
            Transaksi untuk antrean <b>{ticket.label}</b>
            {ticket.customerName ? ` · ${ticket.customerName}` : ""}
            {ticket.staff ? ` · ${ticket.staff}` : ""}. Setelah dibayar, antrean ini otomatis selesai.
          </p>
          <button type="button" className="text-sm font-semibold underline" onClick={() => setTicket(null)}>Lepas dari antrean</button>
        </div>
      ) : null}
      <section aria-label="Daftar produk" className="min-w-0">
        <div className="sticky top-0 z-10 -mx-1 mb-3 flex gap-2 bg-paper/95 px-1 py-2 backdrop-blur">
          <div className="relative flex-1">
            <span aria-hidden className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted">⌕</span>
            <Input
              id="pos-search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key !== "Enter" || !query.trim()) return;
                // Scanner barcode USB/Bluetooth mengetik kode lalu Enter.
                if (query.trim() && productForCode(query.trim())) findBarcode(query.trim());
                // Satu-satunya hasil pencarian langsung masuk keranjang.
                else if (filtered.length === 1 && !(filtered[0].productType !== "SERVICE" && stockOf(filtered[0]) <= 0)) {
                  tap(filtered[0]);
                  setQuery("");
                }
              }}
              placeholder={showScan ? "Cari nama / SKU / barcode" : `Cari ${terms.toLowerCase()}`}
              className="h-11 rounded-xl pl-9 shadow-sm"
            />
          </div>
          <div className="hidden items-center lg:flex"><ShortcutHelp sections={POS_SHORTCUTS} /></div>
          {showScan ? <button type="button" onClick={startScanner} className="flex h-11 shrink-0 items-center gap-2 rounded-xl bg-ink px-4 text-sm font-semibold text-surface shadow-sm" aria-label="Scan barcode">
            <span aria-hidden className="text-lg">▥</span>
            <span className="hidden sm:inline">Scan</span>
          </button> : null}
        </div>
        <div className="mb-4 flex gap-2 overflow-x-auto pb-1">
          {["", ...cats].map((c) => (
            <button
              type="button"
              key={c || "all"}
              onClick={() => setCategory(c)}
              className={`whitespace-nowrap rounded-full px-4 py-1.5 text-sm font-medium transition ${category === c ? "bg-brand text-brand-ink shadow" : "border border-line bg-surface hover:border-brand/50"}`}
            >
              {c || "Semua"}
            </button>
          ))}
        </div>
        {filtered.length === 0 ? <p className="rounded-xl border border-dashed border-line bg-surface px-4 py-10 text-center text-sm text-muted">Produk tidak ditemukan.</p> : null}
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">
          {filtered.map((p) => {
            const stock = stockOf(p);
            const habis = p.productType !== "SERVICE" && stock <= 0;
            const nVar = p.hasVariants ? (variantsOf.get(p.id) ?? []).length : 0;
            const hasOpts = groupsFor(p).length > 0;
            const inCart = p.hasVariants ? (variantsOf.get(p.id) ?? []).reduce((s, v) => s + qtyInCart(v.id), 0) : qtyInCart(p.id);
            return (
              <button
                key={p.id}
                type="button"
                onClick={() => tap(p)}
                disabled={habis}
                aria-disabled={habis}
                className="pos-card group relative flex flex-col overflow-hidden rounded-2xl border border-line bg-surface text-left shadow-sm transition hover:-translate-y-0.5 hover:border-brand hover:shadow-md disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:translate-y-0"
              >
                {p.imageUrl ? (
                  <ProductThumb src={p.imageUrl} className="aspect-[2/1] w-full object-cover" />
                ) : (
                  <span aria-hidden className="pos-initial flex aspect-[2/1] w-full items-center justify-center text-3xl font-black" data-hue={(p.name.charCodeAt(0) || 0) % 6}>
                    {p.name.trim().charAt(0).toUpperCase()}
                  </span>
                )}
                {inCart > 0 ? <span className="absolute right-2 top-2 rounded-full bg-tag px-2 py-0.5 text-xs font-bold text-ink shadow">{inCart}</span> : null}
                <span className="flex flex-1 flex-col p-3">
                  <span className="line-clamp-2 font-semibold leading-snug">{p.name}</span>
                  <span className="mt-1 flex flex-wrap gap-1 text-[11px] text-muted">
                    {nVar ? <span className="rounded-full bg-brand-soft px-2 py-0.5 font-semibold text-brand">{nVar} varian</span> : null}
                    {hasOpts ? <span className="rounded-full bg-tag/30 px-2 py-0.5 font-semibold text-ink">pilihan</span> : null}
                    {!nVar && !hasOpts ? <span>{p.category ?? "Tanpa kategori"} · {p.unit}</span> : null}
                  </span>
                  <span className="mt-auto pt-2 text-base font-bold">{priceLabel(p)}</span>
                  <span className={`text-xs ${habis ? "font-semibold text-danger" : stock <= 5 && p.productType !== "SERVICE" ? "font-semibold text-amber-700" : "text-muted"}`}>
                    {p.productType === "SERVICE" ? "Layanan" : habis ? "Stok habis" : `Stok ${stock}`}
                  </span>
                </span>
              </button>
            );
          })}
        </div>
      </section>

      <aside
        id="pos-cart"
        className={`${cartOpen ? "fixed inset-x-0 bottom-0 z-40 max-h-[88vh] overflow-y-auto rounded-t-3xl pb-8 lg:static lg:z-auto lg:max-h-none lg:rounded-2xl lg:pb-4" : "hidden lg:block"} rounded-2xl border border-line bg-surface p-4 shadow-xl lg:sticky lg:top-4 lg:max-h-[calc(100vh-2rem)] lg:overflow-y-auto`}
      >
        <div className="mb-3 flex items-center justify-between">
          <h2 className="flex items-center gap-2 text-lg font-bold">
            Keranjang {cartCount > 0 ? <span className="rounded-full bg-brand px-2 py-0.5 text-xs text-brand-ink">{cartCount}</span> : null}
          </h2>
          <button type="button" className="rounded-md border border-line px-3 py-1 text-sm font-medium lg:hidden" onClick={() => setCartOpen(false)}>
            Tutup
          </button>
        </div>
        <div className="space-y-2">
          {staleUnit && <ErrorText>Satuan berubah. Hapus baris terkait dan tambahkan lagi.</ErrorText>}
          {cartCount === 0 ? <p className="rounded-xl border border-dashed border-line px-3 py-8 text-center text-sm text-muted">Keranjang masih kosong. Ketuk produk untuk menambahkan.</p> : null}
          {validLines.map((l, i) => {
            const p = byId.get(l.productId)!;
            const opts = l.options.map((id) => optionById.get(id)?.name).filter(Boolean).join(", ");
            const base = linePrice(l);
            const now = finalPrice(i);
            return (
              <div key={l.key} className="flex items-center gap-2 rounded-xl border border-line p-2.5">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-semibold">{p.name}</p>
                  {opts ? <p className="truncate text-xs text-brand">+ {opts}</p> : null}
                  {l.promoId ? <p className="text-xs font-semibold text-success">Tebus murah</p> : null}
                  <p className="text-xs text-muted">
                    {l.qty} {l.unit?.name ?? p.unit} × {now < base ? <><s className="mr-1">{formatRupiah(base)}</s><b className="text-success">{formatRupiah(now)}</b></> : formatRupiah(now)} ={" "}
                    <b className="text-ink">{formatRupiah(now * l.qty)}</b>
                  </p>
                </div>
                <div className="flex shrink-0 items-center rounded-lg border border-line">
                  <button type="button" aria-label={`Kurangi ${p.name}`} className="px-2.5 py-1.5 text-lg leading-none" onClick={() => setQty(l, l.qty - 1)}>−</button>
                  <NumberInput
                    aria-label={`Qty ${p.name}`}
                    min={0}
                    allowDecimal={!l.unit && !!p.decimalStock}
                    value={l.qty}
                    onValueChange={(n) => setQty(l, n)}
                    className="w-12 border-x border-line bg-transparent py-1.5 text-center text-sm"
                  />
                  <button type="button" aria-label={`Tambah ${p.name}`} className="px-2.5 py-1.5 text-lg leading-none" onClick={() => setQty(l, l.qty + 1)}>+</button>
                </div>
              </div>
            );
          })}
          {customItems.map((x, i) => (
            <div key={i} className="rounded-xl border border-dashed border-line p-2.5">
              <div className="flex justify-between text-sm font-semibold">
                <span>{x.name}</span>
                <button type="button" aria-label={`Hapus ${x.name}`} onClick={() => setCustomItems((a) => a.filter((_, j) => j !== i))}>×</button>
              </div>
              <p className="text-xs text-muted">{x.description}</p>
              <p className="text-sm">{x.qty} × {formatRupiah(x.price)}</p>
            </div>
          ))}
        </div>
        {promo.errors.map((e) => <ErrorText key={e}>{e}. Hapus baris tebus murah atau tambah belanja.</ErrorText>)}
        {promo.offers.filter((o) => o.used < o.limit && byId.has(o.productId)).map((o) => (
          <div key={o.promoId} className="mt-2 flex items-center justify-between gap-2 rounded-xl border border-success/40 bg-success/5 p-2.5 text-sm" data-testid={`tebus-${o.promoId}`}>
            <span className="min-w-0">
              <b>{o.name}</b>: {byId.get(o.productId)!.name} {formatRupiah(o.price)}
              {!o.eligible ? <span className="block text-xs text-muted">Belanja {formatRupiah(o.minSpend - promo.spend)} lagi untuk bisa tebus.</span> : null}
            </span>
            {o.eligible ? (
              <button type="button" className="shrink-0 rounded-lg bg-success px-3 py-1.5 text-xs font-bold text-white" onClick={() => addLine(byId.get(o.productId)!, [], 1, undefined, o.promoId)}>
                Tebus
              </button>
            ) : null}
          </div>
        ))}
        <button type="button" onClick={() => setServiceOpen(true)} className="mt-3 w-full rounded-xl border border-dashed border-line px-3 py-2 text-sm font-medium hover:border-brand">
          + Tambah layanan custom
        </button>

        <div className="mt-4 space-y-3">
          {businessType === "CAFE" ? (
            <div className="grid grid-cols-2 gap-2" role="radiogroup" aria-label="Makan di sini atau bawa pulang">
              {(
                [
                  ["DINE_IN", "Makan di sini"],
                  ["TAKE_AWAY", "Bawa pulang"],
                ] as const
              ).map(([v, label]) => (
                <button
                  key={v}
                  type="button"
                  role="radio"
                  aria-checked={dine === v}
                  onClick={() => setDine(v)}
                  className={`rounded-lg border px-3 py-2 text-sm font-semibold ${dine === v ? "border-brand bg-brand text-brand-ink" : "border-line bg-surface"}`}
                >
                  {label}
                </button>
              ))}
            </div>
          ) : null}
          {businessType === "BENGKEL" ? (
            <div className="grid gap-2 sm:grid-cols-2">
              <Field label="Nomor polisi"><Input value={vehiclePlate} onChange={(e) => setVehiclePlate(e.target.value)} placeholder="B 1234 XYZ" maxLength={15} /></Field>
              <Field label="Mekanik"><Input value={serviceWorker} onChange={(e) => setServiceWorker(e.target.value)} maxLength={80} /></Field>
            </div>
          ) : null}
          <Field label="Pelanggan">
            <SearchSelect
              ariaLabel="Pelanggan"
              value={customerId}
              onChange={(v) => {
                setCustomerId(v);
                setPointsRedeemed(0);
              }}
              placeholder="Umum"
              options={[{ value: "", label: "Umum" }, ...customers.map((c) => ({ value: c.id, label: c.name, hint: `${CUSTOMER_TYPE_LABEL[c.customerType] ?? c.customerType} · ${c.points} poin` }))]}
            />
          </Field>
          {points.enabled && customer && customer.points > 0 ? (
            <Field label={`Tukar poin (1 poin = ${formatRupiah(points.value)}, saldo ${customer.points}${points.minRedeem > 0 ? `, minimal ${points.minRedeem}` : ""})`}>
              <NumberInput ui min={0} max={customer.points} value={pointsRedeemed} onValueChange={setPointsRedeemed} />
              {pointsRedeemed > 0 && pointsRedeemed < points.minRedeem ? <span className="mt-1 block text-xs text-danger">Minimal tukar {points.minRedeem} poin</span> : null}
            </Field>
          ) : null}
          <Field label="Diskon (Rp)" kbd="F6"><NumberInput ui id="pos-discount" min={0} value={discount} onValueChange={setDiscount} /></Field>
          <dl className="space-y-1 rounded-xl bg-paper p-3 text-sm">
            <div className="flex justify-between"><dt>Subtotal</dt><dd>{formatRupiah(subtotal)}</dd></div>
            {deductedPromos.map((a) => <div key={a.promoId} className="flex justify-between text-success"><dt>Promo {a.name}</dt><dd>-{formatRupiah(Math.min(a.amount, subtotal))}</dd></div>)}
            {disc > 0 ? <div className="flex justify-between text-danger"><dt>Diskon</dt><dd>-{formatRupiah(disc)}</dd></div> : null}
            {pointDiscount > 0 ? <div className="flex justify-between text-danger"><dt>Poin</dt><dd>-{formatRupiah(pointDiscount)}</dd></div> : null}
            {service > 0 ? <div className="flex justify-between"><dt>{serviceLabel} ({serviceRate}%)</dt><dd>{formatRupiah(service)}</dd></div> : null}
            {taxRate > 0 ? <div className="flex justify-between"><dt>Pajak</dt><dd>{formatRupiah(tax)}</dd></div> : null}
            {rounding > 0 ? <div className="flex justify-between text-muted"><dt>Pembulatan</dt><dd>-{formatRupiah(rounding)}</dd></div> : null}
            <div className="flex items-baseline justify-between border-t border-line pt-2"><dt className="font-semibold">Total</dt><dd className="text-2xl font-black text-brand">{formatRupiah(total)}</dd></div>
            {points.enabled && customer && total >= points.earnEvery ? (
              <div className="flex justify-between text-xs text-muted" data-testid="pos-points-earn"><dt>{customer.name} dapat</dt><dd>{Math.floor(total / points.earnEvery)} poin</dd></div>
            ) : null}
            {saved > 0 ? <div className="flex justify-between text-xs font-semibold text-success" data-testid="pos-saved"><dt>Pembeli hemat</dt><dd>{formatRupiah(saved)}</dd></div> : null}
            {discountOverLimit ? <p className="text-xs text-muted">Diskon melebihi batas kasir {cashierMaxDiscount}%{pos?.pinDiscount ? ": perlu PIN supervisor saat bayar." : "."}</p> : null}
          </dl>
          <div className="grid grid-cols-4 gap-1.5">
            {METHODS.map(([v, l, icon], i) => (
              <button key={v} type="button" onClick={() => setMethod(v)} className={`flex flex-col items-center gap-0.5 rounded-xl border px-2 py-2 text-xs font-semibold transition ${method === v ? "border-brand bg-brand text-brand-ink shadow" : "border-line hover:border-brand/50"}`}>
                <span aria-hidden className="text-base">{icon}</span>
                {l}
                <span className="hidden text-[10px] font-semibold opacity-60 lg:block">Alt+{i + 1}</span>
              </button>
            ))}
          </div>
          {needsRx || businessType === "APOTEK" ? (
            <details className="rounded-xl border border-line px-3 py-2 text-sm" open={needsRx || undefined} data-testid="rx-box">
              <summary className="cursor-pointer font-semibold">Resep dokter{needsRx ? " (wajib: ada obat golongan resep)" : ""}</summary>
              <div className="mt-2 space-y-2">
                <Field label="Nama pasien"><Input id="pos-rx-patient" value={rxPatient} onChange={(e) => setRxPatient(e.target.value)} maxLength={80} /></Field>
                <Field label="Nama dokter"><Input id="pos-rx-doctor" value={rxDoctor} onChange={(e) => setRxDoctor(e.target.value)} maxLength={80} /></Field>
                <Field label="No. resep (bila ada)"><Input id="pos-rx-number" value={rxNumber} onChange={(e) => setRxNumber(e.target.value)} maxLength={80} /></Field>
                {rxMissing ? <p className="font-semibold text-danger">Isi nama pasien dan dokter sebelum menyimpan.</p> : null}
              </div>
            </details>
          ) : null}
          {businessType !== "CAFE" ? (
            <details className="rounded-xl border border-line px-3 py-2 text-sm" open={credit || undefined}>
              <summary className="cursor-pointer font-semibold">Jual tempo / kirim barang</summary>
              <div className="mt-2 space-y-2">
                <label className="flex items-center gap-2">
                  <input id="pos-credit" type="checkbox" checked={credit} onChange={(e) => { setCredit(e.target.checked); setPaid(0); }} />
                  <span>Jual tempo (dicatat sebagai piutang)</span>
                </label>
                {credit ? (
                  <>
                    {!customerId ? <p className="font-semibold text-danger">Pilih pelanggan dulu.</p> : null}
                    <Field label="Uang muka (boleh 0)"><NumberInput ui id="pos-dp" min={0} value={paid} onValueChange={setPaid} /></Field>
                    {paid >= total && total > 0 ? <p className="font-semibold text-danger">Uang muka harus kurang dari total. Kalau lunas, matikan jual tempo.</p> : null}
                    <Field label="Jatuh tempo (kosong = 30 hari)"><Input id="pos-due" type="date" value={dueDate} onChange={(e) => setDueDate(e.target.value)} /></Field>
                    <p className="flex justify-between rounded-xl bg-tag/25 px-3 py-2">Sisa piutang <b className="text-base">{formatRupiah(Math.max(total - paid, 0))}</b></p>
                  </>
                ) : null}
                <Field label="Alamat kirim (untuk surat jalan)"><Input id="pos-delivery" value={deliveryAddress} onChange={(e) => setDeliveryAddress(e.target.value)} maxLength={200} placeholder="Kosongkan bila diambil sendiri" /></Field>
              </div>
            </details>
          ) : null}
          {method === "CASH" && !credit ? (
            <>
              <Field label="Uang diterima" kbd="F7"><NumberInput ui id="pos-paid" min={0} value={paid} onValueChange={setPaid} onKeyDown={(e) => { if (e.key === "Enter" && canPay && !pending) { e.preventDefault(); pay(); } }} className="h-11 text-base font-semibold" /></Field>
              {total > 0 ? (
                <div className="flex flex-wrap gap-1.5">
                  {quickCash.map((v, i) => (
                    <button key={v} type="button" onClick={() => setPaid(v)} className="rounded-full border border-line px-3 py-1 text-xs font-semibold hover:border-brand hover:bg-brand-soft">
                      {i === 0 ? <>Uang pas<KeyHint k="F8" /></> : formatRupiah(v)}
                    </button>
                  ))}
                </div>
              ) : null}
              <p className="flex justify-between rounded-xl bg-tag/25 px-3 py-2 text-sm">Kembalian <b className="text-base">{formatRupiah(Math.max(change, 0))}</b></p>
            </>
          ) : null}
          {method === "CARD" || method === "TRANSFER" ? (
            <div className="grid gap-2 sm:grid-cols-2">
              <Field label={method === "CARD" ? "Bank / mesin EDC *" : "Bank tujuan atau pengirim *"}>
                <Input value={payBank} onChange={(e) => setPayBank(e.target.value)} list="bank-list" maxLength={40} placeholder="BCA, BRI, Mandiri…" required aria-required="true" aria-invalid={payInfoMissing && !payBank.trim()} />
                <datalist id="bank-list">{BANKS.map((b) => <option key={b} value={b} />)}</datalist>
              </Field>
              <Field label={method === "CARD" ? "4 digit terakhir / kode approval *" : "Nama pengirim / no. referensi *"}>
                <Input value={payRef} onChange={(e) => setPayRef(e.target.value)} maxLength={40} inputMode={method === "CARD" ? "numeric" : undefined} placeholder={method === "CARD" ? "mis. 4321" : "mis. Budi / 123456"} required aria-required="true" aria-invalid={payInfoMissing && !payRef.trim()} />
              </Field>
              <p className={`text-xs sm:col-span-2 ${payInfoMissing ? "font-semibold text-danger" : "text-muted"}`}>{payInfoMissing ? "Wajib diisi sebelum bayar. " : ""}Dipakai untuk mencocokkan dengan mutasi bank. Jangan isi nomor kartu lengkap.</p>
            </div>
          ) : null}
          <ErrorText>{error}</ErrorText>
          <Button className="h-12 w-full rounded-xl text-base shadow-md" disabled={!canPay || pending} onClick={() => pay()}>
            {pending ? "Memproses..." : credit ? `Simpan tempo ${formatRupiah(total)}` : `Bayar ${formatRupiah(total)}`}
            <span className="ml-2 hidden rounded border border-current/30 px-1 text-[10px] font-semibold opacity-70 lg:inline">F9</span>
          </Button>
          <button type="button" className="w-full text-sm text-muted underline" onClick={clearCart}>Kosongkan</button>
        </div>
      </aside>

      {!cartOpen ? (
        <button type="button" onClick={() => setCartOpen(true)} className="fixed bottom-5 right-5 z-30 flex h-14 items-center gap-2 rounded-full bg-brand px-5 font-bold text-brand-ink shadow-lg lg:hidden" aria-label={`Buka keranjang, ${cartCount} barang`}>
          🛒 {cartCount > 0 ? <span>{formatRupiah(total)}</span> : null}
          {cartCount > 0 ? <span className="absolute -right-1 -top-1 rounded-full bg-danger px-2 py-0.5 text-xs text-white">{cartCount}</span> : null}
        </button>
      ) : null}
      {cartOpen ? <div className="fixed inset-0 z-30 bg-black/40 lg:hidden" onClick={() => setCartOpen(false)} aria-hidden /> : null}
      {pinAsk ? (
        <SupervisorPinDialog
          supervisors={supervisors}
          reason={pinAsk.reason}
          onCancel={() => setPinAsk(null)}
          onOk={(a) => {
            const run = pinAsk.run;
            setPinAsk(null);
            run(a);
          }}
        />
      ) : null}

      {picker ? (
        <ProductPicker
          parent={picker.parent}
          initialVariantId={picker.variantId}
          initialUnit={picker.unit}
          variants={variantsOf.get(picker.parent.id) ?? []}
          groups={groupsFor(picker.parent)}
          price={price}
          inCart={qtyInCart}
          onClose={() => setPicker(null)}
          onAdd={(p, options, qty, unit) => {
            if (addLine(p, options, qty, unit)) setPicker(null);
          }}
        />
      ) : null}

      {serviceOpen ? (
        <div className="fixed inset-0 z-50 grid place-items-center bg-black/40 p-4">
          <div className="w-full max-w-md rounded-2xl bg-surface p-5 shadow-2xl">
            <h3 className="mb-4 font-bold">Layanan custom</h3>
            <ServiceForm
              onAdd={(x) => {
                setCustomItems((a) => [...a, x]);
                setServiceOpen(false);
              }}
              onClose={() => setServiceOpen(false)}
            />
          </div>
        </div>
      ) : null}
      {scanOpen ? (
        <div className="fixed inset-0 z-50 grid place-items-center bg-black/50 p-4">
          <div className="w-full max-w-md rounded-2xl bg-surface p-4 shadow-2xl">
            <h3 className="font-bold">Scan barcode</h3>
            <video ref={videoRef} className="mt-3 aspect-video w-full rounded-xl bg-black object-cover" muted playsInline />
            <div className="mt-3 flex gap-2">
              <Input autoFocus value={scanCode} onChange={(e) => setScanCode(e.target.value)} onKeyDown={(e) => e.key === "Enter" && findBarcode(scanCode)} placeholder="Ketik barcode jika scanner tidak tersedia" />
              <Button onClick={() => findBarcode(scanCode)}>Cari</Button>
            </div>
            <button className="mt-3 w-full text-sm underline" onClick={() => setScanOpen(false)}>Tutup</button>
          </div>
        </div>
      ) : null}
    </div>
  );
}

// Jendela pilih varian dan pilihan tambahan sebelum masuk keranjang.
function ProductPicker({
  parent,
  initialVariantId,
  initialUnit,
  variants,
  groups,
  price,
  inCart,
  onAdd,
  onClose,
}: {
  parent: PosProduct;
  initialVariantId?: string;
  initialUnit?: ProductUnit;
  variants: PosProduct[];
  groups: PosOptionGroup[];
  price: (p: PosProduct, unit?: ProductUnit) => number;
  inCart: (productId: string) => number;
  onAdd: (p: PosProduct, options: string[], qty: number, unit?: ProductUnit) => void;
  onClose: () => void;
}) {
  const attrs = parent.hasVariants ? parent.variantAttrs ?? [] : [];
  const byKey = useMemo(() => new Map(variants.map((v) => [variantKey((v.variantLabel ?? "").split(" / ")), v])), [variants]);
  const initial = initialVariantId ? variants.find((v) => v.id === initialVariantId) : undefined;
  const [values, setValues] = useState<(string | null)[]>(() => {
    if (initial) return (initial.variantLabel ?? "").split(" / ");
    // Nilai yang hanya ada satu langsung dipilih.
    return attrs.map((a) => (a.values.length === 1 ? a.values[0] : null));
  });
  const [chosen, setChosen] = useState<Record<string, string[]>>(() => Object.fromEntries(groups.map((g) => [g.id, g.minSelect > 0 && g.maxSelect === 1 && g.items[0] ? [g.items[0].id] : []])));
  const [qty, setQty] = useState(1);
  const [packageId, setPackageId] = useState(initialUnit?.id ?? "");

  const variant = parent.hasVariants ? (values.every(Boolean) ? byKey.get(variantKey(values as string[])) : undefined) : parent;
  const available = (v: PosProduct | undefined) => Boolean(v) && (v!.productType === "SERVICE" || v!.stock - inCart(v!.id) > 0);
  // Nilai yang tidak punya varian aktif (atau stoknya habis) dengan pilihan lain saat ini dibuat redup.
  const valueState = (ai: number, val: string) => {
    const test = values.map((v, i) => (i === ai ? val : v));
    const candidates = variants.filter((v) => {
      const vals = (v.variantLabel ?? "").split(" / ");
      return test.every((t, i) => t === null || vals[i] === t);
    });
    if (!candidates.length) return "none";
    return candidates.some(available) ? "ok" : "out";
  };
  const extra = groups.flatMap((g) => g.items.filter((i) => chosen[g.id]?.includes(i.id))).reduce((s, i) => s + i.price, 0);
  const pack = variant?.units?.find((u) => u.id === packageId);
  const unit = variant ? Math.max(0, price(variant, pack) + extra) : 0;
  const enough = variant && (variant.productType === "SERVICE" || variant.stock - inCart(variant.id) >= qty * (pack?.factor ?? 1));
  const missing = groups.filter((g) => (chosen[g.id]?.length ?? 0) < g.minSelect);
  const canAdd = Boolean(enough) && missing.length === 0 && qty > 0 && (!pack || qty * pack.factor <= 1000000);

  function toggle(g: PosOptionGroup, id: string) {
    setChosen((c) => {
      const cur = c[g.id] ?? [];
      if (g.maxSelect === 1) return { ...c, [g.id]: cur.includes(id) && g.minSelect === 0 ? [] : [id] };
      if (cur.includes(id)) return { ...c, [g.id]: cur.filter((x) => x !== id) };
      if (cur.length >= g.maxSelect) return c;
      return { ...c, [g.id]: [...cur, id] };
    });
  }

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-black/50 sm:items-center sm:p-4" onClick={onClose}>
      <div role="dialog" aria-modal aria-label={`Pilih ${parent.name}`} className="max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-surface shadow-2xl sm:rounded-3xl" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-start gap-3 border-b border-line p-4">
          {parent.imageUrl ? <ProductThumb src={parent.imageUrl} className="size-16 shrink-0 rounded-xl object-cover" /> : null}
          <div className="min-w-0 flex-1">
            <p className="text-lg font-bold leading-tight">{parent.name}</p>
            <p className="text-sm text-muted">{variant ? `${variant.variantLabel ? `${variant.variantLabel} · ` : ""}${variant.productType === "SERVICE" ? "Layanan" : `stok ${variant.stock}`}` : "Pilih varian"}</p>
          </div>
          <button type="button" onClick={onClose} aria-label="Tutup" className="rounded-full px-2 text-2xl leading-none text-muted hover:text-ink">×</button>
        </div>
        <div className="space-y-5 p-4">
          {attrs.map((a, ai) => (
            <fieldset key={a.name + ai}>
              <legend className="mb-2 text-sm font-semibold">{a.name}</legend>
              <div className="flex flex-wrap gap-2">
                {a.values.map((val) => {
                  const st = valueState(ai, val);
                  const on = values[ai] === val;
                  return (
                    <button
                      key={val}
                      type="button"
                      disabled={st === "none"}
                      onClick={() => setValues((vs) => vs.map((v, i) => (i === ai ? (on ? null : val) : v)))}
                      className={`min-w-12 rounded-xl border-2 px-4 py-2 text-sm font-semibold transition ${on ? "border-brand bg-brand text-brand-ink" : st === "out" ? "border-dashed border-line text-muted line-through" : "border-line hover:border-brand"} disabled:cursor-not-allowed disabled:opacity-30`}
                    >
                      {val}
                    </button>
                  );
                })}
              </div>
            </fieldset>
          ))}
          {variant && !!variant.units?.length && (
            <Field label="Satuan jual">
              <select value={packageId} onChange={(e) => setPackageId(e.target.value)} className="w-full rounded-lg border border-line bg-surface px-3 py-2">
                <option value="">{variant.unit} · {formatRupiah(price(variant))}</option>
                {variant.units.map((u) => <option key={u.id} value={u.id}>{u.name} · isi {u.factor} {variant.unit} · {formatRupiah(price(variant, u))}</option>)}
              </select>
            </Field>
          )}
          {groups.map((g) => (
            <fieldset key={g.id}>
              <legend className="mb-2 flex w-full items-center justify-between text-sm font-semibold">
                <span>{g.name}</span>
                <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${g.minSelect > 0 ? (missing.includes(g) ? "bg-danger-soft text-danger" : "bg-brand-soft text-brand") : "bg-paper text-muted"}`}>
                  {g.minSelect > 0 ? "Wajib" : "Opsional"}{g.maxSelect > 1 ? ` · maks. ${g.maxSelect}` : ""}
                </span>
              </legend>
              <div className="grid gap-2 sm:grid-cols-2">
                {g.items.map((i) => {
                  const on = chosen[g.id]?.includes(i.id) ?? false;
                  return (
                    <button
                      key={i.id}
                      type="button"
                      role={g.maxSelect === 1 ? "radio" : "checkbox"}
                      aria-checked={on}
                      onClick={() => toggle(g, i.id)}
                      className={`flex items-center justify-between gap-2 rounded-xl border-2 px-3 py-2.5 text-left text-sm transition ${on ? "border-brand bg-brand-soft font-semibold" : "border-line hover:border-brand/60"}`}
                    >
                      <span className="flex items-center gap-2">
                        <span aria-hidden className={`grid size-4 place-items-center border-2 ${g.maxSelect === 1 ? "rounded-full" : "rounded"} ${on ? "border-brand bg-brand" : "border-line"}`}>{on ? <span className="size-1.5 rounded-full bg-white" /> : null}</span>
                        {i.name}
                      </span>
                      {i.price ? <span className="text-xs text-muted">{i.price > 0 ? "+" : "−"}{formatRupiah(Math.abs(i.price))}</span> : null}
                    </button>
                  );
                })}
              </div>
            </fieldset>
          ))}
        </div>
        <div className="sticky bottom-0 flex items-center gap-3 border-t border-line bg-surface p-4">
          <div className="flex items-center rounded-xl border border-line">
            <button type="button" aria-label="Kurangi" className="px-3 py-2 text-lg" onClick={() => setQty((q) => Math.max(1, q - 1))}>−</button>
            <span className="w-8 text-center font-bold" aria-live="polite">{qty}</span>
            <button type="button" aria-label="Tambah" className="px-3 py-2 text-lg" onClick={() => setQty((q) => q + 1)}>+</button>
          </div>
          <Button className="h-12 flex-1 rounded-xl text-base" disabled={!canAdd} onClick={() => variant && onAdd(variant, Object.values(chosen).flat(), qty, pack)}>
            {!variant ? "Pilih varian" : !enough ? "Stok tidak cukup" : missing.length ? `Pilih ${missing[0].name}` : `Tambah · ${formatRupiah(unit * qty)}`}
          </Button>
        </div>
      </div>
    </div>
  );
}

function ServiceForm({ onAdd, onClose }: { onAdd: (x: CustomItem) => void; onClose: () => void }) {
  const [n, setN] = useState("");
  const [d, setD] = useState("");
  const [p, setP] = useState(0);
  const [q, setQ] = useState(1);
  return (
    <div className="space-y-3">
      <Field label="Nama layanan"><Input value={n} onChange={(e) => setN(e.target.value)} placeholder="Contoh: Potong akrilik" /></Field>
      <Field label="Harga"><NumberInput ui min={0} value={p} onValueChange={setP} /></Field>
      <Field label="Qty"><NumberInput ui min={0.01} fallback={1} allowDecimal value={q} onValueChange={setQ} /></Field>
      <Field label="Keterangan"><textarea value={d} onChange={(e) => setD(e.target.value)} className="min-h-20 w-full rounded-md border border-line p-2 text-sm" /></Field>
      <div className="flex gap-2">
        <Button disabled={!n || p < 0} onClick={() => onAdd({ name: n, description: d, price: p, qty: q })}>Tambah</Button>
        <Button variant="secondary" onClick={onClose}>Batal</Button>
      </div>
    </div>
  );
}

