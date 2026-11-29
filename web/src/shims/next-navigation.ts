import { useMemo } from "react";
import { useLocation, useNavigate, useParams as useRouterParams } from "react-router";
import { refreshData } from "@/runtime/nav";

// Pengganti next/navigation untuk komponen klien yang dipakai ulang dari versi Next.js.
export function useRouter() {
  const nav = useNavigate();
  return useMemo(
    () => ({
      push: (to: string) => void nav(to),
      replace: (to: string) => void nav(to, { replace: true }),
      back: () => void nav(-1),
      forward: () => void nav(1),
      refresh: () => refreshData(),
      prefetch: () => undefined,
    }),
    [nav],
  );
}

export function usePathname(): string {
  return useLocation().pathname;
}

export function useSearchParams(): URLSearchParams {
  const { search } = useLocation();
  return useMemo(() => new URLSearchParams(search), [search]);
}

export function useParams<T extends Record<string, string>>(): T {
  return useRouterParams() as T;
}

export class RedirectSignal extends Error {
  constructor(public url: string) {
    super("redirect " + url);
  }
}
export function redirect(url: string): never {
  throw new RedirectSignal(url);
}
export function notFound(): never {
  throw new RedirectSignal("/404");
}
