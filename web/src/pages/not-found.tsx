import Link from "next/link";

export default function NotFound() {
  return (
    <main className="grid flex-1 place-items-center p-6 text-center">
      <div>
        <p className="text-6xl font-black text-brand">404</p>
        <h1 className="mt-2 text-xl font-bold">Halaman tidak ditemukan</h1>
        <Link href="/" className="mt-4 inline-block font-semibold text-brand underline">
          Ke halaman utama
        </Link>
      </div>
    </main>
  );
}
