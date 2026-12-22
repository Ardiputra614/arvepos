import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import { LegalPage, H2 } from "@/components/legal-page";

const SECTIONS = [
  { id: "ruang-lingkup", title: "Ruang lingkup" },
  { id: "peran", title: "Peran kami dan peran pengguna" },
  { id: "data", title: "Data yang kami kumpulkan" },
  { id: "tujuan", title: "Untuk apa data dipakai" },
  { id: "pihak-lain", title: "Pihak lain yang membantu kami" },
  { id: "simpan", title: "Berapa lama data disimpan" },
  { id: "keamanan", title: "Keamanan" },
  { id: "hak", title: "Hak kamu" },
  { id: "hapus", title: "Menghapus akun dan data" },
  { id: "anak", title: "Anak-anak" },
  { id: "perubahan", title: "Perubahan kebijakan" },
];

/* eslint-disable @typescript-eslint/no-explicit-any, @typescript-eslint/no-unused-vars */
export default function PrivacyPage() {
  return (
    <WithPage<any> name="legal">
      {(data) => {
        // eslint-disable-next-line react-hooks/rules-of-hooks
        useTitle(`Kebijakan Privasi · ${data.brand.name}`);
        const i = data.legal;
        const plans = data.plans;
        const free = data.free;
        const INACTIVE_DAYS = data.inactiveDays;
        const contact = i.email ? (
          <a className="text-brand underline" href={`mailto:${i.email}`}>
            {i.email}
          </a>
        ) : (
          "kontak di bagian bawah halaman ini"
        );

        return (
          <LegalPage
            title="Kebijakan Privasi"
            info={i}
            logoUrl={data.brand.logoUrl}
            sections={SECTIONS}
          >
            <p>
              Kebijakan ini menjelaskan bagaimana {i.company} (&quot;kami&quot;)
              mengumpulkan, memakai, menyimpan, dan melindungi data pribadi saat
              kamu memakai {i.brand}, mengikuti Undang-Undang Nomor 27 Tahun
              2022 tentang Pelindungan Data Pribadi.
            </p>

            <H2 id="ruang-lingkup">1. Ruang lingkup</H2>
            <p>
              Berlaku untuk situs dan aplikasi web {i.brand}, aplikasi
              Android/iOS, halaman publik antrean (ambil nomor, layar TV, status
              tiket), dan kios ambil nomor.
            </p>

            <H2 id="peran">2. Peran kami dan peran pengguna</H2>
            <p>
              Untuk data akun dan langganan, kami adalah <b>pengendali data</b>.
              Untuk data yang dimasukkan usaha pengguna tentang pelanggannya
              (mis. nama dan nomor HP pelanggan, data antrean pengunjung),{" "}
              <b>usaha tersebut adalah pengendali data</b> dan kami memprosesnya
              atas nama mereka sebagai <b>prosesor data</b>. Usaha pengguna
              bertanggung jawab memberi tahu pelanggannya dan memiliki dasar
              yang sah untuk menyimpan data mereka.
            </p>

            <H2 id="data">3. Data yang kami kumpulkan</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                <b>Akun</b>: nama, email, password (disimpan dalam bentuk hash,
                tidak bisa dibaca kami), peran, dan nama serta nomor telepon
                usaha.
              </li>
              <li>
                <b>Data usaha</b>: produk, stok, transaksi, biaya, laporan,
                pengguna tim, catatan, dan pengaturan yang kamu masukkan.
              </li>
              <li>
                <b>Data pelanggan usaha</b>: nama, nomor HP, poin, dan riwayat
                belanja yang dicatat kasir.
              </li>
              <li>
                <b>Antrean</b>: nama dan nomor WhatsApp (opsional) yang diisi
                pengunjung saat mengambil nomor, beserta waktu ambil, panggil,
                dan selesai.
              </li>
              <li>
                <b>Perangkat dan akses</b>: nama perangkat yang login, alamat
                IP, waktu akses, dan catatan keamanan (mis. percobaan login
                gagal).
              </li>
              <li>
                <b>Pembayaran langganan</b>: diproses oleh penyedia pembayaran.
                Kami hanya menyimpan status dan nomor referensi transaksi,{" "}
                <b>tidak menyimpan nomor kartu</b> atau data rekening.
              </li>
              <li>
                <b>Cookie dan penyimpanan browser</b>: cookie sesi untuk menjaga
                kamu tetap login, serta pilihan tampilan (mis. menu dilipat,
                loket terpilih) yang disimpan di perangkatmu. Kami tidak memakai
                cookie iklan.
              </li>
              <li>
                <b>Aplikasi HP</b>: transaksi offline disimpan di HP sampai
                terkirim ke server. Kamera dipakai hanya untuk memindai barcode,
                dan Bluetooth hanya untuk printer struk.
              </li>
            </ul>

            <H2 id="tujuan">4. Untuk apa data dipakai</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Menjalankan layanan: kasir, stok, laporan, antrean, struk, dan
                sinkronisasi aplikasi.
              </li>
              <li>
                Mengirim pesan yang diperlukan, mis. verifikasi email, reset
                password, pengingat masa trial/langganan, dan pesan
                &quot;pesanan siap diambil&quot; bila diaktifkan.
              </li>
              <li>Menagih langganan dan memberi bantuan.</li>
              <li>
                Menjaga keamanan: mencegah penyalahgunaan, mendeteksi akses
                mencurigakan, dan mencatat riwayat perubahan.
              </li>
            </ul>
            <p>
              Kami <b>tidak menjual</b> data dan tidak memakai data usaha atau
              pelanggannya untuk iklan.
            </p>

            <H2 id="pihak-lain">5. Pihak lain yang membantu kami</H2>
            <p>
              Data hanya dibagikan seperlunya kepada penyedia layanan yang
              membantu menjalankan {i.brand}:
            </p>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Penyedia server/hosting tempat aplikasi dan database berjalan.
              </li>
              <li>
                Penyedia pembayaran (Tripay atau iPaymu) untuk memproses
                pembayaran langganan dan isi saldo.
              </li>
              <li>Penyedia email untuk mengirim email akun.</li>
              <li>
                WhatsApp, bila fitur pesan WhatsApp diaktifkan, untuk mengirim
                pesan ke nomor tujuan.
              </li>
              <li>
                Penyedia penyimpanan gambar (Cloudinary) untuk gambar yang
                diunggah.
              </li>
              <li>Penyimpanan cadangan (backup) di luar server utama.</li>
            </ul>
            <p>
              Kami juga dapat mengungkapkan data bila diwajibkan oleh hukum atau
              permintaan resmi aparat yang berwenang.
            </p>

            <H2 id="simpan">6. Berapa lama data disimpan</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>Selama akun aktif atau berlangganan.</li>
              <li>
                Usaha yang tidak berlangganan setelah trial memakai paket
                Gratis. Jika belum pernah berlangganan dan{" "}
                <b>tidak aktif 180 hari</b>, seluruh datanya dihapus permanen
                setelah pemberitahuan ke Owner.
              </li>
              <li>
                Usaha yang pernah berlangganan lalu tidak memperpanjang memakai
                paket Gratis; datanya tetap ada sampai diminta dihapus.
              </li>
              <li>
                Salinan cadangan disimpan paling lama {i.backupDays} hari, lalu
                terhapus otomatis.
              </li>
            </ul>

            <H2 id="keamanan">7. Keamanan</H2>
            <p>
              Koneksi memakai HTTPS. Password dan token login disimpan dalam
              bentuk hash. Data setiap usaha dipisahkan, dan akses dibatasi
              sesuai peran (Owner, Admin, Manager, Kasir, Gudang). Harga dan
              total transaksi dihitung ulang di server. Token aplikasi disimpan
              di penyimpanan aman HP dan otomatis tidak berlaku saat password
              diganti. Database dicadangkan setiap hari. Tidak ada sistem yang
              sepenuhnya bebas risiko; bila terjadi kegagalan pelindungan data,
              kami akan memberi tahu pihak yang terdampak sesuai ketentuan
              hukum.
            </p>

            <H2 id="hak">8. Hak kamu</H2>
            <p>
              Kamu berhak meminta akses, memperbaiki, mengunduh, membatasi
              pemrosesan, atau menghapus data pribadimu, serta menarik
              persetujuan. Banyak di antaranya bisa dilakukan sendiri:
            </p>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Mengubah data akun dan usaha di menu <b>Pengaturan</b> dan{" "}
                <b>Pengguna</b>.
              </li>
              <li>
                Mengunduh data (penjualan, produk, pelanggan, laporan) dalam
                format CSV.
              </li>
              <li>
                Pelanggan atau pengunjung antrean sebuah usaha sebaiknya
                menghubungi usaha tersebut lebih dulu; kami akan membantu usaha
                itu memenuhi permintaannya.
              </li>
            </ul>
            <p>
              Untuk permintaan lain, hubungi {contact}. Kami menanggapi paling
              lambat 3×24 jam hari kerja.
            </p>

            <H2 id="hapus">9. Menghapus akun dan data</H2>
            <p>
              Owner dapat meminta penghapusan akun beserta seluruh data usahanya
              (termasuk cabang, pengguna tim, dan data pelanggan) dengan
              menghubungi {contact} dari email yang terdaftar. Kami akan
              memastikan permintaan berasal dari pemilik akun, lalu menghapus
              data dari server utama; salinan cadangan ikut terhapus dalam{" "}
              {i.backupDays} hari. Sebelum menghapus, unduh dulu data yang masih
              kamu perlukan. Data transaksi yang wajib disimpan untuk keperluan
              hukum (mis. bukti pembayaran langganan) dapat kami simpan sesuai
              ketentuan yang berlaku. Permintaan juga bisa dikirim langsung di
              halaman{" "}
              <Link href="/hapus-akun" className="text-brand underline">
                Hapus akun
              </Link>{" "}
              atau dari aplikasi HP (menu › Hapus akun).
            </p>

            <H2 id="anak">10. Anak-anak</H2>
            <p>
              {i.brand} ditujukan untuk usaha dan tidak ditujukan untuk anak di
              bawah 18 tahun. Kami tidak sengaja mengumpulkan data anak.
            </p>

            <H2 id="perubahan">11. Perubahan kebijakan</H2>
            <p>
              Kebijakan ini dapat diperbarui. Perubahan penting akan kami
              umumkan di aplikasi atau lewat email sebelum berlaku. Lihat juga{" "}
              <Link href="/syarat" className="text-brand underline">
                Syarat Layanan
              </Link>
              .
            </p>
          </LegalPage>
        );
      }}
    </WithPage>
  );
}
