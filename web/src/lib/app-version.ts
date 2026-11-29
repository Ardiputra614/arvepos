// Versi minimum aplikasi HP. Isi MIN_APP_BUILD (nomor build, mis. 9 untuk 1.5.2+9) di .env untuk memaksa
// HP dengan aplikasi lebih lama memperbarui aplikasinya. Kosong/0 = tidak dipaksa.
// Aplikasi mengirim nomor build di header X-App-Build (aplikasi lama tidak mengirim = dianggap 0).

export function minAppBuild(): number {
  const n = Number(process.env.MIN_APP_BUILD);
  return Number.isInteger(n) && n > 0 ? n : 0;
}

export function appBuildOf(req: Request): number {
  const n = Number(req.headers.get("x-app-build"));
  return Number.isInteger(n) && n > 0 ? n : 0;
}

export function updateRequired(req: Request): boolean {
  const min = minAppBuild();
  return min > 0 && appBuildOf(req) < min;
}

/** Info versi untuk profil aplikasi (GET /me, login). */
export function appVersionInfo(req: Request) {
  const appUrl = process.env.APP_URL?.trim().replace(/\/+$/, "") ?? "";
  return { minBuild: minAppBuild(), updateRequired: updateRequired(req), downloadUrl: appUrl ? `${appUrl}/unduh` : "/unduh" };
}

export const UPDATE_MESSAGE = "Aplikasi perlu diperbarui. Unduh versi terbaru lewat menu Unduh di web, lalu buka lagi. Transaksi yang belum terkirim tetap aman.";
