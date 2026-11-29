import { useSearchParams } from "react-router";
import { useQr } from "@/runtime/qr";
import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import { StoreButtons } from "@/components/store-buttons";
import { formatDateTime } from "@/lib/format";
import { BrandLogo } from "@/components/brand-logo";

const mb = (n: number) =>
  `${(n / 1024 / 1024).toFixed(1).replace(".", ",")} MB`;

const STEPS = [
  "Tekan Unduh di HP Android, atau scan QR dari komputer.",
  'Buka file yang terunduh. Jika muncul peringatan, izinkan "Instal aplikasi tidak dikenal" untuk browser/Files.',
  "Tekan Instal, lalu buka aplikasinya.",
  "Isi alamat server (alamat situs ini), lalu masuk dengan email dan password akunmu.",
];

// /unduh?produk=antrean dipakai halaman promosi antrean: teksnya tentang antrean, bukan kasir.
const COPY = {
  pos: {
    title: (brand: string) => `${brand} di HP dan tablet`,
    lead: "Kasir tetap jalan walau internet mati, cetak struk dan nomor antrean ke printer Bluetooth, scan barcode dengan kamera, dan pantau dashboard dari mana saja.",
  },
  antrean: {
    title: (brand: string) => `Antrean ${brand} di HP dan tablet`,
    lead: "Panggil nomor berikutnya dari HP petugas di loket, ambilkan nomor untuk pengunjung, cetak tiket antrean ke printer Bluetooth, dan pantau jumlah yang menunggu dari mana saja. Antrean memakai internet supaya kios, loket, dan layar TV selalu sama.",
  },
};

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function DownloadPage() {
  const [params] = useSearchParams();
  return (
    <WithPage<any> name="unduh">
      {(data) => <DownloadView data={data} params={params} />}
    </WithPage>
  );
}

