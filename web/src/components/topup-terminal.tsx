"use client";

import Link from "next/link";
import { useEffect, useMemo, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { checkTopup, submitTopup } from "@/app/actions/topup";
import type { TopupOrderView, TopupService } from "@/lib/services/topup";
import { Badge, Button, ErrorText, Input } from "@/components/ui";
import { useHotkeys } from "@/components/hotkeys";

type Props = {
  services: TopupService[];
  catalogError: string | null;
  balance: number;
  showCost: boolean;
  canManage: boolean;
  history: TopupOrderView[];
  summary: { count: number; success: number; pending: number; failed: number; revenue: number; cost: number | null; profit: number | null };
};

const STATUS: Record<TopupOrderView["status"], { label: string; tone: "green" | "yellow" | "red" }> = {
  SUCCESS: { label: "Berhasil", tone: "green" },
  PENDING: { label: "Diproses", tone: "yellow" },
  FAILED: { label: "Gagal", tone: "red" },
};

export function TopupStatus({ status }: { status: TopupOrderView["status"] }) {
  const s = STATUS[status];
  return <Badge tone={s.tone}>{s.label}</Badge>;
}

// Kasir topup: pilih layanan → isi nomor → pilih nominal → terima tunai → proses.
export function TopupTerminal(p: Props) {
  const router = useRouter();
  const [pending, start] = useTransition();
  const [category, setCategory] = useState("");
  const [query, setQuery] = useState("");
  const [slug, setSlug] = useState<string | null>(null);
  const [field1, setField1] = useState("");
  const [field2, setField2] = useState("");
  const [sku, setSku] = useState<string | null>(null);
  const [paid, setPaid] = useState(0);
  const [method, setMethod] = useState<"CASH" | "QRIS" | "TRANSFER" | "CARD">("CASH");
  const [error, setError] = useState<string>();
  const [result, setResult] = useState<TopupOrderView | null>(null);
  const [tab, setTab] = useState<"jual" | "riwayat">("jual");

  const cats = useMemo(() => [...new Set(p.services.map((s) => s.category))], [p.services]);
  const visible = p.services.filter((s) => (!category || s.category === category) && (!query.trim() || s.name.toLowerCase().includes(query.trim().toLowerCase())));
  const svc = p.services.find((s) => s.slug === slug) ?? null;
  const item = svc?.items.find((i) => i.sku === sku) ?? null;
  const customerNo = svc ? (svc.input.format === "two" ? `${field1.trim()}|${field2.trim()}` : field1.trim()) : "";
  const filled = svc ? (svc.input.format === "two" ? Boolean(field1.trim() && field2.trim()) : field1.trim().length >= 3) : false;
  const cash = method === "CASH" ? paid || item?.price || 0 : item?.price || 0;
  const canSubmit = Boolean(item && item.available && filled && cash >= (item?.price ?? 0) && !pending);
  const lowBalance = item ? item.cost > p.balance : false;

  // Produk yang tiba-tiba gangguan (atau dimatikan Super Admin) langsung dibatalkan pilihannya.
  const [notice, setNotice] = useState<string>();
  const selectedGone = Boolean(sku && svc && (!item || !item.available));
  useEffect(() => {
    if (!selectedGone) return;
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setNotice(`${item?.name ?? "Produk yang dipilih"} sedang tidak bisa dijual${item?.reason ? ` (${item.reason})` : ""}. Pilih nominal lain.`);
    setSku(null);
    setPaid(0);
  }, [selectedGone, item?.name, item?.reason]);

  // Katalog (harga & status gangguan) diperbarui otomatis tiap 15 detik selama halaman terbuka.
  useEffect(() => {
    const t = setInterval(() => {
      if (document.visibilityState === "visible" && !pending) router.refresh();
    }, 15_000);
    return () => clearInterval(t);
  }, [router, pending]);

  // Status realtime: selama masih ada transaksi diproses, layar diperbarui otomatis.
  const anyPending = result?.status === "PENDING" || p.history.some((h) => h.status === "PENDING");
  useEffect(() => {
    if (!anyPending) return;
    const t = setInterval(async () => {
      if (document.visibilityState !== "visible") return;
      if (result?.status === "PENDING") {
        const fresh = await checkTopup(result.id).catch(() => null);
        if (fresh) setResult(fresh);
      }
      router.refresh();
    }, 4000);
    return () => clearInterval(t);
  }, [anyPending, result, router]);

  function choose(s: TopupService) {
    setSlug(s.slug);
    setSku(null);
    setField1("");
    setField2("");
    setPaid(0);
    setError(undefined);
    setNotice(undefined);
    setResult(null);
    setTimeout(() => document.querySelector<HTMLInputElement>("#topup-no")?.focus(), 0);
  }

  function submit() {
    if (!item || !canSubmit) return;
    setError(undefined);
    start(async () => {
      const r = await submitTopup({ sku: item.sku, customerNo, paid: cash, paymentMethod: method });
      if (!r.ok) {
        setError(r.error);
        router.refresh();
        return;
      }
      setResult(r.order);
      if (r.order.status === "FAILED") router.refresh();
      setPaid(0);
      setMethod("CASH");
      router.refresh();
    });
  }

  function reset() {
    setResult(null);
    setSku(null);
    setField1("");
    setField2("");
    setPaid(0);
    setTimeout(() => document.querySelector<HTMLInputElement>("#topup-no")?.focus(), 0);
  }

  useHotkeys({
    F2: () => document.querySelector<HTMLInputElement>("#topup-search")?.focus(),
    "Ctrl+Enter": () => (canSubmit ? submit() : false),
    F9: () => (canSubmit ? submit() : false), // sama dengan Bayar di Kasir
    Escape: () => (result ? reset() : slug ? setSlug(null) : false),
  });

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="flex rounded-xl border border-line bg-surface p-1 text-sm font-semibold">
          {(["jual", "riwayat"] as const).map((t) => (
            <button key={t} type="button" onClick={() => setTab(t)} className={`rounded-lg px-4 py-1.5 ${tab === t ? "bg-ink text-surface" : "text-muted hover:text-ink"}`}>
              {t === "jual" ? "Jual" : `Riwayat${p.summary.pending ? ` (${p.summary.pending} diproses)` : ""}`}
            </button>
          ))}
        </div>
        <div className="ml-auto flex items-center gap-3 rounded-xl border border-line bg-surface px-4 py-2 text-sm">
          <span className="text-muted">Saldo topup</span>
          <b className={p.balance < 50_000 ? "text-danger" : ""}>{formatRupiah(p.balance)}</b>
          {p.canManage ? (
            <Link href="/topup/saldo" className="font-semibold text-brand underline">
              Isi / kelola
            </Link>
          ) : null}
        </div>
      </div>

      {p.catalogError ? <p role="alert" className="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{p.catalogError}</p> : null}

      {tab === "riwayat" ? (
        <TopupHistory history={p.history} summary={p.summary} showCost={p.showCost} />
      ) : (
        <div className="grid gap-5 lg:grid-cols-[1fr_380px]">
          <section className="min-w-0 space-y-3">
            <Input id="topup-search" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Cari layanan (Telkomsel, PLN, Mobile Legends…)  F2" className="h-11 rounded-xl" />
            <div className="flex gap-2 overflow-x-auto pb-1">
              {["", ...cats].map((c) => (
                <button key={c || "all"} type="button" onClick={() => setCategory(c)} className={`whitespace-nowrap rounded-full px-4 py-1.5 text-sm font-medium ${category === c ? "bg-brand text-brand-ink" : "border border-line bg-surface hover:border-brand/50"}`}>
                  {c || "Semua"}
                </button>
              ))}
            </div>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-4">
              {visible.map((s) => (
                <button
                  key={s.slug}
                  type="button"
                  onClick={() => choose(s)}
                  className={`flex items-center gap-3 rounded-2xl border bg-surface p-3 text-left text-sm shadow-sm transition hover:border-brand ${slug === s.slug ? "border-brand ring-2 ring-brand/20" : "border-line"}`}
                >
                  {s.logo ? (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={s.logo} alt="" className="size-9 shrink-0 rounded-lg object-contain" />
                  ) : (
                    <span aria-hidden className="grid size-9 shrink-0 place-items-center rounded-lg bg-brand-soft font-black text-brand">{s.name.charAt(0)}</span>
                  )}
                  <span className="min-w-0">
                    <span className="block truncate font-semibold">{s.name}</span>
                    <span className="block truncate text-xs text-muted">{s.category}</span>
                  </span>
                </button>
              ))}
              {!visible.length && !p.catalogError ? <p className="col-span-full rounded-xl border border-dashed border-line px-4 py-8 text-center text-sm text-muted">Layanan tidak ditemukan.</p> : null}
            </div>
          </section>

          <aside className="space-y-3 rounded-2xl border border-line bg-surface p-4 shadow-sm lg:sticky lg:top-4 lg:self-start">
            {result ? (
              <TopupResult order={result} showCost={p.showCost} onNew={reset} />
            ) : !svc ? (
              <p className="rounded-xl border border-dashed border-line px-3 py-10 text-center text-sm text-muted">Pilih layanan dulu.</p>
            ) : (
              <>
                <h2 className="text-lg font-bold">{svc.name}</h2>
                <label className="block text-sm font-semibold">
                  {svc.input.field1}
                  <Input id="topup-no" inputMode={svc.input.format === "one" ? "numeric" : undefined} value={field1} onChange={(e) => setField1(e.target.value)} placeholder={svc.input.field1_placeholder} className="mt-1 h-11 text-base" />
                </label>
                {svc.input.format === "two" ? (
                  <label className="block text-sm font-semibold">
                    {svc.input.field2 ?? "Server / Zone"}
                    <Input value={field2} onChange={(e) => setField2(e.target.value)} placeholder={svc.input.field2_placeholder ?? ""} className="mt-1 h-11 text-base" />
                  </label>
                ) : null}
                {svc.input.example ? <p className="text-xs text-muted">{svc.input.example}</p> : null}
                <div className="grid max-h-80 grid-cols-2 gap-2 overflow-y-auto pr-1">
                  {svc.items.map((i) => (
                    <button
                      key={i.sku}
                      type="button"
                      disabled={!i.available}
                      onClick={() => {
                        setSku(i.sku);
                        setPaid(0);
                        setNotice(undefined);
                      }}
                      className={`rounded-xl border-2 p-2.5 text-left text-sm transition disabled:opacity-40 ${sku === i.sku ? "border-brand bg-brand-soft" : "border-line hover:border-brand/60"}`}
                    >
                      <span className="line-clamp-2 font-semibold leading-snug">{i.name}</span>
                      <span className="mt-1 block font-bold">{formatRupiah(i.price)}</span>
                      {!i.available ? <span className="text-xs font-semibold text-danger">{i.reason ?? "Gangguan"}</span> : p.showCost ? <span className="text-xs text-muted">untung {formatRupiah(i.profit)}</span> : null}
                    </button>
                  ))}
                </div>
                {item ? (
                  <div className="space-y-2 rounded-xl bg-paper p-3 text-sm">
                    <div className="flex justify-between"><span>Harga jual</span><b className="text-lg">{formatRupiah(item.price)}</b></div>
                    {p.showCost ? (
                      <>
                        <div className="flex justify-between text-muted"><span>Potong saldo</span><span>{formatRupiah(item.cost)}</span></div>
                        <div className="flex justify-between text-brand"><span>Untung</span><span>{formatRupiah(item.profit)}</span></div>
                      </>
                    ) : null}
                    <div className="pt-1" role="radiogroup" aria-label="Cara bayar pembeli">
                      <p className="font-semibold">Cara bayar pembeli</p>
                      <div className="mt-1 grid grid-cols-4 gap-1">
                        {([["CASH", "Tunai"], ["QRIS", "QRIS"], ["TRANSFER", "Transfer"], ["CARD", "Kartu"]] as const).map(([v, l]) => (
                          <button
                            key={v}
                            type="button"
                            role="radio"
                            aria-checked={method === v}
                            data-testid={`topup-pay-${v}`}
                            onClick={() => setMethod(v)}
                            className={`h-9 rounded-lg border text-xs font-semibold ${method === v ? "border-brand bg-brand text-white" : "border-line bg-surface"}`}
                          >
                            {l}
                          </button>
                        ))}
                      </div>
                    </div>
                    {method === "CASH" ? (<>
                    <label className="block pt-1 font-semibold">
                      Uang diterima (tunai)
                      <Input
                        type="number"
                        min={0}
                        value={paid || ""}
                        placeholder={String(item.price)}
                        onChange={(e) => setPaid(Number(e.target.value) || 0)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            e.preventDefault();
                            submit();
                          }
                        }}
                        className="mt-1 h-11 text-base"
                      />
                    </label>
                    <div className="flex justify-between"><span>Kembalian</span><b>{formatRupiah(Math.max(cash - item.price, 0))}</b></div>
                    </>) : (
                      <p className="text-xs text-muted">Pastikan pembayaran {method === "QRIS" ? "QRIS" : method === "TRANSFER" ? "transfer" : "kartu"} sebesar {formatRupiah(item.price)} sudah masuk ke rekening toko sebelum memproses. Tidak masuk hitungan uang tunai kas.</p>
                    )}
                  </div>
                ) : null}
                {notice ? <p role="alert" className="rounded-lg bg-tag/30 px-3 py-2 text-sm">{notice}</p> : null}
                {lowBalance ? <p className="rounded-lg bg-danger-soft px-3 py-2 text-sm text-danger">Saldo topup tidak cukup. {p.canManage ? "Isi saldo dulu." : "Minta Owner mengisi saldo."}</p> : null}
                <ErrorText>{error}</ErrorText>
                <Button className="h-12 w-full rounded-xl text-base" disabled={!canSubmit || lowBalance} onClick={submit}>
                  {pending ? "Memproses…" : item ? `Proses ${formatRupiah(item.price)}` : "Pilih nominal"}
                </Button>
                <p className="text-xs text-muted">Pembeli membayar ke kasir (tunai, QRIS toko, transfer, atau kartu). Bila topup gagal, saldo kembali otomatis dan uang pembeli dikembalikan.</p>
              </>
            )}
          </aside>
        </div>
      )}
    </div>
  );
}

