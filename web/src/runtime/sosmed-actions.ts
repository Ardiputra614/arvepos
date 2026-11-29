import { api, errorText } from "@/runtime/http";

// Super Admin › Upload media sosial: endpoint /api/web/admin/sosmed/* (izin dan batas laju dicek di server).
export type SocialChannel = { id: string; name: string; service: string; organization: string };
export type SocialActionState = { error?: string; ok?: string; channels?: SocialChannel[] };

export async function socialUploadStatus(): Promise<{ cloudinary: boolean; buffer: boolean }> {
  const { data } = await api<{ cloudinary: boolean; buffer: boolean }>("/api/web/admin/sosmed/status");
  return data ?? { cloudinary: false, buffer: false };
}

export async function listSocialChannels(): Promise<SocialActionState> {
  const { status, data } = await api<{ channels?: SocialChannel[] }>("/api/web/admin/sosmed/channels");
  return status >= 400 ? { error: errorText(data) } : { channels: data?.channels ?? [] };
}

export async function createCloudinaryUploadSignature(mediaType: "image" | "video") {
  const { status, data } = await api<{ upload?: never }>("/api/web/admin/sosmed/signature", { method: "POST", json: { mediaType } });
  return status >= 400 ? { error: errorText(data) } : { upload: data?.upload };
}

export async function createSocialDraft(input: { url: string; channelId: string; caption: string }): Promise<SocialActionState> {
  const { status, data } = await api<{ ok?: string }>("/api/web/admin/sosmed/draft", { method: "POST", json: input });
  return status >= 400 ? { error: errorText(data) } : { ok: data?.ok };
}
