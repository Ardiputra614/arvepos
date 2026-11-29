"use client";

import { useState } from "react";
import { getImageUploadSignature, type UploadSignature } from "@/app/actions/uploads";

const MAX_BYTES = 5 * 1024 * 1024;

/** Perkecil gambar (sisi terpanjang maks. 1200 px, JPEG/WebP kualitas 85%). GIF dan gambar kecil dikirim apa adanya. */
async function shrink(file: File, max = 1200): Promise<Blob> {
  if (file.type === "image/gif" || typeof createImageBitmap !== "function") return file;
  try {
    const bmp = await createImageBitmap(file);
    const scale = Math.min(1, max / Math.max(bmp.width, bmp.height));
    if (scale === 1 && file.size < 400 * 1024) return file;
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(bmp.width * scale);
    canvas.height = Math.round(bmp.height * scale);
    const ctx = canvas.getContext("2d");
    if (!ctx) return file;
    if (file.type !== "image/png") {
      ctx.fillStyle = "#fff";
      ctx.fillRect(0, 0, canvas.width, canvas.height);
    }
    ctx.drawImage(bmp, 0, 0, canvas.width, canvas.height);
    const type = file.type === "image/png" ? "image/png" : "image/jpeg";
    const blob = await new Promise<Blob | null>((r) => canvas.toBlob(r, type, 0.85));
    return blob && blob.size < file.size ? blob : file;
  } catch {
    return file;
  }
}

// Upload gambar ke Cloudinary (bila diatur) atau ke server sendiri. URL hasilnya disimpan di input tersembunyi
// dan divalidasi lagi di server saat produk disimpan.
export function ImageUpload({
  name,
  initialUrl,
  enabled,
  signAction = getImageUploadSignature,
  alt = "Gambar produk",
  onChange,
}: {
  name?: string;
  initialUrl?: string | null;
  enabled: boolean;
  signAction?: () => Promise<UploadSignature>;
  alt?: string;
  /** Dipanggil setiap URL berubah (diunggah atau dihapus), untuk form yang dikendalikan. */
  onChange?: (url: string) => void;
}) {
  const [url, setUrlState] = useState(initialUrl ?? "");
  const setUrl = (next: string) => {
    setUrlState(next);
    onChange?.(next);
  };
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function onFile(file: File | undefined) {
    setError(undefined);
    if (!file) return;
    if (!file.type.startsWith("image/")) return setError("File harus berupa gambar.");
    if (file.size > MAX_BYTES) return setError("Ukuran gambar maksimal 5 MB.");
    setBusy(true);
    try {
      const sig = await signAction();
      if (!sig.ok) return setError(sig.error || "Upload gambar tidak bisa dimulai. Coba lagi.");
      let res: Response;
      if (sig.mode === "local") {
        // Disimpan di server sendiri: diperkecil dulu supaya hemat disk dan cepat dimuat.
        const fd = new FormData();
        fd.set("ticket", sig.ticket);
        fd.set("file", await shrink(file));
        res = await fetch(sig.uploadUrl, { method: "POST", body: fd });
      } else {
        // Diperkecil juga sebelum ke Cloudinary: unggah lebih cepat dan kuota penyimpanan lebih hemat.
        const fd = new FormData();
        fd.set("file", await shrink(file));
        fd.set("api_key", sig.apiKey);
        fd.set("timestamp", String(sig.timestamp));
        fd.set("folder", sig.folder);
        fd.set("signature", sig.signature);
        fd.set("allowed_formats", sig.allowedFormats);
        res = await fetch(`https://api.cloudinary.com/v1_1/${sig.cloudName}/image/upload`, { method: "POST", body: fd });
      }
      const json = (await res.json().catch(() => ({}))) as { secure_url?: string; error?: { message?: string } };
      if (!res.ok || !json.secure_url) return setError(json.error?.message ? `Upload gagal: ${json.error.message}` : "Upload gagal. Coba lagi.");
      setUrl(json.secure_url);
    } catch {
      setError("Upload gagal. Periksa koneksi internet.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-2">
      {name ? <input type="hidden" name={name} value={url} /> : null}
      <div className="flex flex-wrap items-center gap-3">
        <div className="grid size-24 shrink-0 place-items-center overflow-hidden rounded-xl border border-dashed border-line bg-surface">
          {url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={url} alt={alt} className="size-full object-cover" />
          ) : (
            <svg aria-hidden viewBox="0 0 24 24" className="size-8 text-muted" fill="none" stroke="currentColor" strokeWidth="1.6">
              <rect x="3" y="4" width="18" height="16" rx="2" />
              <circle cx="9" cy="10" r="2" />
              <path d="m21 16-5-5-8 8" />
            </svg>
          )}
        </div>
        {enabled ? (
          <div className="flex flex-wrap items-center gap-2 text-sm">
            <label className={`inline-flex cursor-pointer items-center rounded-md border border-line bg-surface px-3 py-2 font-semibold hover:bg-brand-soft ${busy ? "pointer-events-none opacity-60" : ""}`}>
              {busy ? "Mengunggah…" : url ? "Ganti gambar" : "Pilih gambar"}
              <input type="file" accept="image/*" disabled={busy} onChange={(e) => onFile(e.target.files?.[0])} className="sr-only" />
            </label>
            {url && !busy ? (
              <button type="button" onClick={() => setUrl("")} className="text-sm text-danger underline">
                Hapus
              </button>
            ) : null}
            <span className="w-full text-xs text-muted">JPG, PNG, WebP, atau GIF, maks. 5 MB.</span>
          </div>
        ) : (
          <p className="text-xs text-muted">Upload gambar belum diaktifkan oleh pengelola.</p>
        )}
      </div>
      {error ? (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}
