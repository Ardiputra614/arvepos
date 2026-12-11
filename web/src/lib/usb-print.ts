// Cetak langsung ke printer USB dari browser (WebUSB), tanpa driver pabrikan.
// Jalan di Chrome/Edge: Android (kabel OTG), ChromeOS, macOS, Linux. Di Windows browser tidak bisa mengambil alih
// printer yang sudah dipegang driver Windows; di sana pakai dialog cetak dengan driver bawaan "Generic / Text Only".
/* eslint-disable @typescript-eslint/no-explicit-any */

export type PrinterInfo = {
  vendorId: number;
  productId: number;
  vendor: string;
  name: string;
  kind: "thermal" | "dotmatrix" | "page" | "label" | "unknown";
  advice: string[];
};

const VENDORS: Record<number, [string, PrinterInfo["kind"]]> = {
  0x04b8: ["Epson", "unknown"],
  0x0519: ["Star Micronics", "thermal"],
  0x1504: ["Bixolon", "thermal"],
  0x1d90: ["Citizen", "thermal"],
  0x0dd4: ["Custom", "thermal"],
  0x154f: ["SNBC", "thermal"],
  0x0483: ["Printer kasir (chip STMicro, mis. Xprinter)", "thermal"],
  0x0416: ["Printer kasir (chip Winbond, mis. POS-58)", "thermal"],
  0x0fe6: ["Printer kasir (chip ICS, mis. POS-58/Rongta)", "thermal"],
  0x28e9: ["Printer kasir (chip GigaDevice, mis. POS-80)", "thermal"],
  0x1fc9: ["Printer kasir (chip NXP)", "thermal"],
  0x0a5f: ["Zebra", "label"],
  0x04f9: ["Brother", "page"],
  0x03f0: ["HP", "page"],
  0x04a9: ["Canon", "page"],
};

export const usbSupported = () => typeof navigator !== "undefined" && "usb" in navigator;
export const isWindows = () => typeof navigator !== "undefined" && /Windows/i.test(navigator.userAgent);

type Os = "windows" | "android" | "chromeos" | "mac" | "linux" | "lain";
export function osName(): Os {
  const ua = typeof navigator !== "undefined" ? navigator.userAgent : "";
  if (/Windows/i.test(ua)) return "windows";
  if (/Android/i.test(ua)) return "android";
  if (/CrOS/i.test(ua)) return "chromeos";
  if (/Macintosh|Mac OS X/i.test(ua)) return "mac";
  if (/Linux/i.test(ua)) return "linux";
  return "lain";
}

/** Pesan bila printer sedang dipegang pihak lain (claimInterface / open gagal), sesuai sistem operasi. */
export function busyMessage(): string {
  switch (osName()) {
    case "windows":
      return "Windows memegang printer ini lewat drivernya, jadi browser tidak bisa mengirim langsung. Pakai bagian \"Windows: ARVEPoS Cetak\" di atas, atau tombol Cetak biasa.";
    case "android":
      return "Printer sedang dipakai aplikasi lain di HP ini (misalnya aplikasi ARVEPoS, RawBT, atau aplikasi printer lain). Tutup aplikasi itu sampai benar-benar keluar, cabut lalu pasang lagi kabel OTG, lalu coba lagi. Bila aplikasi ARVEPoS terpasang, lebih mudah cetak dari aplikasinya.";
    case "chromeos":
      return "Chromebook sudah memasang printer ini sebagai printer sistem. Buka Setelan > Printer, hapus printer ini, cabut lalu pasang lagi kabel USB, lalu coba lagi. Atau pakai tombol Cetak biasa.";
    case "mac":
      return "macOS sudah memasang printer ini. Buka Pengaturan Sistem > Printer & Pemindai, hapus printer ini, cabut lalu pasang lagi kabel USB, lalu coba lagi. Atau pakai tombol Cetak biasa.";
    case "linux":
      return "Linux memegang printer ini lewat driver usblp. Jalankan sekali di Terminal: sudo modprobe -r usblp (agar permanen: echo blacklist usblp | sudo tee /etc/modprobe.d/no-usblp.conf), cabut lalu pasang lagi kabel USB, lalu coba lagi. Atau pasang printer di Pengaturan Printer dan pakai tombol Cetak biasa.";
    default:
      return "Printer sedang dipakai program lain. Tutup program itu, cabut lalu pasang lagi kabel USB, lalu coba lagi.";
  }
}

