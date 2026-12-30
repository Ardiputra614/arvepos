"use client";

import { NumberInput } from "@/components/number-input";
import { useMemo, useRef, useState, useTransition, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { checkout } from "@/app/actions/sales";
import { unitPrice, type ProductUnit } from "@/lib/product-units";
import { applyPromos, cashRounding, type Promo } from "@/lib/promo";
import { SupervisorPinDialog } from "@/components/supervisor-pin";
import { pointRules, type PosSettings } from "@/components/pos-settings-card";
import { formatRupiah } from "@/lib/format";
import type { VariantAttr } from "@/lib/variants";
import { KeyHint, Button, ErrorText, Input } from "@/components/ui";
import { ProductPicker, ServiceForm } from "@/components/pos-picker";
import { Box, BOX_INPUT, Chip, Label } from "@/components/pos-parts";
import { ORDER_SOURCES } from "@/lib/order-source";
import { ProductThumb } from "@/components/product-thumb";
import { SearchSelect } from "@/components/search-select";
import { ShortcutHelp, useHotkeys } from "@/components/hotkeys";
import { POS_SHORTCUTS } from "@/lib/shortcuts";

type BarcodeDetectorCtor = new (opts: { formats: string[] }) => {
  detect: (source: HTMLVideoElement) => Promise<Array<{ rawValue: string }>>;
};

const CUSTOMER_TYPE_LABEL: Record<string, string> = { GENERAL: "Umum", MEMBER: "Member", WHOLESALE: "Grosir" };
// Bank yang paling sering dipakai tampil sebagai tombol; sisanya lewat "Lainnya".
const MAIN_BANKS = ["BCA", "BRI", "Mandiri", "BNI"];
const WALLETS = ["GoPay", "OVO", "DANA", "ShopeePay", "Lainnya"];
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
type Customer = { id: string; name: string; customerType: string; points: number; phone?: string | null; address?: string | null };
type Method = "CASH" | "QRIS" | "CARD" | "TRANSFER";
type Line = { key: string; productId: string; options: string[]; qty: number; unit?: ProductUnit; promoId?: string };
export type CustomItem = { name: string; description: string; price: number; qty: number };

const METHODS: [Method, string][] = [
  ["CASH", "Tunai"],
  ["QRIS", "QRIS"],
  ["CARD", "Kartu"],
  ["TRANSFER", "Transfer"],
];
const TOP = "\u0000terlaris";
const NO_SHIP = { address: "", date: "", driver: "", recipient: "", phone: "" };
const PAGE_SIZE = 120; // kartu yang digambar sekaligus; toko dengan ribuan barang tetap ringan
const angka = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 2 });

// Bank terakhir yang dipakai di perangkat ini langsung terpilih di transaksi berikutnya.
const bankKey = (m: Method) => `pos-bank-${m}`;
function lastBank(m: Method): string {
  try {
    return localStorage.getItem(bankKey(m)) ?? "";
  } catch {
    return "";
  }
}

// Tombol uang: pecahan terdekat di atas total, mis. Rp11.000 → 15.000, 20.000, 50.000, 100.000.
const cashChoices = (total: number) => [...new Set([5000, 10000, 20000, 50000, 100000].map((s) => Math.ceil((total + 1) / s) * s))].slice(0, 4);

