"use client";

import { ActionForm } from "@/components/action-form";
import { Button, Card } from "@/components/ui";
import { callAction } from "@/runtime/actions";

export type BetaStatus = { link: string; group?: string; emails: string[] };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const joinBeta = (...args: any[]): Promise<any> => callAction("beta.join", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const leaveBeta = (...args: any[]): Promise<any> => callAction("beta.leave", args);

/** Ajakan ikut uji coba aplikasi Android di Play Store. Tampil hanya selama Super Admin membuka programnya. */
export function BetaCard({ beta }: { beta: BetaStatus }) {
  const joined = beta.emails.length > 0;
  // Jalur uji memakai Google Grup: toko cukup bergabung sendiri, tidak perlu mendaftarkan email lebih dulu.
  if (beta.group) return <GroupSteps beta={beta} />;
  return (
    <Card className="mt-6 p-4 text-sm" >
      <div data-testid="beta-card">
        <h2 className="text-base font-bold">Ikut uji coba aplikasi Android</h2>
        {joined ? (
          <>
            <p className="mt-1 text-muted">Email terdaftar: <b className="text-ink">{beta.emails.join(", ")}</b></p>
            {beta.link ? (
              <ol className="mt-3 list-decimal space-y-1 pl-5">
                <li>Di HP Android, pastikan Play Store memakai email di atas.</li>
                <li>Buka tautan ini di HP itu, lalu tekan <b>Jadi penguji</b>: <a href={beta.link} target="_blank" rel="noreferrer" className="break-all font-semibold text-brand underline">{beta.link}</a></li>
                <li>Pasang aplikasinya dari Play Store, masuk dengan akun toko ini, dan pakai seperti biasa. Jangan keluar dari program uji coba selama 14 hari.</li>
              </ol>
            ) : (
              <p className="mt-2">Terima kasih. Tautan untuk memasang aplikasinya akan muncul di sini setelah emailmu dimasukkan ke daftar penguji.</p>
            )}
            <details className="mt-3">
              <summary className="cursor-pointer text-muted">Tambah atau tarik email</summary>
              <JoinForm />
              <ul className="mt-2 space-y-1">
                {beta.emails.map((e) => (
                  <li key={e} className="flex items-center gap-3">
                    <span>{e}</span>
                    <ActionForm action={leaveBeta}>
                      <input type="hidden" name="email" value={e} />
                      <button type="submit" className="text-danger underline">Tarik</button>
                    </ActionForm>
                  </li>
                ))}
              </ul>
            </details>
          </>
        ) : (
          <>
            <p className="mt-1 text-muted">Aplikasi Android kami sedang diuji sebelum tampil untuk umum di Play Store. Daftarkan email Google yang dipakai di Play Store HP-mu untuk mendapat aksesnya lebih dulu.</p>
            <JoinForm />
          </>
        )}
      </div>
    </Card>
  );
}

function GroupSteps({ beta }: { beta: BetaStatus }) {
  return (
    <Card className="mt-6 p-4 text-sm">
      <div data-testid="beta-card">
        <h2 className="text-base font-bold">Ikut uji coba aplikasi Android</h2>
        <p className="mt-1 text-muted">Aplikasi Android kami sedang diuji di Google Play sebelum tampil untuk umum. Pakai HP Android dengan akun Gmail yang sama di semua langkah.</p>
        <ol className="mt-3 list-decimal space-y-1 pl-5">
          <li>Gabung grup penguji, ketuk <b>Gabung ke grup</b>: <a href={beta.group} target="_blank" rel="noreferrer" className="break-all font-semibold text-brand underline" data-testid="beta-group-link">{beta.group}</a></li>
          {beta.link ? (
            <li>Buka tautan ini di HP, lalu ketuk <b>Jadi penguji</b>: <a href={beta.link} target="_blank" rel="noreferrer" className="break-all font-semibold text-brand underline">{beta.link}</a></li>
          ) : (
            <li>Tautan untuk ikut serta akan muncul di sini.</li>
          )}
          <li>Pasang aplikasinya dari Play Store, masuk dengan akun toko ini, dan pakai seperti biasa. Jangan keluar dari program uji coba selama 14 hari.</li>
        </ol>
        <p className="mt-3 text-xs text-muted">Panduan lengkap: <a href="/penguji" target="_blank" rel="noreferrer" className="underline">halaman penguji</a>.</p>
      </div>
    </Card>
  );
}

function JoinForm() {
  return (
    <ActionForm action={joinBeta} className="mt-3 grid gap-2 sm:max-w-xl">
      <div className="flex flex-wrap gap-2">
        <input name="email" type="email" required maxLength={100} placeholder="namamu@gmail.com" aria-label="Email Google di HP" className="min-w-0 flex-1 rounded-md border border-line bg-surface px-3 py-2 text-sm" />
        <Button type="submit">Daftar jadi penguji</Button>
      </div>
      <label className="flex items-start gap-2 text-xs text-muted">
        <input type="checkbox" name="consent" required className="mt-0.5 size-4 accent-brand" />
        <span>Saya setuju email ini dimasukkan ke daftar penguji aplikasi di Google Play. Email hanya dipakai untuk itu dan bisa ditarik kapan saja.</span>
      </label>
    </ActionForm>
  );
}
