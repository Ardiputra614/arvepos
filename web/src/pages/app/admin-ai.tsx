import { WithPage, useTitle } from "@/runtime/page";
import { AiSettingsForm, AiTestButton } from "@/components/ai-admin";
import { Card, PageHeader } from "@/components/ui";
import { formatDateTime } from "@/lib/format";
// Pengaturan chat AI (asisten aplikasi + CS halaman utama). Hanya Super Admin.

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function AiAdminPage() {
  useTitle("Chat AI");
  return (
    <WithPage<any> name="admin-ai">
      {(data) => {
  const { cfg, settings, stats } = data;

  return (
    <div className="max-w-3xl">
      <PageHeader title="Chat AI" />
      <div className="space-y-6">
        <Card className="space-y-3 p-4">
          <h2 className="font-semibold">Model</h2>
          {cfg ? (
            <>
              <p className="text-sm">
                Endpoint <code>{cfg.baseUrl}</code> · model <code>{cfg.model}</code> · kunci API {cfg.apiKey ? "terisi" : "tidak dipakai"}
              </p>
              <AiTestButton />
            </>
          ) : (
            <p className="text-sm text-muted">
              Belum diatur. Isi <code>AI_BASE_URL</code> (mis. alamat 9router di VPS, diakhiri <code>/v1</code>), <code>AI_MODEL</code>, dan bila perlu <code>AI_API_KEY</code> di <code>.env</code>, lalu
              restart server. Chat AI tidak tampil sampai ini diisi.
            </p>
          )}
        </Card>
        <Card className="p-4">
          <h2 className="mb-3 font-semibold">Pengaturan</h2>
          <AiSettingsForm settings={settings} />
        </Card>
        <Card className="space-y-3 p-4">
          <h2 className="font-semibold">Pemakaian</h2>
          <p className="text-sm">
            Hari ini: <strong>{stats.todayApp}</strong> pertanyaan di aplikasi, <strong>{stats.todayPublic}</strong> di halaman utama. 7 hari: {stats.weekApp} dan {stats.weekPublic}.
          </p>
          <div>
            <h3 className="mb-2 text-sm font-semibold">Pertanyaan terbaru pengunjung (untuk melengkapi FAQ dan info tambahan)</h3>
            {stats.recentPublic.length ? (
              <ul className="divide-y divide-line text-sm">
                {stats.recentPublic.map((q: any, i: number) => (
                  <li key={i} className="flex gap-3 py-1.5">
                    <span className="shrink-0 text-xs text-muted">{formatDateTime(q.createdAt)}</span>
                    <span className="min-w-0 break-words">{q.content}</span>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="text-sm text-muted">Belum ada.</p>
            )}
          </div>
          <p className="text-xs text-muted">Riwayat chat disimpan 90 hari. Isi chat pengguna toko tidak ditampilkan di sini.</p>
        </Card>
      </div>
    </div>
  );
      }}
    </WithPage>
  );
}
