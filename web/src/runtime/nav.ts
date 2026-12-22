// Penghubung kecil antara modul biasa (aksi, shim next/navigation) dan router React.
type Navigate = (to: string, opts?: { replace?: boolean }) => void;
let navigateFn: Navigate = (to) => window.location.assign(to);

export function setNavigate(fn: Navigate) {
  navigateFn = fn;
}

export function navigate(to: string, opts?: { replace?: boolean }) {
  // Alamat luar (mis. halaman pembayaran) dibuka langsung oleh browser. /bayar/ dibuat server, bukan router React.
  if (to.startsWith(window.location.origin + "/bayar/") || (/^https?:\/\//i.test(to) && !to.startsWith(window.location.origin))) {
    window.location.assign(to);
    return;
  }
  navigateFn(to.startsWith(window.location.origin) ? to.slice(window.location.origin.length) : to, opts);
}

/** Muat ulang data halaman yang sedang tampil (padanan router.refresh / revalidatePath). */
export function refreshData() {
  window.dispatchEvent(new Event("pos:refresh"));
}
