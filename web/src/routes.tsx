import { lazy, Suspense, useEffect, type ComponentType } from "react";
import {
  createBrowserRouter,
  useNavigate,
  Outlet,
  Navigate,
} from "react-router";
import { setNavigate } from "@/runtime/nav";
import { Loading } from "@/runtime/page";
import { registerRoute } from "@/runtime/prefetch";
import { AppShell } from "@/pages/app/shell";
import {
  AuthLayout,
  LoginPage,
  RegisterPage,
  ForgotPasswordPage,
  ResetPasswordPage,
  VerifyEmailPage,
} from "@/pages/auth/auth";

// Peta alamat sama dengan versi Next.js. Halaman dimuat terpisah (lazy) supaya kasir cepat terbuka.
const loaders = new WeakMap<object, () => Promise<unknown>>();

function L(load: () => Promise<{ default: ComponentType }>) {
  const C = lazy(load);
  const el = (
    <Suspense fallback={<Loading />}>
      <C />
    </Suspense>
  );
  loaders.set(el, load);
  return el;
}

// Halaman kecil dikumpulkan di satu modul (pages/app/basic.tsx).
function B(name: keyof typeof import("@/pages/app/basic")) {
  return L(() =>
    import("@/pages/app/basic").then((m) => ({
      default: m[name] as ComponentType,
    })),
  );
}

function Q(name: keyof typeof import("@/pages/app/queue-extra")) {
  return L(() =>
    import("@/pages/app/queue-extra").then((m) => ({
      default: m[name] as ComponentType,
    })),
  );
}
function P(name: keyof typeof import("@/pages/public/queue")) {
  return L(() =>
    import("@/pages/public/queue").then((m) => ({
      default: m[name] as ComponentType,
    })),
  );
}

function Root() {
  const nav = useNavigate();
  useEffect(() => setNavigate((to, opts) => void nav(to, opts)), [nav]);
  return <Outlet />;
}

function ServerRedirect() {
  useEffect(() => window.location.replace(window.location.pathname), []);
  return <Loading />;
}

