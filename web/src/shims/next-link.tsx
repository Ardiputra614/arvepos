import { forwardRef, type AnchorHTMLAttributes } from "react";
import { Link as RouterLink } from "react-router";
import { prefetchHref } from "@/runtime/prefetch";

// Pengganti next/link: tautan dalam aplikasi lewat router, tautan luar dan berkas (CSV, APK) lewat <a> biasa.
type Props = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href"> & { href: string | { pathname?: string; query?: Record<string, string> }; prefetch?: boolean; replace?: boolean; scroll?: boolean };

const DOCUMENT = /^(\/api\/|\/unduh\/android|\/media\/|\/robots\.txt|\/sitemap\.xml)/;

const Link = forwardRef<HTMLAnchorElement, Props>(function Link({ href, prefetch: _p, replace, scroll: _s, ...rest }, ref) {
  void _p;
  void _s;
  const to = typeof href === "string" ? href : `${href.pathname ?? ""}${href.query ? `?${new URLSearchParams(href.query)}` : ""}`;
  if (/^(https?:|mailto:|tel:|#)/.test(to) || DOCUMENT.test(to) || rest.target === "_blank" || rest.download !== undefined) {
    return <a ref={ref} href={to} {...rest} />;
  }
  // Kode dan data halaman tujuan dimuat sejak tautan disorot/disentuh, jadi saat diklik halaman langsung tampil.
  const warm = () => prefetchHref(to);
  return (
    <RouterLink
      ref={ref}
      to={to}
      replace={replace}
      {...rest}
      onMouseEnter={(e) => {
        warm();
        rest.onMouseEnter?.(e);
      }}
      onFocus={(e) => {
        warm();
        rest.onFocus?.(e);
      }}
      onTouchStart={(e) => {
        warm();
        rest.onTouchStart?.(e);
      }}
    />
  );
});

export default Link;