export function describePrinter(d: { vendorId: number; productId: number; manufacturerName?: string | null; productName?: string | null }): PrinterInfo {
  const known = VENDORS[d.vendorId];
  const name = (d.productName ?? "").trim() || "Printer USB";
  let vendor = (d.manufacturerName ?? "").trim() || known?.[0] || "Tidak dikenal";
  if (known && !/[a-z]/i.test(vendor)) vendor = known[0];
  let kind: PrinterInfo["kind"] = known?.[1] ?? "unknown";
  const text = `${vendor} ${name}`;
  if (/\b(LX|LQ|FX|PLQ|DFX)[- ]?\d/i.test(text) || /dot ?matrix|impact/i.test(text)) kind = "dotmatrix";
  else if (/\bTM[- ]?[A-Z]?\d|POS[- ]?(58|80)|thermal|receipt|struk/i.test(text)) kind = "thermal";
  else if (/laser|ink|deskjet|pixma|ecotank|\bL\d{3,4}\b/i.test(text)) kind = "page";
  const win = isWindows();
  const advice: string[] = [];
  if (kind === "thermal") {
    advice.push("Jenis: printer struk termal (ESC/POS). Cocok untuk struk 58/80 mm.");
    advice.push(win ? "Di Windows: pasang sebagai printer dengan driver bawaan \"Generic / Text Only\" (tanpa unduh), lalu cetak lewat bagian \"Windows: ARVEPoS Cetak\" di halaman nota." : "Pakai tombol \"USB: struk\". Tidak perlu driver. Bila muncul pesan printer sedang dipakai, ikuti petunjuk di pesan itu.");
  } else if (kind === "dotmatrix") {
    advice.push("Jenis: printer dot matrix (ESC/P). Cocok untuk nota besar rangkap dan surat jalan.");
    advice.push(win ? "Di Windows: pasang dengan driver bawaan \"Generic / Text Only\" (tanpa unduh), lalu cetak lewat bagian \"Windows: ARVEPoS Cetak\" di halaman nota." : "Pakai tombol \"USB: nota besar\" atau \"USB: surat jalan\". Tidak perlu driver.");
  } else if (kind === "page") {
    advice.push("Jenis: printer inkjet/laser. Tidak bisa dikirimi data mentah; perlu driver dari sistem (Windows biasanya memasang sendiri saat dicolok).");
    advice.push("Pakai tombol Nota besar atau Cetak struk lewat dialog cetak browser.");
  } else if (kind === "label") {
    advice.push("Jenis: printer label. Belum didukung untuk struk atau nota.");
  } else {
    advice.push("Jenis belum dikenali dari nama perangkat.");
    advice.push(win ? "Coba pasang dengan driver bawaan Windows \"Generic / Text Only\", lalu coba cetak lewat \"Windows: ARVEPoS Cetak\"." : "Coba tombol \"USB: struk\" (printer kecil) atau \"USB: nota besar\" (dot matrix). Kalau keluar huruf acak, printer ini butuh driver pabrikan.");
  }
  return { vendorId: d.vendorId, productId: d.productId, vendor, name, kind, advice };
}

const hex = (n: number) => n.toString(16).padStart(4, "0");
export const usbId = (p: { vendorId: number; productId: number }) => `${hex(p.vendorId)}:${hex(p.productId)}`;

/** Minta pengguna memilih printer USB (harus dipanggil dari klik). */
export async function pickPrinter(): Promise<any> {
  const usb = (navigator as any).usb;
  if (!usb) throw new Error("Browser ini tidak mendukung USB langsung. Pakai Chrome atau Edge.");
  return usb.requestDevice({ filters: [{ classCode: 7 }] });
}

/** Printer yang pernah diizinkan di browser ini (tanpa dialog), atau null. */
export async function rememberedPrinter(): Promise<any | null> {
  try {
    const list = await (navigator as any).usb?.getDevices?.();
    return list?.[0] ?? null;
  } catch {
    return null;
  }
}

export async function sendUsb(device: any, data: Uint8Array): Promise<void> {
  try {
    await device.open();
  } catch {
    throw new Error(isWindows() ? busyMessage() : "Printer tidak bisa dibuka. Cabut lalu pasang lagi kabel USB, lalu coba lagi. " + busyMessage());
  }
  try {
    if (!device.configuration) await device.selectConfiguration(1);
    let target: { iface: number; alt: number; ep: number } | null = null;
    for (const iface of device.configuration.interfaces) {
      for (const alt of iface.alternates) {
        if (alt.interfaceClass !== 7) continue;
        const out = alt.endpoints.find((e: any) => e.direction === "out" && e.type === "bulk");
        if (out && !target) target = { iface: iface.interfaceNumber, alt: alt.alternateSetting, ep: out.endpointNumber };
      }
    }
    if (!target) throw new Error("Perangkat ini tidak punya saluran cetak USB.");
    try {
      await device.claimInterface(target.iface);
    } catch {
      throw new Error(busyMessage());
    }
    if (target.alt) await device.selectAlternateInterface(target.iface, target.alt);
    for (let i = 0; i < data.length; i += 4096) {
      const r = await device.transferOut(target.ep, data.slice(i, i + 4096));
      if (r.status !== "ok") throw new Error("Printer menolak data (" + r.status + "). Cek kertas dan tutup printer.");
    }
    await device.releaseInterface(target.iface).catch(() => undefined);
  } finally {
    await device.close().catch(() => undefined);
  }
}
