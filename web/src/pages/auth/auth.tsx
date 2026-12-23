import { createContext, useContext, useEffect, useRef, useState } from "react";
import { Outlet, useSearchParams } from "react-router";
import Link from "next/link";
import { BrandLogo } from "@/components/brand-logo";
import { LoginForm } from "@/components/login-form";
import { RegisterForm } from "@/components/register-form";
import { ForgotPasswordForm, ResetPasswordForm, ResendVerificationForm } from "@/components/account-forms";
import { verifyEmailToken } from "@/app/actions/account";
import { usePage, Loading, useTitle } from "@/runtime/page";

// Padanan app/(auth)/*: masuk, daftar, lupa/reset password, verifikasi email.
type AuthData = { brand: { name: string; logoUrl: string | null }; registrationOpen: boolean; emailFlows: boolean; appsAvailable: boolean; betaOpen?: boolean };
const Ctx = createContext<AuthData | null>(null);
const useAuth = () => useContext(Ctx)!;

export function AuthLayout() {
  const { data } = usePage<AuthData>("auth");
  if (!data) return <Loading />;
  const brand = data.brand;
  return (
    <Ctx.Provider value={data}>
      <main className="grid flex-1 lg:grid-cols-[1fr_1.1fr]">
        <aside className="hidden flex-col justify-between bg-brand p-12 text-brand-ink lg:flex">
          <Link href="/" className="self-start">
            <BrandLogo name={brand.name} logoUrl={brand.logoUrl} />
          </Link>
          <div>
            <p className="max-w-md text-4xl font-bold leading-tight tracking-tight">Satu aplikasi kasir untuk seluruh tim toko.</p>
            <p className="mt-4 max-w-md text-brand-ink/80">
              Kasir menjual, gudang menjaga stok, manager membaca laporan, dan owner memegang kendali. Setiap peran hanya melihat yang ia butuhkan.
            </p>
          </div>
          <div className="font-mono text-sm text-brand-ink/80">
            <p className="inline-block bg-tag px-2 py-1 font-bold text-ink">Rp 18.500</p>
            <p className="mt-2">2 item · tunai · kembalian Rp 1.500</p>
          </div>
        </aside>
        <div className="flex items-center justify-center p-6">
          <div className="w-full max-w-sm">
            <div className="mb-6 lg:hidden">
              <Link href="/" className="inline-block">
                <BrandLogo name={brand.name} logoUrl={brand.logoUrl} />
              </Link>
            </div>
            <Outlet />
          </div>
        </div>
      </main>
    </Ctx.Provider>
  );
}

export function LoginPage() {
  const a = useAuth();
  useTitle("Masuk", a.brand.name);
  return <LoginForm canRegister={a.registrationOpen} canReset={a.emailFlows} androidHref={a.appsAvailable ? "/unduh" : null} />;
}

export function RegisterPage() {
  const a = useAuth();
  const [sp] = useSearchParams();
  useTitle("Daftarkan toko", a.brand.name);
  const jenis = String(sp.get("jenis") ?? "").toUpperCase();
  if (!a.registrationOpen) {
    return (
      <div className="space-y-3">
        <h1 className="text-2xl font-bold tracking-tight">Pendaftaran ditutup</h1>
        <p className="text-sm text-muted">Pendaftaran toko baru sedang tidak dibuka. Hubungi pengelola untuk dibuatkan akun.</p>
        <Link href="/login" className="inline-block text-sm font-semibold text-brand underline">
          Kembali ke halaman masuk
        </Link>
      </div>
    );
  }
  return <RegisterForm initialType={jenis || "UMUM"} betaOpen={!!a.betaOpen} />;
}

export function ForgotPasswordPage() {
  const a = useAuth();
  useTitle("Lupa password", a.brand.name);
  if (!a.emailFlows) {
    return (
      <div className="space-y-4">
        <h1 className="text-2xl font-bold tracking-tight">Lupa password</h1>
        <p className="text-sm text-muted">Reset lewat email belum diaktifkan. Minta Owner atau Admin toko mengubah password-mu.</p>
        <Link href="/login" className="font-semibold text-brand underline">
          Kembali ke halaman masuk
        </Link>
      </div>
    );
  }
  return <ForgotPasswordForm />;
}

export function ResetPasswordPage() {
  const a = useAuth();
  const [sp] = useSearchParams();
  useTitle("Password baru", a.brand.name);
  const token = sp.get("token");
  if (!token) return <p className="text-sm text-muted">Tautan tidak lengkap. Minta tautan reset baru dari halaman lupa password.</p>;
  return <ResetPasswordForm token={token} />;
}

export function VerifyEmailPage() {
  const a = useAuth();
  const [sp] = useSearchParams();
  useTitle("Verifikasi email", a.brand.name);
  const token = sp.get("token");
  const sent = sp.get("sent");
  const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);
  const once = useRef(false);
  useEffect(() => {
    // Tautan sekali pakai: jangan kirim dua kali (mis. saat React menjalankan efek ulang).
    if (!token || once.current) return;
    once.current = true;
    void verifyEmailToken(token).then(setResult);
  }, [token]);

  if (token) {
    if (!result) return <Loading />;
    return (
      <div className="space-y-4">
        <h1 className="text-2xl font-bold tracking-tight">{result.ok ? "Email terverifikasi" : "Verifikasi gagal"}</h1>
        <p className="text-sm text-muted">{result.message}</p>
        {result.ok ? null : <ResendVerificationForm />}
        <Link href="/login" className="font-semibold text-brand underline">
          Ke halaman masuk
        </Link>
      </div>
    );
  }
  return (
    <div className="space-y-4">
      <h1 className="text-2xl font-bold tracking-tight">Cek email kamu</h1>
      <p className="text-sm text-muted">
        {sent ? "Kami sudah mengirim tautan verifikasi. Klik tautannya untuk mengaktifkan akun, lalu masuk." : "Masukkan email akunmu untuk menerima ulang tautan verifikasi."}
      </p>
      {a.emailFlows ? <ResendVerificationForm /> : null}
      <Link href="/login" className="font-semibold text-brand underline">
        Ke halaman masuk
      </Link>
    </div>
  );
}
