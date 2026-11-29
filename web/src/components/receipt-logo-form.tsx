"use client";

import { useActionState, useRef, useState } from "react";
import { saveReceiptLogo } from "@/app/actions/settings";
import { Button } from "@/components/ui";

// Logo struk: gambar diperkecil (lebar maks. 384 titik, tinggi maks. 200) dan diubah ke hitam-putih di browser,
// karena printer termal hanya mencetak titik hitam. Pratinjau = hasil cetak.
const MAX_W = 384;
const MAX_H = 200;

type Logo = { w: number; h: number; raster: string; png: string };

function toLogo(img: HTMLImageElement, targetW: number, threshold: number): Logo {
  let w = Math.min(targetW, img.naturalWidth);
  let h = Math.round((img.naturalHeight * w) / img.naturalWidth);
  if (h > MAX_H) {
    h = MAX_H;
    w = Math.round((img.naturalWidth * h) / img.naturalHeight);
  }
  w = Math.max(8, Math.floor(w / 8) * 8);
  h = Math.max(8, h);
  const c = document.createElement("canvas");
  c.width = w;
  c.height = h;
  const ctx = c.getContext("2d")!;
  ctx.fillStyle = "#fff"; // latar transparan dicetak putih
  ctx.fillRect(0, 0, w, h);
  ctx.drawImage(img, 0, 0, w, h);
  const px = ctx.getImageData(0, 0, w, h);
  const raster = new Uint8Array((w / 8) * h);
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const i = (y * w + x) * 4;
      const lum = 0.299 * px.data[i] + 0.587 * px.data[i + 1] + 0.114 * px.data[i + 2];
      const black = lum < threshold;
      if (black) raster[y * (w / 8) + (x >> 3)] |= 0x80 >> (x & 7);
      const v = black ? 0 : 255;
      px.data[i] = px.data[i + 1] = px.data[i + 2] = v;
      px.data[i + 3] = 255;
    }
  }
  ctx.putImageData(px, 0, 0);
  let bin = "";
  for (const b of raster) bin += String.fromCharCode(b);
  return { w, h, raster: btoa(bin), png: c.toDataURL("image/png") };
}

export function ReceiptLogoForm({ current, allowed }: { current: string | null; allowed: boolean }) {
  const [state, action, pending] = useActionState(saveReceiptLogo, undefined);
  const [logo, setLogo] = useState<Logo | null>(null);
  const [size, setSize] = useState(200);
  const [threshold, setThreshold] = useState(160);
  const img = useRef<HTMLImageElement | null>(null);

  const redraw = (s = size, t = threshold) => {
    if (img.current) setLogo(toLogo(img.current, s, t));
  };
  const pick = (f: File | undefined) => {
    if (!f) return;
    const url = URL.createObjectURL(f);
    const el = new Image();
    el.onload = () => {
      img.current = el;
      redraw();
      URL.revokeObjectURL(url);
    };
    el.src = url;
  };

  if (!allowed) {
    return <p className="text-sm text-muted">Logo di struk tersedia untuk paket berbayar (Basic, Pro, Bisnis). Naikkan paket di bagian Langganan.</p>;
  }
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-start gap-4">
        <div className="grid min-h-24 w-48 place-items-center rounded-lg border border-dashed border-line bg-white p-2">
          {logo ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={logo.png} alt="Pratinjau logo struk" className="max-h-28 max-w-full" />
          ) : current ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={current} alt="Logo struk sekarang" className="max-h-28 max-w-full" />
          ) : (
            <span className="text-xs text-muted">Belum ada logo</span>
          )}
        </div>
        <div className="space-y-2 text-sm">
          <input type="file" accept="image/png,image/jpeg,image/webp" onChange={(e) => pick(e.target.files?.[0])} aria-label="Pilih gambar logo" />
          {logo ? (
            <>
              <label className="block">
                Lebar di struk: <b>{size} titik</b>
                <input type="range" min={96} max={MAX_W} step={8} value={size} onChange={(e) => { const v = Number(e.target.value); setSize(v); redraw(v, threshold); }} className="block w-56" />
              </label>
              <label className="block">
                Ketebalan hitam
                <input type="range" min={60} max={230} value={threshold} onChange={(e) => { const v = Number(e.target.value); setThreshold(v); redraw(size, v); }} className="block w-56" />
              </label>
            </>
          ) : null}
          <p className="text-xs text-muted">Printer struk hanya mencetak hitam. Pakai logo kontras di latar putih/transparan. Pratinjau di samping = hasil cetak.</p>
        </div>
      </div>
      <form action={action} className="flex flex-wrap items-center gap-2">
        <input type="hidden" name="logo" value={logo ? JSON.stringify(logo) : ""} />
        <Button type="submit" disabled={!logo || pending}>{pending ? "Menyimpan…" : "Simpan logo"}</Button>
        {current ? (
          <Button type="submit" name="remove" value="1" variant="secondary" disabled={pending}>Hapus logo</Button>
        ) : null}
        {state?.error ? <span role="alert" className="text-sm text-danger">{state.error}</span> : null}
        {state?.ok ? <span role="status" className="text-sm text-brand">{state.ok}</span> : null}
      </form>
    </div>
  );
}
