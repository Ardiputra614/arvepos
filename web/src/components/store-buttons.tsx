// Tombol unduh dari Google Play dan App Store. Ikon sederhana buatan sendiri (bukan logo resmi);
// bila ingin memakai lencana resmi, ganti isi tombol dengan gambar lencana dari Google dan Apple.

type Props = { play: string | null; appStore: string | null; apkHref?: string | null; size?: "md" | "lg"; tone?: "dark" | "light" };

function Btn({ href, top, label, icon, size, tone }: { href: string; top: string; label: string; icon: React.ReactNode; size: "md" | "lg"; tone: "dark" | "light" }) {
  const external = href.startsWith("http");
  return (
    <a
      href={href}
      {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}
      className={`inline-flex items-center gap-3 rounded-xl ${size === "lg" ? "px-5 py-3" : "px-4 py-2"} ${tone === "dark" ? "bg-ink text-white hover:bg-ink/90" : "bg-white text-ink ring-1 ring-line hover:ring-ink"}`}
    >
      <span aria-hidden className={size === "lg" ? "size-7" : "size-6"}>{icon}</span>
      <span className="text-left leading-tight">
        <span className="block text-[11px] opacity-80">{top}</span>
        <span className={`block font-bold ${size === "lg" ? "text-lg" : "text-base"}`}>{label}</span>
      </span>
    </a>
  );
}

const svg = (d: string) => (
  <svg viewBox="0 0 24 24" className="size-full" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round">
    <path d={d} />
  </svg>
);
const PLAY_ICON = svg("M6 3.5v17l14-8.5zM6 3.5l9 9M6 20.5l9-8");
const PHONE_ICON = svg("M8 2h8a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zM11 18h2");
const DOWN_ICON = svg("M12 3v12M7 10l5 5 5-5M5 21h14");

export function StoreButtons({ play, appStore, apkHref = null, size = "md", tone = "dark" }: Props) {
  if (!play && !appStore && !apkHref) return null;
  return (
    <div className="flex flex-wrap gap-3">
      {play ? <Btn href={play} top="Unduh di" label="Google Play" icon={PLAY_ICON} size={size} tone={tone} /> : null}
      {appStore ? <Btn href={appStore} top="Unduh di" label="App Store" icon={PHONE_ICON} size={size} tone={tone} /> : null}
      {apkHref ? <Btn href={apkHref} top="Android, langsung" label="Unduh APK" icon={DOWN_ICON} size={size} tone="light" /> : null}
    </div>
  );
}
