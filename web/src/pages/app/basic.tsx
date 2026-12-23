import { MyPinCard } from "@/components/pos-settings-card";
import Link from "next/link";
import { saveCategory } from "@/app/actions/categories";
import { addMaterial, purchaseMaterial, saveRecipe, produce, recordMaterialWaste } from "@/app/actions/materials";
import { deleteNotification, deleteReadNotifications, markAllNotificationsRead, markNotificationRead } from "@/app/actions/notifications";
import { addExpense, addSupplier } from "@/app/actions/operations";
import { ShiftPanel, type ShiftReport } from "@/components/shift-panel";
import { updateUser } from "@/app/actions/users";
import { changeOwnPassword, minPasswordLength } from "@/app/actions/my-account";
import { ActionForm } from "@/components/action-form";
import { SearchSelect } from "@/components/search-select";
import { Badge, Button, Card, Empty, Field, Input, PageHeader } from "@/components/ui";
import { CustomerForm } from "@/components/customer-form";
import { ExportLink } from "@/components/export-panel";
import { UserForm } from "@/components/user-form";
import { StockForm, type StockProduct } from "@/components/stock-form";
import { StockOpnameForm } from "@/components/stock-opname-form";
import { CategoryRow } from "@/components/category-row";
import { Icon } from "@/components/icons";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { ROLE_LABEL, type Role } from "@/lib/roles";
import { WithPage, useTitle, d } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";
import { useSearchParams } from "react-router";

// Padanan halaman sederhana di app/(app)/*: kategori, bahan, notifikasi, operasional, pelanggan, pengguna, riwayat, stok, akun, catatan.

type Row<T> = { rows: T[] };

export function CategoriesPage() {
  useTitle("Kategori");
  return (
    <WithPage<Row<{ id: string; name: string; description: string | null; products: number }>> name="categories">
      {({ rows }) => (
        <>
          <PageHeader title="Kategori" />
          <div className="space-y-5">
            <Card className="p-4">
              <ActionForm action={saveCategory} className="grid gap-3 sm:grid-cols-[1fr_2fr_auto]">
                <Field label="Nama"><Input name="name" required maxLength={60} /></Field>
                <Field label="Keterangan"><Input name="description" maxLength={300} /></Field>
                <Button type="submit" className="self-end">Tambah kategori</Button>
              </ActionForm>
            </Card>
            <Card>
              {rows.length === 0 ? (
                <Empty title="Belum ada kategori">Tambahkan kategori untuk mengelompokkan produk.</Empty>
              ) : (
                rows.map((c) => <CategoryRow key={c.id} c={c} manage />)
              )}
            </Card>
          </div>
        </>
      )}
    </WithPage>
  );
}

type MaterialsData = {
  suppliers: { id: string; name: string }[];
  materials: { id: string; sku: string; name: string; stock: number }[];
  products: { id: string; sku: string; name: string }[];
  recipes: { id: string; product: string; material: string; qty: number }[];
  annual: { year: string; cost: number; qty: number }[];
  year: number;
};

