// Dibuat otomatis dari app/actions/sosmed.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type SocialChannel = { id: string; name: string; service: string; organization: string };
export type SocialActionState = { error?: string; ok?: string; channels?: SocialChannel[] };

export { socialUploadStatus } from "@/runtime/sosmed-actions";
export { listSocialChannels } from "@/runtime/sosmed-actions";
export { createCloudinaryUploadSignature } from "@/runtime/sosmed-actions";
export { createSocialDraft } from "@/runtime/sosmed-actions";
