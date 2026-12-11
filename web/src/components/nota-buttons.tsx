"use client";

import { useEffect, useState } from "react";
import { Button } from "@/components/ui";
import { describePrinter, isWindows, pickPrinter, rememberedPrinter, sendUsb, usbId, usbSupported, type PrinterInfo } from "@/lib/usb-print";
import { helperPrint, helperStatus, savePrinter, savedPrinter, type HelperStatus } from "@/lib/win-print";

type Doc = "nota" | "surat-jalan";

// Nota besar (continuous form 9,5 x 5,5 inci, rangkap) dan surat jalan, plus cetak USB langsung tanpa driver.
export function NotaButtons({ saleId }: { saleId: string }) {
  const [busy, setBusy] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string }>();
  const [info, setInfo] = useState<PrinterInfo>();
  const base = `/api/receipt/${encodeURIComponent(saleId)}`;
  // Windows: lewat program bantu "ARVEPoS Cetak" (browser tidak bisa mengirim langsung ke printer USB di Windows).
  const [win, setWin] = useState(false);
  const [helper, setHelper] = useState<HelperStatus | null>();
  const [strukPrinter, setStrukPrinter] = useState("");
  const [notaPrinter, setNotaPrinter] = useState("");
  const [open, setOpen] = useState(false);

  async function checkHelper() {
    const st = await helperStatus();
    setHelper(st);
    if (st) {
      const pick = (kind: "struk" | "nota") => {
        const saved = savedPrinter(kind);
        return st.printers.includes(saved) ? saved : st.printers.includes(st.default) ? st.default : (st.printers[0] ?? "");
      };
      setStrukPrinter(pick("struk"));
      setNotaPrinter(pick("nota"));
    }
  }
  useEffect(() => {
    setWin(isWindows());
  }, []);
  useEffect(() => {
    if (win && open && helper === undefined) void checkHelper();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [win, open]);

  async function viaHelper(kind: Doc | "struk") {
    setMsg(undefined);
    setBusy("w-" + kind);
    try {
      const printer = kind === "struk" ? strukPrinter : notaPrinter;
      if (!printer) throw new Error("Pilih printernya dulu.");
      const res = await fetch(kind === "struk" ? `${base}?width=80` : `${base}?doc=${kind}`);
      if (!res.ok) throw new Error("Data cetak gagal diambil dari server.");
      await helperPrint(printer, kind === "struk" ? "Struk" : kind === "nota" ? "Nota" : "Surat jalan", new Uint8Array(await res.arrayBuffer()));
      setMsg({ ok: true, text: `Terkirim ke ${printer}.` });
    } catch (e) {
      setMsg({ ok: false, text: e instanceof Error && e.message ? e.message : "Gagal mencetak." });
    } finally {
      setBusy("");
    }
  }

  // Dialog cetak browser: halaman nota dimuat di iframe tersembunyi, tiap halaman = satu lembar 9,5 x 5,5 inci.
  function printDialog(doc: Doc) {
    setMsg(undefined);
    document.getElementById("nota-frame")?.remove();
    const f = document.createElement("iframe");
    f.id = "nota-frame";
    f.style.cssText = "position:fixed;right:0;bottom:0;width:0;height:0;border:0;visibility:hidden";
    f.onload = () => {
      try {
        f.contentWindow?.focus();
        f.contentWindow?.print();
      } catch {
        window.open(f.src, "_blank", "noopener");
      }
    };
    f.src = `${base}?doc=${doc}&as=html`;
    document.body.appendChild(f);
  }

  async function usb(kind: Doc | "struk") {
    setMsg(undefined);
    setBusy(kind);
    try {
      const device = (await rememberedPrinter()) ?? (await pickPrinter());
      setInfo(describePrinter(device));
      const res = await fetch(kind === "struk" ? `${base}?width=80` : `${base}?doc=${kind}`);
      if (!res.ok) throw new Error("Data cetak gagal diambil dari server.");
      await sendUsb(device, new Uint8Array(await res.arrayBuffer()));
      setMsg({ ok: true, text: "Terkirim ke printer." });
    } catch (e) {
      const name = (e as { name?: string })?.name;
      if (name !== "NotFoundError") setMsg({ ok: false, text: e instanceof Error && e.message ? e.message : "Gagal mencetak lewat USB." });
    } finally {
      setBusy("");
    }
  }

  async function detect() {
    setMsg(undefined);
    try {
      setInfo(describePrinter(await pickPrinter()));
    } catch (e) {
      const name = (e as { name?: string })?.name;
      if (name === "NotFoundError") setMsg({ ok: false, text: "Tidak ada printer dipilih. Pastikan kabel USB terpasang dan printer menyala." });
      else setMsg({ ok: false, text: e instanceof Error && e.message ? e.message : "Printer tidak bisa dibaca." });
    }
  }

  const canUsb = usbSupported();
  return (
    <details className="mb-4 max-w-3xl rounded-md border border-line bg-surface p-3 text-sm" onToggle={(e) => setOpen((e.currentTarget as HTMLDetailsElement).open)}>
      <summary className="cursor-pointer font-medium">Nota besar, surat jalan, dan printer USB</summary>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button variant="secondary" onClick={() => printDialog("nota")}>Nota besar</Button>
        <Button variant="secondary" onClick={() => printDialog("surat-jalan")}>Surat jalan</Button>
        <a href={`${base}?doc=nota&as=html`} target="_blank" rel="noreferrer" className="rounded-md border border-line px-3 py-2 text-sm font-medium hover:bg-paper">Lihat nota</a>
      </div>
      <p className="mt-2 text-xs text-muted">Kertas sambung 9,5 × 5,5 inci (setengah folio, bisa rangkap NCR), 12 barang per lembar. Di dialog cetak pilih ukuran kertas itu dan margin &quot;Tidak ada&quot;.</p>
      {win ? (
        <div className="mt-3 border-t border-line pt-3" data-testid="win-print">
          <p className="mb-2 font-medium">Windows: cetak lewat ARVEPoS Cetak (tanpa driver pabrikan)</p>
          {helper ? (
            <div className="space-y-2">
              <div className="grid gap-2 sm:grid-cols-2">
                <label>
                  <span className="mb-1 block">Printer struk (termal)</span>
                  <select aria-label="Printer struk" value={strukPrinter} onChange={(e) => { setStrukPrinter(e.target.value); savePrinter("struk", e.target.value); }} className="w-full rounded-md border border-line bg-surface px-2 py-2">
                    {helper.printers.map((n) => <option key={n} value={n}>{n}</option>)}
                  </select>
                </label>
                <label>
                  <span className="mb-1 block">Printer nota besar (dot matrix)</span>
                  <select aria-label="Printer nota besar" value={notaPrinter} onChange={(e) => { setNotaPrinter(e.target.value); savePrinter("nota", e.target.value); }} className="w-full rounded-md border border-line bg-surface px-2 py-2">
                    {helper.printers.map((n) => <option key={n} value={n}>{n}</option>)}
                  </select>
                </label>
              </div>
              {helper.printers.length === 0 ? <p className="text-danger">Belum ada printer terpasang di Windows. Pasang dulu dengan driver bawaan &quot;Generic / Text Only&quot; (lihat panduan).</p> : null}
              <div className="flex flex-wrap gap-2">
                <Button variant="secondary" disabled={!!busy || !strukPrinter} onClick={() => void viaHelper("struk")}>{busy === "w-struk" ? "Mengirim…" : "Cetak struk"}</Button>
                <Button variant="secondary" disabled={!!busy || !notaPrinter} onClick={() => void viaHelper("nota")}>{busy === "w-nota" ? "Mengirim…" : "Cetak nota besar"}</Button>
                <Button variant="secondary" disabled={!!busy || !notaPrinter} onClick={() => void viaHelper("surat-jalan")}>{busy === "w-surat-jalan" ? "Mengirim…" : "Cetak surat jalan"}</Button>
              </div>
            </div>
          ) : helper === null ? (
            <div className="space-y-2">
              <p>Program <b>ARVEPoS Cetak</b> belum berjalan di komputer ini.</p>
              <ol className="list-decimal space-y-0.5 pl-5">
                <li><a className="font-semibold underline" href="/unduh/cetak-windows">Unduh arvepos-cetak.exe</a>, lalu jalankan (biarkan jendelanya terbuka).</li>
                <li>Pasang printer di Windows dengan driver bawaan &quot;Generic / Text Only&quot; (tanpa unduh driver).</li>
                <li>Kalau browser bertanya izin mengakses perangkat di jaringan lokal, pilih Izinkan.</li>
              </ol>
              <Button variant="secondary" onClick={() => void checkHelper()}>Cek lagi</Button>
            </div>
          ) : (
            <p className="text-muted">Memeriksa ARVEPoS Cetak…</p>
          )}
        </div>
      ) : null}
      <div className="mt-3 border-t border-line pt-3">
        <p className="mb-2 font-medium">Cetak USB langsung (tanpa driver)</p>
        {canUsb ? (
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" disabled={!!busy} onClick={() => void usb("struk")}>{busy === "struk" ? "Mengirim…" : "USB: struk"}</Button>
            <Button variant="secondary" disabled={!!busy} onClick={() => void usb("nota")}>{busy === "nota" ? "Mengirim…" : "USB: nota besar"}</Button>
            <Button variant="secondary" disabled={!!busy} onClick={() => void usb("surat-jalan")}>{busy === "surat-jalan" ? "Mengirim…" : "USB: surat jalan"}</Button>
            <Button variant="secondary" disabled={!!busy} onClick={() => void detect()}>Kenali printer</Button>
          </div>
        ) : (
          <p className="text-muted">Browser ini tidak mendukung USB langsung. Pakai Chrome atau Edge, atau cetak lewat tombol di atas.</p>
        )}
        {info ? (
          <div className="mt-3 rounded-md bg-paper p-3" role="status">
            <p className="font-semibold">{info.vendor} · {info.name} <span className="font-normal text-muted">(USB {usbId(info)})</span></p>
            <ul className="mt-1 list-disc space-y-0.5 pl-5">
              {info.advice.map((a) => <li key={a}>{a}</li>)}
            </ul>
          </div>
        ) : null}
        {msg ? <p role={msg.ok ? "status" : "alert"} className={`mt-2 ${msg.ok ? "text-brand" : "text-danger"}`}>{msg.text}</p> : null}
      </div>
    </details>
  );
}
