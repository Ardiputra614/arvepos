import { createContext, useContext, useEffect } from "react";
import { useStillValid, validUntilText } from "@/lib/payment-expiry";
import { Outlet, useLocation } from "react-router";
import Link from "next/link";
import { formatDate, formatRupiah } from "@/lib/format";
import { SEAT_LOCKED_MESSAGE } from "@/lib/subscription";
import { logout } from "@/app/actions/auth";
import { ROLE_LABEL, can, type Role } from "@/lib/roles";
import { Nav, NavRail, type NavItem } from "@/components/nav";
import { menuFor } from "@/lib/menu";
import { isQueueOnly } from "@/lib/business-types";
import { SidebarShell } from "@/components/sidebar-shell";
import { SIDEBAR_COOKIE } from "@/lib/ui-prefs";
import { BrandLogo } from "@/components/brand-logo";
import { switchStore } from "@/app/actions/stores";
import { SubscriptionPanel, type SubscriptionData } from "@/components/subscription-panel";
import { checkPaymentNow } from "@/app/actions/billing";
import { ExportLink } from "@/components/export-panel";
import { Icon } from "@/components/icons";
import { AiChat } from "@/components/ai-chat";
import { usePage, Loading, PageError } from "@/runtime/page";
import { useRealtime } from "@/runtime/realtime";
import { prefetchCurrent, warmAppRoutes } from "@/runtime/prefetch";
import type { CurrentUser } from "@/lib/auth";

// Padanan app/(app)/layout.tsx: sidebar, ringkasan paket, dan pemberitahuan langganan di atas semua halaman.
type Access = { state: "trial" | "paid" | "free"; trialEndsAt: string | null; trialDaysLeft: number | null; endsAt: string | null };
export type ShellData = {
  user: CurrentUser;
  brand: { name: string; logoUrl: string | null };
  queueEnabled: boolean;
  topupEnabled: boolean;
  ai: { name: string } | null;
  stores: { id: string; name: string }[];
  branch: { isBranch: boolean; allowed: boolean; reason?: string } | null;
  access: Access | null;
  pendingPay: { id: string; planName: string; months: number; amount: number; paymentUrl: string; expiresAt?: string | null } | null;
  pendingWithdrawals: { count: number; late: number } | null;
  /** Isian .env yang masih kurang bila pembayaran masih mode uji; kosong bila produksi. */
  paymentTestEnv?: string;
  locationIncomplete?: boolean;
  salesToday: number;
  free: { name: string; maxSalesPerDay: number };
  canPay: boolean;
  now: string;
  subscription?: SubscriptionData;
};

const ShellContext = createContext<ShellData | null>(null);
/** Data kerangka (pengguna, brand) untuk halaman di dalam aplikasi. */
export function useShell(): ShellData {
  const v = useContext(ShellContext);
  if (!v) throw new Error("useShell di luar AppShell");
  return v;
}
export const useUser = () => useShell().user;

export function AppShell() {
  prefetchCurrent();
  const { data, error } = usePage<ShellData>("shell", "", { withSearch: false });
  useRealtime(data ? ["payment"] : []);
  // Setelah aplikasi tampil: kode halaman lain dimuat diam-diam supaya pindah menu tidak menunggu unduhan.
  useEffect(() => {
    if (data) warmAppRoutes();
  }, [data]);
  if (error) return <div className="p-6"><PageError message={error} /></div>;
  if (!data) return <Loading />;
  return (
    <ShellContext.Provider value={data}>
      <Shell data={data} />
    </ShellContext.Provider>
  );
}

