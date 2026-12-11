import { useState } from "react";
import { WithPage, useTitle } from "@/runtime/page";
import { callAction } from "@/runtime/actions";
import { ActionForm } from "@/components/action-form";
import { Button, Card, Empty, Field, Input, PageHeader, StatCard } from "@/components/ui";

// Super Admin › Penguji Android: daftar email Google yang didaftarkan toko untuk uji coba tertutup (closed testing)
// di Play Store, dan tautan ikut-sertanya. Dimatikan setelah aplikasi rilis publik.
type Tester = { id: string; email: string; storeName: string; createdAt: string };
type Data = { config: { enabled: boolean; link: string; group?: string }; testers: Tester[] };

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const saveBeta = (...args: any[]): Promise<any> => callAction("admin.saveBeta", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const removeTester = (...args: any[]): Promise<any> => callAction("admin.removeBetaTester", args);

function CopyAll({ emails }: { emails: string[] }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      variant="secondary"
      disabled={emails.length === 0}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(emails.join(", "));
          setDone(true);
          setTimeout(() => setDone(false), 2500);
        } catch {
          /* izin clipboard ditolak: pakai kotak teks di bawah */
        }
      }}
    >
      {done ? "Tersalin" : `Salin ${emails.length} email`}
    </Button>
  );
}

export default function AdminBetaPage() {
  useTitle("Penguji Android");
  return (
    <WithPage<Data> name="admin-penguji">
      {({ config, testers }) => {
        const emails = testers.map((t) => t.email);
        return (
          <div className="max-w-3xl">
            <PageHeader title="Penguji Android" subtitle="Uji coba tertutup di Play Store: minimal 12 penguji ikut serta 14 hari berturut-turut sebelum boleh rilis publik." />
            <div className="mb-5 grid gap-4 sm:grid-cols-2">
              <StatCard tone={testers.length >= 12 ? "green" : "yellow"} label="Email terdaftar" value={testers.length} hint={testers.length >= 12 ? "sudah mencapai 12; sebaiknya 18–20 untuk cadangan" : `kurang ${12 - testers.length} lagi untuk mencapai 12`} />
              <StatCard tone="white" label="Status program" value={config.enabled ? "Dibuka" : "Ditutup"} hint={config.enabled ? "tampil di halaman daftar dan dashboard toko" : "tidak tampil di mana pun"} />
            </div>
            <Card className="mb-5 p-4">
              <ActionForm action={saveBeta} className="grid gap-4">
                <label className="flex items-start gap-3 text-sm">
                  <input type="checkbox" name="enabled" defaultChecked={config.enabled} className="mt-0.5 size-4 accent-brand" />
                  <span>
                    <b>Buka pendaftaran penguji</b>
                    <span className="block text-xs text-muted">Menampilkan isian email Google di halaman daftar toko dan kartu ajakan di dashboard pemilik toko. Matikan setelah aplikasi rilis publik di Play Store.</span>
                  </span>
                </label>
                <Field label="Tautan ikut-serta dari Play Console" hint="Play Console → Pengujian → Pengujian tertutup → tab Penguji → Salin link. Kosongkan bila jalurnya belum dibuat.">
                  <Input name="link" defaultValue={config.link} placeholder="https://play.google.com/apps/testing/com.arvepos.pos" maxLength={300} />
                </Field>
                <Field label="Tautan Google Grup penguji (bila jalur uji memakai Google Grup)" hint="Contoh https://groups.google.com/g/arvepos. Grup diatur 'Siapa saja dapat bergabung' supaya toko bergabung sendiri, tanpa perlu menyalin email.">
                  <Input name="group" defaultValue={config.group ?? ""} placeholder="https://groups.google.com/g/arvepos" maxLength={200} />
                </Field>
                <p className="text-xs text-muted">
                  Halaman publik untuk disebar lewat WhatsApp/media sosial: <a href="/penguji" target="_blank" rel="noreferrer" className="font-semibold text-brand underline">/penguji</a> (tampil selama pendaftaran dibuka).
                </p>
                <div><Button type="submit">Simpan</Button></div>
              </ActionForm>
            </Card>
            <Card className="mb-5 p-4 text-sm">
              <p className="mb-2 font-semibold">Urutan kerja</p>
              <ol className="list-decimal space-y-1 pl-5">
                <li>Buka pendaftaran di atas, lalu sebar halaman <b>/penguji</b> atau ajak toko mengisi email Google HP-nya.</li>
                <li>Memakai Google Grup: isi tautan grup di atas; toko bergabung sendiri. Memakai daftar email: salin daftar email di bawah, tempel ke daftar penguji di Play Console (bisa dipisah koma), atau tambahkan sebagai anggota grup.</li>
                <li>Isi tautan ikut-serta di atas. Toko yang sudah mendaftar langsung melihat tautan itu di dashboardnya.</li>
                <li>Tiap toko harus membuka tautan itu dan menekan <b>Jadi penguji</b> sendiri, lalu memasang aplikasinya. Email yang hanya ada di daftar belum dihitung Google.</li>
                <li>Setelah 12 penguji bertahan 14 hari, ajukan akses produksi. Setelah rilis publik, tutup program ini.</li>
              </ol>
            </Card>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-base font-bold">Daftar email ({testers.length})</h2>
              <CopyAll emails={emails} />
            </div>
            {testers.length === 0 ? (
              <Card><Empty title="Belum ada email">Email muncul di sini setelah toko mendaftar sebagai penguji.</Empty></Card>
            ) : (
              <>
                <textarea readOnly aria-label="Semua email penguji" value={emails.join(", ")} rows={3} className="mb-3 w-full rounded-md border border-line bg-surface p-2 text-xs" onFocus={(e) => e.currentTarget.select()} />
                <Card className="overflow-x-auto">
                  <table className="w-full text-sm">
                    <thead className="border-b border-line text-left text-muted">
                      <tr><th className="px-4 py-3 font-medium">Email Google</th><th className="px-4 py-3 font-medium">Toko</th><th className="px-4 py-3 font-medium">Didaftarkan</th><th className="px-4 py-3" /></tr>
                    </thead>
                    <tbody>
                      {testers.map((t) => (
                        <tr key={t.id} className="border-b border-line last:border-0">
                          <td className="px-4 py-3 font-medium">{t.email}</td>
                          <td className="px-4 py-3">{t.storeName}</td>
                          <td className="px-4 py-3">{t.createdAt}</td>
                          <td className="px-4 py-3 text-right">
                            <ActionForm action={removeTester}>
                              <input type="hidden" name="id" value={t.id} />
                              <button type="submit" className="text-danger underline">Hapus</button>
                            </ActionForm>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </Card>
              </>
            )}
          </div>
        );
      }}
    </WithPage>
  );
}
