import type { ImgHTMLAttributes } from "react";

// Pengganti next/image: <img> biasa (gambar sudah diperkecil oleh Cloudinary atau disajikan dari /media).
type Props = Omit<ImgHTMLAttributes<HTMLImageElement>, "src"> & { src: string; fill?: boolean; priority?: boolean; unoptimized?: boolean; sizes?: string; quality?: number };

export default function Image({ fill, priority, unoptimized: _u, quality: _q, style, ...rest }: Props) {
  void _u;
  void _q;
  return (
    <img
      {...rest}
      loading={priority ? "eager" : (rest.loading ?? "lazy")}
      decoding="async"
      style={fill ? { position: "absolute", inset: 0, width: "100%", height: "100%", ...style } : style}
    />
  );
}
