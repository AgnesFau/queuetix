import Link from "next/link";

export default function NotFound() {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 px-6 py-16 text-center">
      <h1 className="text-2xl font-semibold tracking-tight">Halaman tidak ditemukan</h1>
      <Link href="/" className="font-medium underline underline-offset-4">
        Lihat daftar konser
      </Link>
    </div>
  );
}