function TopupResult({ order, showCost, onNew }: { order: TopupOrderView; showCost: boolean; onNew: () => void }) {
  return (
    <div className="space-y-3 text-sm">
      <div className="flex items-center justify-between">
        <h2 className="text-lg font-bold">Transaksi</h2>
        <TopupStatus status={order.status} />
      </div>
      <p className="font-semibold">{order.productName}</p>
      <p>Ke: <b className="font-mono">{order.customerNo}</b></p>
      <p>Harga: <b>{formatRupiah(order.price)}</b>{showCost && order.profit !== null ? <span className="text-brand"> · untung {formatRupiah(order.profit)}</span> : null}</p>
      {order.status === "PENDING" ? <p className="rounded-lg bg-tag/25 px-3 py-2">Sedang diproses provider. Status diperbarui otomatis, tidak perlu mengulang transaksi.</p> : null}
      {order.status === "SUCCESS" && order.sn ? (
        <div className="rounded-lg bg-brand-soft px-3 py-2">
          <p className="text-xs text-muted">SN / token</p>
          <p className="break-all font-mono text-base font-bold">{order.sn}</p>
        </div>
      ) : null}
      {order.status === "FAILED" ? <p className="rounded-lg bg-danger-soft px-3 py-2 text-danger">Gagal: {order.message}. Saldo sudah dikembalikan. Kembalikan {formatRupiah(order.price)} ke pembeli.</p> : null}
      <div className="flex gap-2">
        <Link href={`/topup/${order.id}`} className="flex-1 rounded-lg border border-line px-3 py-2 text-center font-semibold hover:bg-paper">
          Struk
        </Link>
        <Button className="flex-1" onClick={onNew}>Transaksi baru</Button>
      </div>
    </div>
  );
}

