// Varian gambar Cloudinary yang diperkecil (sama dengan cldImage di lib/landing versi Next).
export function cldImage(url: string, width: number): string {
  const marker = "/image/upload/";
  const i = url.indexOf(marker);
  if (i < 0) return url;
  return `${url.slice(0, i + marker.length)}f_auto,q_auto,c_limit,w_${width}/${url.slice(i + marker.length)}`;
}
