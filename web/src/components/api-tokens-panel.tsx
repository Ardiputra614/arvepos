import { revokeApiToken } from "@/app/actions/api-tokens";
import { Button } from "@/components/ui";

export type ApiTokenRow = {
  id: string;
  name: string;
  createdAt: string;
  lastUsedAt: string | null;
  expiresAt: string;
};

function fmt(iso: string | null) {
  if (!iso) return "belum pernah";
  return new Date(iso).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", dateStyle: "medium", timeStyle: "short" });
}

// HP yang sedang login ke aplikasi dengan akun ini. Mengeluarkan HP langsung mencabut aksesnya ke /api/v1.
export function ApiTokensPanel({ tokens }: { tokens: ApiTokenRow[] }) {
  return (
    <div className="space-y-3 p-4">
      <div>
        <h2 className="font-semibold">HP yang login ke aplikasi</h2>
        <p className="mt-1 text-sm text-muted">Keluarkan HP yang hilang atau tidak dipakai lagi. Mengganti password juga mengeluarkan semua HP.</p>
      </div>
      {tokens.length === 0 ? (
        <p className="text-sm text-muted">Belum ada HP yang login dengan akun ini.</p>
      ) : (
        <ul className="divide-y divide-line text-sm">
          {tokens.map((t) => (
            <li key={t.id} className="flex flex-wrap items-center justify-between gap-2 py-3">
              <div>
                <p className="font-medium">{t.name}</p>
                <p className="text-xs text-muted">
                  login {fmt(t.createdAt)} · terakhir dipakai {fmt(t.lastUsedAt)} · berlaku sampai {fmt(t.expiresAt)}
                </p>
              </div>
              <form action={revokeApiToken}>
                <input type="hidden" name="tokenId" value={t.id} />
                <Button type="submit" variant="secondary">
                  Keluarkan
                </Button>
              </form>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
