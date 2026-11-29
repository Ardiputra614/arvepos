"use client";

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { HELP_SHORTCUT, type ShortcutSection } from "@/lib/shortcuts";

// Tombol pintas keyboard untuk komputer/laptop.
// - Tombol F, Ctrl+…, Alt+…, dan Esc tetap jalan walau kursor sedang di kotak isian.
// - Tombol biasa (huruf, angka, +, −, Delete, /, ?) hanya jalan bila tidak sedang mengetik.

export type HotkeyHandler = (e: KeyboardEvent) => void | false;

export function isTyping(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null;
  if (!el || !el.tagName) return false;
  const tag = el.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || el.isContentEditable;
}

/** Nama kombinasi tombol, mis. "F2", "Ctrl+Enter", "Alt+1", "+", "N". */
export function comboOf(e: KeyboardEvent): string {
  const mods: string[] = [];
  if (e.ctrlKey || e.metaKey) mods.push("Ctrl");
  if (e.altKey) mods.push("Alt");
  let key = e.key;
  // Dengan Alt/Ctrl, e.key bisa berubah (mis. di Mac), jadi huruf/angka dibaca dari posisi tombol.
  if (mods.length && /^Key[A-Z]$/.test(e.code)) key = e.code.slice(3);
  else if (mods.length && /^Digit\d$/.test(e.code)) key = e.code.slice(5);
  else if (key.length === 1) key = key.toUpperCase();
  if (key === "Esc") key = "Escape";
  if (key === "Del") key = "Delete";
  if (key === "Subtract" || (key === "-" && e.code === "NumpadSubtract")) key = "-";
  if (key === "Add") key = "+";
  return [...mods, key].join("+");
}

// Saat jendela daftar pintasan terbuka, pintasan halaman lain berhenti dulu.
let helpOpen = false;

const ALWAYS = (combo: string) => /^F\d+$/.test(combo) || combo.startsWith("Ctrl+") || combo.startsWith("Alt+") || combo === "Escape";

export function useHotkeys(map: Record<string, HotkeyHandler>, enabled = true, isHelp = false) {
  const ref = useRef(map);
  useEffect(() => {
    ref.current = map;
  });
  useEffect(() => {
    if (!enabled) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.repeat && !["+", "-", "=", "Delete"].includes(e.key)) return;
      const combo = comboOf(e);
      // "=" di keyboard tanpa Shift dianggap "+" supaya tidak perlu menekan Shift.
      const fn = ref.current[combo] ?? (combo === "=" ? ref.current["+"] : undefined);
      if (!fn || (helpOpen && !isHelp)) return;
      if (!ALWAYS(combo) && isTyping(e.target)) return;
      // Enter pada tombol/tautan yang sedang terpilih tetap menjalankan tombol itu sendiri.
      if (combo === "Enter" && (e.target as HTMLElement | null)?.closest?.("button, a, summary, [role=button]")) return;
      if (fn(e) !== false) e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [enabled, isHelp]);
}

function Kbd({ k }: { k: string }) {
  return <kbd className="inline-block min-w-7 rounded-md border border-line border-b-2 bg-paper px-1.5 py-0.5 text-center font-mono text-xs font-semibold">{k}</kbd>;
}

/** Tombol kecil "Pintasan" + jendela daftar tombol pintas (dibuka juga dengan F1 atau ?). */
export function ShortcutHelp({ sections }: { sections: ShortcutSection[] }) {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    helpOpen = open;
    return () => {
      helpOpen = false;
    };
  }, [open]);
  useHotkeys(
    {
      F1: () => setOpen((v) => !v),
      "?": () => setOpen((v) => !v),
      Escape: () => (open ? setOpen(false) : false),
    },
    true,
    true,
  );
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="hidden items-center gap-1.5 rounded-lg border border-line bg-surface px-2.5 py-1.5 text-xs font-semibold text-muted hover:text-ink lg:inline-flex"
        title={HELP_SHORTCUT.label}
      >
        <span aria-hidden>⌨</span> Pintasan <Kbd k="F1" />
      </button>
      {open && typeof document !== "undefined" ? createPortal(
        <div className="fixed inset-0 z-[60] grid place-items-center bg-black/50 p-4" onClick={() => setOpen(false)}>
          <div role="dialog" aria-modal aria-label="Tombol pintas keyboard" className="max-h-[88vh] w-full max-w-2xl overflow-y-auto rounded-2xl bg-surface p-5 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-3 flex items-center justify-between">
              <h2 className="text-lg font-bold">Tombol pintas keyboard</h2>
              <button type="button" onClick={() => setOpen(false)} aria-label="Tutup" className="px-2 text-2xl leading-none text-muted hover:text-ink">×</button>
            </div>
            <div className="grid gap-5 sm:grid-cols-2">
              {sections.map((s) => (
                <section key={s.title}>
                  <h3 className="mb-2 text-sm font-bold text-muted">{s.title}</h3>
                  <ul className="space-y-1.5">
                    {s.items.map((i) => (
                      <li key={i.label} className="flex items-start justify-between gap-3 text-sm">
                        <span>{i.label}</span>
                        <span className="flex shrink-0 flex-wrap justify-end gap-1">{i.keys.map((k) => <Kbd key={k} k={k} />)}</span>
                      </li>
                    ))}
                  </ul>
                </section>
              ))}
            </div>
            <p className="mt-4 text-xs text-muted">Tombol huruf, angka, +, −, dan Delete tidak jalan saat kursor di kotak isian (supaya tidak mengganggu mengetik). Tekan Esc dulu untuk keluar dari kotak isian. Di Mac, Ctrl bisa diganti ⌘.</p>
          </div>
        </div>,
        document.body,
      ) : null}
    </>
  );
}
