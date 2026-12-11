import { useState, type ReactNode } from "react";
import { WithPage, useTitle } from "@/runtime/page";
import { PLATFORM_SLUG } from "@/lib/config";
import { checkPaymentAction, markPaymentPaidAction, saveBrand, setTenantBusinessType, setTenantPlan, setTenantStatus, setTenantTrial } from "@/app/actions/admin";
import { accessOf } from "@/lib/subscription";
import { getBrandUploadSignature } from "@/app/actions/uploads";
import { ActionForm } from "@/components/action-form";
import { ImageUpload } from "@/components/image-upload";
import { SELECTABLE_TYPES, BUSINESS_TYPE_INFO } from "@/lib/business-types";
import { formatDate, formatDateTime, formatRupiah } from "@/lib/format";
import { Button, Card, Empty, PageHeader } from "@/components/ui";
import { sendNotification } from "@/app/actions/notifications";
import { Field, Input } from "@/components/ui";
import { AdminPushCard } from "@/components/admin-push";
const PAYMENT_LABEL: Record<string, string> = { PENDING: "Menunggu", PAID: "Lunas", EXPIRED: "Kedaluwarsa", FAILED: "Gagal" };

function wibDate(d0: Date | string | null): string {
  const d = d0 ? new Date(d0) : null;
  return d ? new Date(d.getTime() + 7 * 60 * 60 * 1000).toISOString().slice(0, 10) : "";
}

function countBy(rows: { tenantId: string; n: number }[]) {
  return new Map(rows.map((r) => [r.tenantId, r.n]));
}

/* eslint-disable @typescript-eslint/no-explicit-any */
type BackupStatus = { lastLocalAt: string | null; lastFile: string | null; lastSizeBytes: number | null; offsiteConfigured: boolean; encrypted: boolean; lastOffsiteAt: string | null; lastOffsiteOk: boolean | null; lastError: string | null };
function backupHealth(s: BackupStatus | null, now = Date.now()): { level: "ok" | "warn" | "bad"; message: string } {
  if (!s?.lastLocalAt) return { level: "bad", message: "Belum ada backup. Jadwalkan `npm run backup` harian lewat cron." };
  const ageH = (now - new Date(s.lastLocalAt).getTime()) / 3_600_000;
  if (ageH > 36) return { level: "bad", message: `Backup terakhir ${Math.floor(ageH)} jam lalu. Cek jadwal cron.` };
  if (!s.offsiteConfigured) return { level: "warn", message: "Backup hanya tersimpan di server ini. Isi BACKUP_COPY_CMD supaya ada salinan di luar server." };
  if (s.lastOffsiteOk === false) return { level: "bad", message: `Salin ke luar server gagal: ${s.lastError ?? "tidak diketahui"}` };
  if (!s.encrypted) return { level: "warn", message: "Salinan di luar server belum dienkripsi. Isi BACKUP_ENCRYPT_KEY." };
  return { level: "ok", message: "Backup harian tersimpan dan tersalin (terenkripsi) ke luar server." };
}
type Data = { plans: { code: string; name: string; active: boolean; isFree: boolean }[]; tenants: any[]; brand: { name: string; logoUrl: string | null }; imageUploadEnabled: boolean; revenue: number; now: string;
  users: Record<string, number>; products: Record<string, number>; sales: Record<string, number>; recentPayments: any[]; deletions: any[]; backup: BackupStatus | null };

