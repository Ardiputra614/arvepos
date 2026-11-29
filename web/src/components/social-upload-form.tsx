"use client";

import { useEffect, useMemo, useState } from "react";
import Image from "next/image";
import { createCloudinaryUploadSignature, createSocialDraft, listSocialChannels } from "@/app/actions/sosmed";

type Channel = { id: string; name: string; service: string; organization: string };
const LIMIT = 100_000_000;

export function SocialUploadForm() {
  const [channels, setChannels] = useState<Channel[]>([]);
  const [channelId, setChannelId] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [caption, setCaption] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const preview = useMemo(() => file ? URL.createObjectURL(file) : "", [file]);

  useEffect(() => () => { if (preview) URL.revokeObjectURL(preview); }, [preview]);
  useEffect(() => {
    let active = true;
    listSocialChannels().then(result => {
      if (!active) return;
      if (result.channels) setChannels(result.channels);
      else setError(result.error || "Channel Buffer tidak tersedia.");
    }).catch(() => active && setError("Channel Buffer tidak tersedia."));
    return () => { active = false; };
  }, []);

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(""); setMessage("");
    if (!file || !channelId || !caption.trim()) { setError("Pilih file, channel, dan isi caption."); return; }
    if (file.size < 1 || file.size > LIMIT) { setError("File harus berukuran maksimal 100 MB."); return; }
    const mediaType = file.type.startsWith("image/") ? "image" : file.type.startsWith("video/") ? "video" : null;
    if (!mediaType) { setError("Pilih file gambar atau video yang didukung."); return; }
    setBusy(true);
    try {
      const signed = await createCloudinaryUploadSignature(mediaType);
      if (!signed.upload) throw new Error(signed.error || "Tidak bisa menyiapkan upload.");
      const { cloud, apiKey, timestamp, assetFolder, publicId, allowedFormats, signature } = signed.upload;
      const body = new FormData();
      body.append("file", file);
      body.append("api_key", apiKey);
      body.append("timestamp", String(timestamp));
      if (assetFolder) body.append("asset_folder", assetFolder);
      body.append("public_id", publicId);
      body.append("allowed_formats", allowedFormats);
      body.append("signature", signature);
      const response = await fetch(`https://api.cloudinary.com/v1_1/${encodeURIComponent(cloud)}/${mediaType}/upload`, { method: "POST", body });
      if (!response.ok) throw new Error("Upload Cloudinary gagal. Coba lagi.");
      const asset = await response.json() as { secure_url?: string; public_id?: string; bytes?: number; resource_type?: string };
      if (!asset.secure_url || asset.public_id !== publicId || asset.resource_type !== mediaType || typeof asset.bytes !== "number" || asset.bytes < 1 || asset.bytes > LIMIT) throw new Error("Cloudinary mengembalikan data media yang tidak valid.");
      const result = await createSocialDraft({ url: asset.secure_url, channelId, caption });
      if (result.error) throw new Error(result.error);
      setMessage(result.ok || "Draft Buffer dibuat.");
      setFile(null); setCaption("");
      const input = document.getElementById("social-media-file") as HTMLInputElement | null;
      if (input) input.value = "";
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Terjadi kesalahan saat membuat draft.");
    } finally { setBusy(false); }
  }

  return <form onSubmit={submit} className="max-w-3xl space-y-5 rounded-2xl border border-line bg-surface p-5 md:p-7">
    <div>
      <label htmlFor="social-media-file" className="mb-2 block text-sm font-semibold">File gambar atau video</label>
      <input id="social-media-file" type="file" accept=".jpg,.jpeg,.png,.webp,.gif,.mp4,.mov,.webm,.m4v" onChange={e => { setError(""); setMessage(""); setFile(e.target.files?.[0] ?? null); }} className="block w-full rounded-xl border border-line bg-white p-3 text-sm" />
      <p className="mt-2 text-xs text-muted">Upload langsung dari browser ke Cloudinary. Maksimal 100 MB.</p>
    </div>
    {file && <div className="rounded-xl border border-line p-3">
      {file.type.startsWith("image/") ? <Image src={preview} alt="Pratinjau media" width={800} height={600} unoptimized className="max-h-80 max-w-full rounded-lg object-contain" /> : <video src={preview} controls className="max-h-80 max-w-full rounded-lg" />}
      <p className="mt-2 truncate text-xs text-muted">{file.name} · {(file.size / 1_000_000).toFixed(1)} MB</p>
    </div>}
    <div>
      <label htmlFor="social-channel" className="mb-2 block text-sm font-semibold">Channel Buffer</label>
      <select id="social-channel" value={channelId} onChange={e => setChannelId(e.target.value)} required className="w-full rounded-xl border border-line bg-white p-3 text-sm">
        <option value="">Pilih channel</option>
        {channels.map(c => <option key={c.id} value={c.id}>{c.service} · {c.name} ({c.organization})</option>)}
      </select>
      {!channels.length && !error && <p className="mt-2 text-xs text-muted">Memuat channel Buffer…</p>}
    </div>
    <div>
      <label htmlFor="social-caption" className="mb-2 block text-sm font-semibold">Caption</label>
      <textarea id="social-caption" value={caption} onChange={e => setCaption(e.target.value)} required maxLength={5000} rows={5} placeholder="Tulis caption untuk draft…" className="w-full rounded-xl border border-line bg-white p-3 text-sm" />
      <p className="mt-1 text-right text-xs text-muted">{caption.length}/5000</p>
    </div>
    {error && <p role="alert" className="rounded-lg bg-danger-soft px-3 py-2 text-sm text-danger">{error}</p>}
    {message && <p role="status" className="rounded-lg bg-green-50 px-3 py-2 text-sm text-green-800">{message}</p>}
    <button type="submit" disabled={busy || !channels.length} className="rounded-xl bg-brand px-5 py-3 text-sm font-bold text-brand-ink disabled:cursor-not-allowed disabled:opacity-50">
      {busy ? "Mengunggah & membuat draft…" : "Unggah & buat draft Buffer"}
    </button>
    <p className="text-xs text-muted">Draft hanya dikirim ke Buffer setelah tombol ini ditekan. Tidak ada penjadwalan atau publikasi otomatis.</p>
  </form>;
}
