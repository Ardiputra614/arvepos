import { useEffect, useState } from "react";
import Link from "next/link";
import { WithPage, useTitle } from "@/runtime/page";
import { api, errorText } from "@/runtime/http";
import { ContactList, type Contact } from "@/components/contact-card";

// Halaman hapus akun (syarat Google Play: bisa diminta tanpa memasang aplikasi). Pemohon masuk dulu dan
// mengetik ulang password; penghapusan dikerjakan Super Admin (Kebijakan Privasi bagian 9).
type Data = { brand: { name: string }; contact: Contact };
type Me = { user: { name: string; email: string; role: string; roleLabel: string }; tenant: { name: string } };

export default function DeleteAccountPage() {
  return <WithPage<Data> name="kontak">{(d) => <Body d={d} />}</WithPage>;
}

function Body({ d }: { d: Data }) {
  const brand = d.brand.name;
  useTitle(`Hapus akun · ${brand}`);
  const [me, setMe] = useState<Me | null | undefined>(undefined);
  useEffect(() => {
    api<Me>("/api/web/session").then(({ status, data }) => setMe(status === 200 ? data : null), () => setMe(null));
  }, []);

  return (
    <div className="mx-auto max-w-2xl py-6">
      <h1 className="text-3xl font-black tracking-tight md:text-4xl">Hapus akun {brand}</h1>
      <p className="mt-3 text-lg text-[var(--lp-muted)]">
        Kamu bisa meminta akun dan data dihapus kapan saja, dari halaman ini atau dari aplikasi HP (menu › Hapus akun).
      </p>

      <section className="mt-8 space-y-3 rounded-2xl border border-[var(--lp-line)] bg-[var(--lp-surface)] p-5 text-sm leading-relaxed">
        <h2 className="text-lg font-bold">Yang dihapus</h2>
        <ul className="list-disc space-y-1 pl-5">
          <li><b>Owner:</b> seluruh usaha beserta cabang, akun tim, produk, stok, pelanggan, dan riwayat transaksi.</li>
          <li><b>Admin, manager, kasir, gudang:</b> hanya akun penggunamu. Data penjualan usaha tetap milik owner.</li>
        </ul>
        <h2 className="pt-2 text-lg font-bold">Waktu dan yang disimpan</h2>
        <ul className="list-disc space-y-1 pl-5">
          <li>Diproses paling lambat 7 hari kerja. Kamu menerima email saat permintaan diterima dan saat selesai.</li>
          <li>Salinan cadangan ikut terhapus sesuai jadwal di <Link href="/privasi#hapus" className="underline">Kebijakan Privasi</Link>.</li>
          <li>Bukti pembayaran langganan bisa tetap kami simpan bila diwajibkan hukum.</li>
          <li>Unduh dulu laporan atau data yang masih kamu perlukan. Data yang sudah dihapus tidak bisa dikembalikan.</li>
        </ul>
      </section>

      <section className="mt-6">
        {me === undefined ? (
          <p className="text-sm text-[var(--lp-muted)]">Memeriksa akun…</p>
        ) : me === null ? (
          <div className="rounded-2xl border border-[var(--lp-line)] p-5">
            <p className="font-semibold">Masuk dulu untuk mengajukan penghapusan.</p>
            <p className="mt-1 text-sm text-[var(--lp-muted)]">Ini memastikan permintaan benar dari pemilik akun.</p>
            <Link href="/login?next=/hapus-akun" className="mt-4 inline-block rounded-full bg-[var(--lp-accent)] px-5 py-2.5 font-semibold text-[var(--lp-accent-ink)]">
              Masuk untuk melanjutkan
            </Link>
          </div>
        ) : (
          <RequestForm me={me} />
        )}
      </section>

      <section className="mt-10">
        <h2 className="text-lg font-bold">Tidak bisa masuk?</h2>
        <p className="mt-1 text-sm text-[var(--lp-muted)]">Kirim permintaan dari email yang terdaftar ke kontak di bawah. Kami memastikan dulu bahwa kamu pemilik akun.</p>
        <div className="mt-4"><ContactList contact={d.contact} /></div>
      </section>
    </div>
  );
}

function RequestForm({ me }: { me: Me }) {
  const owner = me.user.role === "OWNER";
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState("");
  if (me.user.role === "SUPERADMIN") return <p className="text-sm">Akun Super Admin tidak bisa dihapus lewat halaman ini.</p>;
  if (done) return <div className="rounded-2xl border border-[var(--lp-line)] p-5 font-semibold" role="status" data-testid="delete-done">{done}</div>;

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    const { status, data } = await api<{ ok?: string }>("/api/web/account/delete-request", {
      method: "POST",
      json: { password: String(fd.get("password") ?? ""), reason: String(fd.get("reason") ?? "") },
    });
    setBusy(false);
    if (status >= 400) setError(errorText(data));
    else setDone(String(data.ok ?? "Permintaan terkirim."));
  }

  return (
    <form onSubmit={submit} className="space-y-4 rounded-2xl border border-[var(--lp-line)] p-5">
      <p>
        Masuk sebagai <b>{me.user.name}</b> ({me.user.email}) · {me.user.roleLabel} di <b>{me.tenant.name}</b>.
      </p>
      <p className="rounded-lg bg-red-50 p-3 text-sm text-red-800">
        {owner ? `Yang dihapus: seluruh usaha ${me.tenant.name} beserta semua datanya.` : "Yang dihapus: akun penggunamu saja."}
      </p>
      <label className="block text-sm font-semibold">
        Password
        <input name="password" type="password" required autoComplete="current-password" className="mt-1 w-full rounded-lg border border-[var(--lp-line)] bg-white px-3 py-2 font-normal" />
      </label>
      <label className="block text-sm font-semibold">
        Alasan (boleh dikosongkan)
        <textarea name="reason" rows={2} maxLength={500} className="mt-1 w-full rounded-lg border border-[var(--lp-line)] bg-white px-3 py-2 font-normal" />
      </label>
      <label className="flex items-start gap-2 text-sm">
        <input type="checkbox" required className="mt-1" />
        Saya mengerti data yang dihapus tidak bisa dikembalikan.
      </label>
      {error ? <p className="text-sm font-semibold text-red-700" role="alert">{error}</p> : null}
      <button type="submit" disabled={busy} className="rounded-full bg-red-700 px-5 py-2.5 font-semibold text-white disabled:opacity-60">
        {busy ? "Mengirim…" : "Kirim permintaan hapus akun"}
      </button>
    </form>
  );
}
