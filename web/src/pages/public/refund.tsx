import { WithPage, useTitle } from "@/runtime/page";
import Link from "next/link";
import { LegalPage, H2 } from "@/components/legal-page";

const SECTIONS = [
  { id: "ringkasan", title: "Ringkasan" },
  { id: "bisa", title: "Pembayaran yang bisa dikembalikan" },
  { id: "tidak", title: "Pembayaran yang tidak bisa dikembalikan" },
  { id: "pindah", title: "Naik paket, perpanjang, dan berhenti" },
  { id: "cara", title: "Cara mengajukan refund" },
  { id: "proses", title: "Proses dan lama pengembalian" },
  { id: "saldo", title: "Saldo deposit isi saldo" },
  { id: "perubahan", title: "Perubahan kebijakan" },
];

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function RefundPage() {
  return (
    <WithPage<any> name="legal">
      {(data) => {
        // eslint-disable-next-line react-hooks/rules-of-hooks
        useTitle(`Kebijakan Refund · ${data.brand.name}`);
        const i = data.legal;
        const free = data.free;
        const contact =
          i.email || i.whatsapp ? (
            <>
              {i.email ? (
                <>
                  email{" "}
                  <a className="text-brand underline" href={`mailto:${i.email}`}>
                    {i.email}
                  </a>
                </>
              ) : null}
              {i.email && i.whatsapp ? " atau " : null}
              {i.whatsapp ? <>WhatsApp {i.whatsapp}</> : null}
            </>
          ) : (
            <Link href="/kontak" className="text-brand underline">
              halaman Kontak
            </Link>
          );

        return (
          <LegalPage
            title="Kebijakan Refund"
            info={i}
            logoUrl={data.brand.logoUrl}
            sections={SECTIONS}
          >
            <p>
              Kebijakan ini menjelaskan kapan pembayaran langganan {i.brand}{" "}
              dapat dikembalikan dan bagaimana caranya. Kebijakan ini bagian dari{" "}
              <Link href="/syarat" className="text-brand underline">
                Syarat Layanan
              </Link>
              .
            </p>

            <H2 id="ringkasan">1. Ringkasan</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Usaha baru bisa mencoba {i.brand} lewat trial{" "}
                {data.trialDays ?? 14} hari tanpa membayar apa pun, jadi kamu
                bisa memastikan aplikasinya cocok sebelum berlangganan.
              </li>
              <li>
                Tidak ada penagihan otomatis. Langganan hanya dibayar saat Owner
                atau Admin memilih paket dan membayar dari menu Pengaturan ›
                Langganan.
              </li>
              <li>
                Pembayaran yang sudah diterima pada dasarnya tidak dapat
                dikembalikan, kecuali terjadi kesalahan tagihan atau kendala
                dari pihak kami seperti yang dijelaskan di bawah.
              </li>
            </ul>

            <H2 id="bisa">2. Pembayaran yang bisa dikembalikan</H2>
            <p>Kami mengembalikan dana sepenuhnya bila:</p>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                <b>Pembayaran ganda:</b> tagihan yang sama terbayar lebih dari
                sekali. Kelebihannya dikembalikan.
              </li>
              <li>
                <b>Nominal tidak sesuai:</b> jumlah yang terpotong lebih besar
                dari total tagihan yang tertera. Selisihnya dikembalikan.
              </li>
              <li>
                <b>Paket tidak aktif:</b> pembayaran sudah berhasil tetapi
                paket tidak aktif dan tidak bisa kami aktifkan dalam 3 hari
                kerja setelah kamu melapor.
              </li>
              <li>
                <b>Kesalahan tagihan dari pihak kami:</b> misalnya harga atau
                jumlah bulan di tagihan berbeda dari yang tertera saat kamu
                membayar karena kesalahan sistem kami.
              </li>
            </ul>

            <H2 id="tidak">3. Pembayaran yang tidak bisa dikembalikan</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Sisa masa aktif langganan yang tidak dipakai, termasuk bila kamu
                berhenti memakai aplikasi sebelum masa aktif berakhir.
              </li>
              <li>
                Salah memilih paket, jumlah bulan, atau jumlah cabang. Hubungi
                kami dulu; untuk kasus seperti ini kami bantu menyesuaikan
                paket, bukan mengembalikan uang.
              </li>
              <li>
                Langganan pada akun yang ditangguhkan atau ditutup karena
                melanggar Syarat Layanan.
              </li>
              <li>
                Kendala di perangkat, jaringan internet, atau layanan pihak
                ketiga milik pengguna yang tidak berasal dari {i.brand}.
              </li>
            </ul>

            <H2 id="pindah">4. Naik paket, perpanjang, dan berhenti</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Saat pindah paket, sisa masa aktif paket lama dihitung secara
                prorata ke paket baru. Nilainya ditambahkan ke masa aktif, tidak
                dikembalikan dalam bentuk uang.
              </li>
              <li>
                Memperpanjang langganan menambah masa aktif dari tanggal
                berakhir yang sekarang.
              </li>
              <li>
                Kamu bisa berhenti kapan saja dengan tidak memperpanjang. Setelah
                masa aktif berakhir, usaha otomatis memakai paket {free.name} dan
                data tidak dihapus.
              </li>
              <li>
                Tautan pembayaran berlaku paling lama 24 jam (sebagian metode,
                misalnya QRIS, lebih singkat). Tagihan yang tidak dibayar
                sampai batas itu kedaluwarsa dengan sendirinya dan tidak
                menimbulkan biaya.
              </li>
            </ul>

            <H2 id="cara">5. Cara mengajukan refund</H2>
            <p>
              Ajukan paling lambat 7 hari kalender setelah tanggal pembayaran
              lewat {contact}, dengan menyertakan:
            </p>
            <ul className="list-disc space-y-1 pl-6">
              <li>nama usaha dan email akun Owner;</li>
              <li>tanggal dan nominal pembayaran;</li>
              <li>nomor referensi tagihan atau ID transaksi pembayaran;</li>
              <li>bukti bayar (tangkapan layar atau struk dari bank/e-wallet);</li>
              <li>alasan singkat pengajuan.</li>
            </ul>

            <H2 id="proses">6. Proses dan lama pengembalian</H2>
            <ul className="list-disc space-y-1 pl-6">
              <li>
                Kami memeriksa pengajuan dan memberi jawaban paling lama 3 hari
                kerja setelah data lengkap diterima.
              </li>
              <li>
                Refund yang disetujui ditransfer paling lama 14 hari kerja
                setelah disetujui, ke rekening bank atau e-wallet atas nama
                pembayar, atau lewat metode pembayaran asal bila penyedia
                pembayaran mendukungnya.
              </li>
              <li>
                Refund karena kesalahan dari pihak kami dikembalikan penuh tanpa
                potongan biaya.
              </li>
              <li>
                Setelah refund untuk langganan diproses, masa aktif yang berasal
                dari pembayaran tersebut dibatalkan.
              </li>
            </ul>

            <H2 id="saldo">7. Saldo deposit isi saldo</H2>
            <p>
              Bila usahamu memakai fitur isi saldo, saldo deposit bukan
              pembayaran langganan. Transaksi isi saldo yang gagal otomatis
              mengembalikan saldo dan membatalkan penjualannya. Sisa saldo
              deposit dapat diajukan untuk ditarik oleh Owner, dan penarikan
              ditransfer oleh tim kami.
            </p>

            <H2 id="perubahan">8. Perubahan kebijakan</H2>
            <p>
              Kebijakan ini dapat diperbarui. Perubahan tidak berlaku surut
              untuk pembayaran yang sudah dilakukan sebelum perubahan diumumkan.
              Pertanyaan umum lain ada di halaman{" "}
              <Link href="/faq" className="text-brand underline">
                FAQ
              </Link>
              .
            </p>
          </LegalPage>
        );
      }}
    </WithPage>
  );
}