export function MaterialsPage() {
  useTitle("Bahan & Produksi");
  return (
    <WithPage<MaterialsData> name="materials">
      {({ suppliers, materials, products, recipes, annual, year }) => (
        <>
          <PageHeader title="Bahan & Produksi" />
          <div className="space-y-5">
            <Card className="p-4"><h2 className="mb-3 font-semibold">Tambah bahan</h2><ActionForm action={addMaterial} className="grid gap-3 sm:grid-cols-3"><Field label="SKU"><Input name="sku" required /></Field><Field label="Nama bahan"><Input name="name" placeholder="Akrilik lembaran" required /></Field><Field label="Barcode"><Input name="barcode" /></Field><Field label="Satuan"><Input name="unit" defaultValue="lembar" required /></Field><Field label="Modal terakhir"><Input name="purchaseCost" type="number" min={0} step="any" /></Field><Field label="Stok awal"><Input name="stock" type="number" min={0} step="any" /></Field><Button type="submit">Simpan bahan</Button></ActionForm></Card>
            <Card className="p-4"><h2 className="mb-3 font-semibold">Pembelian bahan</h2><ActionForm action={purchaseMaterial} className="grid gap-3 sm:grid-cols-4"><Field label="Bahan"><SearchSelect name="materialId" required ariaLabel="Bahan" placeholder="Cari bahan…" options={materials.map((m) => ({ value: m.id, label: m.name, hint: m.sku }))} /></Field><Field label="Qty"><Input name="qty" type="number" step="any" min={0.01} required /></Field><Field label="Harga satuan"><Input name="unitCost" type="number" step="any" min={0} required /></Field><Field label="Supplier"><SearchSelect name="supplierId" ariaLabel="Supplier" placeholder="Tanpa supplier" options={[{ value: "", label: "Tanpa supplier" }, ...suppliers.map((s) => ({ value: s.id, label: s.name }))]} /></Field><Button type="submit">Catat pembelian</Button></ActionForm></Card>
            <Card className="p-4"><h2 className="mb-3 font-semibold">Waste / bahan terbuang</h2><ActionForm action={recordMaterialWaste} className="grid gap-3 sm:grid-cols-3"><Field label="Bahan"><SearchSelect name="materialId" required ariaLabel="Bahan" placeholder="Cari bahan…" options={materials.map((m) => ({ value: m.id, label: m.name, hint: `stok ${m.stock}` }))} /></Field><Field label="Qty terbuang"><Input name="qty" type="number" min="0.0001" step="any" required /></Field><Field label="Alasan"><Input name="reason" placeholder="Salah potong / rusak / sisa" /></Field><Button type="submit">Catat waste</Button></ActionForm></Card>
            <Card className="p-4"><h2 className="mb-3 font-semibold">Resep konversi bahan → produk</h2><ActionForm action={saveRecipe} className="grid gap-3 sm:grid-cols-3"><Field label="Produk jadi"><SearchSelect name="productId" required ariaLabel="Produk" placeholder="Cari produk…" options={products.map((p) => ({ value: p.id, label: p.name, hint: p.sku }))} /></Field><Field label="Bahan"><SearchSelect name="materialId" required ariaLabel="Bahan" placeholder="Cari bahan…" options={materials.map((m) => ({ value: m.id, label: m.name, hint: m.sku }))} /></Field><Field label="Kebutuhan / 1 produk"><Input name="qtyPerUnit" type="number" step="any" min={0.0001} required /></Field><Button type="submit">Simpan resep</Button></ActionForm><div className="mt-4 divide-y divide-line">{recipes.map((r) => <p key={r.id} className="py-2 text-sm">{r.product} membutuhkan <b>{r.qty}</b> {r.material}</p>)}</div></Card>
            <Card className="p-4"><h2 className="mb-3 font-semibold">Produksi produk jadi</h2><ActionForm action={produce} className="grid gap-3 sm:grid-cols-2"><Field label="Produk"><SearchSelect name="productId" required ariaLabel="Produk" placeholder="Cari produk…" options={products.map((p) => ({ value: p.id, label: p.name, hint: p.sku }))} /></Field><Field label="Jumlah dibuat"><Input name="qty" type="number" min={1} step={1} required /></Field><Button type="submit">Produksi</Button></ActionForm></Card>
            <Card><h2 className="border-b border-line px-4 py-3 font-semibold">Ringkasan pembelian per tahun</h2><div className="overflow-x-auto"><table className="w-full text-sm"><thead><tr className="border-b border-line"><th className="p-3 text-left">Tahun</th><th className="p-3 text-right">Qty</th><th className="p-3 text-right">Total modal</th></tr></thead><tbody>{annual.map((a) => <tr key={a.year} className="border-b border-line"><td className="p-3">{a.year}{Number(a.year) === year ? <span className="ml-2 text-xs text-brand">tahun ini</span> : null}</td><td className="p-3 text-right">{a.qty}</td><td className="p-3 text-right">{formatRupiah(Math.round(a.cost))}</td></tr>)}</tbody></table></div></Card>
          </div>
        </>
      )}
    </WithPage>
  );
}