export default function AdminPage() {
  useTitle("Kelola toko");
  return (
    <WithPage<Data> name="admin">
      {(data) => {
  const allPlans = data.plans;
  const planNames = new Map(allPlans.map((p) => [p.code, p.name]));
  const tenants = data.tenants;
  const users = new Map(Object.entries(data.users));
  const products = new Map(Object.entries(data.products));
  const sales = new Map(Object.entries(data.sales));
  const recentPayments = data.recentPayments.map((p) => ({ p, tenantName: p.tenantName }));
  const brand = data.brand;
  const now = new Date(data.now);
  const companies = tenants.filter((t) => !t.parentTenantId);
  const pro = companies.filter((t) => t.access?.state === "paid").length;
  const trial = companies.filter((t) => t.access?.state === "trial").length;
  const deletions = data.deletions;
  const suspended = tenants.filter((t) => t.status !== "active").length;
  const revenue = data.revenue;
  const stats = [
    { label: "Total toko", value: String(tenants.length) },
    { label: "Berlangganan Pro", value: String(pro) },
    { label: "Sedang trial", value: String(trial) },
    { label: "Ditangguhkan", value: String(suspended) },
    { label: "Pendapatan langganan", value: formatRupiah(revenue) },
  ];


  return (
    <>
      <PageHeader title="Kelola toko" />
      <div className="space-y-6">
        <BackupCard status={data.backup} />
        <AdminPushCard />
        <Card>
          <h2 className="border-b border-line px-4 py-3 font-semibold">Brand aplikasi</h2>
          <ActionForm action={saveBrand} className="grid max-w-xl gap-4 p-4">
            <Field label="Nama brand" hint="Tampil di halaman login, sidebar, dan judul tab browser.">
              <Input name="brandName" defaultValue={brand.name} required minLength={2} maxLength={40} />
            </Field>
            <Field label="Logo" hint="Disarankan persegi, latar transparan (PNG/SVG), maksimal 5 MB. Disimpan di Cloudinary folder pos/brand.">
              <ImageUpload name="logoUrl" initialUrl={brand.logoUrl} enabled={data.imageUploadEnabled} signAction={getBrandUploadSignature} alt="Logo brand" />
            </Field>
            <div>
              <Button type="submit">Simpan brand</Button>
            </div>
          </ActionForm>
        </Card>

        <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
          {stats.map((s) => (
            <Card key={s.label} className="p-4">
              <p className="text-sm text-muted">{s.label}</p>
              <p className="mt-1 text-xl font-bold tabular-nums">{s.value}</p>
            </Card>
          ))}
        </div>

        <Card>
          <h2 className="border-b border-line px-4 py-3 font-semibold">Daftar toko</h2>
          {tenants.length === 0 ? (
            <Empty title="Belum ada toko terdaftar" />
          ) : (
            <TenantSearch tenants={tenants}>
              {(shown) => (
            <ul className="divide-y divide-line">
              {shown.map((t) => {
                const access = t.access;
                const active = t.status === "active";
                return (
                  <li key={t.id} className="space-y-3 p-4">
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <div>
                        <p className="font-medium">
                          {t.name}
                          {!active ? <span className="ml-2 rounded-full bg-danger-soft px-2.5 py-0.5 text-xs font-semibold text-danger">Ditangguhkan</span> : null}
                        </p>
                        {t.owner || t.phone ? <p className="text-xs text-muted">{[t.owner, t.phone].filter(Boolean).join(" · ")}</p> : null}
                        <p className="text-xs text-muted">
                          {t.slug} · daftar {formatDate(t.createdAt)} · {users.get(t.id) ?? 0} pengguna · {products.get(t.id) ?? 0} produk ·{" "}
                          {sales.get(t.id) ?? 0} transaksi
                        </p>
                      </div>
                      <p className="text-sm">
                        {!access ? (
                          <span className="text-muted">Cabang (ikut toko induk)</span>
                        ) : access.state === "paid" ? (
                          <>
                            <strong>{planNames.get(t.planCode) ?? t.planCode}</strong>
                            {t.planExpiresAt ? ` · sampai ${formatDate(t.planExpiresAt)}` : " · tanpa batas waktu"}
                          </>
                        ) : access.state === "trial" ? (
                          <>
                            <strong>Trial</strong> · sampai {formatDate(access.trialEndsAt!)} (sisa {access.trialDaysLeft} hari)
                          </>
                        ) : (
                          <span className="text-muted">
                            <strong>Gratis</strong>
                            {access.freeSince ? ` · sejak ${formatDate(access.freeSince)}` : ""}
                            {access.everPaid ? " · pernah berlangganan" : " · belum pernah bayar"}
                          </span>
                        )}
                      </p>
                    </div>

                    <div className="flex flex-wrap items-end gap-3">
                      {/* key: setelah disimpan, React mereset form ke nilai lama; dengan key yang ikut berubah form dibuat ulang dengan nilai terbaru. */}
                      <form key={`${t.plan}-${t.planCode ?? ""}-${t.planExpiresAt ?? ""}-${t.branchQuota}`} action={setTenantPlan} className="flex flex-wrap items-end gap-3">
                        <input type="hidden" name="tenantId" value={t.id} />
                        <label className="text-sm">
                          <span className="mb-1 block font-medium">Paket</span>
                          <select name="planCode" defaultValue={t.plan === "pro" ? t.planCode : ""} className="rounded-md border border-line bg-surface px-3 py-2 text-sm">
                            <option value="">Belum berlangganan</option>
                            {allPlans.map((p) => (
                              <option key={p.code} value={p.code}>
                                {p.name}
                                {p.active ? "" : " (tidak dijual)"}
                              </option>
                            ))}
                          </select>
                        </label>
                        <label className="text-sm">
                          <span className="mb-1 block font-medium">Aktif sampai (kosong = tanpa batas)</span>
                          <input
                            type="date"
                            name="expiresAt"
                            defaultValue={wibDate(t.planExpiresAt)}
                            className="rounded-md border border-line bg-surface px-3 py-2 text-sm"
                          />
                        </label>
                        {!t.parentTenantId ? (
                          <label className="text-sm">
                            <span className="mb-1 block font-medium">Kuota cabang</span>
                            <input type="number" name="branchQuota" min={1} max={100} defaultValue={t.branchQuota} className="w-24 rounded-md border border-line bg-surface px-3 py-2 text-sm" />
                          </label>
                        ) : null}
                        <Button type="submit" variant="secondary">
                          Simpan paket
                        </Button>
                      </form>
                      {access && access.state !== "paid" ? (
                        <form action={setTenantTrial} className="flex flex-wrap items-end gap-3">
                          <input type="hidden" name="tenantId" value={t.id} />
                          <label className="text-sm">
                            <span className="mb-1 block font-medium">Trial (hari dari sekarang)</span>
                            <input type="number" name="days" min={1} max={60} defaultValue={7} className="w-24 rounded-md border border-line bg-surface px-3 py-2 text-sm" />
                          </label>
                          <Button type="submit" variant="secondary">
                            Atur trial
                          </Button>
                        </form>
                      ) : null}
                      <form key={t.businessType} action={setTenantBusinessType} className="flex flex-wrap items-end gap-3">
                        <input type="hidden" name="tenantId" value={t.id} />
                        <label className="text-sm">
                          <span className="mb-1 block font-medium">Jenis usaha</span>
                          <select name="businessType" defaultValue={t.businessType} className="rounded-md border border-line bg-surface px-3 py-2 text-sm">
                            {(t.businessType === "ANTREAN" ? [...SELECTABLE_TYPES, "ANTREAN" as const] : SELECTABLE_TYPES).map((b) => (
                              <option key={b} value={b}>
                                {BUSINESS_TYPE_INFO[b].label}
                              </option>
                            ))}
                          </select>
                        </label>
                        <Button type="submit" variant="secondary">
                          Ubah jenis
                        </Button>
                      </form>
                      <form action={setTenantStatus}>
                        <input type="hidden" name="tenantId" value={t.id} />
                        <input type="hidden" name="status" value={active ? "suspended" : "active"} />
                        <Button type="submit" variant={active ? "danger" : "primary"}>
                          {active ? "Tangguhkan toko" : "Aktifkan kembali"}
                        </Button>
                      </form>
                    </div>
                    <p className="text-xs text-muted">
                      Tanggal kosong pada paket Pro berarti tanpa batas waktu.
                      {t.parentTenantId ? " Toko ini adalah cabang: paket dan kuota mengikuti toko induknya." : " Kuota cabang menghitung toko ini sebagai 1."}
                    </p>
                    <form action={sendNotification} className="grid gap-2 rounded-md border border-line bg-paper p-3 sm:grid-cols-[180px_1fr_2fr_auto]"><input type="hidden" name="tenantId" value={t.id}/><Input name="title" placeholder="Judul notifikasi" required/><Input name="message" placeholder="Pesan untuk toko" required/><Button type="submit" variant="secondary">Kirim notifikasi</Button></form>
                  </li>
                );
              })}
            </ul>
              )}
            </TenantSearch>
          )}
        </Card>

        {deletions.length ? (
          <Card>
            <h2 className="border-b border-line px-4 py-3 font-semibold">Usaha yang datanya dihapus otomatis</h2>
            <ul className="divide-y divide-line text-sm">
              {deletions.map((d) => (
                <li key={d.id} className="px-4 py-3">
                  <p className="font-medium">
                    {d.tenantName}
                    {d.branchCount ? ` + ${d.branchCount} cabang` : ""}
                  </p>
                  <p className="text-xs text-muted">
                    {formatDateTime(d.createdAt)} · {d.ownerEmail ?? "-"} · {d.reason}
                  </p>
                </li>
              ))}
            </ul>
          </Card>
        ) : null}

        <Card>
          <h2 className="border-b border-line px-4 py-3 font-semibold">Pembayaran terbaru</h2>
          {recentPayments.length === 0 ? (
            <Empty title="Belum ada pembayaran" />
          ) : (
            <ul className="divide-y divide-line text-sm">
              {recentPayments.map(({ p, tenantName }) => (
                <li key={p.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
                  <div>
                    <p className="font-medium">
                      {tenantName} · {planNames.get(p.plan) ?? p.plan} {p.months} bulan{p.branches > 1 ? ` · ${p.branches} cabang` : ""}
                    </p>
                    <p className="text-xs text-muted">
                      {formatDateTime(p.createdAt)}
                      {p.trxId ? ` · trx ${p.trxId}` : ""}
                      {p.paidAt ? ` · lunas ${formatDateTime(p.paidAt)}` : ""}
                    </p>
                  </div>
                  <div className="text-right">
                    <p className="tabular-nums">{formatRupiah(p.amount)}</p>
                    <p className={p.status === "PAID" ? "text-xs font-medium text-brand" : "text-xs text-muted"}>{PAYMENT_LABEL[p.status] ?? p.status}</p>
                  </div>
                  {p.status !== "PAID" ? (
                    <div className="flex w-full flex-wrap items-start gap-2">
                      <ActionForm action={checkPaymentAction}>
                        <input type="hidden" name="paymentId" value={p.id} />
                        <Button type="submit" variant="secondary">Cek ke iPaymu</Button>
                      </ActionForm>
                      <details className="text-xs">
                        <summary className="cursor-pointer py-2 text-muted">Tandai lunas manual…</summary>
                        <ActionForm action={markPaymentPaidAction} className="mt-2 flex flex-wrap items-center gap-2">
                          <input type="hidden" name="paymentId" value={p.id} />
                          <Input name="note" placeholder="Bukti: no. transaksi iPaymu / mutasi" className="w-64" maxLength={200} required />
                          <Button type="submit">Tandai lunas</Button>
                        </ActionForm>
                      </details>
                    </div>
                  ) : null}
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
      }}
    </WithPage>
  );
}

/** Status backup harian (dibaca dari BACKUP_DIR/status.json yang ditulis `npm run backup`). */
function BackupCard({ status }: { status: BackupStatus | null }) {
  const s = status;
  const h = backupHealth(s);
  const tone = h.level === "ok" ? "border-brand/40 bg-brand-soft" : h.level === "warn" ? "border-tag bg-tag/20" : "border-danger/40 bg-danger-soft";
  return (
    <Card className={`flex flex-wrap items-start gap-4 border p-4 ${tone}`}>
      <span aria-hidden className="text-2xl">{h.level === "ok" ? "✅" : h.level === "warn" ? "⚠️" : "⛔"}</span>
      <div className="min-w-0 flex-1 text-sm">
        <p className="font-bold">Backup database</p>
        <p>{h.message}</p>
        {s?.lastLocalAt ? (
          <p className="mt-1 text-xs text-muted">
            Terakhir {formatDateTime(new Date(s.lastLocalAt))}
            {s.lastSizeBytes ? ` · ${(s.lastSizeBytes / 1024 / 1024).toFixed(1)} MB` : ""}
            {s.lastOffsiteAt ? ` · tersalin ke luar server ${formatDateTime(new Date(s.lastOffsiteAt))}` : ""}
          </p>
        ) : null}
      </div>
    </Card>
  );
}

// Cari toko di Kelola toko: nama, slug, owner (nama/email), atau nomor HP, plus filter status.
/* eslint-disable @typescript-eslint/no-explicit-any */
const STATUS_FILTER: { value: string; label: string; test: (t: any) => boolean }[] = [
  { value: "", label: "Semua", test: () => true },
  { value: "trial", label: "Trial", test: (t) => t.access?.state === "trial" },
  { value: "paid", label: "Berlangganan", test: (t) => t.access?.state === "paid" },
  { value: "free", label: "Gratis", test: (t) => t.access?.state === "free" },
  { value: "branch", label: "Cabang", test: (t) => !!t.parentTenantId },
  { value: "suspended", label: "Ditangguhkan", test: (t) => t.status !== "active" },
];

function TenantSearch({ tenants, children }: { tenants: any[]; children: (shown: any[]) => ReactNode }) {
  const [q, setQ] = useState("");
  const [status, setStatus] = useState("");
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  const digits = q.replace(/\D/g, "");
  const test = STATUS_FILTER.find((f) => f.value === status)?.test ?? (() => true);
  const shown = tenants.filter((t) => {
    if (!test(t)) return false;
    if (!words.length) return true;
    const hay = [t.name, t.slug, t.owner, t.phone, t.id].filter(Boolean).join(" ").toLowerCase();
    const phone = String(t.phone ?? "").replace(/\D/g, "");
    return words.every((w) => hay.includes(w)) || (digits.length >= 4 && phone.includes(digits.replace(/^0/, "")));
  });
  return (
    <>
      <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-3">
        <input
          type="search"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Cari nama toko, slug, owner, email, atau nomor HP"
          aria-label="Cari toko"
          data-testid="admin-tenant-search"
          className="min-w-0 flex-1 rounded-md border border-line bg-surface px-3 py-2 text-sm"
        />
        <select value={status} onChange={(e) => setStatus(e.target.value)} aria-label="Filter status" className="rounded-md border border-line bg-surface px-3 py-2 text-sm">
          {STATUS_FILTER.map((f) => (
            <option key={f.value} value={f.value}>{f.label}</option>
          ))}
        </select>
        <span className="text-xs text-muted" data-testid="admin-tenant-count">{shown.length} dari {tenants.length} toko</span>
      </div>
      {shown.length ? children(shown) : <p className="p-4 text-sm text-muted">Tidak ada toko yang cocok.</p>}
    </>
  );
}
/* eslint-enable @typescript-eslint/no-explicit-any */
