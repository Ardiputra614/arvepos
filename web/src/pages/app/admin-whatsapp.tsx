import { WithPage, useTitle } from "@/runtime/page";
import { connectWa, logoutWa, saveWaSettings } from "@/app/actions/wa";
import { WaAutoRefresh, WaTestForm } from "@/components/wa-widgets";
import { Button, Card, PageHeader } from "@/components/ui";
const STATE_LABEL: Record<string, string> = { open: "Tersambung", qr: "Menunggu scan QR", connecting: "Menyambung…", disconnected: "Belum tersambung" };

// Pengaturan notifikasi WhatsApp lewat wa-gateway (Baileys). Hanya Super Admin.

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function WhatsappPage() {
  useTitle("WhatsApp");
  return (
    <WithPage<any> name="admin-whatsapp">
      {(data) => {
  const { cfg, status, settings } = data;
  const waiting = status?.state === "qr" || status?.state === "connecting";

  return (
    <div className="max-w-3xl">
      <PageHeader title="WhatsApp" />
      <WaAutoRefresh active={waiting} />
      <div className="space-y-6">
        <Card className="space-y-3 p-4">
          <h2 className="font-semibold">Sambungan</h2>
          {!cfg ? (
            <p className="text-sm text-muted">
              Gateway belum diatur. Jalankan layanan <code>wa-gateway</code> di server, lalu isi <code>WA_GATEWAY_URL</code> dan <code>WA_GATEWAY_TOKEN</code> di <code>.env</code> POS. Lihat
              README bagian WhatsApp.
            </p>
          ) : !status ? (
            <p role="alert" className="rounded-md bg-danger-soft px-3 py-2 text-sm text-danger">
              Gateway tidak menjawab di {cfg.url}. Pastikan layanan wa-gateway berjalan dan tokennya sama.
            </p>
          ) : (
            <>
              <p className="text-sm">
                Status: <strong>{STATE_LABEL[status.state] ?? status.state}</strong>
                {status.me?.id ? <> · nomor {status.me.id.split(":")[0].split("@")[0]}</> : null}
              </p>
              <p className="text-sm text-muted">
                Antrean {status.queue} pesan · terkirim hari ini {status.sentToday}
              </p>
              {status.lastError ? <p className="text-sm text-danger">{status.lastError}</p> : null}
              {status.state === "qr" && status.qr ? (
                <div className="space-y-2">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img src={status.qr} alt="QR WhatsApp" className="h-64 w-64 rounded border border-line bg-white p-2" />
                  <p className="text-sm text-muted">Di HP dengan nomor notifikasi: WhatsApp → Perangkat tertaut → Tautkan perangkat, lalu pindai QR ini.</p>
                </div>
              ) : null}
              <div className="flex flex-wrap gap-2">
                {status.state !== "open" ? (
                  <form action={connectWa}>
                    <Button type="submit">{status.hasSession ? "Sambung ulang" : "Hubungkan (tampilkan QR)"}</Button>
                  </form>
                ) : null}
                {status.state === "open" || status.hasSession ? (
                  <form action={logoutWa}>
                    <Button type="submit" variant="danger">
                      Putuskan nomor
                    </Button>
                  </form>
                ) : null}
              </div>
            </>
          )}
          <p className="text-xs text-muted">
            Gateway ini memakai WhatsApp Web tidak resmi. Satu nomor dipakai semua toko di platform, jadi makin banyak pesan makin besar risiko diblokir. Pakai nomor khusus notifikasi (bukan nomor utama), kirim hanya pesan yang perlu, dan jangan untuk promosi massal. Batas kirim per menit dan per hari diatur di gateway (MAX_PER_MINUTE, MAX_PER_DAY).
          </p>
        </Card>

        <Card className="p-4">
          <h2 className="mb-3 font-semibold">Pesan otomatis</h2>
          <form action={saveWaSettings} className="space-y-2 text-sm">
            <label className="flex items-start gap-2">
              <input type="checkbox" name="trial" defaultChecked={settings.trial} className="mt-1" />
              <span>Pengingat langganan dan penghapusan data, ke nomor telepon toko yang pernah berlangganan (trial cukup lewat email dan notifikasi). Setiap usaha dibatasi 30 pesan WA/hari saat trial/Gratis, 500 saat berlangganan.</span>
            </label>
            <label className="flex items-start gap-2">
              <input type="checkbox" name="orderDone" defaultChecked={settings.orderDone} className="mt-1" />
              <span>&quot;Sudah selesai, silakan diambil&quot; ke pelanggan Laundry dan Bengkel (barangnya ditinggal). Satu pesan per pesanan. <b>Disarankan aktif.</b></span>
            </label>
            <label className="flex items-start gap-2">
              <input type="checkbox" name="receipt" defaultChecked={settings.receipt} className="mt-1" />
              <span>Struk dikirim lewat nomor gateway. Jika mati (disarankan), tombol kirim struk membuka WhatsApp di HP kasir sehingga terkirim dari nomor toko sendiri.</span>
            </label>
            <label className="flex items-start gap-2">
              <input type="checkbox" name="dailySummary" defaultChecked={settings.dailySummary} className="mt-1" />
              <span>Ringkasan penjualan harian pukul 21.00 WIB ke nomor telepon setiap toko.</span>
            </label>
            <label className="flex items-start gap-2">
              <input type="checkbox" name="queue" defaultChecked={settings.queue} className="mt-1" />
              <span>Antrean di tempat (Barber, Kafe, dll): nomor dibuat, sebentar lagi giliran, dipanggil, dan siap. Pelanggan sudah melihat layar TV dan halaman tiket, jadi sebaiknya mati supaya pesan dari satu nomor tidak terlalu banyak.</span>
            </label>
            <Button type="submit" variant="secondary">
              Simpan
            </Button>
          </form>
        </Card>

        {cfg ? (
          <Card className="p-4">
            <h2 className="mb-3 font-semibold">Kirim pesan tes</h2>
            <WaTestForm />
          </Card>
        ) : null}
      </div>
    </div>
  );
      }}
    </WithPage>
  );
}
