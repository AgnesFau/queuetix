import Link from "next/link";

export function SiteHeader() {
  return (
    <header className="flex h-16 items-center justify-between px-6">
      <Link href="/" className="text-lg font-semibold tracking-tight">
        QueueTix
      </Link>
      <Link
        href="/account"
        className="rounded-lg px-3 py-2 text-sm font-medium hover:bg-zinc-100 dark:hover:bg-zinc-900"
      >
        Akun
      </Link>
    </header>
  );
}
