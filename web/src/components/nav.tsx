"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";
import { Icon } from "@/components/icons";

export type NavItem = { key: string; href: string; label: string };

// Menu dikelompokkan supaya mudah dipindai. Kunci yang tidak terdaftar masuk kelompok "Lainnya".
const GROUPS: { title: string; keys: string[] }[] = [
  { title: "Platform", keys: ["admin", "plans", "landing", "contact-admin", "beta-admin", "guide-editor", "whatsapp", "topup-admin", "ai-admin", "social-upload"] },
  { title: "Jualan", keys: ["dashboard", "pos", "topup", "queue", "shift", "sales", "deliveries", "receivables", "rx", "reports", "queue-report"] },
  { title: "Barang", keys: ["products", "categories", "stock", "purchases", "expiry", "materials"] },
  { title: "Bisnis", keys: ["operations", "customers", "users", "audit", "settings", "subscription", "stores"] },
  { title: "Catatan & bantuan", keys: ["notes", "notifications", "guide"] },
];

export function Nav({ items, queueOnly = false }: { items: NavItem[]; queueOnly?: boolean }) {
  const pathname = usePathname();
  // Menu yang baru diklik langsung ditandai aktif (sebelum halaman selesai dimuat) supaya klik terasa seketika.
  // Penanda berlaku selama alamat belum berubah; begitu halaman baru tampil, penanda otomatis tidak dipakai.
  const [clicked, setClicked] = useState<{ href: string; from: string } | null>(null);
  const pending = clicked && clicked.from === pathname ? clicked.href : null;
  // Hanya menu dengan alamat paling cocok yang aktif, mis. /admin/landing tidak ikut menandai /admin.
  const current = items
    .filter((i) => pathname === i.href || pathname.startsWith(i.href + "/"))
    .sort((a, b) => b.href.length - a.href.length)[0]?.href;
  // Usaha antrean saja tidak berjualan: kelompok pertama dinamai "Layanan".
  const base = queueOnly ? GROUPS.map((g) => (g.title === "Jualan" ? { ...g, title: "Layanan", keys: ["dashboard", "queue", "kiosk", "queue-report"] } : g)) : GROUPS;
  const known = new Set(base.flatMap((g) => g.keys));
  const groups = [...base, { title: "Lainnya", keys: items.filter((i) => !known.has(i.key)).map((i) => i.key) }]
    .map((g) => ({ title: g.title, items: g.keys.map((k) => items.find((i) => i.key === k)).filter((i): i is NavItem => Boolean(i)) }))
    .filter((g) => g.items.length);

  return (
    <nav className="flex flex-col gap-5" aria-label="Menu utama">
      {groups.map((g) => (
        <div key={g.title}>
          <p className="mb-1.5 px-3 text-[11px] font-semibold uppercase tracking-[0.14em] text-white/45">{g.title}</p>
          <div className="flex flex-col gap-0.5">
            {g.items.map((item) => {
              const active = item.href === (pending ?? current);
              const loading = pending === item.href && pending !== current;
              return (
                <Link
                  key={item.key + item.href}
                  href={item.href}
                  aria-current={active ? "page" : undefined}
                  onClick={(e) => {
                    if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0 || item.href === current) return;
                    setClicked({ href: item.href, from: pathname });
                  }}
                  className={`group flex items-center gap-3 whitespace-nowrap rounded-xl px-3 py-2 text-sm font-medium transition ${
                    active ? "bg-tag text-ink shadow-[0_6px_16px_-6px_rgba(246,201,40,0.7)]" : "text-white/80 hover:bg-white/10 hover:text-white"
                  }`}
                >
                  <span className={`grid size-7 shrink-0 place-items-center rounded-lg ${active ? "bg-ink/10" : "bg-white/10 group-hover:bg-white/15"}`}>
                    <Icon name={item.key} className="size-4" />
                  </span>
                  <span className="flex-1">{item.label}</span>
                  {loading ? <span aria-hidden className="size-3.5 animate-spin rounded-full border-2 border-ink/25 border-t-ink" /> : null}
                </Link>
              );
            })}
          </div>
        </div>
      ))}
    </nav>
  );
}

// Bilah ringkas di kasir: menu yang paling sering dibuka, sisanya lewat "Lainnya".
const RAIL: [key: string, label: string][] = [["pos", "Kasir"], ["queue", "Antrean"], ["sales", "Penjualan"], ["deliveries", "Kirim"], ["products", "Barang"], ["customers", "Pelanggan"], ["reports", "Laporan"], ["shift", "Shift"]];

export function NavRail({ items, onMore }: { items: NavItem[]; onMore: () => void }) {
  const pathname = usePathname();
  const cell = "mx-1.5 flex flex-col items-center gap-1 rounded-xl px-1 py-2.5 text-[11px] font-medium transition";
  return (
    <nav className="flex flex-col gap-1" aria-label="Menu kasir">
      {RAIL.map(([key, label]) => {
        const item = items.find((i) => i.key === key);
        if (!item) return null;
        const active = pathname === item.href;
        return (
          <Link key={key} href={item.href} aria-current={active ? "page" : undefined} title={item.label} className={`${cell} ${active ? "bg-tag font-bold text-ink" : "text-white/80 hover:bg-white/10 hover:text-white"}`}>
            <Icon name={key} className="size-5" />
            {label}
          </Link>
        );
      })}
      <button type="button" onClick={onMore} className={`${cell} text-white/80 hover:bg-white/10 hover:text-white`}>
        <Icon name="menu" className="size-5" />
        Lainnya
      </button>
    </nav>
  );
}
