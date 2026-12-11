import type { ThemeId } from "@/lib/landing-content";

// Tema halaman utama. Tema hanya mengatur tampilan (warna dan gaya hero); isi tetap dari database.
// Menambah tema baru:
// 1. Tambahkan id dan nama di THEMES (lib/landing-content.ts), supaya muncul di editor.
// 2. Tambahkan token warnanya di sini. Untuk desain yang benar-benar berbeda, buat komponen
//    halaman sendiri yang membaca LandingContent yang sama, lalu pilih komponennya di app/page.tsx.
export type ThemeTokens = {
  bg: string;
  surface: string;
  ink: string;
  muted: string;
  line: string;
  accent: string;
  tag: string;
  /** Latar bagian ajakan daftar di bawah. */
  band: string;
  /** Hero: struk berdiri sendiri, atau struk di atas panel berwarna. */
  hero: "plain" | "panel";
};

export const THEME_TOKENS: Record<ThemeId, ThemeTokens> = {
  segar: {
    bg: "#f2f5fa",
    surface: "#ffffff",
    ink: "#0b1a2e",
    muted: "#5b6577",
    line: "#d8dee8",
    accent: "#0b223d",
    tag: "#f6c928",
    band: "#0b223d",
    hero: "panel",
  },
  malam: {
    bg: "#071629",
    surface: "#0b223d",
    ink: "#eaf1fb",
    muted: "#9fb2cc",
    line: "#1d3a5f",
    accent: "#f6c928",
    tag: "#f6c928",
    band: "#0b223d",
    hero: "plain",
  },
};

// Warna teks di atas warna aksen: gelap untuk aksen terang, putih untuk aksen gelap.
export function inkOn(hex: string): string {
  const n = Number.parseInt(hex.slice(1), 16);
  const [r, g, b] = [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;
  return lum > 0.4 ? "#0b1a2e" : "#ffffff";
}

export function themeStyle(theme: ThemeId, accentOverride: string): React.CSSProperties {
  const t = THEME_TOKENS[theme] ?? THEME_TOKENS.segar;
  const accent = accentOverride || t.accent;
  const band = theme === "segar" && accentOverride ? accentOverride : t.band;
  return {
    "--lp-bg": t.bg,
    "--lp-surface": t.surface,
    "--lp-ink": t.ink,
    "--lp-muted": t.muted,
    "--lp-line": t.line,
    "--lp-accent": accent,
    "--lp-accent-ink": inkOn(accent),
    "--lp-tag": t.tag,
    "--lp-band": band,
    "--lp-band-ink": inkOn(band),
    // Label harga di kartu Pro (berlatar aksen): jika aksen terang, label dibuat gelap supaya tetap terbaca.
    "--lp-protag-bg": inkOn(accent) === "#ffffff" ? t.tag : "#0f1b17",
    "--lp-protag-ink": inkOn(accent) === "#ffffff" ? "#0f1b17" : t.tag,
  } as React.CSSProperties;
}