export function TopupHistory({ history, summary, showCost }: Pick<Props, "history" | "summary" | "showCost">) {
  return (
    <div className="space-y-3">
      <div className="grid gap-2 sm:grid-cols-4">
        <Stat label="Transaksi" value={String(summary.count)} hint={`${summary.success} berhasil · ${summary.pending} diproses · ${summary.failed} gagal`} />
        <Stat label="Penjualan" value={formatRupiah(summary.revenue)} />
        {showCost ? <Stat label="Potong saldo" value={formatRupiah(summary.cost ?? 0)} /> : null}
        {showCost ? <Stat label="Untung" value={formatRupiah(summary.profit ?? 0)} tone="text-brand" /> : null}
      </div>
      <div className="overflow-x-auto rounded-2xl border border-line bg-surface">
        <table className="w-full min-w-[720px] text-sm">
          <thead className="bg-paper text-left text-xs text-muted">
            <tr>
              <th className="px-3 py-2">Waktu</th>
              <th className="px-3 py-2">Produk</th>
              <th className="px-3 py-2">Nomor</th>
              <th className="px-3 py-2 text-right">Harga</th>
              {showCost ? <th className="px-3 py-2 text-right">Potong saldo</th> : null}
              {showCost ? <th className="px-3 py-2 text-right">Untung</th> : null}
              <th className="px-3 py-2">Status</th>
              <th className="px-3 py-2">SN</th>
            </tr>
          </thead>
          <tbody>
            {history.map((o) => (
              <tr key={o.id} className="border-t border-line align-top">
                <td className="whitespace-nowrap px-3 py-2 text-muted">{formatDateTime(new Date(o.createdAt))}</td>
                <td className="px-3 py-2">
                  <Link href={`/topup/${o.id}`} className="font-semibold hover:underline">{o.productName}</Link>
                </td>
                <td className="px-3 py-2 font-mono">{o.customerNo}</td>
                <td className="px-3 py-2 text-right">{formatRupiah(o.price)}</td>
                {showCost ? <td className="px-3 py-2 text-right">{o.status === "FAILED" ? <s className="text-muted">{formatRupiah(o.cost ?? 0)}</s> : formatRupiah(o.cost ?? 0)}</td> : null}
                {showCost ? <td className="px-3 py-2 text-right text-brand">{o.status === "FAILED" ? "-" : formatRupiah(o.profit ?? 0)}</td> : null}
                <td className="px-3 py-2">
                  <TopupStatus status={o.status} />
                  {o.status === "FAILED" ? <span className="block text-xs text-muted">saldo kembali</span> : null}
                </td>
                <td className="max-w-48 break-all px-3 py-2 font-mono text-xs">{o.sn ?? (o.status === "FAILED" ? o.message : "")}</td>
              </tr>
            ))}
            {!history.length ? (
              <tr>
                <td colSpan={8} className="px-3 py-8 text-center text-muted">Belum ada transaksi topup.</td>
              </tr>
            ) : null}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function Stat({ label, value, hint, tone = "" }: { label: string; value: string; hint?: string; tone?: string }) {
  return (
    <div className="rounded-2xl border border-line bg-surface p-3">
      <p className="text-xs text-muted">{label}</p>
      <p className={`text-xl font-black ${tone}`}>{value}</p>
      {hint ? <p className="text-xs text-muted">{hint}</p> : null}
    </div>
  );
}
