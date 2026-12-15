"use client";

import Link from "next/link";

import { useSession } from "@/lib/session";

const linkClass = "rounded-lg px-3 py-2 text-sm font-medium hover:bg-zinc-100 dark:hover:bg-zinc-900";

export function SiteHeader() {
  const { status, user } = useSession();
  return (
    <header className="flex h-16 items-center justify-between px-6">
      <Link href="/" className="text-lg font-semibold tracking-tight">
        QueueTix
      </Link>
      <nav className="flex min-w-0 items-center gap-1">
        {status === "authenticated" && (
          <Link href="/account" className={`${linkClass} max-w-48 truncate`}>
            {user.name}
          </Link>
        )}
        {(status === "anonymous" || status === "error") && (
          <>
            <Link href="/login" className={linkClass}>
              Masuk
            </Link>
            <Link href="/register" className={linkClass}>
              Daftar
            </Link>
          </>
        )}
      </nav>
    </header>
  );
}
