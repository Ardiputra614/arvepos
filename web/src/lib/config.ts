// Pendaftaran toko baru dibuka secara bawaan. Isi ALLOW_REGISTRATION=false
// di .env untuk menutupnya (mis. untuk deployment satu toko).
export function registrationOpen(): boolean {
  return process.env.ALLOW_REGISTRATION !== "false";
}

// Toko khusus tempat akun Super Admin berada. Tidak muncul di daftar toko dan tidak bisa diubah dari /admin.
export const PLATFORM_SLUG = "platform";

// Slug yang tidak boleh dipakai usaha yang mendaftar (mis. nama toko "Platform" tidak boleh mengambil toko Super Admin).
const RESERVED_SLUGS = new Set([PLATFORM_SLUG, "admin", "api", "app", "superadmin", "root", "system", "support", "billing"]);
export function isReservedSlug(slug: string): boolean {
  return RESERVED_SLUGS.has(slug);
}