export function NotificationsPage() {
  useTitle("Notifikasi");
  const user = useUser();
  // Notifikasi berlaku untuk seluruh pengguna toko: hanya Owner/Admin yang bisa menghapus.
  const canDelete = user.role === "OWNER" || user.role === "ADMIN";
  return (
    <WithPage<Row<{ id: string; title: string; message: string; readAt: string | null }>> name="notifications">
      {({ rows }) => (
        <>
          <PageHeader title="Notifikasi">
            <div className="flex flex-wrap gap-2">
              {rows.some((n) => !n.readAt) ? <form action={markAllNotificationsRead}><button className="rounded-md border border-line bg-surface px-3 py-2 text-sm font-semibold hover:bg-brand-soft">Tandai semua dibaca</button></form> : null}
              {canDelete && rows.some((n) => n.readAt) ? <form action={deleteReadNotifications}><button data-testid="notif-delete-read" className="rounded-md border border-line bg-surface px-3 py-2 text-sm font-semibold text-danger hover:bg-danger-soft">Hapus yang sudah dibaca</button></form> : null}
            </div>
          </PageHeader>
          <Card>
            {rows.length === 0 ? <Empty title="Belum ada notifikasi" /> : (
              <ul className="divide-y divide-line">
                {rows.map((n) => (
                  <li key={n.id} className={`p-4 ${!n.readAt ? "bg-brand-soft/40" : ""}`}>
                    <div className="flex justify-between gap-3">
                      <div><b>{n.title}</b><p className="mt-1 text-sm text-muted whitespace-pre-wrap">{n.message}</p></div>
                      <div className="flex shrink-0 flex-col items-end gap-2">
                        {!n.readAt ? <form action={markNotificationRead.bind(null, n.id)}><button className="whitespace-nowrap text-xs text-brand underline">Tandai dibaca</button></form> : null}
                        {canDelete ? <form action={deleteNotification.bind(null, n.id)}><button aria-label={`Hapus notifikasi ${n.title}`} className="whitespace-nowrap text-xs text-danger underline">Hapus</button></form> : null}
                      </div>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </>
      )}
    </WithPage>
  );
}

type OpsData = {
  all: boolean; canShift: boolean; canSupplier: boolean; canExpense: boolean;
  suppliers: { id: string; name: string; phone: string | null }[];
  expenses: { id: string; category: string; note: string | null; amount: number }[];
  shifts: { id: string; userId: string; openedAt: string; closedAt: string | null; openingCash: number; closingCash: number | null; difference: number | null }[];
  current: ShiftReport | null;
};

export function OperationsPage() {
  return (
    <WithPage<OpsData> name="operations">
      {({ all, canShift, canSupplier, canExpense, suppliers, expenses, shifts, current }) => {
        return (
          <>
            <Title t={all ? "Operasional" : "Shift kasir"} />
            <PageHeader title={all ? "Operasional" : "Shift kasir"} />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-2 [&>*]:min-w-0">
              {canSupplier ? <Card className="p-4"><h2 className="mb-3 font-semibold">Supplier</h2><ActionForm action={addSupplier} className="grid gap-3 sm:grid-cols-2"><Field label="Nama"><Input name="name" required /></Field><Field label="Telepon"><Input name="phone" /></Field><Field label="Alamat"><Input name="address" /></Field><Button type="submit">Tambah supplier</Button></ActionForm><ul className="mt-4 divide-y divide-line">{suppliers.map((s) => <li key={s.id} className="py-2 text-sm"><b>{s.name}</b>{s.phone ? ` · ${s.phone}` : ""}</li>)}</ul></Card> : null}
              {canExpense ? <Card className="p-4"><h2 className="mb-3 font-semibold">Biaya operasional</h2><ActionForm action={addExpense} className="grid gap-3 sm:grid-cols-2"><Field label="Kategori"><Input name="category" placeholder="Listrik / sewa / gaji" required /></Field><Field label="Jumlah"><Input name="amount" type="number" min="1" required /></Field><Field label="Keterangan"><Input name="note" /></Field><Button type="submit">Catat biaya</Button></ActionForm><ul className="mt-4 divide-y divide-line">{expenses.map((e) => <li key={e.id} className="flex justify-between py-2 text-sm"><span>{e.category}<small className="ml-2 text-muted">{e.note}</small></span><b>{formatRupiah(e.amount)}</b></li>)}</ul></Card> : null}
              {canShift ? <ShiftPanel current={current} shifts={shifts} showUser={all} /> : null}
            </div>
          </>
        );
      }}
    </WithPage>
  );
}

function Title({ t }: { t: string }) {
  useTitle(t);
  return null;
}

const CUSTOMER_TYPE: Record<string, string> = { GENERAL: "Umum", MEMBER: "Member", WHOLESALE: "Grosir" };

export function CustomersPage() {
  useTitle("Pelanggan");
  return (
    <WithPage<Row<{ id: string; name: string; customerType: string; points: number; phone: string | null; email: string | null; visits: number; spent: number; address: string | null; due: number }>> name="customers">
      {({ rows }) => (
        <>
          <PageHeader title="Pelanggan">
            <ExportLink kind="customers" label="Unduh CSV pelanggan" />
          </PageHeader>
          <div className="space-y-6">
            <Card>
              <h2 className="border-b border-line px-4 py-3 font-semibold">Tambah pelanggan</h2>
              <CustomerForm />
            </Card>
            <Card className="overflow-x-auto">
              {rows.length === 0 ? (
                <Empty title="Belum ada pelanggan">Pelanggan yang kamu tambahkan bisa dipilih saat transaksi di kasir.</Empty>
              ) : (
                <table className="w-full text-sm">
                  <thead>
                    <tr className="border-b border-line text-left text-muted">
                      <th className="px-4 py-3 font-medium">Nama</th>
                      <th className="px-4 py-3 font-medium">Level</th><th className="px-4 py-3 font-medium">Poin</th><th className="px-4 py-3 font-medium">Kontak</th>
                      <th className="px-4 py-3 text-right font-medium">Transaksi</th>
                      <th className="px-4 py-3 text-right font-medium">Total belanja</th>
                      <th className="px-4 py-3 text-right font-medium">Piutang</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((c) => (
                      <tr key={c.id} className="border-b border-line last:border-0">
                        <td className="px-4 py-3 font-medium">{c.name}{c.address ? <span className="block text-xs font-normal text-muted">{c.address}</span> : null}</td>
                        <td className="px-4 py-3 text-muted">{CUSTOMER_TYPE[c.customerType] ?? c.customerType}</td><td className="px-4 py-3 text-right font-semibold">{c.points}</td><td className="px-4 py-3 text-muted">{[c.phone, c.email].filter(Boolean).join(" · ") || "-"}</td>
                        <td className="px-4 py-3 text-right">{c.visits}</td>
                        <td className="px-4 py-3 text-right">{formatRupiah(c.spent)}</td>
                        <td className="px-4 py-3 text-right">{c.due > 0 ? <Link href={`/receivables?q=${encodeURIComponent(c.name)}`} className="font-semibold text-danger underline">{formatRupiah(c.due)}</Link> : "-"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </Card>
          </div>
        </>
      )}
    </WithPage>
  );
}

export function UsersPage() {
  useTitle("Pengguna");
  const actor = useUser();
  return (
    <WithPage<{ roles: Role[]; rows: { id: string; name: string; email: string; role: string; active: boolean }[] }> name="users">
      {({ roles, rows }) => (
        <>
          <PageHeader title="Pengguna" />
          <div className="space-y-6">
            <Card>
              <h2 className="border-b border-line px-4 py-3 font-semibold">Tambah pengguna</h2>
              <UserForm roles={roles} />
            </Card>
            <Card>
              <h2 className="border-b border-line px-4 py-3 font-semibold">Daftar pengguna</h2>
              <ul className="divide-y divide-line">
                {rows.map((u) => {
                  const editable = u.id !== actor.id && (roles as string[]).includes(u.role);
                  return (
                    <li key={u.id} className="p-4">
                      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                        <div>
                          <p className="font-medium">
                            {u.name}
                            {u.id === actor.id ? <span className="ml-2 text-xs text-muted">(kamu)</span> : null}
                            {!u.active ? <span className="ml-2 rounded-full bg-danger-soft px-2.5 py-0.5 text-xs font-semibold text-danger">Nonaktif</span> : null}
                          </p>
                          <p className="text-sm text-muted">{u.email}</p>
                        </div>
                        {!editable ? <span className="rounded-full bg-brand-soft px-3 py-1 text-xs font-semibold text-brand">{ROLE_LABEL[u.role as Role] ?? u.role}</span> : null}
                      </div>
                      {editable ? (
                        <ActionForm action={updateUser} className="flex flex-wrap items-end gap-3">
                          <input type="hidden" name="userId" value={u.id} />
                          <label className="text-sm">
                            <span className="mb-1 block font-medium">Peran</span>
                            <select name="role" defaultValue={u.role} className="rounded-md border border-line bg-surface px-3 py-2 text-sm">
                              {roles.map((r) => <option key={r} value={r}>{ROLE_LABEL[r]}</option>)}
                            </select>
                          </label>
                          <label className="text-sm">
                            <span className="mb-1 block font-medium">Password baru</span>
                            <input name="newPassword" type="password" minLength={8} placeholder="Kosongkan jika tidak diubah" autoComplete="new-password" className="rounded-md border border-line bg-surface px-3 py-2 text-sm" />
                          </label>
                          <label className="flex items-center gap-2 pb-2 text-sm">
                            <input type="checkbox" name="active" defaultChecked={u.active} className="size-4 accent-brand" />
                            Akun aktif
                          </label>
                          <Button type="submit" variant="secondary">Simpan</Button>
                        </ActionForm>
                      ) : null}
                    </li>
                  );
                })}
              </ul>
            </Card>
          </div>
        </>
      )}
    </WithPage>
  );
}

const AUDIT_LABEL: Record<string, string> = {
  SALE_VOID: "Batal transaksi", PRICE_CHANGE: "Ubah harga/modal", STOCK_ADJUST: "Penyesuaian stok", PASSWORD_RESET: "Reset password",
  STORE_CREATE: "Usaha dibuat", BUSINESS_TYPE_CHANGE: "Jenis usaha diubah", OFFLINE_SALE: "Penjualan offline perlu dicek",
  SUPERVISOR_APPROVAL: "Persetujuan supervisor", OFFLINE_APPROVAL: "Persetujuan offline perlu ditinjau",
};

export function AuditPage() {
  useTitle("Riwayat perubahan");
  return (
    <WithPage<Row<{ id: string; action: string; detail: string; createdAt: string; userName: string | null }>> name="audit">
      {({ rows }) => (
        <>
          <PageHeader title="Riwayat perubahan" />
          <p className="mb-4 text-sm text-muted">Menampilkan 300 perubahan terakhir: pembatalan transaksi, perubahan harga dan modal, penyesuaian stok, dan reset password.</p>
          <Card>
            {rows.length === 0 ? <Empty title="Belum ada perubahan tercatat" /> : (
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead><tr className="border-b border-line"><th className="p-2 text-left">Waktu</th><th className="p-2 text-left">Oleh</th><th className="p-2 text-left">Jenis</th><th className="p-2 text-left">Detail</th></tr></thead>
                  <tbody>
                    {rows.map((r) => (
                      <tr key={r.id} className="border-b border-line align-top">
                        <td className="p-2 whitespace-nowrap">{d(r.createdAt).toLocaleString("id-ID", { timeZone: "Asia/Jakarta" })}</td>
                        <td className="p-2">{r.userName ?? "(akun dihapus)"}</td>
                        <td className="p-2">{AUDIT_LABEL[r.action] ?? r.action}</td>
                        <td className="p-2">{r.detail}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </>
      )}
    </WithPage>
  );
}

const STOCK_TYPE: Record<string, string> = { SALE: "Terjual", RESTOCK: "Barang masuk", ADJUST: "Koreksi", VOID: "Transaksi dibatalkan", RETURN: "Retur penjualan" };
type StockData = {
  products: StockProduct[];
  low: { id: string; name: string; stock: number; minStock: number }[];
  history: { id: string; type: string; qty: number; note: string | null; createdAt: string; product: string; user: string }[];
};

export function StockPage() {
  useTitle("Stok");
  return (
    <WithPage<StockData> name="stock">
      {({ products, low, history }) => (
        <>
          <PageHeader title="Stok" />
          <div className="space-y-6">
            <Card>
              <h2 className="border-b border-line px-4 py-3 font-semibold">Catat perubahan stok</h2>
              <StockForm products={products} />
            </Card>
            <Card><h2 className="border-b border-line px-4 py-3 font-semibold">Stock opname</h2><StockOpnameForm products={products} /></Card>
            <Card>
              <h2 className="border-b border-line px-4 py-3 font-semibold">Stok menipis</h2>
              {low.length === 0 ? <Empty title="Semua stok aman" /> : (
                <ul className="divide-y divide-line">
                  {low.map((p) => (
                    <li key={p.id} className="flex items-center justify-between px-4 py-3 text-sm">
                      <span>{p.name}</span>
                      {p.stock < 0 ? <span className="rounded-full bg-danger-soft px-2.5 py-0.5 font-semibold text-danger">minus {p.stock}: input barang masuk / opname</span> : <span className="rounded-full bg-warn-soft px-2.5 py-0.5 font-semibold text-[#6b4f00]">sisa {p.stock} (batas {p.minStock})</span>}
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card className="overflow-x-auto">
              <h2 className="border-b border-line px-4 py-3 font-semibold">Riwayat terbaru</h2>
              {history.length === 0 ? <Empty title="Belum ada pergerakan stok" /> : (
                <table className="w-full text-sm">
                  <tbody>
                    {history.map((h) => (
                      <tr key={h.id} className="border-b border-line last:border-0">
                        <td className="px-4 py-3">
                          <p className="font-medium">{h.product}</p>
                          <p className="text-xs text-muted">{STOCK_TYPE[h.type] ?? h.type} · {h.user}{h.note ? ` · ${h.note}` : ""}</p>
                        </td>
                        <td className="px-4 py-3 text-right text-muted">{formatDateTime(d(h.createdAt))}</td>
                        <td className={`px-4 py-3 text-right font-semibold ${h.qty < 0 ? "text-danger" : "text-brand"}`}>{h.qty > 0 ? "+" : ""}{h.qty}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </Card>
          </div>
        </>
      )}
    </WithPage>
  );
}

export function AccountPage() {
  useTitle("Akun saya");
  const user = useUser();
  const min = user.role === "SUPERADMIN" ? 12 : 8;
  void minPasswordLength;
  return (
    <div className="max-w-xl space-y-5">
      <PageHeader title="Akun saya" subtitle="Data login dan password akunmu sendiri." />
      <Card className="space-y-1 p-5 text-sm">
        <p><span className="text-muted">Nama:</span> <b>{user.name}</b></p>
        <p><span className="text-muted">Email login:</span> <b>{user.email}</b></p>
        <p><span className="text-muted">Peran:</span> {ROLE_LABEL[user.role as Role] ?? user.role}</p>
      </Card>
      <Card className="space-y-3 p-5">
        <h2 className="font-semibold">Ganti password</h2>
        <ActionForm action={changeOwnPassword} className="space-y-3">
          <Field label="Password lama"><Input name="current" type="password" autoComplete="current-password" required /></Field>
          <Field label={`Password baru (minimal ${min} karakter)`}><Input name="password" type="password" autoComplete="new-password" minLength={min} maxLength={72} required /></Field>
          <Field label="Ulangi password baru"><Input name="confirm" type="password" autoComplete="new-password" minLength={min} maxLength={72} required /></Field>
          <Button type="submit">Ganti password</Button>
        </ActionForm>
        <p className="text-xs text-muted">Setelah diganti, semua HP dan browser lain yang memakai akun ini otomatis keluar. Browser ini tetap masuk.</p>
      </Card>
      {user.role === "SUPERADMIN" ? null : <MyPinCard />}
    </div>
  );
}

type Note = { id: string; title: string | null; body: string; isPrivate: boolean; pinned: boolean; author: string | null; mine: boolean; canEdit: boolean; createdAt: string; updatedAt: string };
const NOTE_FILTERS = [{ key: "", label: "Semua" }, { key: "team", label: "Tim" }, { key: "mine", label: "Tulisan saya" }];

export function NotesPage() {
  useTitle("Catatan");
  const [sp] = useSearchParams();
  const q = sp.get("q") ?? "";
  const f = sp.get("f");
  const only = f === "mine" || f === "team" ? f : undefined;
  const qs = (k: string) => `/notes?${new URLSearchParams({ ...(q ? { q } : {}), ...(k ? { f: k } : {}) })}`;
  return (
    <WithPage<{ notes: Note[] }> name="notes">
      {({ notes }) => (
        <>
          <PageHeader title="Catatan" subtitle="Catatan biasa untuk kamu dan tim: jadwal, nomor supplier, pesan antar-shift, apa saja.">
            <Link href="/notes/new" className="inline-flex items-center gap-2 rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink shadow-sm shadow-brand/30">
              <Icon name="notes" className="size-4" /> Catatan baru
            </Link>
          </PageHeader>
          {sp.get("simpan") ? <p role="status" className="mb-4 rounded-lg bg-brand-soft px-3 py-2 text-sm text-brand">Catatan disimpan.</p> : null}
          <div className="mb-5 flex flex-wrap items-center gap-3">
            <form className="flex min-w-0 flex-1 gap-2 sm:max-w-md" method="get" action="/notes">
              {only ? <input type="hidden" name="f" value={only} /> : null}
              <input name="q" defaultValue={q} placeholder="Cari judul atau isi…" aria-label="Cari catatan" className="min-w-0 flex-1 rounded-lg border border-line bg-surface px-3 py-2 text-sm" />
              <button className="rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold hover:border-brand">Cari</button>
            </form>
            <div className="flex rounded-xl border border-line bg-surface p-1">
              {NOTE_FILTERS.map((x) => (
                <Link key={x.key} href={qs(x.key)} className={`rounded-lg px-3 py-1.5 text-sm font-semibold ${(only ?? "") === x.key ? "bg-ink text-surface" : "text-muted hover:text-ink"}`}>{x.label}</Link>
              ))}
            </div>
          </div>
          {notes.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-line bg-surface/70 px-6 py-14 text-center">
              <p className="text-lg font-bold">{q ? "Tidak ada catatan yang cocok" : "Belum ada catatan"}</p>
              <p className="mt-1 text-sm text-muted">{q ? "Coba kata lain." : "Tulis catatan pertama: jadwal belanja, kontak supplier, atau pesan untuk tim."}</p>
              {q ? null : <Link href="/notes/new" className="mt-4 inline-flex rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-brand-ink">Tulis catatan</Link>}
            </div>
          ) : (
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
              {notes.map((n) => {
                const edited = d(n.updatedAt).getTime() - d(n.createdAt).getTime() > 60_000;
                return (
                  <article key={n.id} className={`flex min-w-0 flex-col rounded-2xl border bg-surface p-4 shadow-sm ${n.pinned ? "border-tag ring-2 ring-tag/40" : "border-line"}`}>
                    <div className="flex items-start gap-2">
                      <Link href={`/notes/${n.id}`} className="min-w-0 flex-1">
                        <h2 className="line-clamp-2 font-bold">{n.title || <span className="text-muted">Tanpa judul</span>}</h2>
                      </Link>
                      {n.canEdit ? (
                        <form action={togglePinAction}>
                          <input type="hidden" name="id" value={n.id} />
                          <input type="hidden" name="pinned" value={n.pinned ? "0" : "1"} />
                          <button className={`rounded-lg px-2 py-1 text-sm ${n.pinned ? "bg-tag/40" : "opacity-40 hover:opacity-100"}`} aria-label={n.pinned ? "Lepas sematan" : "Sematkan"} title={n.pinned ? "Lepas sematan" : "Sematkan"}>📌</button>
                        </form>
                      ) : null}
                    </div>
                    <Link href={`/notes/${n.id}`} className="mt-2 flex-1">
                      <p className="line-clamp-6 whitespace-pre-line break-words text-sm text-ink/80">{n.body || <span className="text-muted">Kosong</span>}</p>
                    </Link>
                    <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1 border-t border-line pt-3 text-xs text-muted">
                      {n.isPrivate ? <Badge tone="purple">🔒 pribadi</Badge> : null}
                      <span>Dibuat {formatDateTime(d(n.createdAt))}</span>
                      {n.author ? <span>· {n.mine ? "saya" : n.author}</span> : null}
                      {edited ? <span className="w-full">Diubah {formatDateTime(d(n.updatedAt))}</span> : null}
                    </div>
                  </article>
                );
              })}
            </div>
          )}
        </>
      )}
    </WithPage>
  );
}
import { togglePin as togglePinAction } from "@/app/actions/notes";
