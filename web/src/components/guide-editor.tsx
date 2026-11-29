"use client";

import { useEffect, useState, useTransition } from "react";
import { resetGuide, saveGuide } from "@/app/actions/guide";
import { getGuideUploadSignature } from "@/app/actions/uploads";
import { ArticleBody } from "@/components/guide/article-body";
import { ImageUpload } from "@/components/image-upload";
import { Button, ErrorText } from "@/components/ui";
import {
  GUIDE_ROLE_LABEL,
  GUIDE_ROLES,
  GUIDE_TYPE_LABEL,
  GUIDE_TYPES,
  slugify,
  type GuideArticle,
  type GuideContent,
} from "@/lib/guide-content";

const FORMAT_HELP = `## Subjudul
1. Langkah bernomor
- Poin
> Tips atau catatan penting
**tebal**
(baris kosong = paragraf baru)`;

// Editor panduan untuk Super Admin: daftar artikel di kiri, isi artikel di kanan.
export function GuideEditor({ initial, uploadEnabled, brandName }: { initial: GuideContent; uploadEnabled: boolean; brandName: string }) {
  const [g, setG] = useState(initial);
  const [saved, setSaved] = useState(initial);
  const [sel, setSel] = useState(0);
  const [preview, setPreview] = useState(false);
  const [msg, setMsg] = useState<{ ok?: string; error?: string }>({});
  const [pending, start] = useTransition();
  const dirty = JSON.stringify(g) !== JSON.stringify(saved);
  const art = g.articles[sel];
  const categories = [...new Set(g.articles.map((a) => a.category).filter(Boolean))];
  const fill = (s: string) => s.replaceAll("{brand}", brandName);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  function setArt(next: Partial<GuideArticle>) {
    setG((prev) => ({ ...prev, articles: prev.articles.map((a, i) => (i === sel ? { ...a, ...next } : a)) }));
  }

  function setTitle(title: string) {
    // Alamat ikut judul selama belum diubah sendiri.
    const autoSlug = !art.slug || art.slug === slugify(art.title);
    setArt({ title, ...(autoSlug ? { slug: slugify(title) } : {}) });
  }

  function add() {
    const category = art?.category || categories[0] || "Umum";
    const next: GuideArticle = { slug: "", category, title: "", summary: "", body: "", image: "", roles: [], businessTypes: [] };
    const at = sel + 1;
    setG((prev) => ({ ...prev, articles: [...prev.articles.slice(0, at), next, ...prev.articles.slice(at)] }));
    setSel(at);
    setPreview(false);
  }

  function remove() {
    if (!art || !confirm(`Hapus artikel "${art.title || "tanpa judul"}"?`)) return;
    setG((prev) => ({ ...prev, articles: prev.articles.filter((_, i) => i !== sel) }));
    setSel((i) => Math.max(0, Math.min(i, g.articles.length - 2)));
  }

  function move(d: number) {
    const j = sel + d;
    if (j < 0 || j >= g.articles.length) return;
    setG((prev) => {
      const list = [...prev.articles];
      [list[sel], list[j]] = [list[j], list[sel]];
      return { ...prev, articles: list };
    });
    setSel(j);
  }

  function toggle<T extends string>(list: T[], v: T): T[] {
    return list.includes(v) ? list.filter((x) => x !== v) : [...list, v];
  }

  function save() {
    setMsg({});
    start(async () => {
      const r = await saveGuide(JSON.stringify(g));
      if (r.content) {
        setG(r.content);
        setSaved(r.content);
      }
      setMsg(r);
    });
  }

  function reset() {
    if (!confirm("Kembalikan semua artikel panduan ke isi bawaan? Artikel yang kamu tulis sendiri akan hilang.")) return;
    setMsg({});
    start(async () => {
      const r = await resetGuide();
      if (r.content) {
        setG(r.content);
        setSaved(r.content);
        setSel(0);
      }
      setMsg(r);
    });
  }

  const input = "w-full rounded-md border border-line bg-surface px-3 py-2 text-sm";

  return (
    <div className="space-y-5">
      <div className="grid gap-3 rounded-lg border border-line bg-surface p-4 md:grid-cols-2">
        <label className="block">
          <span className="mb-1 block text-sm font-medium">Judul halaman panduan</span>
          <input className={input} value={g.title} maxLength={80} onChange={(e) => setG({ ...g, title: e.target.value })} />
        </label>
        <label className="block">
          <span className="mb-1 block text-sm font-medium">Pengantar</span>
          <input className={input} value={g.intro} maxLength={400} onChange={(e) => setG({ ...g, intro: e.target.value })} />
        </label>
      </div>

      <div className="grid gap-5 lg:grid-cols-[18rem_1fr]">
        <div className="rounded-lg border border-line bg-surface">
          <div className="flex items-center justify-between border-b border-line px-3 py-2">
            <span className="text-sm font-semibold">{g.articles.length} artikel</span>
            <button type="button" onClick={add} className="text-sm font-semibold text-brand">
              + Artikel baru
            </button>
          </div>
          <ul className="max-h-[32rem] overflow-y-auto py-1 text-sm lg:max-h-[calc(100vh-16rem)]">
            {g.articles.map((a, i) => (
              <li key={i}>
                {i === 0 || g.articles[i - 1].category !== a.category ? <p className="px-3 pb-1 pt-3 text-xs font-semibold text-muted">{a.category || "Tanpa kategori"}</p> : null}
                <button
                  type="button"
                  onClick={() => {
                    setSel(i);
                    setPreview(false);
                  }}
                  aria-current={i === sel ? "true" : undefined}
                  className={`block w-full px-3 py-1.5 text-left ${i === sel ? "bg-brand text-brand-ink" : "hover:bg-brand-soft"}`}
                >
                  {a.title || <em className="opacity-70">Tanpa judul</em>}
                </button>
              </li>
            ))}
          </ul>
        </div>

        {art ? (
          <div className="space-y-4 rounded-lg border border-line bg-surface p-4">
            <div className="flex flex-wrap items-center gap-2">
              <button type="button" onClick={() => move(-1)} disabled={sel === 0} className="rounded border border-line px-2 py-1 text-sm disabled:opacity-30" aria-label="Naikkan artikel">
                ↑
              </button>
              <button type="button" onClick={() => move(1)} disabled={sel === g.articles.length - 1} className="rounded border border-line px-2 py-1 text-sm disabled:opacity-30" aria-label="Turunkan artikel">
                ↓
              </button>
              <span className="text-xs text-muted">Urutan di sini sama dengan urutan di halaman panduan.</span>
              <span className="ml-auto flex gap-3">
                {art.slug && saved.articles.some((a) => a.slug === art.slug) ? (
                  <a href={`/panduan/${art.slug}`} target="_blank" rel="noopener" className="text-sm text-brand underline">
                    Buka artikel
                  </a>
                ) : null}
                <button type="button" onClick={remove} className="text-sm text-danger underline">
                  Hapus artikel
                </button>
              </span>
            </div>

            <div className="grid gap-3 md:grid-cols-2">
              <label className="block md:col-span-2">
                <span className="mb-1 block text-sm font-medium">Judul</span>
                <input className={input} value={art.title} maxLength={90} onChange={(e) => setTitle(e.target.value)} />
              </label>
              <label className="block">
                <span className="mb-1 block text-sm font-medium">Kategori</span>
                <input className={input} value={art.category} maxLength={40} list="guide-categories" onChange={(e) => setArt({ category: e.target.value })} />
                <datalist id="guide-categories">
                  {categories.map((c) => (
                    <option key={c} value={c} />
                  ))}
                </datalist>
              </label>
              <label className="block">
                <span className="mb-1 block text-sm font-medium">Alamat</span>
                <span className="flex items-center rounded-md border border-line bg-paper text-sm">
                  <span className="pl-3 text-muted">/panduan/</span>
                  <input className="min-w-0 flex-1 rounded-r-md bg-surface px-2 py-2" value={art.slug} maxLength={60} onChange={(e) => setArt({ slug: slugify(e.target.value) || e.target.value.toLowerCase() })} />
                </span>
              </label>
              <label className="block md:col-span-2">
                <span className="mb-1 block text-sm font-medium">Ringkasan</span>
                <input className={input} value={art.summary} maxLength={200} onChange={(e) => setArt({ summary: e.target.value })} />
              </label>
            </div>

            <div className="grid gap-3 md:grid-cols-2">
              <div>
                <p className="mb-1 text-sm font-medium">Untuk peran</p>
                <div className="flex flex-wrap gap-x-4 gap-y-1">
                  {GUIDE_ROLES.map((r) => (
                    <label key={r} className="flex items-center gap-1.5 text-sm">
                      <input type="checkbox" checked={art.roles.includes(r)} onChange={() => setArt({ roles: toggle(art.roles, r) })} />
                      {GUIDE_ROLE_LABEL[r]}
                    </label>
                  ))}
                </div>
                <p className="mt-1 text-xs text-muted">Tidak dicentang = untuk semua peran.</p>
              </div>
              <div>
                <p className="mb-1 text-sm font-medium">Untuk jenis usaha</p>
                <div className="flex flex-wrap gap-x-4 gap-y-1">
                  {GUIDE_TYPES.map((t) => (
                    <label key={t} className="flex items-center gap-1.5 text-sm">
                      <input type="checkbox" checked={art.businessTypes.includes(t)} onChange={() => setArt({ businessTypes: toggle(art.businessTypes, t) })} />
                      {GUIDE_TYPE_LABEL[t]}
                    </label>
                  ))}
                </div>
                <p className="mt-1 text-xs text-muted">Tidak dicentang = untuk semua jenis usaha.</p>
              </div>
            </div>

            <div>
              <span className="mb-1 block text-sm font-medium">Gambar (opsional), mis. tangkapan layar</span>
              <ImageUpload key={`${sel}-${art.image || "kosong"}`} initialUrl={art.image} enabled={uploadEnabled} signAction={getGuideUploadSignature} alt={art.title} onChange={(image) => setArt({ image })} />
            </div>

            <div>
              <div className="mb-1 flex items-center justify-between">
                <span className="text-sm font-medium">Isi</span>
                <span className="flex rounded-md border border-line text-xs">
                  <button type="button" onClick={() => setPreview(false)} className={`px-2 py-1 ${!preview ? "bg-brand text-brand-ink" : ""}`}>
                    Tulis
                  </button>
                  <button type="button" onClick={() => setPreview(true)} className={`px-2 py-1 ${preview ? "bg-brand text-brand-ink" : ""}`}>
                    Pratinjau
                  </button>
                </span>
              </div>
              {preview ? (
                <div className="lp rounded-md border border-line p-4" style={{ "--lp-accent": "#0066ff", "--lp-accent-ink": "#fff", "--lp-surface": "#f2f5fa", "--lp-tag": "#f6c928", "--lp-muted": "#5b6577", "--lp-bg": "#fff", "--lp-ink": "#0b1a2e" } as React.CSSProperties}>
                  <ArticleBody body={art.body} fill={fill} />
                </div>
              ) : (
                <div className="grid gap-3 md:grid-cols-[1fr_13rem]">
                  <textarea className={`${input} font-mono`} rows={18} value={art.body} maxLength={12000} onChange={(e) => setArt({ body: e.target.value })} />
                  <div className="rounded-md bg-paper p-3 text-xs text-muted">
                    <p className="mb-2 font-semibold text-ink">Format</p>
                    <pre className="whitespace-pre-wrap font-mono">{FORMAT_HELP}</pre>
                    <p className="mt-2">
                      Tulis <code>{"{brand}"}</code> untuk nama brand.
                    </p>
                  </div>
                </div>
              )}
            </div>
          </div>
        ) : (
          <div className="rounded-lg border border-dashed border-line p-8 text-center text-sm text-muted">
            Belum ada artikel.{" "}
            <button type="button" onClick={add} className="font-semibold text-brand underline">
              Tulis artikel pertama
            </button>
          </div>
        )}
      </div>

      <div className="sticky bottom-0 z-20 -mx-4 border-t border-line bg-surface/95 px-4 py-3 backdrop-blur md:-mx-6 md:px-6">
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" onClick={save} disabled={pending || !dirty}>
            {pending ? "Menyimpan..." : dirty ? "Simpan" : "Tersimpan"}
          </Button>
          <a href="/panduan" target="_blank" rel="noopener" className="text-sm font-semibold text-brand underline">
            Lihat halaman panduan
          </a>
          {dirty ? (
            <button type="button" onClick={() => setG(saved)} className="text-sm text-muted underline">
              Batalkan perubahan
            </button>
          ) : null}
          <button type="button" onClick={reset} disabled={pending} className="ml-auto text-sm text-danger underline">
            Kembalikan ke isi bawaan
          </button>
          <div className="w-full empty:hidden" aria-live="polite">
            {msg.error ? <ErrorText>{msg.error}</ErrorText> : msg.ok ? <p className="text-sm text-brand">{msg.ok}</p> : null}
          </div>
        </div>
      </div>
    </div>
  );
}
