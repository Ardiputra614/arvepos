import { escposToImage } from "@/lib/escpos-image";

// Cetak byte ESC/POS dari server (struk, laporan shift) lewat dialog cetak browser sebagai gambar hitam-putih
// selebar titik printer, supaya huruf tajam tanpa bayangan. false = gagal (pemanggil bisa memberi tahu pengguna).
export async function printEscposUrl(url: string, paper: "58" | "80"): Promise<boolean> {
  let box: HTMLDivElement | null = null;
  try {
    const res = await fetch(url);
    if (!res.ok) return false;
    const src = escposToImage(new Uint8Array(await res.arrayBuffer()), paper);
    if (!src) return false;
    box = document.createElement("div");
    box.className = "receipt-raster";
    const img = new Image();
    img.src = src;
    img.alt = "";
    img.style.width = paper === "58" ? "48mm" : "72mm";
    await img.decode().catch(() => undefined);
    box.appendChild(img);
    document.body.appendChild(box);
  } catch {
    box?.remove();
    return false;
  }
  const style = document.createElement("style");
  style.textContent = `@page { size: ${paper}mm auto; margin: 0 ${paper === "58" ? 5 : 4}mm; }`;
  document.head.appendChild(style);
  document.documentElement.dataset.raster = "1";
  const cleanup = () => {
    style.remove();
    box?.remove();
    delete document.documentElement.dataset.raster;
    window.removeEventListener("afterprint", cleanup);
  };
  window.addEventListener("afterprint", cleanup);
  window.print();
  return true;
}

// Kertas pilihan terakhir di browser ini (sama untuk struk dan laporan shift).
export function savedPaper(): "58" | "80" {
  try {
    return localStorage.getItem("print-paper") === "58" ? "58" : "80";
  } catch {
    return "80";
  }
}
export function savePaper(p: "58" | "80") {
  try {
    localStorage.setItem("print-paper", p);
  } catch {
    // abaikan
  }
}
