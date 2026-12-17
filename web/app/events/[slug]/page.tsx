import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { SiteHeader } from "@/components/site-header";
import { getEvent } from "@/lib/events";
import { formatDateTime, formatRupiah } from "@/lib/format";

import { JoinButton } from "./join-button";
import { SaleStatus } from "./sale-status";

type Props = PageProps<"/events/[slug]">;

export function generateStaticParams() {
  return [{ slug: "__placeholder__" }];
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const event = await getEvent((await params).slug);
  return { title: event ? `${event.name} | QueueTix` : "QueueTix" };
}

export default function EventPage({ params }: Props) {
  return (
    <>
      <SiteHeader />
      <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-8 px-6 py-10">
        <Suspense fallback={<p role="status">Memuat...</p>}>
          <EventContent params={params} />
        </Suspense>
      </main>
    </>
  );
}

async function EventContent({ params }: Pick<Props, "params">) {
  const { slug } = await params;
  const event = await getEvent(slug);
  if (!event) {
    notFound();
  }
  return (
    <>
      <div className="flex flex-col gap-2">
        <h1 className="text-3xl font-semibold tracking-tight">{event.name}</h1>
        <p className="text-zinc-600 dark:text-zinc-400">{event.venue}</p>
        <p className="text-zinc-600 dark:text-zinc-400">{formatDateTime(event.starts_at)}</p>
      </div>

      <SaleStatus opensAt={event.sale_opens_at} closesAt={event.sale_closes_at} />

      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-medium">Kategori tiket</h2>
        <ul className="divide-y divide-zinc-200 border-y border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
          {event.categories.map((category) => (
            <li key={category.id} className="flex min-h-14 items-center justify-between gap-4 py-2">
              <span className="min-w-0 break-words">{category.name}</span>
              <span className="shrink-0 font-medium tabular-nums">{formatRupiah(category.price)}</span>
            </li>
          ))}
        </ul>
        <JoinButton event={event} />
        <p className="text-sm text-zinc-600 dark:text-zinc-400">
          Penjualan: {formatDateTime(event.sale_opens_at)} sampai {formatDateTime(event.sale_closes_at)}
        </p>
      </section>
    </>
  );
}
