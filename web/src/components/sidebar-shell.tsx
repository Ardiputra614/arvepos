"use client";

import { useState, type ReactNode } from "react";
import { SIDEBAR_COOKIE } from "@/lib/ui-prefs";
import { Icon } from "@/components/icons";

// Kerangka halaman dengan sidebar yang bisa ditutup.
// - Desktop: tombol "Tutup menu" menyembunyikan sidebar, tombol "Menu" membukanya lagi.
//   Pilihan disimpan di cookie supaya server langsung merender keadaan yang sama (tanpa kedip).
// - Mobile: sidebar berupa panel geser yang dibuka lewat tombol ☰ dan tertutup setelah memilih menu.
export function SidebarShell({ title, sidebar, rail, initialCollapsed, children }: { title: ReactNode; sidebar: ReactNode; /** Bilah menu ringkas (kasir): menggantikan sidebar lebar; menu lengkap dibuka sebagai panel. */ rail?: (openMenu: () => void) => ReactNode; initialCollapsed: boolean; children: ReactNode }) {
  const [closed, setCollapsed] = useState(initialCollapsed);
  const collapsed = closed && !rail;
  const [mobileOpen, setMobileOpen] = useState(false);

  function setDesktop(next: boolean) {
    setCollapsed(next);
    document.cookie = `${SIDEBAR_COOKIE}=${next ? "collapsed" : "open"}; path=/; max-age=31536000; samesite=lax`;
  }

  return (
    // Kolom kiri selalu hijau sampai bawah halaman, walau isi halaman lebih panjang dari sidebar.
    <div className={`flex flex-1 flex-col md:flex-row ${collapsed || rail ? "" : "md:bg-[linear-gradient(to_right,#0b223d_16rem,transparent_16rem)]"}`}>
      <div className="app-sidebar sticky top-0 z-20 flex items-center gap-3 px-3 py-2.5 text-white shadow-md md:hidden">
        <button type="button" onClick={() => setMobileOpen(true)} aria-label="Buka menu" aria-expanded={mobileOpen} className="grid size-9 place-items-center rounded-xl bg-white/15">
          <Icon name="menu" className="size-5" />
        </button>
        <div className="min-w-0 truncate text-sm font-bold">{title}</div>
      </div>

      {rail ? <div className="app-sidebar sticky top-0 z-20 hidden h-dvh w-[76px] shrink-0 overflow-y-auto py-3 text-white [scrollbar-width:none] md:block">{rail(() => setMobileOpen(true))}</div> : null}

      {mobileOpen ? <div className={`fixed inset-0 z-[49] bg-black/40 ${rail ? "" : "md:hidden"}`} onClick={() => setMobileOpen(false)} aria-hidden /> : null}

      <aside
        onClick={(e) => {
          if ((e.target as HTMLElement).closest("a")) setMobileOpen(false);
        }}
        className={`app-sidebar fixed inset-y-0 left-0 z-50 w-72 overflow-y-auto p-4 text-white transition-transform ${rail ? "" : "md:sticky md:top-0 md:z-auto md:h-screen md:w-64 md:shrink-0 md:translate-x-0 md:transition-none"} ${
          mobileOpen ? "translate-x-0" : "-translate-x-full"
        } ${collapsed ? "md:hidden" : ""}`}
      >
        <div className="mb-3 flex justify-end">
          <button type="button" onClick={() => setMobileOpen(false)} className={`flex items-center gap-1 rounded-lg bg-white/10 px-2 py-1 text-xs font-medium ${rail ? "" : "md:hidden"}`}>
            <Icon name="close" className="size-3.5" /> Tutup
          </button>
          <button type="button" onClick={() => setDesktop(true)} className={`hidden items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium text-white/60 hover:bg-white/10 hover:text-white ${rail ? "" : "md:inline-flex"}`}>
            <Icon name="chevron" className="size-3.5" /> Tutup menu
          </button>
        </div>
        {sidebar}
      </aside>

      <div className="min-w-0 flex-1">
        {collapsed ? (
          <button type="button" onClick={() => setDesktop(false)} className="app-sidebar ml-4 mt-4 hidden items-center gap-2 rounded-xl px-3 py-2 text-sm font-semibold text-white shadow md:ml-8 md:mt-6 md:inline-flex">
            <Icon name="menu" className="size-4" /> Menu
          </button>
        ) : null}
        {children}
      </div>
    </div>
  );
}
