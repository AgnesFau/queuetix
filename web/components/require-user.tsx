"use client";

import { usePathname, useRouter } from "next/navigation";
import { useEffect } from "react";

import { withNext } from "@/lib/next-path";
import { loadSession, useSession } from "@/lib/session";

export function RequireUser({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const { status } = useSession();

  useEffect(() => {
    if (status === "anonymous") {
      router.replace(withNext("/login", pathname + window.location.search));
    }
  }, [status, router, pathname]);

  if (status === "authenticated") {
    return children;
  }
  if (status === "error") {
    return (
      <div role="alert" className="flex flex-1 flex-col items-center justify-center gap-3 px-6 text-center">
        <p>Tidak bisa memuat sesi kamu. Periksa koneksi lalu coba lagi.</p>
        <button
          type="button"
          onClick={() => void loadSession()}
          className="h-11 rounded-lg border border-zinc-300 px-4 font-medium hover:bg-zinc-100 dark:border-zinc-700 dark:hover:bg-zinc-900"
        >
          Coba lagi
        </button>
      </div>
    );
  }
  return (
    <p role="status" className="flex flex-1 items-center justify-center text-zinc-600 dark:text-zinc-400">
      Memuat...
    </p>
  );
}
