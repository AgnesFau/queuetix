"use client";

import Link from "next/link";
import { useState } from "react";

import { FormError } from "@/components/form-error";
import { errorMessage } from "@/lib/messages";
import { endSession, useSession } from "@/lib/session";

export function AccountPanel() {
  const { user } = useSession();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onLogout() {
    setError(null);
    setPending(true);
    try {
      await endSession();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  if (!user) {
    return null;
  }
  return (
    <>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-3">
        <dt className="text-zinc-600 dark:text-zinc-400">Nama</dt>
        <dd className="min-w-0 break-words">{user.name}</dd>
        <dt className="text-zinc-600 dark:text-zinc-400">Email</dt>
        <dd className="min-w-0 break-words">{user.email}</dd>
      </dl>
      {user.role === "admin" && (
        <Link href="/admin" className="self-start font-medium underline underline-offset-4">
          Buka halaman admin
        </Link>
      )}
      <FormError message={error} />
      <button
        type="button"
        onClick={onLogout}
        disabled={pending}
        className="h-11 self-start rounded-lg border border-zinc-300 px-4 font-medium hover:bg-zinc-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground disabled:opacity-60 dark:border-zinc-700 dark:hover:bg-zinc-900"
      >
        {pending ? "Keluar..." : "Keluar"}
      </button>
    </>
  );
}