function Shell({ data }: { data: ShellData }) {
  const { user, brand, access, free, branch, pendingPay, pendingWithdrawals, canPay, stores } = data;
  const payStillValid = useStillValid(pendingPay?.expiresAt);
  const items: NavItem[] = menuFor(user.role as Role, user.businessType, { queue: data.queueEnabled, features: user.features as never, topup: data.topupEnabled }).map(({ key, href, label }) => ({ key, href, label }));
  const now = new Date(data.now);
  // Kasir memakai seluruh layar: menu kiri menjadi bilah ringkas, dan di layar lebar hanya daftar barang dan keranjang yang bergulir.
  const onPos = useLocation().pathname === "/pos" && !user.locked;
  const daysLeft = (d: Date) => Math.max(0, Math.ceil((d.getTime() - now.getTime()) / (24 * 60 * 60 * 1000)));
  const trialEnd = access?.trialEndsAt ? new Date(access.trialEndsAt) : null;
  const endsAt = access?.endsAt ? new Date(access.endsAt) : null;
  const planLine = !access
    ? null
    : access.state === "trial" && trialEnd
      ? `Trial · s/d ${formatDate(trialEnd)} (${daysLeft(trialEnd)} hari lagi)`
      : access.state === "paid"
        ? endsAt
          ? `${user.planName} · aktif s/d ${formatDate(endsAt)} (${daysLeft(endsAt)} hari lagi)`
          : `${user.planName} · tanpa batas waktu`
        : `Paket ${free.name}`;
  const dueSoon = Boolean(endsAt && endsAt.getTime() - now.getTime() <= 7 * 24 * 60 * 60 * 1000);
  const initialCollapsed = /(?:^|;\s*)pos_sidebar=collapsed/.test(document.cookie) && SIDEBAR_COOKIE === "pos_sidebar";

  return (
    <SidebarShell
      rail={onPos ? (openMenu) => <NavRail items={items} onMore={openMenu} /> : undefined}
      title={user.tenantName}
      initialCollapsed={initialCollapsed}
      sidebar={
        <>
          <div className="mb-5 px-1">
            <div className="mb-4 text-white">
              <BrandLogo name={brand.name} logoUrl={brand.logoUrl} size="sm" />
            </div>
            <div className="rounded-2xl bg-white/10 p-3 ring-1 ring-white/10">
              <div className="flex items-center gap-3">
                <span aria-hidden className="grid size-10 shrink-0 place-items-center rounded-xl bg-tag text-base font-black text-ink">
                  {user.tenantName.trim().charAt(0).toUpperCase()}
                </span>
                <div className="min-w-0">
                  <p className="line-clamp-2 font-bold leading-tight text-white">{user.tenantName}</p>
                  <Link href="/akun" className="block truncate text-xs text-white/60 hover:text-white hover:underline" title="Akun saya & ganti password">
                    {user.name} · {ROLE_LABEL[user.role as Role] ?? user.role}
                  </Link>
                  {planLine ? (
                    canPay ? (
                      <Link href="/langganan" className="mt-0.5 block text-xs font-semibold leading-snug text-tag hover:underline" title="Langganan">
                        {planLine}
                      </Link>
                    ) : (
                      <p className="mt-0.5 text-xs font-semibold leading-snug text-tag">{planLine}</p>
                    )
                  ) : null}
                </div>
              </div>
              {stores.length > 1 ? (
                <form action={switchStore} className="mt-3 flex gap-1">
                  <label className="sr-only" htmlFor="store-switch">
                    Pindah usaha
                  </label>
                  <select id="store-switch" name="tenantId" defaultValue={user.tenantId} className="min-w-0 flex-1 rounded-lg border-0 bg-white/90 px-2 py-1.5 text-xs text-ink">
                    {stores.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name}
                      </option>
                    ))}
                  </select>
                  <button className="rounded-lg bg-white/15 px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-white/25">Pindah</button>
                </form>
              ) : null}
            </div>
          </div>
          <Nav items={items} queueOnly={isQueueOnly(user.businessType)} />
          <Link href="/akun" className="mt-6 flex w-full items-center gap-3 rounded-xl border-t border-white/10 px-3 pb-2 pt-4 text-sm font-medium text-white/70 hover:bg-white/10 hover:text-white">
            <Icon name="users" className="size-4" />
            Akun & password
          </Link>
          <Link href="/kontak" className="flex w-full items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-white/70 hover:bg-white/10 hover:text-white">
            <Icon name="contact-admin" className="size-4" />
            Hubungi kami
          </Link>
          <form action={logout} className="pt-1">
            <button className="flex w-full items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-white/70 hover:bg-white/10 hover:text-white">
              <Icon name="logout" className="size-4" />
              Keluar
            </button>
          </form>
        </>
      }
    >
      <main className={onPos ? "min-w-0 flex-1 p-3 pb-24 lg:flex lg:h-dvh lg:flex-col lg:overflow-hidden lg:p-0 lg:[&>.mb-5]:mx-4 lg:[&>.mb-5]:mb-0 lg:[&>.mb-5]:mt-3 lg:[&>.mb-5]:shrink-0" : "min-w-0 flex-1 p-4 md:p-8"}>
        {user.locked ? (
          <div className="mx-auto max-w-2xl space-y-5">
            <h1 className="text-xl font-bold tracking-tight">Akun ini di luar batas paket</h1>
            <p className="text-sm text-muted">{SEAT_LOCKED_MESSAGE} Data tetap aman.</p>
            <SubscriptionPanel data={data.subscription ?? null} />
            {can(user.role as Role, "dashboard.view") ? (
              <div className="rounded-lg border border-line bg-surface p-4 text-sm">
                <p className="mb-2 font-medium">Unduh data</p>
                <div className="flex flex-wrap gap-2">
                  <ExportLink kind="sales" label="Penjualan" />
                  <ExportLink kind="products" label="Produk" />
                  <ExportLink kind="customers" label="Pelanggan" />
                  <ExportLink kind="report" query="preset=thisYear&group=month" label="Laporan tahun ini" />
                </div>
              </div>
            ) : null}
          </div>
        ) : (
          <>
            {pendingWithdrawals ? (
              <p className={`mb-5 rounded-2xl border px-4 py-3 text-sm ${pendingWithdrawals.late ? "border-danger/40 bg-danger-soft text-danger" : "border-tag/60 bg-warn-soft"}`}>
                <strong>{pendingWithdrawals.count} penarikan saldo topup</strong> menunggu transfer
                {pendingWithdrawals.late ? <>, {pendingWithdrawals.late} sudah lewat batas 3 hari</> : null}.{" "}
                <Link href="/admin/topup" className="font-semibold underline">Proses sekarang</Link>
              </p>
            ) : null}
            {data.locationIncomplete ? (
              <p role="status" data-testid="location-banner" className="mb-5 rounded-2xl border border-tag/60 bg-warn-soft px-4 py-3 text-sm">
                <strong>Lengkapi alamat toko.</strong> Isi alamat, provinsi, kabupaten/kota, kecamatan, dan nomor HP toko.{" "}
                <Link href="/settings" className="font-semibold text-brand underline">Buka Pengaturan</Link>
              </p>
            ) : null}
            {data.paymentTestEnv ? (
              <p role="status" className="mb-5 rounded-2xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">
                <strong>Pembayaran masih mode uji (sandbox).</strong> Tautan bayar mengarah ke sandbox dan pembayaran tidak sungguhan. Isi{" "}
                <code className="rounded bg-surface px-1">{data.paymentTestEnv}</code> dan kunci produksi di .env server sebelum menerima pembayaran.
              </p>
            ) : null}
            {pendingPay && payStillValid ? (
              <div className="mb-5 flex flex-wrap items-center gap-3 rounded-2xl border border-brand/40 bg-brand-soft px-4 py-3 text-sm">
                <span className="min-w-0 basis-full sm:basis-auto sm:flex-1">
                  Tagihan <strong>{pendingPay.planName} {pendingPay.months} bulan · {formatRupiah(pendingPay.amount)}</strong> menunggu pembayaran{validUntilText(pendingPay.expiresAt) ? <span className="text-muted"> ({validUntilText(pendingPay.expiresAt)})</span> : null}.
                </span>
                <a href={pendingPay.paymentUrl} className="rounded-lg bg-brand px-4 py-2 font-semibold text-brand-ink">
                  Lanjutkan pembayaran
                </a>
                <form action={checkPaymentNow}>
                  <input type="hidden" name="paymentId" value={pendingPay.id} />
                  <button type="submit" className="rounded-lg border border-brand/40 bg-surface px-4 py-2 font-semibold text-brand">
                    Sudah bayar? Cek status
                  </button>
                </form>
              </div>
            ) : null}
            {access?.state === "trial" ? (
              <p className="mb-5 rounded-2xl border border-tag/60 bg-warn-soft px-4 py-3 text-sm">
                Trial: sisa <strong>{access.trialDaysLeft} hari</strong>, semua fitur aktif. Setelah itu tanpa berlangganan, usaha turun ke paket {free.name}
                {free.maxSalesPerDay >= 0 ? ` (maks. ${free.maxSalesPerDay} transaksi per hari)` : ""}; data tetap aman.{" "}
                {canPay ? (
                  <Link href="/langganan" className="font-semibold text-brand underline">
                    Berlangganan
                  </Link>
                ) : null}
              </p>
            ) : null}
            {access?.state === "paid" && endsAt && dueSoon ? (
              <p className="mb-5 rounded-2xl border border-tag/60 bg-warn-soft px-4 py-3 text-sm">
                Langganan berakhir <strong>{formatDate(endsAt)}</strong>. Setelah itu usaha turun ke paket {free.name}.{" "}
                {canPay ? (
                  <Link href="/langganan" className="font-semibold text-brand underline">
                    Perpanjang
                  </Link>
                ) : null}
              </p>
            ) : null}
            {access?.state === "free" && !branch?.isBranch ? (
              <p className="mb-5 rounded-2xl border border-line bg-surface px-4 py-3 text-sm">
                Paket <strong>{free.name}</strong>
                {free.maxSalesPerDay >= 0 ? <>: {data.salesToday} dari {free.maxSalesPerDay} transaksi hari ini</> : null}.{" "}
                {canPay ? (
                  <Link href="/langganan" className="font-semibold text-brand underline">
                    Buka semua fitur
                  </Link>
                ) : null}
              </p>
            ) : null}
            {branch && !branch.allowed ? (
              <p role="alert" className="mb-5 rounded-2xl bg-danger-soft px-4 py-3 text-sm text-danger">
                Cabang ini belum bisa bertransaksi. {branch.reason}
              </p>
            ) : null}
            <Outlet />
          </>
        )}
      </main>
      {data.ai && !user.locked ? <AiChat mode="app" name={data.ai.name} /> : null}
    </SidebarShell>
  );
}

/** Halaman tanpa sidebar (cetak tiket, poster) tetapi tetap butuh login: data kerangka dimuat untuk useUser. */
export function AuthOnly({ children }: { children: React.ReactNode }) {
  const { data, error } = usePage<ShellData>("shell", "", { withSearch: false });
  if (error) return <div className="p-6"><PageError message={error} /></div>;
  if (!data) return <Loading />;
  return (
    <ShellContext.Provider value={data}>
      <main className="flex-1 p-4 md:p-8">{children}</main>
    </ShellContext.Provider>
  );
}
