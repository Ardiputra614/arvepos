import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import type { ReactNode } from "react";
import { formatRupiah } from "@/lib/format";
import { LegalPage, H2 } from "@/components/legal-page";

const SECTIONS = [
  { id: "umum", title: "Tentang aplikasi" },
  { id: "trial", title: "Trial dan paket" },
  { id: "bayar", title: "Pembayaran dan refund" },
  { id: "data", title: "Data dan keamanan" },
  { id: "bantuan", title: "Bantuan" },
];

function Q({ q, children }: { q: string; children: ReactNode }) {
  return (
    <div className="rounded-2xl border border-line bg-surface p-4">
      <h3 className="font-bold">{q}</h3>
      <div className="mt-1 text-sm leading-relaxed">{children}</div>
    </div>
  );
}

const A = ({ href, children }: { href: string; children: ReactNode }) => (
  <Link href={href} className="text-brand underline">
    {children}
  </Link>
);

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function FaqPage() {
  return (
    <WithPage<any> name="legal">
      {(data) => {
        // eslint-disable-next-line react-hooks/rules-of-hooks
        useTitle(`FAQ · ${data.brand.name}`);
        const i = data.legal;
        const plans: any[] = data.plans;
        const free = data.free;
        const trialDays = data.trialDays ?? 14;
        const yearly = [
          ...new Set(
            plans
              .filter((p) => p.yearlyDiscount > 0)
              .map((p) => p.yearlyDiscount as number),
          ),
        ].sort((a, b) => a - b);

        return (
          <LegalPage
            title="Pertanyaan umum (FAQ)"
            info={i}
            logoUrl={data.brand.logoUrl}
            sections={SECTIONS}
            meta={<>Jawaban singkat seputar {i.brand} · {i.company}</>}
          >
            <H2 id="umum">1. Tentang aplikasi</H2>
            <Q q={`Apa itu ${i.brand}?`}>
              {i.brand} adalah aplikasi berlangganan untuk kasir, stok,
              laporan, dan antrean usaha. Fitur yang tersedia menyesuaikan
              jenis usaha dan paket yang dipilih.
            </Q>
            <Q q="Bisa dipakai di perangkat apa?">
              Lewat browser di komputer, laptop, atau HP, dan lewat aplikasi
              HP. Lihat cara memasangnya di halaman{" "}
              <A href="/unduh">Unduh aplikasi</A>.
            </Q>
            <Q q="Apakah bisa dipakai tanpa internet?">
              Kasir di aplikasi HP tetap bisa mencatat transaksi saat offline,
              lalu menyinkronkan data ketika tersambung lagi. Aplikasi perlu
              tersambung ke internet setidaknya sekali dalam beberapa hari.
              Antrean, layar TV, dan kios membutuhkan koneksi internet.
            </Q>

            <H2 id="trial">2. Trial dan paket</H2>
            <Q q="Apakah ada masa coba?">
              Ya. Setiap usaha baru mendapat trial {trialDays} hari dengan semua
              fitur paket tertinggi, tanpa perlu membayar di depan.
            </Q>
            <Q q="Apa yang terjadi setelah trial selesai?">
              Kalau belum berlangganan, usaha otomatis pindah ke paket{" "}
              {free.name} dan tetap bisa berjualan dengan batas paket itu. Data
              tidak dihapus.
            </Q>
            <Q q="Berapa harganya, dan dihitung per apa?">
              {plans.length ? (
                <>
                  Saat ini{" "}
                  {plans
                    .map((p) => `${p.name} ${formatRupiah(p.priceMonthly)}`)
                    .join(", ")}{" "}
                  per usaha per bulan.{" "}
                </>
              ) : null}
              Harga berlaku per usaha (toko atau cabang). Punya beberapa
              cabang? Totalnya harga paket dikali jumlah cabang. Rincian batas
              tiap paket ada di halaman <A href="/harga">Harga</A>.
            </Q>
            {yearly.length ? (
              <Q q="Ada potongan untuk bayar tahunan?">
                Ada. Bayar 12 bulan sekaligus hemat{" "}
                {yearly.length === 1
                  ? `${yearly[0]}%`
                  : `${yearly[0]}–${yearly[yearly.length - 1]}%`}{" "}
                (tergantung paket).
              </Q>
            ) : null}
            <Q q="Kalau memperpanjang, apakah jumlah pengguna bertambah?">
              Tidak. Memperpanjang menambah masa aktif saja. Jumlah pengguna dan
              produk mengikuti batas paket; naikkan paket bila butuh lebih
              banyak. Saat pindah paket, sisa masa aktif paket lama dihitung
              prorata ke paket baru.
            </Q>

            <H2 id="bayar">3. Pembayaran dan refund</H2>
            <Q q="Bagaimana cara membayar langganan?">
              Owner atau Admin memilih paket dan lama langganan (1, 3, atau 12
              bulan) di menu Pengaturan › Langganan, lalu membayar di halaman
              pembayaran online (transfer/VA, QRIS, dan lainnya). Paket
              langsung aktif setelah pembayaran diterima.
            </Q>
            <Q q="Apakah langganan diperpanjang dan ditagih otomatis?">
              Tidak. Tidak ada penagihan otomatis. Kamu sendiri yang memutuskan
              kapan memperpanjang.
            </Q>
            <Q q="Tautan pembayaran saya kedaluwarsa, bagaimana?">
              Tautan pembayaran berlaku 24 jam. Bila lewat, buat tagihan baru
              dari menu Pengaturan › Langganan. Tagihan yang kedaluwarsa tidak
              menimbulkan biaya.
            </Q>
            <Q q="Sudah membayar tapi paket belum aktif?">
              Status pembayaran biasanya diperbarui dalam beberapa menit. Bila
              paket belum aktif juga, hubungi kami dengan nomor referensi
              tagihan dan bukti bayar.
            </Q>
            <Q q="Apakah pembayaran bisa dikembalikan?">
              Pembayaran dikembalikan bila terjadi pembayaran ganda, nominal
              tidak sesuai, paket tidak bisa kami aktifkan, atau ada kesalahan
              tagihan dari pihak kami. Syarat dan caranya ada di{" "}
              <A href="/refund">Kebijakan Refund</A>.
            </Q>

            <H2 id="data">4. Data dan keamanan</H2>
            <Q q="Siapa pemilik data usaha saya?">
              Data usaha yang kamu masukkan tetap milikmu, dan dapat kamu unduh
              kapan saja selama akun masih bisa diakses. Kami memprosesnya hanya
              untuk menjalankan layanan. Selengkapnya di{" "}
              <A href="/privasi">Kebijakan Privasi</A>.
            </Q>
            <Q q="Apakah data saya dicadangkan?">
              Ya. Data dicadangkan setiap hari di server kami.
            </Q>
            <Q q="Apakah data bisa terhapus?">
              Data tidak dihapus saat trial atau langganan berakhir. Usaha paket{" "}
              {free.name} yang belum pernah berlangganan dan tidak aktif{" "}
              {data.inactiveDays} hari dihapus beserta datanya, dengan
              pemberitahuan ke Owner sebelumnya.
            </Q>
            <Q q="Bagaimana cara menghapus akun?">
              Ikuti langkah di halaman <A href="/hapus-akun">Hapus akun</A>.
            </Q>

            <H2 id="bantuan">5. Bantuan</H2>
            <Q q="Di mana saya bisa belajar memakai aplikasinya?">
              Baca artikel di halaman <A href="/panduan">Panduan</A>.
            </Q>
            <Q q={`Bagaimana menghubungi tim ${i.brand}?`}>
              Lewat kontak di bawah halaman ini atau di halaman{" "}
              <A href="/kontak">Kontak</A>.
            </Q>
          </LegalPage>
        );
      }}
    </WithPage>
  );
}
