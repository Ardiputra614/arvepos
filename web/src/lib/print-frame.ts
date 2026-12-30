/** Cetak halaman lewat iframe tersembunyi, supaya layar tidak berpindah. Bila gagal, dibuka di tab baru. */
export function printFrame(src: string) {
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
  f.src = src;
  document.body.appendChild(f);
}