function DownloadView({
  data,
  params,
}: {
  data: any;
  params: URLSearchParams;
}) {
  useTitle(`Unduh aplikasi · ${data.brand.name}`);
  {
    const copy = params.get("produk") === "antrean" ? COPY.antrean : COPY.pos;
    const brand = data.brand;
    const d = data.android;
    const stores = data.stores;
    const base = data.base;
    const anything = Boolean(d || stores.play || stores.appStore);
    const qrUrl = anything
      ? `${base}/unduh${copy === COPY.antrean ? "?produk=antrean" : ""}`
      : null;
    const qr = useQr(qrUrl, {
      margin: 1,
      width: 200,
      color: { dark: "#0f1b17", light: "#ffffff" },
    });
    const host = base.replace(/^https?:\/\//, "");

    return (
      <main className="min-h-screen bg-paper text-ink">
        <header className="mx-auto flex max-w-5xl items-center justify-between px-4 py-5">
          <Link href="/" aria-label={brand.name}>
            <BrandLogo name={brand.name} logoUrl={brand.logoUrl} size="sm" />
          </Link>
          <Link
            href="/login"
            className="rounded-lg px-3 py-2 text-sm font-semibold hover:bg-surface"
          >
            Masuk lewat web
          </Link>
        </header>

        <section className="mx-auto grid max-w-5xl gap-8 px-4 pb-16 pt-4 lg:grid-cols-[1.2fr_1fr] lg:items-start">
          <div>
            <p className="inline-flex rounded-full bg-brand-soft px-3 py-1 text-xs font-bold uppercase tracking-wider text-brand">
              Aplikasi HP
            </p>
            <h1 className="mt-3 text-4xl font-black leading-tight tracking-tight sm:text-5xl">
              {copy.title(brand.name)}
            </h1>
            <p className="mt-4 max-w-xl text-lg text-muted">{copy.lead}</p>

            {stores.play || stores.appStore ? (
              <div className="mt-7">
                <StoreButtons
                  play={stores.play}
                  appStore={stores.appStore}
                  size="lg"
                />
                {d ? (
                  <p className="mt-4 text-sm text-muted">
                    HP Android tanpa Google Play? Unduh APK langsung di bawah.
                  </p>
                ) : null}
              </div>
            ) : null}

            {d ? (
              <div className="mt-7 flex flex-wrap items-center gap-4">
                <a
                  href={d.href}
                  className="inline-flex items-center gap-3 rounded-2xl bg-brand px-7 py-4 text-lg font-bold text-brand-ink shadow-lg shadow-brand/30"
                  download
                >
                  <svg
                    viewBox="0 0 24 24"
                    className="size-6"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth={2}
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    aria-hidden
                  >
                    <path d="M12 3v12M7 10l5 5 5-5M5 21h14" />
                  </svg>
                  Unduh APK{d.version ? ` ${d.version}` : ""}
                </a>
                <p className="text-sm text-muted">
                  Android 7.0 ke atas
                  {d.sizeBytes ? ` · ${mb(d.sizeBytes)}` : ""}
                  {d.updatedAt ? (
                    <>
                      <br />
                      Diperbarui {formatDateTime(d.updatedAt)}
                    </>
                  ) : null}
                </p>
              </div>
            ) : anything ? null : (
              <div className="mt-7 rounded-2xl border border-dashed border-line bg-surface p-5">
                <p className="font-bold">Aplikasi HP segera tersedia</p>
                <p className="text-sm text-muted">
                  Sementara itu, semua fitur bisa dipakai lewat browser di HP:
                  buka {host} dan masuk.
                </p>
              </div>
            )}

            {d ? <h2 className="mt-10 font-bold">Cara pasang APK</h2> : null}
            <ol className={`space-y-3 ${d ? "mt-3" : "mt-10"}`}>
              {(d ? STEPS : STEPS.slice(3)).map((s, i, all) => (
                <li key={s} className="flex gap-3">
                  <span className="grid size-7 shrink-0 place-items-center rounded-full bg-ink text-sm font-bold text-surface">
                    {i + 1}
                  </span>
                  <span className="pt-0.5">
                    {i === all.length - 1 ? (
                      <>
                        {d ? "" : "Setelah terpasang, buka aplikasinya. "}Isi
                        alamat server <b className="font-mono">{host}</b>, lalu
                        masuk dengan email dan password akunmu.
                      </>
                    ) : (
                      s
                    )}
                  </span>
                </li>
              ))}
            </ol>
          </div>

          <aside className="space-y-4">
            {qr ? (
              <div className="rounded-3xl border border-line bg-surface p-6 text-center shadow-sm">
                <p className="font-bold">Scan dari HP</p>
                <p className="mb-3 text-sm text-muted">
                  Buka kamera HP, arahkan ke QR ini.
                </p>
                <div
                  className="mx-auto w-[200px]"
                  dangerouslySetInnerHTML={{ __html: qr }}
                  data-qr
                />
              </div>
            ) : null}
            <div className="rounded-3xl border border-line bg-surface p-5 text-sm">
              <p className="font-bold">Aman diunduh</p>
              <ul className="mt-2 list-disc space-y-1 pl-5 text-muted">
                <li>
                  Hanya unduh dari halaman resmi ini, jangan dari file kiriman
                  orang lain.
                </li>
                <li>
                  Paling aman lewat Google Play atau App Store. APK langsung
                  ditandatangani pengembang: pembaruan harus dari tanda tangan
                  yang sama, jadi APK palsu tidak bisa menimpa aplikasi asli.
                </li>
                <li>Koneksi ke server memakai https.</li>
              </ul>
              {d?.sha256 ? (
                <details className="mt-3">
                  <summary className="cursor-pointer font-semibold text-brand">
                    Kode SHA-256 (untuk cek keaslian)
                  </summary>
                  <p className="mt-2 break-all rounded-lg bg-paper p-2 font-mono text-xs">
                    {d.sha256}
                  </p>
                </details>
              ) : null}
            </div>
          </aside>
        </section>
        <footer className="mx-auto flex max-w-5xl gap-4 px-4 pb-10 text-xs text-muted">
          <Link href="/kontak" className="hover:underline">Kontak</Link>
          <Link href="/privasi" className="hover:underline">
            Kebijakan Privasi
          </Link>
          <Link href="/syarat" className="hover:underline">
            Syarat Layanan
          </Link>
          <Link href="/hapus-akun" className="hover:underline">Hapus akun</Link>
        </footer>
      </main>
    );
  }
}
