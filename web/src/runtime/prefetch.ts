import { prefetchPage } from "@/runtime/page";

// Muat lebih dulu kode dan data halaman supaya pindah halaman tidak menunggu.
// - Kode halaman (chunk) didaftarkan dari routes.tsx, lalu dimuat diam-diam setelah aplikasi terbuka.
// - Saat tautan menu disorot/disentuh, kode + data halaman tujuan langsung diminta.

type Loader = () => Promise<unknown>;
const routes: { path: string; re: RegExp; load: Loader; app: boolean }[] = [];

export function registerRoute(path: string, load: Loader, app: boolean) {
  if (!path.startsWith("/") || path.includes("*")) return; // halaman 404 dan sejenisnya tidak dimuat lebih dulu
  const pattern = path
    .split("/")
    .map((seg) => (seg.startsWith(":") ? "[^/]+" : seg.replace(/[.+?^${}()|[\]\\]/g, "\\$&")))
    .join("/");
  const re = new RegExp("^" + pattern + "/?$");
  routes.push({ path, re, load, app });
}

// Nama data halaman di server untuk alamat tetap (tanpa :id). Alamat lain tidak dimuat datanya lebih dulu.
const PAGE_NAMES = new Set([
  "admin", "admin-ai", "admin-guide", "admin-landing", "admin-paket", "admin-sosmed", "admin-topup", "admin-topup-produk", "admin-whatsapp", "kontak",
  "audit", "categories", "customers", "dashboard", "expiry", "langganan", "materials", "notes", "notifications", "operations", "options", "pos", "products",
  "promos", "purchases", "queue", "queue-poster", "queue-report", "queue-settings", "receivables", "reports", "rx", "sales", "settings", "stock", "stores", "topup", "topup-saldo", "users",
]);

const loaded = new Set<Loader>();
function loadCode(l: Loader) {
  if (loaded.has(l)) return;
  loaded.add(l);
  void l().catch(() => loaded.delete(l));
}

/** Dipanggil saat tautan disorot/disentuh/difokus. */
export function prefetchHref(href: string) {
  let u: URL;
  try {
    u = new URL(href, window.location.origin);
  } catch {
    return;
  }
  if (u.origin !== window.location.origin || u.pathname === window.location.pathname + "") {
    if (u.search === window.location.search) return;
  }
  load(u.pathname, u.search);
}

function load(pathname: string, search: string) {
  const r = routes.find((x) => x.re.test(pathname));
  if (!r) return;
  loadCode(r.load);
  const name = pathname.replace(/^\/|\/$/g, "").replace(/\//g, "-");
  if (PAGE_NAMES.has(name)) prefetchPage(name, search.replace(/^\?/, ""));
}

let started = false;
/** Saat aplikasi baru dibuka: kode dan data halaman ini diminta bersamaan dengan kerangka, tidak menunggu kerangka selesai. */
export function prefetchCurrent() {
  if (started) return;
  started = true;
  load(window.location.pathname, window.location.search);
}

let warmed = false;
/** Setelah aplikasi (bagian login) terbuka: muat kode semua halaman aplikasi pelan-pelan saat browser senggang. */
export function warmAppRoutes() {
  if (warmed) return;
  warmed = true;
  const list = routes.filter((r) => r.app).map((r) => r.load);
  const idle = (fn: () => void) =>
    "requestIdleCallback" in window ? (window as Window & { requestIdleCallback: (f: () => void, o?: { timeout: number }) => number }).requestIdleCallback(fn, { timeout: 3000 }) : setTimeout(fn, 400);
  // Lalu data halaman di menu samping (maks. 16), supaya kunjungan pertama pun langsung tampil. Data ini
  // ditampilkan sementara lalu diperbarui saat halaman dibuka.
  const menuData = () => {
    const hrefs = [...new Set([...document.querySelectorAll<HTMLAnchorElement>("aside a[href^='/']")].map((a) => a.getAttribute("href") ?? ""))]
      .filter((h) => h && h !== window.location.pathname)
      .slice(0, 16);
    const step = () => {
      const h = hrefs.shift();
      if (!h) return;
      prefetchHref(h);
      setTimeout(() => idle(step), 250);
    };
    idle(step);
  };
  const next = () => {
    const l = list.shift();
    if (!l) return menuData();
    loadCode(l);
    idle(next);
  };
  setTimeout(() => idle(next), 1500);
}
