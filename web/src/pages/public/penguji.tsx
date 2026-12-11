import Link from "next/link";
import { WithPage, useTitle } from "@/runtime/page";

// Halaman publik ajakan uji coba tertutup aplikasi Android di Google Play. Satu tautan (arvepos.com/penguji) untuk
// disebar lewat WhatsApp/media sosial. Isinya dari Super Admin › Penguji Android (tautan grup dan tautan ikut-serta).
type Data = { brand: { name: string }; beta: { link: string; group: string } | null };

export default function TesterPage() {
  return <WithPage<Data> name="penguji">{(d) => <Body d={d} />}</WithPage>;
}

function Step({ n, title, children }: { n: number; title: string; children: React.ReactNode }) {
  return (
    <li className="flex gap-4 rounded-xl border border-[var(--lp-line)] bg-[var(--lp-surface)] p-4">
      <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-[var(--lp-accent)] text-base font-bold text-[var(--lp-accent-ink)]">{n}</span>
      <div className="min-w-0 flex-1">
        <p className="font-bold">{title}</p>
        <div className="mt-1 text-[var(--lp-muted)]">{children}</div>
      </div>
    </li>
  );
}

function Go({ href, children, testId }: { href: string; children: React.ReactNode; testId: string }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      data-testid={testId}
      className="mt-3 inline-flex items-center rounded-lg bg-[var(--lp-accent)] px-4 py-2 text-sm font-semibold text-[var(--lp-accent-ink)] hover:opacity-90"
    >
      {children}
    </a>
  );
}

function Body({ d }: { d: Data }) {
  const brand = d.brand.name;
  useTitle(`Jadi penguji aplikasi · ${brand}`);
  const b = d.beta;
  return (
    <div className="mx-auto max-w-2xl py-6">
      <h1 className="text-3xl font-black tracking-tight md:text-4xl">Jadi penguji aplikasi {brand}</h1>
      {!b ? (
        <p className="mt-3 text-lg text-[var(--lp-muted)]" data-testid="beta-closed">
          Program uji coba sedang tidak dibuka. Aplikasi {brand} bisa diunduh di halaman{" "}
          <Link href="/unduh" className="font-semibold underline">Unduh</Link>.
        </p>
      ) : (
        <>
          <p className="mt-3 text-lg text-[var(--lp-muted)]">
            Aplikasi kasir {brand} sedang diuji di Google Play sebelum tampil untuk umum. Bantu kami dengan memakainya selama 14 hari.
            Gratis, cukup HP Android dan akun Gmail.
          </p>
          <ol className="mt-8 grid gap-3" data-testid="beta-steps">
            {b.group && (
              <Step n={1} title="Gabung grup penguji">
                Pakai akun Gmail yang sama dengan Play Store di HP-mu, lalu ketuk <b>Gabung ke grup</b>.
                <br />
                <Go href={b.group} testId="beta-group">Buka grup penguji</Go>
              </Step>
            )}
            <Step n={b.group ? 2 : 1} title="Ketuk “Jadi penguji”">
              {b.link ? (
                <>
                  Buka tautan ini di HP Android, lalu ketuk <b>Jadi penguji</b>.
                  <br />
                  <Go href={b.link} testId="beta-optin">Jadi penguji di Google Play</Go>
                </>
              ) : (
                <>Tautannya segera tersedia di halaman ini.</>
              )}
            </Step>
            <Step n={b.group ? 3 : 2} title="Pasang dan pakai aplikasinya">
              Ketuk <b>Download di Google Play</b>, pasang, lalu daftar toko atau masuk dengan akun {brand}-mu. Coba tambah produk, buat transaksi,
              dan cetak struk bila ada printer.
            </Step>
          </ol>
          <div className="mt-8 rounded-xl border border-[var(--lp-line)] bg-[var(--lp-surface)] p-4 text-sm">
            <p className="font-bold">Mohon diperhatikan</p>
            <ul className="mt-2 list-disc space-y-1 pl-5">
              <li>Gunakan akun Gmail yang sama di semua langkah. Bila beda, tautan Google Play tidak bisa dibuka.</li>
              <li>Jangan hapus aplikasi dan jangan keluar dari program uji selama 14 hari.</li>
              <li>Buka aplikasinya beberapa kali dalam 14 hari itu. Masukan dan keluhan sangat kami harapkan.</li>
            </ul>
            <p className="mt-3">
              Ada kendala atau masukan? <Link href="/kontak" className="font-semibold underline">Hubungi kami</Link>.
            </p>
          </div>
        </>
      )}
    </div>
  );
}
