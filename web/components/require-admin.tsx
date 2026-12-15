"use client";

import Link from "next/link";

import { useSession } from "@/lib/session";

export function RequireAdmin({ children }: { children: React.ReactNode }) {
  const { user } = useSession();
  if (user?.role !== "admin") {
    return (
      <div role="alert" className="flex flex-1 flex-col items-center justify-center gap-3 px-6 text-center">
        <p>Halaman ini hanya untuk admin.</p>
        <Link href="/" className="font-medium underline underline-offset-4">
          Kembali ke beranda
        </Link>
      </div>
    );
  }
  return children;
}
