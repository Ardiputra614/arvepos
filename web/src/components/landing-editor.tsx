"use client";

import { useEffect, useState, useTransition, type ReactNode } from "react";
import { resetLanding, saveLanding } from "@/app/actions/landing";
import { getLandingUploadSignature } from "@/app/actions/uploads";
import { ImageUpload } from "@/components/image-upload";
import { Button, ErrorText } from "@/components/ui";
import { SECTION_LABEL, THEMES, type LandingContent, type SectionKey } from "@/lib/landing-content";

// Editor isi halaman utama untuk Super Admin. Semua isi dikirim sebagai satu JSON dan diperiksa lagi di server.
export function LandingEditor({ initial, uploadEnabled, planCount }: { initial: LandingContent; uploadEnabled: boolean; planCount: number }) {
  const [c, setC] = useState(initial);
  const [saved, setSaved] = useState(initial);
  const [msg, setMsg] = useState<{ ok?: string; error?: string }>({});
  const [pending, start] = useTransition();
  const dirty = JSON.stringify(c) !== JSON.stringify(saved);

  // Ingatkan sebelum meninggalkan halaman jika ada perubahan yang belum disimpan.
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  function patch<K extends keyof LandingContent>(key: K, value: Partial<LandingContent[K]>) {
    setC((prev) => ({ ...prev, [key]: typeof prev[key] === "object" && !Array.isArray(prev[key]) ? { ...(prev[key] as object), ...value } : value }));
  }

  function save() {
    setMsg({});
    start(async () => {
      const r = await saveLanding(JSON.stringify(c));
      if (r.content) {
        setC(r.content);
        setSaved(r.content);
      }
      setMsg(r);
    });
  }

  function reset() {
    if (!confirm("Kembalikan semua teks, gambar, dan pengaturan halaman utama ke isi bawaan? Isi yang sekarang akan hilang.")) return;
    setMsg({});
    start(async () => {
      const r = await resetLanding();
      if (r.content) {
        setC(r.content);
        setSaved(r.content);
      }
      setMsg(r);
    });
  }

  function move(key: SectionKey, delta: number) {
    setC((prev) => {
      const order = [...prev.order];
      const i = order.indexOf(key);
      const j = i + delta;
      if (i < 0 || j < 0 || j >= order.length) return prev;
      [order[i], order[j]] = [order[j], order[i]];
      return { ...prev, order };
    });
  }

  const img = (value: string, onChange: (v: string) => void, alt: string) => (
    <ImageUpload key={value || "kosong"} initialUrl={value} enabled={uploadEnabled} signAction={getLandingUploadSignature} alt={alt} onChange={onChange} />
  );

  const bodies: Record<SectionKey, ReactNode> = {
    stats: (
      <ListEditor
        items={c.stats.items}
        onChange={(items) => patch("stats", { items })}
        max={6}
        blank={{ value: "", label: "" }}
        addLabel="Tambah fakta"
        render={(it, set) => (
          <div className="grid gap-3 sm:grid-cols-[10rem_1fr]">
            <Text label="Angka / teks besar" value={it.value} max={16} onChange={(value) => set({ ...it, value })} />
            <Text label="Keterangan" value={it.label} max={50} onChange={(label) => set({ ...it, label })} />
          </div>
        )}
      />
    ),
    businessTypes: (
      <>
        <Heading title={c.businessTypes.title} subtitle={c.businessTypes.subtitle} onChange={(v) => patch("businessTypes", v)} />
        <ListEditor
          items={c.businessTypes.items}
          onChange={(items) => patch("businessTypes", { items })}
          max={10}
          blank={{ name: "", description: "", image: "", points: [] }}
          addLabel="Tambah jenis usaha"
          render={(it, set) => (
            <div className="grid gap-3 md:grid-cols-2">
              <div className="space-y-3">
                <Text label="Nama" value={it.name} max={30} onChange={(name) => set({ ...it, name })} />
                <Text label="Keterangan" value={it.description} max={240} multiline onChange={(description) => set({ ...it, description })} />
                <Lines label="Fitur yang tampil (satu baris satu poin)" value={it.points} maxItems={6} onChange={(points) => set({ ...it, points })} />
              </div>
              <Labeled label="Gambar (opsional)">{img(it.image, (image) => set({ ...it, image }), it.name)}</Labeled>
            </div>
          )}
        />
      </>
    ),
    features: (
      <>
        <Heading title={c.features.title} subtitle={c.features.subtitle} onChange={(v) => patch("features", v)} />
        <ListEditor
          items={c.features.items}
          onChange={(items) => patch("features", { items })}
          max={15}
          blank={{ title: "", description: "" }}
          addLabel="Tambah fitur"
          render={(it, set) => (
            <div className="grid gap-3 sm:grid-cols-[14rem_1fr]">
              <Text label="Judul" value={it.title} max={50} onChange={(title) => set({ ...it, title })} />
              <Text label="Keterangan" value={it.description} max={200} multiline onChange={(description) => set({ ...it, description })} />
            </div>
          )}
        />
      </>
    ),
    showcase: (
      <>
        <p className="text-sm text-muted">Tangkapan layar aplikasi. Bagian ini baru tampil setelah ada gambar.</p>
        <Heading title={c.showcase.title} subtitle={c.showcase.subtitle} onChange={(v) => patch("showcase", v)} />
        <ListEditor
          items={c.showcase.items}
          onChange={(items) => patch("showcase", { items })}
          max={8}
          blank={{ image: "", caption: "" }}
          addLabel="Tambah gambar"
          render={(it, set) => (
            <div className="grid gap-3 sm:grid-cols-[auto_1fr]">
              {img(it.image, (image) => set({ ...it, image }), it.caption || "Tampilan aplikasi")}
              <Text label="Keterangan" value={it.caption} max={80} onChange={(caption) => set({ ...it, caption })} />
            </div>
          )}
        />
      </>
    ),
    steps: (
      <>
        <Text label="Judul bagian" value={c.steps.title} max={80} onChange={(title) => patch("steps", { title })} />
        <ListEditor
          items={c.steps.items}
          onChange={(items) => patch("steps", { items })}
          max={6}
          blank={{ title: "", description: "" }}
          addLabel="Tambah langkah"
          render={(it, set) => (
            <div className="grid gap-3 sm:grid-cols-[14rem_1fr]">
              <Text label="Langkah" value={it.title} max={50} onChange={(title) => set({ ...it, title })} />
              <Text label="Keterangan" value={it.description} max={200} multiline onChange={(description) => set({ ...it, description })} />
            </div>
          )}
        />
      </>
    ),
    about: (
      <>
        <Text label="Judul" value={c.about.title} max={80} onChange={(title) => patch("about", { title })} />
        <Text label="Isi (pisahkan paragraf dengan baris kosong)" value={c.about.body} max={2000} multiline rows={8} onChange={(body) => patch("about", { body })} />
        <Labeled label="Foto (opsional), mis. tim atau kantor">{img(c.about.image, (image) => patch("about", { image }), "Tentang kami")}</Labeled>
        <ListEditor
          items={c.about.points}
          onChange={(points) => patch("about", { points })}
          max={4}
          blank={{ title: "", description: "" }}
          addLabel="Tambah poin (mis. Visi, Misi)"
          render={(it, set) => (
            <div className="grid gap-3 sm:grid-cols-[12rem_1fr]">
              <Text label="Judul" value={it.title} max={40} onChange={(title) => set({ ...it, title })} />
              <Text label="Isi" value={it.description} max={240} multiline onChange={(description) => set({ ...it, description })} />
            </div>
          )}
        />
      </>
    ),
    pricing: (
      <>
        <Heading title={c.pricing.title} subtitle={c.pricing.subtitle} onChange={(v) => patch("pricing", v)} />
        <p className="rounded-md bg-brand-soft px-3 py-2 text-sm">
          {planCount
            ? `Kartu paket (${planCount} paket) diambil otomatis dari Super Admin › Paket & harga, sama dengan yang ditagihkan. Di sini cukup atur kartu trial dan catatan.`
            : "Belum ada paket yang dijual di Paket & harga, jadi kartu Pro di bawah yang ditampilkan."}
        </p>
        <div className="grid gap-4 md:grid-cols-2">
          <div className="space-y-3">
            <Text label="Nama paket gratis" value={c.pricing.freeName} max={24} onChange={(freeName) => patch("pricing", { freeName })} />
            <Lines label="Isi paket gratis (satu baris satu poin)" value={c.pricing.freeFeatures} maxItems={8} onChange={(freeFeatures) => patch("pricing", { freeFeatures })} />
          </div>
          <div className="space-y-3">
            <Text label="Nama paket cadangan (bila belum ada paket)" value={c.pricing.proName} max={24} onChange={(proName) => patch("pricing", { proName })} />
            <Lines label="Isi paket cadangan (satu baris satu poin)" value={c.pricing.proFeatures} maxItems={10} onChange={(proFeatures) => patch("pricing", { proFeatures })} />
            <Text label="Teks harga jika harga belum diatur" value={c.pricing.proPriceFallback} max={40} onChange={(proPriceFallback) => patch("pricing", { proPriceFallback })} />
          </div>
        </div>
        <Text label="Catatan di bawah harga" value={c.pricing.note} max={240} onChange={(note) => patch("pricing", { note })} />
      </>
    ),
    testimonials: (
      <>
        <p className="rounded-md bg-warn-soft px-3 py-2 text-sm">Isi hanya dengan testimoni asli dari pelanggan yang sudah setuju namanya ditampilkan.</p>
        <Text label="Judul bagian" value={c.testimonials.title} max={80} onChange={(title) => patch("testimonials", { title })} />
        <ListEditor
          items={c.testimonials.items}
          onChange={(items) => patch("testimonials", { items })}
          max={9}
          blank={{ quote: "", name: "", role: "", photo: "" }}
          addLabel="Tambah testimoni"
          render={(it, set) => (
            <div className="grid gap-3 md:grid-cols-[1fr_auto]">
              <div className="space-y-3">
                <Text label="Kutipan" value={it.quote} max={400} multiline onChange={(quote) => set({ ...it, quote })} />
                <div className="grid gap-3 sm:grid-cols-2">
                  <Text label="Nama" value={it.name} max={50} onChange={(name) => set({ ...it, name })} />
                  <Text label="Usaha / jabatan" value={it.role} max={60} onChange={(role) => set({ ...it, role })} />
                </div>
              </div>
              <Labeled label="Foto (opsional)">{img(it.photo, (photo) => set({ ...it, photo }), it.name)}</Labeled>
            </div>
          )}
        />
      </>
    ),
    faq: (
      <>
        <Text label="Judul bagian" value={c.faq.title} max={80} onChange={(title) => patch("faq", { title })} />
        <ListEditor
          items={c.faq.items}
          onChange={(items) => patch("faq", { items })}
          max={15}
          blank={{ q: "", a: "" }}
          addLabel="Tambah pertanyaan"
          render={(it, set) => (
            <div className="space-y-3">
              <Text label="Pertanyaan" value={it.q} max={140} onChange={(q) => set({ ...it, q })} />
              <Text label="Jawaban" value={it.a} max={800} multiline onChange={(a) => set({ ...it, a })} />
            </div>
          )}
        />
      </>
    ),
    contact: (
      <>
        <p className="text-sm text-muted">Hanya kontak yang diisi yang tampil. Bagian ini disembunyikan jika semua kosong.</p>
        <Heading title={c.contact.title} subtitle={c.contact.subtitle} onChange={(v) => patch("contact", v)} />
        <div className="grid gap-3 md:grid-cols-2">
          <Text label="WhatsApp" hint="Mis. 0812xxxx. Tombol chat WhatsApp ikut tampil." value={c.contact.whatsapp} max={20} onChange={(whatsapp) => patch("contact", { whatsapp })} />
          <Text label="Telepon" value={c.contact.phone} max={24} onChange={(phone) => patch("contact", { phone })} />
          <Text label="Email" value={c.contact.email} max={100} type="email" onChange={(email) => patch("contact", { email })} />
          <Text label="Jam layanan" value={c.contact.hours} max={80} onChange={(hours) => patch("contact", { hours })} />
          <Text label="Alamat" value={c.contact.address} max={240} multiline onChange={(address) => patch("contact", { address })} />
          <Text label="Tautan Google Maps" hint="Alamat menjadi tautan ke peta." value={c.contact.mapsUrl} max={300} placeholder="https://maps.app.goo.gl/…" onChange={(mapsUrl) => patch("contact", { mapsUrl })} />
          <Text label="Instagram" value={c.contact.instagram} max={300} placeholder="https://instagram.com/…" onChange={(instagram) => patch("contact", { instagram })} />
          <Text label="Facebook" value={c.contact.facebook} max={300} placeholder="https://facebook.com/…" onChange={(facebook) => patch("contact", { facebook })} />
          <Text label="TikTok" value={c.contact.tiktok} max={300} placeholder="https://tiktok.com/@…" onChange={(tiktok) => patch("contact", { tiktok })} />
          <Text label="YouTube" value={c.contact.youtube} max={300} placeholder="https://youtube.com/@…" onChange={(youtube) => patch("contact", { youtube })} />
        </div>
      </>
    ),
    cta: (
      <>
        <Text label="Judul" value={c.cta.title} max={90} onChange={(title) => patch("cta", { title })} />
        <Text label="Keterangan" value={c.cta.subtitle} max={240} onChange={(subtitle) => patch("cta", { subtitle })} />
        <Text label="Teks tombol" value={c.cta.label} max={30} onChange={(label) => patch("cta", { label })} />
      </>
    ),
  };

  return (
    <div className="space-y-5">
      <p className="text-sm text-muted">
        Tulis <code className="rounded bg-paper px-1">{"{brand}"}</code> di teks mana pun untuk menampilkan nama brand. Gambar disimpan di Cloudinary folder pos/landing.
      </p>

      <Panel title="Pengaturan umum" open>
        <label className="flex items-center gap-2 text-sm font-medium">
          <input type="checkbox" checked={c.enabled} onChange={(e) => patch("enabled", e.target.checked as never)} />
          Tampilkan halaman utama
        </label>
        <p className="-mt-2 text-xs text-muted">Jika dimatikan, pengunjung alamat utama langsung diarahkan ke halaman login.</p>

        <fieldset>
          <legend className="mb-2 text-sm font-medium">Tema tampilan</legend>
          <div className="grid gap-3 sm:grid-cols-2">
            {THEMES.map((t) => (
              <label key={t.id} className={`block cursor-pointer rounded-lg border p-3 ${c.theme === t.id ? "border-brand bg-brand-soft" : "border-line"}`}>
                <span className="flex items-center gap-2 font-semibold">
                  <input type="radio" name="theme" checked={c.theme === t.id} onChange={() => patch("theme", t.id as never)} />
                  {t.label}
                </span>
                <span className="mt-1 block text-sm text-muted">{t.description}</span>
                <a href={`/?tema=${t.id}`} target="_blank" rel="noopener" className="mt-2 inline-block text-sm text-brand underline">
                  Coba lihat (isi yang sudah disimpan)
                </a>
              </label>
            ))}
          </div>
        </fieldset>

        <div className="flex flex-wrap items-end gap-3">
          <label className="block">
            <span className="mb-1 block text-sm font-medium">Warna aksen</span>
            <input type="color" value={c.accent || "#0066ff"} onChange={(e) => patch("accent", e.target.value as never)} className="h-10 w-16 cursor-pointer rounded border border-line" />
          </label>
          <span className="pb-2 text-sm text-muted">{c.accent ? c.accent : "Mengikuti tema"}</span>
          {c.accent ? (
            <button type="button" onClick={() => patch("accent", "" as never)} className="pb-2 text-sm text-brand underline">
              Pakai warna tema
            </button>
          ) : null}
        </div>
      </Panel>

      <Panel title="Mesin pencari dan berbagi tautan">
        <Text label="Judul halaman" hint="Tampil di tab browser dan hasil Google." value={c.seo.title} max={70} onChange={(title) => patch("seo", { title })} />
        <Text label="Deskripsi" hint="Ringkasan di hasil Google dan saat tautan dibagikan." value={c.seo.description} max={160} multiline onChange={(description) => patch("seo", { description })} />
        <Labeled label="Gambar saat tautan dibagikan (opsional, 1200×630)">{img(c.seo.image, (image) => patch("seo", { image }), "Gambar berbagi")}</Labeled>
      </Panel>

      <Panel title="Menu atas dan bagian pembuka">
        <div className="grid gap-3 sm:grid-cols-2">
          <Text label="Tombol masuk" value={c.nav.loginLabel} max={20} onChange={(loginLabel) => patch("nav", { loginLabel })} />
          <Text label="Tombol daftar" value={c.nav.ctaLabel} max={24} onChange={(ctaLabel) => patch("nav", { ctaLabel })} />
        </div>
        <Text label="Judul utama" value={c.hero.title} max={90} onChange={(title) => patch("hero", { title })} />
        <Text label="Keterangan" value={c.hero.subtitle} max={240} multiline onChange={(subtitle) => patch("hero", { subtitle })} />
        <div className="grid gap-3 sm:grid-cols-2">
          <Text label="Tombol utama (ke daftar)" value={c.hero.primaryLabel} max={30} onChange={(primaryLabel) => patch("hero", { primaryLabel })} />
          <Text label="Tombol kedua (ke fitur)" hint="Kosongkan untuk menyembunyikan." value={c.hero.secondaryLabel} max={30} onChange={(secondaryLabel) => patch("hero", { secondaryLabel })} />
        </div>
        <Labeled label="Gambar besar (opsional)">
          {img(c.hero.image, (image) => patch("hero", { image }), "Gambar utama")}
          <span className="mt-1 block text-xs text-muted">Tanpa gambar, sisi kanan menampilkan struk di bawah. Dengan gambar, struk tampil kecil di atas gambar.</span>
        </Labeled>
        <div className="rounded-lg border border-line p-3">
          <p className="mb-3 text-sm font-medium">Isi struk</p>
          <div className="space-y-3">
            <Text label="Judul struk" value={c.hero.receiptTitle} max={30} onChange={(receiptTitle) => patch("hero", { receiptTitle })} />
            <ListEditor
              items={c.hero.receiptLines}
              onChange={(receiptLines) => patch("hero", { receiptLines })}
              max={8}
              blank={{ label: "", value: "✓" }}
              addLabel="Tambah baris"
              render={(it, set) => (
                <div className="grid gap-3 sm:grid-cols-[1fr_7rem]">
                  <Text label="Baris" value={it.label} max={40} onChange={(label) => set({ ...it, label })} />
                  <Text label="Kanan" value={it.value} max={16} onChange={(value) => set({ ...it, value })} />
                </div>
              )}
            />
            <div className="grid gap-3 sm:grid-cols-2">
              <Text label="Baris total" value={c.hero.receiptTotalLabel} max={24} onChange={(receiptTotalLabel) => patch("hero", { receiptTotalLabel })} />
              <Text label="Nilai total (juga di label kuning)" value={c.hero.receiptTotalValue} max={20} onChange={(receiptTotalValue) => patch("hero", { receiptTotalValue })} />
            </div>
          </div>
        </div>
      </Panel>

      <h2 className="pt-2 font-semibold">Bagian halaman</h2>
      <p className="-mt-3 text-sm text-muted">Urutan di sini sama dengan urutan di halaman. Pakai tombol ↑ ↓ untuk memindahkan.</p>
      {c.order.map((key, i) => {
        const section = c[key] as { show: boolean };
        return (
          <Panel
            key={key}
            title={SECTION_LABEL[key]}
            badge={section.show ? undefined : "Disembunyikan"}
            actions={
              <>
                <label className="flex items-center gap-1.5 text-sm">
                  <input type="checkbox" checked={section.show} onChange={(e) => patch(key, { show: e.target.checked } as never)} />
                  Tampil
                </label>
                <button type="button" aria-label={`Naikkan ${SECTION_LABEL[key]}`} disabled={i === 0} onClick={() => move(key, -1)} className="rounded border border-line px-2 py-0.5 text-sm disabled:opacity-30">
                  ↑
                </button>
                <button type="button" aria-label={`Turunkan ${SECTION_LABEL[key]}`} disabled={i === c.order.length - 1} onClick={() => move(key, 1)} className="rounded border border-line px-2 py-0.5 text-sm disabled:opacity-30">
                  ↓
                </button>
              </>
            }
          >
            {bodies[key]}
          </Panel>
        );
      })}

      <Panel title="Kaki halaman">
        <Text label="Teks singkat di bawah logo" value={c.footer.text} max={240} onChange={(text) => patch("footer", { text })} />
      </Panel>

      <div className="sticky bottom-0 z-20 -mx-4 border-t border-line bg-surface/95 px-4 py-3 backdrop-blur md:-mx-6 md:px-6">
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" onClick={save} disabled={pending || !dirty}>
            {pending ? "Menyimpan..." : dirty ? "Simpan" : "Tersimpan"}
          </Button>
          <a href="/" target="_blank" rel="noopener" className="text-sm font-semibold text-brand underline">
            Lihat halaman utama
          </a>
          {dirty ? (
            <button type="button" onClick={() => setC(saved)} className="text-sm text-muted underline">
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

function Panel({ title, badge, actions, open, children }: { title: string; badge?: string; actions?: ReactNode; open?: boolean; children: ReactNode }) {
  return (
    <details open={open} className="group rounded-lg border border-line bg-surface">
      <summary className="flex cursor-pointer list-none flex-wrap items-center gap-3 px-4 py-3">
        <span aria-hidden className="text-muted transition-transform group-open:rotate-90">
          ▸
        </span>
        <span className="font-semibold">{title}</span>
        {badge ? <span className="rounded bg-paper px-1.5 py-0.5 text-xs text-muted">{badge}</span> : null}
        {actions ? (
          <span className="ml-auto flex items-center gap-2" onClick={(e) => e.stopPropagation()}>
            {actions}
          </span>
        ) : null}
      </summary>
      <div className="space-y-4 border-t border-line p-4">{children}</div>
    </details>
  );
}

function Labeled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <span className="mb-1 block text-sm font-medium">{label}</span>
      {children}
    </div>
  );
}

function Text({
  label,
  value,
  onChange,
  max,
  multiline,
  rows = 3,
  hint,
  placeholder,
  type = "text",
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  max: number;
  multiline?: boolean;
  rows?: number;
  hint?: string;
  placeholder?: string;
  type?: string;
}) {
  const cls = "w-full rounded-md border border-line bg-surface px-3 py-2 text-sm";
  return (
    <label className="block">
      <span className="mb-1 flex justify-between gap-2 text-sm font-medium">
        {label}
        {value.length > max * 0.8 ? <span className="text-xs font-normal text-muted">{value.length}/{max}</span> : null}
      </span>
      {multiline ? (
        <textarea value={value} maxLength={max} rows={rows} placeholder={placeholder} onChange={(e) => onChange(e.target.value)} className={cls} />
      ) : (
        <input type={type} value={value} maxLength={max} placeholder={placeholder} onChange={(e) => onChange(e.target.value)} className={cls} />
      )}
      {hint ? <span className="mt-1 block text-xs text-muted">{hint}</span> : null}
    </label>
  );
}

function Heading({ title, subtitle, onChange }: { title: string; subtitle: string; onChange: (v: { title?: string; subtitle?: string }) => void }) {
  return (
    <div className="grid gap-3 md:grid-cols-2">
      <Text label="Judul bagian" value={title} max={80} onChange={(t) => onChange({ title: t })} />
      <Text label="Keterangan" value={subtitle} max={240} multiline rows={2} onChange={(s) => onChange({ subtitle: s })} />
    </div>
  );
}

// Daftar baris yang diketik satu per baris. Baris kosong di akhir dibiarkan supaya bisa mengetik baris baru.
function Lines({ label, value, onChange, maxItems }: { label: string; value: string[]; onChange: (v: string[]) => void; maxItems: number }) {
  return (
    <label className="block">
      <span className="mb-1 block text-sm font-medium">{label}</span>
      <textarea
        value={value.join("\n")}
        rows={Math.max(3, Math.min(maxItems, value.length + 1))}
        onChange={(e) => onChange(e.target.value.split("\n").slice(0, maxItems).map((l) => l.slice(0, 80)))}
        className="w-full rounded-md border border-line bg-surface px-3 py-2 text-sm"
      />
      <span className="mt-1 block text-xs text-muted">Maksimal {maxItems} baris.</span>
    </label>
  );
}

function ListEditor<T>({
  items,
  onChange,
  render,
  blank,
  max,
  addLabel,
}: {
  items: T[];
  onChange: (items: T[]) => void;
  render: (item: T, set: (next: T) => void) => ReactNode;
  blank: T;
  max: number;
  addLabel: string;
}) {
  const set = (i: number, next: T) => onChange(items.map((it, j) => (j === i ? next : it)));
  const move = (i: number, d: number) => {
    const j = i + d;
    if (j < 0 || j >= items.length) return;
    const copy = [...items];
    [copy[i], copy[j]] = [copy[j], copy[i]];
    onChange(copy);
  };
  return (
    <div className="space-y-3">
      {items.map((it, i) => (
        <div key={i} className="rounded-lg border border-line bg-paper/50 p-3">
          <div className="mb-2 flex items-center gap-2 text-xs text-muted">
            <span>#{i + 1}</span>
            <span className="ml-auto flex gap-1">
              <button type="button" aria-label="Naikkan" disabled={i === 0} onClick={() => move(i, -1)} className="rounded border border-line bg-surface px-2 py-0.5 disabled:opacity-30">
                ↑
              </button>
              <button type="button" aria-label="Turunkan" disabled={i === items.length - 1} onClick={() => move(i, 1)} className="rounded border border-line bg-surface px-2 py-0.5 disabled:opacity-30">
                ↓
              </button>
              <button type="button" onClick={() => onChange(items.filter((_, j) => j !== i))} className="rounded border border-line bg-surface px-2 py-0.5 text-danger">
                Hapus
              </button>
            </span>
          </div>
          {render(it, (next) => set(i, next))}
        </div>
      ))}
      {items.length < max ? (
        <button type="button" onClick={() => onChange([...items, blank])} className="rounded-md border border-dashed border-line px-3 py-2 text-sm font-semibold text-brand">
          + {addLabel}
        </button>
      ) : (
        <p className="text-xs text-muted">Sudah mencapai batas {max}.</p>
      )}
    </div>
  );
}