const routeTree = [
  {
    element: <Root />,
    children: [
      { path: "/", element: L(() => import("@/pages/public/home")) },
      { path: "/harga", element: L(() => import("@/pages/public/harga")) },
      {
        element: L(() => import("@/pages/public/guide-layout")),
        children: [
          { path: "/panduan", element: L(() => import("@/pages/public/panduan")) },
          { path: "/kontak", element: L(() => import("@/pages/public/kontak")) },
          { path: "/hapus-akun", element: L(() => import("@/pages/public/hapus-akun")) },
          { path: "/penguji", element: L(() => import("@/pages/public/penguji")) },
          {
            path: "/panduan/:slug",
            element: L(() => import("@/pages/public/panduan-artikel")),
          },
        ],
      },
      { path: "/privasi", element: L(() => import("@/pages/public/privasi")) },
      { path: "/syarat", element: L(() => import("@/pages/public/syarat")) },
      { path: "/refund", element: L(() => import("@/pages/public/refund")) },
      { path: "/faq", element: L(() => import("@/pages/public/faq")) },
      { path: "/unduh", element: L(() => import("@/pages/public/unduh")) },
      // Dialihkan di server (ANTREAN_PRODUCT_URL atau beranda); muat ulang penuh agar redirect server berjalan.
      { path: "/solusi/antrean", element: <ServerRedirect /> },
      {
        element: <AuthLayout />,
        children: [
          { path: "/login", element: <LoginPage /> },
          { path: "/register", element: <RegisterPage /> },
          { path: "/forgot-password", element: <ForgotPasswordPage /> },
          { path: "/reset-password", element: <ResetPasswordPage /> },
          { path: "/verify-email", element: <VerifyEmailPage /> },
        ],
      },
      {
        element: <AppShell />,
        children: [
          {
            path: "/dashboard",
            element: L(() => import("@/pages/app/dashboard")),
          },
          { path: "/categories", element: B("CategoriesPage") },
          { path: "/materials", element: B("MaterialsPage") },
          { path: "/notifications", element: B("NotificationsPage") },
          { path: "/operations", element: B("OperationsPage") },
          { path: "/customers", element: B("CustomersPage") },
          { path: "/users", element: B("UsersPage") },
          { path: "/audit", element: B("AuditPage") },
          { path: "/stock", element: B("StockPage") },
          { path: "/akun", element: B("AccountPage") },
          { path: "/notes", element: B("NotesPage") },
          { path: "/notes/:id", element: L(() => import("@/pages/app/note")) },
          { path: "/pos", element: L(() => import("@/pages/app/pos")) },
          { path: "/sales", element: L(() => import("@/pages/app/sales")) },
          { path: "/sales/:id", element: L(() => import("@/pages/app/sale")) },
          { path: "/receivables", element: L(() => import("@/pages/app/receivables")) },
          { path: "/pengiriman", element: L(() => import("@/pages/app/deliveries")) },
          { path: "/purchases", element: L(() => import("@/pages/app/purchases")) },
          { path: "/promos", element: L(() => import("@/pages/app/promos")) },
          { path: "/purchases/:id", element: L(() => import("@/pages/app/purchase")) },
          { path: "/expiry", element: L(() => import("@/pages/app/expiry")) },
          { path: "/rx", element: L(() => import("@/pages/app/rx")) },
          { path: "/queue", element: L(() => import("@/pages/app/queue")) },
          { path: "/queue/report", element: Q("QueueReportPage") },
          { path: "/queue/poster", element: Q("QueuePosterPage") },
          { path: "/queue/:id/print", element: Q("PrintTicketPage") },
          { path: "/queue/settings", element: Q("QueueSettingsPage") },
          { path: "/admin", element: L(() => import("@/pages/app/admin")) },
          {
            path: "/admin/ai",
            element: L(() => import("@/pages/app/admin-ai")),
          },
          {
            path: "/admin/guide",
            element: L(() => import("@/pages/app/admin-guide")),
          },
          {
            path: "/admin/kontak",
            element: L(() => import("@/pages/app/admin-kontak")),
          },
          {
            path: "/admin/penguji",
            element: L(() => import("@/pages/app/admin-penguji")),
          },
          {
            path: "/admin/landing",
            element: L(() => import("@/pages/app/admin-landing")),
          },
          {
            path: "/admin/paket",
            element: L(() => import("@/pages/app/admin-paket")),
          },
          {
            path: "/admin/sosmed",
            element: L(() => import("@/pages/app/admin-sosmed")),
          },
          {
            path: "/admin/whatsapp",
            element: L(() => import("@/pages/app/admin-whatsapp")),
          },
          {
            path: "/admin/topup",
            element: L(() => import("@/pages/app/admin-topup")),
          },
          {
            path: "/admin/topup/produk",
            element: L(() => import("@/pages/app/admin-topup-produk")),
          },
          {
            path: "/sosmed/upload",
            element: <Navigate to="/admin/sosmed" replace />,
          },
          { path: "/topup", element: L(() => import("@/pages/app/topup")) },
          {
            path: "/topup/saldo",
            element: L(() => import("@/pages/app/topup-saldo")),
          },
          {
            path: "/topup/:id",
            element: L(() => import("@/pages/app/topup-order")),
          },
          { path: "/reports", element: L(() => import("@/pages/app/reports")) },
          {
            path: "/settings",
            element: L(() => import("@/pages/app/settings")),
          },
          { path: "/langganan", element: L(() => import("@/pages/app/subscription")) },
          { path: "/stores", element: L(() => import("@/pages/app/stores")) },
          {
            path: "/products",
            element: L(() => import("@/pages/app/products")),
          },
          {
            path: "/products/options",
            element: L(() => import("@/pages/app/options")),
          },
          {
            path: "/products/new",
            element: L(() =>
              import("@/pages/app/product-form").then((m) => ({
                default: m.NewProductPage,
              })),
            ),
          },
          {
            path: "/products/:id",
            element: L(() =>
              import("@/pages/app/product-form").then((m) => ({
                default: m.EditProductPage,
              })),
            ),
          },
        ],
      },
      // Halaman cetak dan layar penuh tanpa sidebar.
      { path: "/kios-antrean", element: P("KioskPage") },
      { path: "/antrean/tiket/:token", element: P("TicketPage") },
      { path: "/antrean/:key", element: P("TakeNumberPage") },
      { path: "/antrean/:key/tv", element: P("QueueTvPage") },
      { path: "*", element: L(() => import("@/pages/not-found")) },
    ],
  },
];

// Daftarkan kode tiap halaman untuk dimuat lebih dulu (lihat runtime/prefetch.ts).
type RouteDef = { path?: string; element?: unknown; children?: RouteDef[] };
function registerAll(list: RouteDef[], app: boolean) {
  for (const r of list) {
    const isShell = (r.element as { type?: unknown } | undefined)?.type === AppShell;
    const load = r.element && typeof r.element === "object" ? loaders.get(r.element) : undefined;
    if (r.path && load) registerRoute(r.path, load, app || isShell);
    if (r.children) registerAll(r.children, app || isShell);
  }
}
registerAll(routeTree as RouteDef[], false);

export const router = createBrowserRouter(routeTree);
