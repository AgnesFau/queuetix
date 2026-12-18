import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { SiteHeader } from "@/components/site-header";
import { getEvent } from "@/lib/events";

import { WaitingRoom } from "./waiting-room";

type Props = PageProps<"/events/[slug]/queue">;

export const metadata: Metadata = { title: "Ruang tunggu | QueueTix" };

export default function QueuePage({ params }: Props) {
  return (
    <>
      <SiteHeader />
      <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-8 px-6 py-10">
        <Suspense fallback={<p role="status">Memuat...</p>}>
          <QueueContent params={params} />
        </Suspense>
      </main>
    </>
  );
}

async function QueueContent({ params }: Pick<Props, "params">) {
  const { slug } = await params;
  const event = await getEvent(slug);
  if (!event) {
    notFound();
  }
  return (
    <>
      <div className="flex flex-col gap-1">
        <h1 className="text-2xl font-semibold tracking-tight break-words">{event.name}</h1>
        <p className="text-zinc-600 dark:text-zinc-400">{event.venue}</p>
      </div>
      <WaitingRoom event={event} />
    </>
  );
}
