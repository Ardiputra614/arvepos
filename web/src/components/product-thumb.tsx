import { cldImage } from "@/lib/cld-image";

// Gambar produk. Gambar Cloudinary diminta dalam ukuran kecil (format dan kualitas otomatis), jadi layar
// kasir tidak memuat file asli yang bisa berukuran megabyte. Gambar dari server sendiri dipakai apa adanya.
export function ProductThumb({ src, className, width = 400 }: { src: string; className?: string; width?: number }) {
  // eslint-disable-next-line @next/next/no-img-element
  return <img src={cldImage(src, width)} alt="" loading="lazy" decoding="async" className={className} />;
}
