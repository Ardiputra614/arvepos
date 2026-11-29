"use client";

import { useEffect, useId, useMemo, useRef, useState } from "react";

export type SearchOption = { value: string; label: string; hint?: string };

const MAX_SHOWN = 100;

// Dropdown yang bisa dicari. Mengetik menyaring berdasarkan nama dan keterangan (mis. SKU, stok).
// Bisa dipakai di form biasa (prop `name`, nilai dikirim lewat input) atau dikendalikan (value + onChange).
// Keyboard: panah atas/bawah untuk memilih, Enter untuk memakai, Esc untuk menutup.
export function SearchSelect({
  name,
  options,
  value,
  defaultValue = "",
  onChange,
  placeholder = "Pilih…",
  required,
  ariaLabel,
}: {
  name?: string;
  options: SearchOption[];
  value?: string;
  defaultValue?: string;
  onChange?: (value: string) => void;
  placeholder?: string;
  required?: boolean;
  ariaLabel?: string;
}) {
  const [inner, setInner] = useState(defaultValue);
  const selected = value ?? inner;
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const wrapRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const listId = useId();

  const current = options.find((o) => o.value === selected);
  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return options;
    return options.filter((o) => o.label.toLowerCase().includes(q) || (o.hint ?? "").toLowerCase().includes(q));
  }, [options, query]);
  const shown = filtered.slice(0, MAX_SHOWN);

  // Tutup saat klik di luar.
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!wrapRef.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  function choose(v: string) {
    if (value === undefined) setInner(v);
    onChange?.(v);
    setOpen(false);
    setQuery("");
  }

  function openList() {
    setOpen(true);
    setQuery("");
    setActive(Math.max(0, options.findIndex((o) => o.value === selected)));
  }

  function onKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      if (!open) return openList();
      setActive((i) => Math.min(i + 1, shown.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((i) => Math.max(i - 1, 0));
    } else if (e.key === "Enter") {
      if (open) {
        e.preventDefault(); // jangan kirim form saat memilih
        if (shown[active]) choose(shown[active].value);
      }
    } else if (e.key === "Escape") {
      setOpen(false);
      setQuery("");
    }
  }

  return (
    <div ref={wrapRef} className="relative">
      {/* Nilai yang dikirim ke server. Input ini juga yang divalidasi browser untuk `required`. */}
      {name ? (
        <input
          tabIndex={-1}
          aria-hidden
          name={name}
          value={selected}
          required={required}
          onChange={() => {}}
          onFocus={() => inputRef.current?.focus()}
          className="pointer-events-none absolute inset-x-0 bottom-0 h-px opacity-0"
        />
      ) : null}
      <input
        ref={inputRef}
        type="text"
        role="combobox"
        aria-label={ariaLabel}
        aria-expanded={open}
        aria-controls={listId}
        aria-autocomplete="list"
        autoComplete="off"
        value={open ? query : current?.label ?? ""}
        placeholder={open ? "Ketik untuk mencari…" : placeholder}
        onFocus={openList}
        onClick={() => !open && openList()}
        onChange={(e) => {
          setQuery(e.target.value);
          setActive(0);
          if (!open) setOpen(true);
        }}
        onKeyDown={onKeyDown}
        className="w-full rounded-md border border-line bg-surface px-3 py-2 pr-8 text-sm"
      />
      <span aria-hidden className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted">
        ▾
      </span>
      {open ? (
        <ul id={listId} role="listbox" className="absolute z-20 mt-1 max-h-64 w-full overflow-auto rounded-md border border-line bg-surface py-1 text-sm shadow-lg">
          {shown.length === 0 ? <li className="px-3 py-2 text-muted">Tidak ada yang cocok</li> : null}
          {shown.map((o, i) => (
            <li
              key={o.value || "__kosong__"}
              role="option"
              aria-selected={o.value === selected}
              onMouseDown={(e) => {
                e.preventDefault(); // pilih sebelum input kehilangan fokus
                choose(o.value);
              }}
              onMouseEnter={() => setActive(i)}
              className={`cursor-pointer px-3 py-2 ${i === active ? "bg-brand-soft" : ""} ${o.value === selected ? "font-semibold" : ""}`}
            >
              {o.label}
              {o.hint ? <span className="ml-2 text-xs text-muted">{o.hint}</span> : null}
            </li>
          ))}
          {filtered.length > MAX_SHOWN ? (
            <li className="px-3 py-2 text-xs text-muted">{filtered.length - MAX_SHOWN} lainnya. Ketik untuk mempersempit.</li>
          ) : null}
        </ul>
      ) : null}
    </div>
  );
}
