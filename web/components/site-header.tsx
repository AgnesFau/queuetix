import Link from "next/link";

const linkClass = "rounded-lg px-3 py-2 text-sm font-medium hover:bg-zinc-100 dark:hover:bg-zinc-900";

export function SiteHeader() {
  return (
    <header className="flex h-16 items-center justify-between px-6">
      <Link href="/" className="text-lg font-semibold tracking-tight">
        QueueTix
      </Link>
      <nav aria-label="Menu utama" className="flex gap-1">
        <Link href="/tickets" className={linkClass}>
          Tiket Saya
        </Link>
        <Link href="/account" className={linkClass}>
          Akun
        </Link>
      </nav>
    </header>
  );
}
