import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import { formatRupiah } from "@/lib/format";
import { LegalPage, H2 } from "@/components/legal-page";

const SECTIONS = [
  { id: "layanan", title: "Layanan" },
  { id: "akun", title: "Akun dan keamanan" },
  { id: "trial", title: "Trial, langganan, dan pembayaran" },
  { id: "data", title: "Data milik pengguna" },
  { id: "larangan", title: "Penggunaan yang dilarang" },
  { id: "pesan", title: "Pesan WhatsApp dan email" },
  { id: "ketersediaan", title: "Ketersediaan layanan" },
  { id: "tanggung-jawab", title: "Batas tanggung jawab" },
  { id: "pajak", title: "Pajak dan kewajiban usaha" },
  { id: "berhenti", title: "Penghentian" },
  { id: "perubahan", title: "Perubahan dan hukum yang berlaku" },
];

/* eslint-disable @typescript-eslint/no-explicit-any, @typescript-eslint/no-unused-vars */
export default function TermsPage() {
  return (
    <WithPage<any> name="legal">
      {(data) => {
        // eslint-disable-next-line react-hooks/rules-of-hooks
        useTitle(`Syarat Layanan · ${data.brand.name}`);
        const i = data.legal;
        const plans = data.plans;
        const free = data.free;
        const INACTIVE_DAYS = data.inactiveDays;

        return (
          <LegalPage
            title="Syarat Layanan"
            info={i}
            logoUrl={data.brand.logoUrl}
            sections={SECTIONS}
          >
            <p>
              Dengan mendaftar atau memakai {i.brand}, kamu menyetujui syarat
              ini dan{" "}
              <Link href="/privasi" className="text-brand underline">
                Kebijakan Privasi
              </Link>
              . Jika mendaftar atas nama usaha, kamu menyatakan berwenang
              mewakili usaha tersebut.
            </p>

            <H2 id="layanan">1. Layanan</H2>
            <p>
              {i.brand} adalah aplikasi berlangganan untuk kasir, stok, laporan,
              dan antrean, yang dapat dipakai lewat browser dan aplikasi HP.
              Fitur dapat berbeda menurut jenis usaha dan paket, dan dapat kami
              kembangkan atau ubah dari waktu ke waktu.
            </p>

            <H2 id="akun">2. Akun dan keamanan</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Isi data pendaftaran dengan benar dan jaga kerahasiaan password.
              </li>
              <li>
                Owner bertanggung jawab atas pengguna tim yang ia tambahkan dan
                atas semua aktivitas di akun usahanya.
              </li>
              <li>
                Segera hubungi kami bila menduga akun disalahgunakan. Cabut
                perangkat yang hilang dari menu perangkat atau ganti password.
              </li>
            </ul>

            <H2 id="trial">3. Trial, langganan, dan pembayaran</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Usaha baru mendapat trial {data.trialDays ?? 14} hari dengan fitur paket tertinggi.
              </li>
              <li>
                Langganan dibayar di muka per usaha/cabang sesuai paket yang
                dipilih
                {plans.length
                  ? ` (saat ini ${plans.map((p: any) => `${p.name} ${formatRupiah(p.priceMonthly)}`).join(", ")} per usaha per bulan)`
                  : ""}{" "}
                lewat penyedia pembayaran resmi. Setiap paket punya batas
                pengguna, produk, cabang, dan fitur yang tertera di halaman
                harga. Harga dapat berubah dengan pemberitahuan sebelumnya dan
                tidak memengaruhi periode yang sudah dibayar.
              </li>
              <li>
                Jika trial atau langganan berakhir, usaha otomatis memakai paket{" "}
                {free.name} dengan batasnya
                {free.maxSalesPerDay >= 0
                  ? ` (antara lain ${free.maxSalesPerDay} transaksi per hari)`
                  : ""}
                . Data tidak dihapus; data fitur berbayar (cabang, pengguna
                tambahan, varian, bahan baku) disimpan dan aktif lagi saat
                berlangganan. Pengguna di luar batas paket tidak bisa masuk
                sampai paket dinaikkan.
              </li>
              <li>
                Usaha paket {free.name} yang{" "}
                <b>
                  belum pernah berlangganan dan tidak aktif {INACTIVE_DAYS} hari
                </b>{" "}
                (tidak ada login atau transaksi) dihapus beserta datanya, dengan
                pemberitahuan ke email/WhatsApp Owner sebelumnya.
              </li>
              <li>
                Aplikasi HP bisa dipakai offline. Lewat tanggal berakhir
                trial/langganan, aplikasi memakai aturan paket {free.name} walau
                sedang offline, dan perlu tersambung ke internet setidaknya
                sekali dalam beberapa hari.
              </li>
              <li>
                Pembayaran yang sudah diterima tidak dapat dikembalikan, kecuali
                terjadi kesalahan tagihan dari pihak kami.
              </li>
            </ul>

            <H2 id="data">4. Data milik pengguna</H2>
            <p>
              Data usaha yang kamu masukkan tetap milikmu. Kamu memberi kami
              izin memproses data itu sebatas untuk menjalankan layanan. Kamu
              bertanggung jawab atas kebenaran data dan atas dasar hukum
              menyimpan data pelanggan dan pengunjungmu, termasuk memberi tahu
              mereka bahwa datanya dicatat. Kamu dapat mengunduh datamu kapan
              saja selama akun masih bisa diakses.
            </p>

            <H2 id="larangan">5. Penggunaan yang dilarang</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Memakai layanan untuk kegiatan yang melanggar hukum, termasuk
                penipuan, pencucian uang, atau menjual barang terlarang.
              </li>
              <li>Mengirim pesan massal atau promosi tanpa izin penerima.</li>
              <li>
                Mencoba membobol, mengganggu, membebani server secara sengaja,
                atau mengakses data usaha lain.
              </li>
              <li>
                Menyalin, menjual ulang, atau merekayasa balik aplikasi tanpa
                izin tertulis.
              </li>
            </ul>

            <H2 id="pesan">6. Pesan WhatsApp dan email</H2>
            <p>
              Pesan otomatis (mis. pesanan siap diambil, struk) hanya dikirim ke
              pelanggan yang bertransaksi atau mengambil nomor di usahamu.
              Pengiriman WhatsApp bergantung pada layanan pihak ketiga dan dapat
              gagal atau dibatasi; jangan jadikan satu-satunya cara memberi
              informasi penting.
            </p>

            <H2 id="ketersediaan">7. Ketersediaan layanan</H2>
            <p>
              Kami berusaha menjaga layanan tetap berjalan dan mencadangkan data
              setiap hari, tetapi tidak menjamin layanan selalu tersedia tanpa
              gangguan. Pemeliharaan terjadwal akan diumumkan bila memungkinkan.
              Kasir di aplikasi HP tetap bisa mencatat transaksi saat offline;
              antrean, layar TV, dan kios membutuhkan koneksi internet.
            </p>

            <H2 id="tanggung-jawab">8. Batas tanggung jawab</H2>
            <p>
              Layanan disediakan &quot;sebagaimana adanya&quot;. Sepanjang
              diizinkan hukum, kami tidak bertanggung jawab atas kerugian tidak
              langsung, kehilangan keuntungan, atau kesalahan akibat data yang
              dimasukkan pengguna, perangkat atau jaringan pengguna, maupun
              gangguan layanan pihak ketiga. Total tanggung jawab kami paling
              banyak sebesar biaya langganan yang kamu bayar dalam 3 bulan
              terakhir.
            </p>

            <H2 id="pajak">9. Pajak dan kewajiban usaha</H2>
            <p>
              Laporan di {i.brand} membantu pencatatan, tetapi kewajiban pajak,
              perizinan, dan pembukuan resmi usaha tetap menjadi tanggung jawab
              pengguna.
            </p>

            <H2 id="berhenti">10. Penghentian</H2>
            <p>
              Kamu dapat berhenti berlangganan kapan saja. Kami dapat
              menangguhkan atau menutup akun yang melanggar syarat ini, setelah
              memberi pemberitahuan bila memungkinkan. Penghapusan data
              mengikuti Kebijakan Privasi.
            </p>

            <H2 id="perubahan">11. Perubahan dan hukum yang berlaku</H2>
            <p>
              Syarat ini dapat diperbarui; perubahan penting akan diumumkan
              sebelum berlaku. Syarat ini tunduk pada hukum Republik Indonesia.
              Perselisihan diselesaikan secara musyawarah lebih dulu.
            </p>
          </LegalPage>
        );
      }}
    </WithPage>
  );
}