type Extra = "customer" | "discount" | "note" | "tempo" | "ship" | "rx";
type Ticket = { id: string; label: string; customerName: string | null; customerId: string | null; vehiclePlate: string | null; staff: string | null };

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
  topIds = [],
  expiry = {},
  staff = [],
  drivers = [],
  tickets = [],
  header,
}: {
  /** Produk yang paling sering dijual (tab Terlaris). */
  topIds?: string[];
  /** Apotek: kedaluwarsa terdekat per produk, "MM/YY". */
  expiry?: Record<string, string>;
  /** Bengkel dan salon: petugas dari pengaturan antrean. */
  staff?: string[];
  /** Sopir yang sering dipakai untuk mengantar barang. */
  drivers?: string[];
  /** Salon: nomor antrean hari ini yang belum dibayar. */
  tickets?: Ticket[];
  /** Isi di atas daftar produk (pesanan berjalan). */
  header?: ReactNode;
  /** Promo otomatis toko ini (dihitung sama dengan server). */
  promos?: Promo[];
  /** Pengaturan kasir: pembulatan tunai, stok minus, PIN supervisor. */
  pos?: PosSettings;
  supervisors?: { id: string; name: string; role: string }[];
  cashierMaxDiscount?: number;
  role?: string;
  showScan?: boolean;
  terms?: string;
  queueTicket?: Ticket | null;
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
  const [lines, setLines] = useState<Line[]>([]);
  const [customItems, setCustomItems] = useState<CustomItem[]>([]);
  const [customerId, setCustomerId] = useState(queueTicket?.customerId ?? "");
  const [ticket, setTicket] = useState(queueTicket ?? null);
  const [discount, setDiscount] = useState(0);
  const [pointsRedeemed, setPointsRedeemed] = useState(0);
  const [method, setMethod] = useState<Method>("CASH");
  // Kafe: makan di sini / bawa pulang, tercetak di struk dan tampil di papan barista.
  const [dine, setDine] = useState<"DINE_IN" | "TAKE_AWAY">("DINE_IN");
  // Tunai: "exact" = uang pas (ikut total), "typed" = diketik di `paid`, angka = pecahan yang diketuk.
  const [cash, setCash] = useState<"exact" | "typed" | number | null>(null);
  const [paid, setPaid] = useState(0);
  const [downPayment, setDownPayment] = useState(0);
  // Jual tempo (piutang): wajib pilih pelanggan; "paid" menjadi uang muka (boleh 0).
  const [credit, setCredit] = useState(false);
  const [dueDate, setDueDate] = useState("");
  const [ship, setShip] = useState(NO_SHIP);
  const setShipField = (k: keyof typeof NO_SHIP) => (e: { target: { value: string } }) => { const v = e.target.value; setShip((x) => ({ ...x, [k]: v })); };
  const [deliveryFee, setDeliveryFee] = useState(0);
  const [rxNumber, setRxNumber] = useState("");
  const [rxDoctor, setRxDoctor] = useState("");
  const [rxPatient, setRxPatient] = useState("");
  const [error, setError] = useState<string>();
  const [cartOpen, setCartOpen] = useState(false);
  const [serviceOpen, setServiceOpen] = useState(false);
  const [scanOpen, setScanOpen] = useState(false);
  const [scanCode, setScanCode] = useState("");
  const [vehiclePlate, setVehiclePlate] = useState(queueTicket?.vehiclePlate ?? "");
  const [banks, setBanks] = useState<Partial<Record<Method, string>>>(() => ({ CARD: lastBank("CARD"), TRANSFER: lastBank("TRANSFER") }));
  const [typingBank, setTypingBank] = useState(false);
  const [payRef, setPayRef] = useState("");
  const [serviceWorker, setServiceWorker] = useState(businessType === "BENGKEL" || businessType === "SALON" ? queueTicket?.staff ?? "" : "");
  const [orderStatus, setOrderStatus] = useState(queueTicket ? "DIAMBIL" : "DIPROSES");
  const [source, setSource] = useState("");
  const [tableNo, setTableNo] = useState("");
  const [orderName, setOrderName] = useState(queueTicket?.customerId ? "" : queueTicket?.customerName ?? "");
  const [note, setNote] = useState("");
  const [readyAt, setReadyAt] = useState("");
  const [deliver, setDeliver] = useState(false);
  const [extras, setExtras] = useState<Set<Extra>>(() => new Set(queueTicket?.customerId ? ["customer"] : []));
  const show = (x: Extra) => setExtras((e) => new Set(e).add(x));
  const [shown, setShown] = useState(PAGE_SIZE);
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
  const often = useMemo(() => topIds.map((id) => byId.get(id)).filter((p): p is PosProduct => Boolean(p)), [topIds, byId]);
  // Laundry dan salon punya sedikit layanan, jadi langsung semuanya.
  const showTop = often.length >= 4 && businessType !== "LAUNDRY" && businessType !== "SALON";
  const [category, setCategory] = useState(showTop ? TOP : "");
  const hasImages = useMemo(() => top.some((p) => p.imageUrl), [top]);
  const customer = customers.find((c) => c.id === customerId);

  const price = (p: PosProduct, unit?: ProductUnit) => unitPrice(p, customer?.customerType, unit);
  const extraOf = (options: string[]) => options.reduce((s, id) => s + (optionById.get(id)?.price ?? 0), 0);
  const linePrice = (l: Line) => Math.max(0, price(byId.get(l.productId)!, l.unit) + extraOf(l.options));
  const stockOf = (p: PosProduct) => (p.hasVariants ? (variantsOf.get(p.id) ?? []).reduce((s, v) => s + v.stock, 0) : p.stock);
  const priceLabel = (p: PosProduct) => {
    if (!p.hasVariants) return angka.format(price(p));
    const prices = (variantsOf.get(p.id) ?? []).map((v) => price(v));
    if (!prices.length) return "-";
    const lo = Math.min(...prices), hi = Math.max(...prices);
    return lo === hi ? angka.format(lo) : <><span className="text-xs font-medium text-muted">mulai </span>{angka.format(lo)}</>;
  };

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    const match = (p: PosProduct) => p.name.toLowerCase().includes(q) || p.sku.toLowerCase().includes(q) || (p.barcode ?? "").includes(q) || p.units?.some((u) => u.barcode.toLowerCase().includes(q));
    if (category === TOP && !q) return often;
    return top.filter((p) => (!category || category === TOP || p.category === category) && (!q || match(p) || (variantsOf.get(p.id) ?? []).some(match)));
  }, [top, often, variantsOf, query, category]);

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
  // Ongkir masuk total setelah pajak, dan tidak menghasilkan poin (sama dengan server).
  const fee = deliver ? deliveryFee : 0;
  const gross = taxable + service + tax + fee;
  const rounding = method === "CASH" && !credit ? cashRounding(gross, pos?.cashRounding ?? 0) : 0;
  const total = gross - rounding;
  const saved = promo.applied.reduce((s, a) => s + a.amount, 0);
  const deductedPromos = promo.applied.filter((a) => a.kind === "BXGY" || a.kind === "MIN_SPEND");
  // Diskon kasir di atas batas: perlu PIN supervisor (bila toko mengizinkan), selain itu ditolak.
  const isCashier = role === "CASHIER";
  const discountOverLimit = isCashier && disc * 100 > afterPromo * cashierMaxDiscount;
  const cashPaid = cash === "exact" ? total : cash === "typed" ? paid : cash ?? 0;
  const change = method === "CASH" && !credit ? cashPaid - total : 0;
  const creditInvalid = credit && (!customerId || downPayment >= total || downPayment < 0);
  const cartCount = validLines.reduce((s, l) => s + l.qty, 0) + customItems.reduce((s, x) => s + x.qty, 0);
  // Cara bayar yang benar-benar dipakai sekarang: jual tempo tanpa uang muka belum ada pembayaran.
  const paying = !credit || downPayment > 0;
  const bank = method === "CASH" ? "" : (banks[method] ?? "").trim();
  const rowCount = validLines.length + customItems.length;
  const staleUnit = validLines.some((l) => l.unit && !byId.get(l.productId)?.units?.some((u) => u.id === l.unit?.id));
  const needsRx = validLines.some((l) => rxProductIds.includes(l.productId) || rxProductIds.includes(products.find((x) => x.id === l.productId)?.parentId ?? ""));
  const shipMissing = deliver && !ship.address.trim();
  const rxMissing = needsRx && (!rxDoctor.trim() || !rxPatient.trim());
  const canPay = promo.errors.length === 0 && !rxMissing && !staleUnit && !shipMissing && cartCount > 0 && (credit ? !creditInvalid : method !== "CASH" || (cash !== null && cashPaid >= total));
  const payLater = credit && businessType === "LAUNDRY";
  // Alasan tombol Bayar belum bisa ditekan, tampil tepat di atasnya.
  const hint = cartCount === 0 || canPay ? ""
    : rxMissing ? "Isi nama pasien dan dokter dulu."
    : shipMissing ? "Isi alamat kirim dulu."
    : credit && !customerId ? "Pilih pelanggan dulu."
    : credit && downPayment >= total ? "Uang muka harus kurang dari total."
    : !credit && method === "CASH" ? (cash === null || cashPaid === 0 ? "Ketuk uang diterima." : cashPaid < total ? `Uang kurang ${formatRupiah(total - cashPaid)}.` : "") : "";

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
    const only = parent.hasVariants && !p.parentId && !groupsFor(parent).length ? variantsOf.get(parent.id) ?? [] : [];
    if (only.length === 1) addLine(only[0]);
    else if ((parent.hasVariants && !p.parentId) || groupsFor(parent).length || (!scanned && p.units?.length)) setPicker({ parent, variantId: p.parentId ? p.id : undefined, unit });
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
    setCash(null);
    setDownPayment(0);
    setPointsRedeemed(0);
    setCredit(false);
    setDueDate("");
    setShip(NO_SHIP);
    setDeliveryFee(0);
    setDeliver(false);
    setSource("");
    setTableNo("");
    setOrderName("");
    setNote("");
    setReadyAt("");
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
        ...(businessType === "BENGKEL" ? { vehiclePlate, orderStatus } : {}),
        ...(businessType === "BENGKEL" || businessType === "SALON" ? { serviceWorker } : {}),
        ...(source ? { orderSource: source } : {}),
        ...(businessType === "CAFE" ? { ...(dine === "DINE_IN" && tableNo.trim() ? { tableNo: tableNo.trim() } : {}), ...(orderName.trim() ? { orderName: orderName.trim() } : {}) } : {}),
        ...(note.trim() ? { note: note.trim() } : {}),
        ...(readyAt ? { readyAt } : {}),
        ...(businessType === "CAFE" ? { dineOption: dine } : {}),
        pointsRedeemed: pointsUsed,
        paymentMethod: paying ? method : "CASH",
        paid: credit ? Math.max(0, downPayment) : method === "CASH" ? cashPaid : total,
        // Laundry "bayar saat ambil": jatuh tempo = hari cucian selesai.
        ...(credit ? { credit: true, ...(payLater && readyAt ? { dueDate: readyAt.slice(0, 10) } : dueDate ? { dueDate } : {}) } : {}),
        ...(deliver ? { deliveryFee: fee, deliveryAddress: ship.address.trim(), deliveryDate: ship.date, deliveryDriver: ship.driver.trim(), deliveryRecipient: ship.recipient.trim(), deliveryPhone: ship.phone.trim() } : {}),
        ...(needsRx || rxNumber.trim() || rxDoctor.trim() || rxPatient.trim() ? { rxNumber: rxNumber.trim(), rxDoctor: rxDoctor.trim(), rxPatient: rxPatient.trim() } : {}),
        ...(ticket ? { queueTicketId: ticket.id } : {}),
        ...(paying && bank ? { paymentBank: bank } : {}),
        ...(paying && (method === "CARD" || method === "TRANSFER") && payRef.trim() ? { paymentRef: payRef.trim() } : {}),
      });
      if (r.ok) {
        if (paying && bank && method !== "QRIS") {
          try {
            localStorage.setItem(bankKey(method), bank);
          } catch {}
        }
        router.push(`/sales/${r.saleId}?baru=1`);
      } else {
        if (/PIN/.test(r.error ?? "")) setApproval(null);
        setError(r.error);
      }
    });
  }

  // ---------- Tombol pintas keyboard (daftar lengkap: lib/shortcuts.ts, tekan F1 di Kasir) ----------
  const dialogOpen = Boolean(picker) || serviceOpen || scanOpen || Boolean(pinAsk);
  // Kotak isian dicari lewat id saat tombol ditekan (keranjang di HP baru tampil setelah dibuka).
  const focusField = (selector: string) => {
    if (selector !== "#pos-search") setCartOpen(true);
    setTimeout(() => {
      const el = document.querySelector<HTMLInputElement>(selector);
      el?.focus();
      el?.select?.();
    }, 0);
  };
  // Alamat dan HP dari data pelanggan hanya mengisi yang masih kosong.
  function fillShip(id: string) {
    const c = customers.find((x) => x.id === id);
    if (c) setShip((x) => ({ ...x, address: x.address || c.address || "", phone: x.phone || c.phone || "" }));
  }
  function startShip() {
    setDeliver(true);
    fillShip(customerId);
    focusField(customer?.address || ship.address ? "#pos-fee" : "#pos-delivery");
  }
  const lastLine = validLines.at(-1);
  const typeCash = () => {
    setMethod("CASH");
    if (credit) return focusField("#pos-dp");
    setPaid(cashPaid);
    setCash("typed");
    focusField("#pos-paid");
  };
  const choose = (m: Method) => {
    setTypingBank(false);
    if (m === "CASH") typeCash();
    else setMethod(m);
  };
  const guard = (fn: () => void) => () => {
    if (dialogOpen) return false;
    fn();
  };
  useHotkeys({
    F2: guard(() => focusField("#pos-search")),
    "/": guard(() => focusField("#pos-search")),
    F3: guard(() => document.querySelector<HTMLButtonElement>('button[aria-label="Scan barcode"]')?.click()),
    F4: guard(() => {
      show("customer");
      focusField('#pos-cart input[aria-label="Pelanggan"]');
    }),
    F6: guard(() => {
      show("discount");
      focusField("#pos-discount");
    }),
    F7: guard(typeCash),
    F8: guard(() => {
      if (credit) return;
      setMethod("CASH");
      setCash("exact");
      focusField("#pos-pay"); // lalu Enter (atau F9) langsung bayar
    }),
    F9: guard(() => canPay && !pending && pay()),
    "Alt+1": guard(() => choose("CASH")),
    "Alt+2": guard(() => choose("QRIS")),
    "Alt+3": guard(() => choose("CARD")),
    "Alt+4": guard(() => choose("TRANSFER")),
    "Alt+L": guard(() => setServiceOpen(true)),
    "Alt+M": guard(() => {
      if (businessType !== "CAFE") return;
      setSource("");
      setDine((d) => (d === "DINE_IN" ? "TAKE_AWAY" : "DINE_IN"));
    }),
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

  const isCafe = businessType === "CAFE";
  const isWholesale = businessType === "GROSIR";
  const showTempo = isWholesale || businessType === "UMUM" || extras.has("tempo") || (credit && !payLater);
  const showShip = isWholesale || extras.has("ship") || deliver;
  const showRx = needsRx || extras.has("rx");
  // Laundry dan salon selalu menanyakan pelanggan di bagian usahanya sendiri.
  const customerInSection = businessType === "LAUNDRY" || businessType === "SALON";
  const showCustomer = !customerInSection && (extras.has("customer") || Boolean(customerId) || credit);
  const sources = ORDER_SOURCES.filter(([k]) => pos?.orderSources?.includes(k));
  const placeholder = { CAFE: "Cari menu", APOTEK: "Cari obat atau scan", BENGKEL: "Cari jasa atau suku cadang", LAUNDRY: "Cari layanan", SALON: "Cari layanan" }[businessType ?? ""]
    ?? (showScan ? "Cari nama atau scan barcode" : `Cari ${terms.toLowerCase()}`);

  // Baris kecil di bawah nama barang, sesuai yang dicari kasir di usaha itu.
  function subtitle(p: PosProduct, stock: number) {
    const parts: string[] = [];
    const nVar = p.hasVariants ? (variantsOf.get(p.id) ?? []).length : 0;
    if (nVar) parts.push(isCafe && p.variantAttrs?.[0] ? p.variantAttrs[0].values.join(" / ") : `${nVar} varian`);
    if (rxProductIds.includes(p.id)) parts.push("Resep");
    if (expiry[p.id]) parts.push(`Exp ${expiry[p.id]}`);
    if (p.units?.length) parts.push([p.unit, ...p.units.map((u) => u.name)].join(" / "));
    if (p.productType === "SERVICE") parts.push(p.unit && p.unit !== "jasa" ? `per ${p.unit}` : "Layanan");
    else if (stock <= 0) parts.push("Stok habis");
    else if (!isCafe || stock <= 5) parts.push(`Stok ${angka.format(stock)}`);
    return parts.join(" · ");
  }

  const customerSelect = (
    <SearchSelect
      ariaLabel="Pelanggan"
      value={customerId}
      onChange={(v) => {
        setCustomerId(v);
        setPointsRedeemed(0);
        if (deliver) fillShip(v);
      }}
      placeholder="Umum"
      options={[{ value: "", label: "Umum" }, ...customers.map((c) => ({ value: c.id, label: c.name, hint: `${CUSTOMER_TYPE_LABEL[c.customerType] ?? c.customerType} · ${c.points} poin` }))]}
    />
  );
  const extraLinks: [Extra | "service", string][] = [
    ...(!customerInSection && !showCustomer ? [["customer", "Pelanggan"] as [Extra, string]] : []),
    ...(!extras.has("discount") && discount <= 0 ? [["discount", "Diskon"] as [Extra, string]] : []),
    ...(!extras.has("note") ? [["note", "Catatan"] as [Extra, string]] : []),
    ["service", "Layanan lain"],
    ...(!isCafe && !showTempo && businessType !== "LAUNDRY" ? [["tempo", "Tempo"] as [Extra, string]] : []),
    ...(!isCafe && !showShip ? [["ship", "Kirim"] as [Extra, string]] : []),
    ...(businessType === "APOTEK" && !showRx ? [["rx", "Resep"] as [Extra, string]] : []),
  ];
  const bankChips = (m: Method) => (m === "QRIS" ? WALLETS : [...MAIN_BANKS, ...(bank && !typingBank && !MAIN_BANKS.includes(bank) ? [bank] : [])]);
  const payLabel = pending ? "Memproses..." : payLater ? `Simpan, bayar saat ambil ${formatRupiah(total)}` : credit ? `Simpan tempo ${formatRupiah(total)}` : `Bayar ${formatRupiah(total)}`;
  const staffNames = [...new Set([...staff, ...(serviceWorker && !staff.includes(serviceWorker) && businessType === "SALON" ? [serviceWorker] : [])])];
  const visible = filtered.slice(0, shown);

  return (
    <div className="relative lg:grid lg:min-h-0 lg:flex-1 lg:grid-cols-[minmax(0,1fr)_390px] xl:grid-cols-[minmax(0,1fr)_420px]">
      <section aria-label="Daftar produk" className="min-w-0 lg:overflow-y-auto lg:px-4 lg:pb-6">
        {header || ticket ? (
          <div className="lg:pt-4">
            {header}
            {ticket ? (
              <div className="mb-3 flex flex-wrap items-center gap-3 rounded-2xl border-2 border-tag bg-warn-soft px-4 py-3">
                <span className="rounded-xl bg-tag px-3 py-1 text-xl font-black">{ticket.label}</span>
                <p className="flex-1 text-sm">
                  Transaksi untuk antrean <b>{ticket.label}</b>
                  {ticket.customerName ? ` · ${ticket.customerName}` : ""}
                  {ticket.staff ? ` · ${ticket.staff}` : ""}. Setelah dibayar, antrean ini otomatis selesai.
                </p>
                <button type="button" className="text-sm font-semibold underline" onClick={() => setTicket(null)}>Lepas dari antrean</button>
              </div>
            ) : null}
          </div>
        ) : null}
        <div className="sticky top-14 z-10 -mx-3 bg-paper/95 px-3 pb-2 pt-2 backdrop-blur md:top-0 lg:-mx-4 lg:px-4 lg:pt-4">
          <div className="flex gap-2">
            <div className="relative flex-1">
              <span aria-hidden className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted">⌕</span>
              <Input
                id="pos-search"
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setShown(PAGE_SIZE);
                }}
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
                placeholder={placeholder}
                className="h-11 rounded-xl pl-9 shadow-sm"
              />
            </div>
            <div className="hidden items-center lg:flex"><ShortcutHelp sections={POS_SHORTCUTS} /></div>
            {showScan ? <button type="button" onClick={startScanner} className="flex h-11 shrink-0 items-center gap-2 rounded-xl bg-ink px-4 text-sm font-semibold text-surface shadow-sm" aria-label="Scan barcode">
              <span aria-hidden className="text-lg">▥</span>
              <span className="hidden sm:inline">Scan</span>
            </button> : null}
          </div>
          <div className="mt-2 flex gap-2 overflow-x-auto [scrollbar-width:none]">
            {[...(showTop ? [TOP] : []), "", ...cats].map((c) => (
              <button
                type="button"
                key={c || "all"}
                aria-pressed={category === c}
                onClick={() => {
                  setCategory(c);
                  setShown(PAGE_SIZE);
                }}
                className={`whitespace-nowrap rounded-full border px-4 py-1.5 text-sm font-medium transition ${category === c ? "border-brand bg-brand text-brand-ink" : "border-line bg-surface hover:border-brand/50"}`}
              >
                {c === TOP ? "Terlaris" : c || "Semua"}
              </button>
            ))}
          </div>
        </div>
        {filtered.length === 0 ? <p className="mt-2 rounded-xl border border-dashed border-line bg-surface px-4 py-10 text-center text-sm text-muted">Produk tidak ditemukan.</p> : null}
        <div className="mt-1 grid grid-cols-2 gap-2.5 sm:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
          {visible.map((p) => {
            const stock = stockOf(p);
            const habis = p.productType !== "SERVICE" && stock <= 0;
            const inCart = p.hasVariants ? (variantsOf.get(p.id) ?? []).reduce((s, v) => s + qtyInCart(v.id), 0) : qtyInCart(p.id);
            // Toko tanpa foto memakai kepala kartu pendek supaya lebih banyak barang terlihat.
            const shape = hasImages ? "aspect-[4/3]" : "aspect-[5/2]";
            const initial = (
              <span aria-hidden className={`pos-initial flex ${shape} w-full items-center justify-center text-3xl font-black`} data-hue={(p.name.charCodeAt(0) || 0) % 6}>
                {p.name.trim().charAt(0).toUpperCase()}
              </span>
            );
            return (
              <button
                key={p.id}
                type="button"
                onClick={() => tap(p)}
                disabled={habis}
                aria-disabled={habis}
                className="pos-card group relative flex flex-col overflow-hidden rounded-2xl border border-line bg-surface text-left shadow-sm transition hover:border-brand hover:shadow-md active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
              >
                {p.imageUrl ? <ProductThumb src={p.imageUrl} className={`${shape} w-full object-cover`} fallback={initial} /> : initial}
                {inCart > 0 ? <span className="absolute right-2 top-2 rounded-full bg-tag px-2.5 py-0.5 text-sm font-bold text-ink shadow">{angka.format(inCart)}</span> : null}
                <span className="flex flex-1 flex-col px-3 pb-2.5 pt-2">
                  <span className="line-clamp-2 text-sm font-semibold leading-snug">{p.name}</span>
                  <span className={`mt-0.5 line-clamp-1 text-xs ${habis ? "font-semibold text-danger" : stock <= 5 && p.productType !== "SERVICE" ? "font-semibold text-amber-700" : "text-muted"}`}>{subtitle(p, stock)}</span>
                  <span className="mt-auto pt-1 text-base font-extrabold">{priceLabel(p)}</span>
                </span>
              </button>
            );
          })}
        </div>
        {filtered.length > shown ? (
          <button type="button" onClick={() => setShown((n) => n + PAGE_SIZE)} className="mt-3 w-full rounded-xl border border-line bg-surface py-3 text-sm font-semibold hover:border-brand">
            Tampilkan {Math.min(PAGE_SIZE, filtered.length - shown)} barang lagi
          </button>
        ) : null}
      </section>

      {cartOpen ? <div className="fixed inset-0 z-[44] bg-black/40 lg:hidden" onClick={() => setCartOpen(false)} aria-hidden /> : null}
      <aside
        id="pos-cart"
        aria-label="Keranjang"
        className={`${cartOpen ? "flex" : "hidden"} fixed inset-x-0 bottom-0 top-14 z-[45] min-h-0 flex-col rounded-t-3xl bg-surface shadow-xl md:left-[76px] md:top-4 lg:static lg:z-auto lg:flex lg:rounded-none lg:border-l lg:border-line lg:shadow-none`}
      >
        <div className="flex shrink-0 items-center justify-between px-4 pb-2 pt-4">
          <h2 className="flex items-center gap-2 text-lg font-extrabold">
            Keranjang {cartCount > 0 ? <span className="rounded-full bg-tag px-2.5 py-0.5 text-sm text-ink">{rowCount}</span> : null}
          </h2>
          <span className="flex items-center gap-3">
            {cartCount > 0 ? <button type="button" className="text-sm text-muted underline" onClick={() => confirm("Kosongkan keranjang?") && clearCart()}>Kosongkan</button> : null}
            <button type="button" className="rounded-lg border border-line px-3 py-1.5 text-sm font-semibold lg:hidden" onClick={() => setCartOpen(false)}>Tutup</button>
          </span>
        </div>

        <div className="min-h-0 flex-1 space-y-3 overflow-y-auto overscroll-contain px-4 pb-4">
          <div className="space-y-2">
            {staleUnit && <ErrorText>Satuan berubah. Hapus baris terkait dan tambahkan lagi.</ErrorText>}
            {cartCount === 0 ? <p className="rounded-xl border border-dashed border-line px-3 py-8 text-center text-sm text-muted">Keranjang masih kosong. Ketuk produk untuk menambahkan.</p> : null}
            {validLines.map((l, i) => {
              const p = byId.get(l.productId)!;
              const opts = l.options.map((id) => optionById.get(id)?.name).filter(Boolean).join(", ");
              const base = linePrice(l);
              const now = finalPrice(i);
              return (
                <div key={l.key} className="flex items-center gap-2 rounded-xl border border-line px-3 py-2">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-semibold">{p.name}</p>
                    {opts ? <p className="truncate text-xs text-brand">{opts}</p> : null}
                    {l.promoId ? <p className="text-xs font-semibold text-success">Tebus murah</p> : null}
                    <p className="text-xs text-muted">
                      {angka.format(l.qty)} {l.unit?.name ?? p.unit} × {now < base ? <><s className="mr-1">{angka.format(base)}</s><b className="text-success">{angka.format(now)}</b></> : angka.format(now)} ={" "}
                      <b className="text-ink">{angka.format(now * l.qty)}</b>
                    </p>
                  </div>
                  <div className="flex shrink-0 items-center">
                    <button type="button" aria-label={`Kurangi ${p.name}`} className="grid size-9 place-items-center rounded-lg text-xl font-bold leading-none hover:bg-paper" onClick={() => setQty(l, l.qty - 1)}>−</button>
                    <NumberInput
                      aria-label={`Qty ${p.name}`}
                      min={0}
                      allowDecimal={!l.unit && !!p.decimalStock}
                      value={l.qty}
                      onValueChange={(n) => setQty(l, n)}
                      className="w-11 rounded-md bg-transparent py-1.5 text-center text-sm font-bold"
                    />
                    <button type="button" aria-label={`Tambah ${p.name}`} className="grid size-9 place-items-center rounded-lg text-xl font-bold leading-none hover:bg-paper" onClick={() => setQty(l, l.qty + 1)}>+</button>
                  </div>
                </div>
              );
            })}
            {customItems.map((x, i) => (
              <div key={i} className="flex items-start gap-2 rounded-xl border border-dashed border-line px-3 py-2">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-semibold">{x.name}</p>
                  <p className="text-xs text-muted">{angka.format(x.qty)} × {angka.format(x.price)}{x.description ? ` · ${x.description}` : ""}</p>
                </div>
                <button type="button" aria-label={`Hapus ${x.name}`} className="px-2 text-xl leading-none text-muted" onClick={() => setCustomItems((a) => a.filter((_, j) => j !== i))}>×</button>
              </div>
            ))}
            {promo.errors.map((e) => <ErrorText key={e}>{e}. Hapus baris tebus murah atau tambah belanja.</ErrorText>)}
            {promo.offers.filter((o) => o.used < o.limit && byId.has(o.productId)).map((o) => (
              <div key={o.promoId} className="flex items-center justify-between gap-2 rounded-xl border border-success/40 bg-success/5 p-2.5 text-sm" data-testid={`tebus-${o.promoId}`}>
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
          </div>

          <div className="flex flex-wrap gap-x-4 gap-y-1">
            {extraLinks.map(([k, label]) => (
              <button
                key={k}
                type="button"
                className="py-1 text-[13px] font-semibold text-muted hover:text-ink"
                onClick={() => {
                  if (k === "service") return setServiceOpen(true);
                  show(k);
                  if (k === "tempo") setCredit(true);
                  if (k === "ship") startShip();
                  if (k === "discount") focusField("#pos-discount");
                  if (k === "note") focusField("#pos-note");
                }}
              >
                + {label}
              </button>
            ))}
          </div>

          {showCustomer ? <div className="space-y-1.5"><Label>Pelanggan</Label>{customerSelect}</div> : null}
          {extras.has("discount") || discount > 0 || extras.has("note") ? (
            <div className="grid grid-cols-2 gap-2">
              {extras.has("discount") || discount > 0 ? <Box label="Diskon (Rp)"><NumberInput id="pos-discount" min={0} value={discount} onValueChange={setDiscount} className={BOX_INPUT} /></Box> : null}
              {extras.has("note") ? <Box label="Catatan"><input id="pos-note" value={note} onChange={(e) => setNote(e.target.value)} maxLength={200} placeholder="mis. tanpa sedotan" className={BOX_INPUT} /></Box> : null}
            </div>
          ) : null}

          {isCafe ? (
            <div className="space-y-2">
              <Label>Pesanan</Label>
              <div className="flex flex-wrap gap-1.5">
                <Chip on={!source && dine === "DINE_IN"} onClick={() => { setSource(""); setDine("DINE_IN"); }}>Makan di sini</Chip>
                <Chip on={!source && dine === "TAKE_AWAY"} onClick={() => { setSource(""); setDine("TAKE_AWAY"); }}>Bawa pulang</Chip>
                {sources.map(([k, label]) => <Chip key={k} on={source === k} onClick={() => { setSource(k); setDine("TAKE_AWAY"); }}>{label}</Chip>)}
              </div>
              <div className="grid grid-cols-2 gap-2">
                {dine === "DINE_IN" ? <Box label="Meja"><input value={tableNo} onChange={(e) => setTableNo(e.target.value)} maxLength={20} placeholder="mis. 5" className={BOX_INPUT} /></Box> : null}
                <Box label="Nama"><input value={orderName} onChange={(e) => setOrderName(e.target.value)} maxLength={60} placeholder="Boleh kosong" className={BOX_INPUT} /></Box>
              </div>
            </div>
          ) : sources.length ? (
            <div className="space-y-2">
              <Label>Pesanan dari</Label>
              <div className="flex flex-wrap gap-1.5">
                <Chip on={!source} onClick={() => setSource("")}>Di toko</Chip>
                {sources.map(([k, label]) => <Chip key={k} on={source === k} onClick={() => setSource(k)}>{label}</Chip>)}
              </div>
            </div>
          ) : null}

          {businessType === "BENGKEL" ? (
            <div className="space-y-2">
              <Label>Kendaraan</Label>
              <div className="grid grid-cols-2 gap-2">
                <Box label="Nomor polisi"><input value={vehiclePlate} onChange={(e) => setVehiclePlate(e.target.value.toUpperCase())} placeholder="B 1234 XYZ" maxLength={15} className={BOX_INPUT} /></Box>
                <Box label="Montir">
                  <input value={serviceWorker} onChange={(e) => setServiceWorker(e.target.value)} maxLength={80} list="pos-staff" placeholder="Boleh kosong" className={BOX_INPUT} />
                  <datalist id="pos-staff">{staff.map((s) => <option key={s} value={s} />)}</datalist>
                </Box>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {([["DIPROSES", "Dikerjakan"], ["SELESAI", "Selesai"], ["DIAMBIL", "Sudah diambil"]] as const).map(([k, label]) => <Chip key={k} on={orderStatus === k} onClick={() => setOrderStatus(k)}>{label}</Chip>)}
              </div>
            </div>
          ) : null}

          {businessType === "LAUNDRY" ? (
            <div className="space-y-2">
              <Label>Pesanan</Label>
              {customerSelect}
              <Box label="Selesai"><input type="datetime-local" value={readyAt} onChange={(e) => setReadyAt(e.target.value)} className={BOX_INPUT} /></Box>
              <div className="flex flex-wrap gap-1.5">
                <Chip on={!credit} onClick={() => setCredit(false)}>Bayar sekarang</Chip>
                <Chip on={credit} onClick={() => { setCredit(true); setDownPayment(0); }}>Bayar saat ambil</Chip>
              </div>
            </div>
          ) : null}

          {businessType === "SALON" ? (
            <div className="space-y-2">
              <Label>Dikerjakan oleh</Label>
              {staffNames.length ? (
                <div className="flex flex-wrap gap-1.5">
                  {staffNames.map((s) => <Chip key={s} on={serviceWorker === s} onClick={() => setServiceWorker(serviceWorker === s ? "" : s)}>{s}</Chip>)}
                </div>
              ) : (
                <Box label="Nama kapster"><input value={serviceWorker} onChange={(e) => setServiceWorker(e.target.value)} maxLength={80} placeholder="Boleh kosong" className={BOX_INPUT} /></Box>
              )}
              {customerSelect}
              {tickets.length || ticket ? (
                <Box label="Nomor antrean">
                  <select
                    value={ticket?.id ?? ""}
                    onChange={(e) => {
                      const t = tickets.find((x) => x.id === e.target.value) ?? null;
                      setTicket(t);
                      if (t?.customerId) setCustomerId(t.customerId);
                      if (t?.staff) setServiceWorker(t.staff);
                    }}
                    className={BOX_INPUT}
                  >
                    <option value="">Tanpa antrean</option>
                    {(ticket && !tickets.some((t) => t.id === ticket.id) ? [ticket, ...tickets] : tickets).map((t) => <option key={t.id} value={t.id}>{t.label}{t.customerName ? ` · ${t.customerName}` : ""}</option>)}
                  </select>
                </Box>
              ) : null}
            </div>
          ) : null}

          {showRx ? (
            <div className="space-y-2" data-testid="rx-box">
              <Label>Resep dokter{needsRx ? " (wajib, ada obat resep)" : ""}</Label>
              <div className="grid grid-cols-2 gap-2">
                <Box label="Nama pasien"><input id="pos-rx-patient" value={rxPatient} onChange={(e) => setRxPatient(e.target.value)} maxLength={80} className={BOX_INPUT} /></Box>
                <Box label="Nama dokter"><input id="pos-rx-doctor" value={rxDoctor} onChange={(e) => setRxDoctor(e.target.value)} maxLength={80} className={BOX_INPUT} /></Box>
                <Box wide label="No. resep (bila ada)"><input id="pos-rx-number" value={rxNumber} onChange={(e) => setRxNumber(e.target.value)} maxLength={80} className={BOX_INPUT} /></Box>
              </div>
            </div>
          ) : null}

          {showShip ? (
            <div className="space-y-2">
              <Label>Pengambilan</Label>
              <div className="flex flex-wrap gap-1.5">
                <Chip on={!deliver} onClick={() => setDeliver(false)}>Ambil sendiri</Chip>
                <Chip on={deliver} onClick={startShip}>Diantar</Chip>
              </div>
              {deliver ? (
                <div className="grid grid-cols-2 gap-2">
                  <Box wide label="Alamat kirim"><input id="pos-delivery" value={ship.address} onChange={setShipField("address")} maxLength={200} placeholder="mis. Jl. Melati 12, dekat masjid" className={BOX_INPUT} /></Box>
                  <Box label="Ongkir (Rp)"><NumberInput id="pos-fee" min={0} max={1_000_000_000} value={deliveryFee} onValueChange={setDeliveryFee} className={BOX_INPUT} /></Box>
                  <Box label="Tanggal antar"><input type="date" value={ship.date} onChange={setShipField("date")} className={BOX_INPUT} /></Box>
                  <Box label="Sopir"><input value={ship.driver} onChange={setShipField("driver")} maxLength={60} list="pos-drivers" autoComplete="off" placeholder="Boleh kosong" className={BOX_INPUT} /></Box>
                  <Box label="HP penerima"><input value={ship.phone} onChange={setShipField("phone")} maxLength={30} inputMode="tel" placeholder="Boleh kosong" className={BOX_INPUT} /></Box>
                  <Box wide label="Nama penerima"><input value={ship.recipient} onChange={setShipField("recipient")} maxLength={80} placeholder={customer ? `Kosong = ${customer.name}` : "Boleh kosong"} className={BOX_INPUT} /></Box>
                  <datalist id="pos-drivers">{drivers.map((n) => <option key={n} value={n} />)}</datalist>
                </div>
              ) : null}
            </div>
          ) : null}

          {points.enabled && customer && customer.points > 0 ? (
            <Box label={`Tukar poin (1 poin = ${formatRupiah(points.value)}, saldo ${customer.points}${points.minRedeem > 0 ? `, minimal ${points.minRedeem}` : ""})`}>
              <NumberInput min={0} max={customer.points} value={pointsRedeemed} onValueChange={setPointsRedeemed} className={BOX_INPUT} />
              {pointsRedeemed > 0 && pointsRedeemed < points.minRedeem ? <span className="block text-xs text-danger">Minimal tukar {points.minRedeem} poin</span> : null}
            </Box>
          ) : null}

          {payLater ? (
            <p className="rounded-xl bg-paper px-3 py-2.5 text-sm text-muted">Dicatat di Piutang. Terima uangnya dari sana, atau dari halaman notanya, saat cucian diambil.</p>
          ) : (
            <div className="space-y-2">
              <Label>Cara bayar</Label>
              <div className={`grid gap-1.5 ${showTempo ? "grid-cols-5" : "grid-cols-4"}`}>
                {METHODS.map(([v, l]) => <Chip key={v} square on={!credit && method === v} onClick={() => { setCredit(false); setTypingBank(false); setMethod(v); }}>{l}</Chip>)}
                {showTempo ? <Chip square on={credit} onClick={() => setCredit(true)}>Tempo</Chip> : null}
              </div>
              {credit ? (
                <>
                  <div className="grid grid-cols-2 gap-2">
                    <Box label="Uang muka (boleh 0)"><NumberInput id="pos-dp" min={0} value={downPayment} onValueChange={setDownPayment} className={BOX_INPUT} /></Box>
                    <Box label={dueDate ? "Jatuh tempo" : "Jatuh tempo (30 hari)"}><input id="pos-due" type="date" value={dueDate} onChange={(e) => setDueDate(e.target.value)} className={BOX_INPUT} /></Box>
                  </div>
                  {downPayment > 0 ? (
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="text-xs text-muted">Uang muka lewat</span>
                      {METHODS.map(([v, l]) => <Chip key={v} on={method === v} onClick={() => { setTypingBank(false); setMethod(v); }}>{l}</Chip>)}
                    </div>
                  ) : null}
                  <p className="flex items-center justify-between rounded-xl bg-warn-soft px-3 py-2 text-sm font-bold">Sisa piutang <span className="text-xl font-black">{formatRupiah(Math.max(total - downPayment, 0))}</span></p>
                </>
              ) : null}
              {method === "CASH" && !credit ? (
                <>
                  <div className="grid grid-cols-3 gap-1.5">
                    <Chip square on={cash === "exact"} onClick={() => setCash("exact")}>Uang pas<KeyHint k="F8" /></Chip>
                    {total > 0 ? cashChoices(total).map((v) => <Chip key={v} square on={cash === v} onClick={() => setCash(v)}>{angka.format(v)}</Chip>) : null}
                    <Chip square on={cash === "typed"} onClick={typeCash}>Ketik…<KeyHint k="F7" /></Chip>
                  </div>
                  {cash === "typed" ? (
                    <NumberInput ui id="pos-paid" aria-label="Uang diterima" min={0} value={paid} onValueChange={setPaid} onKeyDown={(e) => { if (e.key === "Enter" && canPay && !pending) { e.preventDefault(); pay(); } }} className="h-12 text-lg font-bold" />
                  ) : null}
                  <p className="flex items-center justify-between rounded-xl bg-warn-soft px-3 py-2 text-sm font-bold" data-testid="pos-change">Kembalian <span className="text-2xl font-black">{formatRupiah(Math.max(change, 0))}</span></p>
                </>
              ) : null}
              {method !== "CASH" && paying ? (
                <>
                  <div className="flex flex-wrap gap-1.5" role="group" aria-label={method === "QRIS" ? "Dibayar lewat, boleh dilewati" : "Bank"}>
                    {bankChips(method).map((b) => (
                      <Chip key={b} on={!typingBank && bank === b} onClick={() => { setTypingBank(false); setBanks((x) => ({ ...x, [method]: bank === b && !typingBank ? "" : b })); }}>{b}</Chip>
                    ))}
                    {method !== "QRIS" ? <Chip on={typingBank} onClick={() => { setBanks((x) => ({ ...x, [method]: "" })); setTypingBank(true); focusField("#pos-bank"); }}>Lainnya</Chip> : null}
                  </div>
                  {method !== "QRIS" ? (
                    <div className="grid grid-cols-2 gap-2">
                      {typingBank ? (
                        <Box label={method === "CARD" ? "Bank / mesin EDC" : "Bank"}>
                          <input id="pos-bank" value={banks[method] ?? ""} onChange={(e) => { const v = e.target.value; setBanks((x) => ({ ...x, [method]: v })); }} list="bank-list" maxLength={40} className={BOX_INPUT} />
                          <datalist id="bank-list">{BANKS.map((b) => <option key={b} value={b} />)}</datalist>
                        </Box>
                      ) : null}
                      <Box wide={!typingBank} label={method === "CARD" ? "4 digit terakhir (boleh dilewati)" : "Nama pengirim / no. referensi (boleh dilewati)"}>
                        <input value={payRef} onChange={(e) => setPayRef(e.target.value)} maxLength={40} inputMode={method === "CARD" ? "numeric" : undefined} placeholder={method === "CARD" ? "mis. 4321" : "mis. Budi"} className={BOX_INPUT} />
                      </Box>
                    </div>
                  ) : <p className="text-xs text-muted">Dibayar lewat apa. Boleh dilewati.</p>}
                </>
              ) : null}
            </div>
          )}

          {subtotal !== total || saved > 0 || (points.enabled && customer && total - fee >= points.earnEvery) || discountOverLimit ? (
            <dl className="space-y-1 rounded-xl bg-paper px-3 py-2.5 text-sm">
              {subtotal !== total ? <div className="flex justify-between"><dt>Subtotal</dt><dd>{formatRupiah(subtotal)}</dd></div> : null}
              {deductedPromos.map((a) => <div key={a.promoId} className="flex justify-between text-success"><dt>Promo {a.name}</dt><dd>-{formatRupiah(Math.min(a.amount, subtotal))}</dd></div>)}
              {disc > 0 ? <div className="flex justify-between text-danger"><dt>Diskon</dt><dd>-{formatRupiah(disc)}</dd></div> : null}
              {pointDiscount > 0 ? <div className="flex justify-between text-danger"><dt>Poin</dt><dd>-{formatRupiah(pointDiscount)}</dd></div> : null}
              {service > 0 ? <div className="flex justify-between"><dt>{serviceLabel} ({serviceRate}%)</dt><dd>{formatRupiah(service)}</dd></div> : null}
              {taxRate > 0 ? <div className="flex justify-between"><dt>Pajak</dt><dd>{formatRupiah(tax)}</dd></div> : null}
              {fee > 0 ? <div className="flex justify-between"><dt>Ongkir</dt><dd>{formatRupiah(fee)}</dd></div> : null}
              {rounding > 0 ? <div className="flex justify-between text-muted"><dt>Pembulatan</dt><dd>-{formatRupiah(rounding)}</dd></div> : null}
              {points.enabled && customer && total - fee >= points.earnEvery ? (
                <div className="flex justify-between text-xs text-muted" data-testid="pos-points-earn"><dt>{customer.name} dapat</dt><dd>{Math.floor((total - fee) / points.earnEvery)} poin</dd></div>
              ) : null}
              {saved > 0 ? <div className="flex justify-between text-xs font-semibold text-success" data-testid="pos-saved"><dt>Pembeli hemat</dt><dd>{formatRupiah(saved)}</dd></div> : null}
              {discountOverLimit ? <p className="text-xs text-muted">Diskon melebihi batas kasir {cashierMaxDiscount}%{pos?.pinDiscount ? ": perlu PIN supervisor saat bayar." : "."}</p> : null}
            </dl>
          ) : null}
        </div>

        <div className="shrink-0 border-t border-line bg-surface px-4 pb-4 pt-3 shadow-[0_-6px_18px_-10px_rgba(11,33,64,0.25)]">
          <ErrorText>{error}</ErrorText>
          <div className="mb-2 flex items-baseline justify-between gap-3">
            <span className="font-extrabold">Total</span>
            <span className="min-w-0 text-right text-xs font-semibold leading-tight text-danger" role="status">{hint}</span>
            <span className="shrink-0 text-2xl font-black" data-testid="pos-total">{formatRupiah(total)}</span>
          </div>
          <Button id="pos-pay" className="h-13 w-full rounded-xl text-base shadow-md" disabled={!canPay || pending} onClick={() => pay()}>
            {payLabel}
            <span className="ml-1 hidden rounded border border-current/30 px-1 text-[10px] font-semibold opacity-70 lg:inline">F9</span>
          </Button>
        </div>
      </aside>

      {!cartOpen ? (
        <div className="fixed inset-x-0 bottom-0 z-30 space-y-2 border-t border-line bg-surface p-3 shadow-[0_-6px_18px_-10px_rgba(11,33,64,0.25)] md:left-[76px] lg:hidden">
          <ErrorText>{error}</ErrorText>
          <button type="button" disabled={cartCount === 0} onClick={() => setCartOpen(true)} className="flex h-13 w-full items-center justify-between rounded-xl bg-brand px-4 text-base font-bold text-brand-ink disabled:opacity-50" aria-label={`Buka keranjang, ${rowCount} barang`}>
            <span>Keranjang ({rowCount})</span>
            <span>{formatRupiah(total)} ›</span>
          </button>
        </div>
      ) : null}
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
