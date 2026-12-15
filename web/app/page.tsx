import Link from "next/link";

import { SiteHeader } from "@/components/site-header";
import { getEvents } from "@/lib/events";
import { formatDateTime } from "@/lib/format";

export default async function Home() {
  const events = await getEvents();
  return (
    <>
      <SiteHeader />
      <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 px-6 py-10">
        <h1 className="text-3xl font-semibold tracking-tight">Konser mendatang</h1>
        {events.length === 0 ? (
          <p className="text-zinc-600 dark:text-zinc-400">Belum ada konser yang dijual. Cek lagi nanti.</p>
        ) : (
          <ul className="flex flex-col divide-y divide-zinc-200 border-y border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
            {events.map((event) => (
              <li key={event.id}>
                <Link
                  href={`/events/${event.slug}`}
                  className="flex flex-col gap-1 py-5 hover:bg-zinc-50 focus-visible:outline-2 focus-visible:outline-foreground dark:hover:bg-zinc-900"
                >
                  <span className="text-xl font-medium tracking-tight">{event.name}</span>
                  <span className="text-zinc-600 dark:text-zinc-400">{event.venue}</span>
                  <span className="text-zinc-600 dark:text-zinc-400">{formatDateTime(event.starts_at)}</span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </main>
    </>
  );
}
