"use client";

import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui";
import { useHotkeys } from "@/components/hotkeys";
import { escposToImage } from "@/lib/escpos-image";

// Cetak struk dengan lebar kertas termal 58 mm atau 80 mm.
// Ukuran halaman (@page) disuntikkan sementara saat cetak, supaya dialog cetak memakai ukuran kertas yang sama.
// Lebar isi struk diatur di globals.css lewat html[data-paper].
export function PrintButton({ label = "Cetak struk", autoPrint = false, hotkeys = false, saleId }: { label?: string; autoPrint?: boolean; hotkeys?: boolean; saleId?: string }) {
  const [paper, setPaper] = useState<"58" | "80">("80");
  // Browser tidak bisa membuka printer Bluetooth klasik. Di HP Android, struk ESC/POS dikirim ke aplikasi RawBT
  // (gratis di Play Store) yang meneruskannya ke printer Bluetooth. Tombol hanya tampil di Android.
  const [android, setAndroid] = useState(false);
  const [btBusy, setBtBusy] = useState(false);
  const [btError, setBtError] = useState<string>();
  // Ketebalan tulisan untuk printer Bluetooth (disimpan di browser ini saja).
  const [ink, setInk] = useState("0");
  useEffect(() => {
    const t = setTimeout(() => {
      setAndroid(/Android/i.test(navigator.userAgent));
      try {
        const v = localStorage.getItem("print-ink");
        if (v === "1" || v === "2") setInk(v);
      } catch {
        // penyimpanan browser tidak tersedia: pakai standar
      }
    }, 0);
    return () => clearTimeout(t);
  }, []);
  function chooseInk(v: string) {
    setInk(v);
    try {
      localStorage.setItem("print-ink", v);
    } catch {
      // abaikan
    }
  }

  async function printBluetooth() {
    if (!saleId) return;
    setBtError(undefined);
    setBtBusy(true);
    try {
      const res = await fetch(`/api/receipt/${encodeURIComponent(saleId)}?width=${paper}&density=${ink}`);
      if (!res.ok) throw new Error(await res.text());
      const bytes = new Uint8Array(await res.arrayBuffer());
      let bin = "";
      for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
      // Bila RawBT belum terpasang, Android membuka halamannya di Play Store.
      window.location.href = `intent:base64,${btoa(bin)}#Intent;scheme=rawbt;package=ru.a402d.rawbtprinter;end;`;
    } catch (e) {
      setBtError(e instanceof Error && e.message ? e.message : "Struk gagal dikirim ke printer.");
    } finally {
      setBtBusy(false);
    }
  }

  // Struk penjualan dicetak sebagai gambar hitam-putih selebar titik printer (dari byte ESC/POS yang sama dengan
  // printer Bluetooth): huruf tajam tanpa bayangan. Bila gagal (offline, browser lama), cetak teks seperti biasa.
  async function rasterImage(): Promise<HTMLElement | null> {
    if (!saleId) return null;
    try {
      const res = await fetch(`/api/receipt/${encodeURIComponent(saleId)}?width=${paper}`);
      if (!res.ok) return null;
      const url = escposToImage(new Uint8Array(await res.arrayBuffer()), paper);
      if (!url) return null;
      const box = document.createElement("div");
      box.className = "receipt-raster";
      const img = new Image();
      img.src = url;
      img.alt = "";
      img.style.width = paper === "58" ? "48mm" : "72mm";
      await img.decode().catch(() => undefined);
      box.appendChild(img);
      document.body.appendChild(box);
      return box;
    } catch {
      return null;
    }
  }

  async function print() {
    const style = document.createElement("style");
    style.id = "print-paper-size";
    const box = await rasterImage();
    if (box) {
      style.textContent = `@page { size: ${paper}mm auto; margin: 0 ${paper === "58" ? 5 : 4}mm; }`;
      document.documentElement.dataset.raster = "1";
    } else style.textContent = `@page { size: ${paper}mm auto; margin: 2mm; }`;
    document.head.appendChild(style);
    document.documentElement.dataset.paper = paper;
    const cleanup = () => {
      style.remove();
      box?.remove();
      delete document.documentElement.dataset.raster;
      window.removeEventListener("afterprint", cleanup);
    };
    window.addEventListener("afterprint", cleanup);
    window.print();
  }

  // Ctrl+P / P memakai ukuran kertas yang dipilih (bukan dialog cetak bawaan browser tanpa ukuran kertas).
  useHotkeys({ "Ctrl+P": () => void print(), P: () => void print() }, hotkeys);

  // Halaman tiket antrean langsung membuka dialog cetak.
  const done = useRef(false);
  useEffect(() => {
    if (autoPrint && !done.current) {
      done.current = true;
      setTimeout(() => void print(), 300);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoPrint]);

  return (
    <div className="flex flex-wrap items-center gap-2">
      <label className="text-sm">
        <span className="sr-only">Lebar kertas</span>
        <select
          value={paper}
          onChange={(e) => setPaper(e.target.value as "58" | "80")}
          className="rounded-md border border-line bg-surface px-2 py-2 text-sm"
        >
          <option value="58">Kertas 58 mm</option>
          <option value="80">Kertas 80 mm</option>
        </select>
      </label>
      <Button variant="secondary" onClick={() => void print()} title={hotkeys ? "Ctrl+P" : undefined}>
        {label}
        {hotkeys ? <span className="ml-1.5 hidden rounded border border-current/30 px-1 text-[10px] opacity-70 lg:inline">Ctrl+P</span> : null}
      </Button>
      {saleId && android ? (
        <label className="text-sm">
          <span className="sr-only">Ketebalan tulisan</span>
          <select value={ink} onChange={(e) => chooseInk(e.target.value)} title="Ketebalan tulisan di printer Bluetooth" className="rounded-md border border-line bg-surface px-2 py-2 text-sm">
            <option value="0">Tulisan standar</option>
            <option value="1">Tulisan tipis</option>
            <option value="2">Tulisan lebih tipis</option>
          </select>
        </label>
      ) : null}
      {saleId && android ? (
        <Button variant="secondary" onClick={printBluetooth} disabled={btBusy} title="Cetak ke printer Bluetooth lewat aplikasi RawBT">
          {btBusy ? "Mengirim…" : "Cetak Bluetooth"}
        </Button>
      ) : null}
      {btError ? <span role="alert" className="text-sm text-danger">{btError}</span> : null}
    </div>
  );
}
