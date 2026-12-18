import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { SiteHeader } from "@/components/site-header";
import { getEvent } from "@/lib/events";

import { Checkout } from "./checkout";

type Props = PageProps<"/events/[slug]/checkout">;

export const metadata: Metadata = { title: "Pilih tiket | QueueTix" };

export default function CheckoutPage({ params }: Props) {
  return (
    <>
      <SiteHeader />
      <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-8 px-6 py-10">
        <Suspense fallback={<p role="status">Memuat...</p>}>
          <CheckoutContent params={params} />
        </Suspense>
      </main>
    </>
  );
}

async function CheckoutContent({ params }: Pick<Props, "params">) {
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
      <Checkout event={event} />
    </>
  );
}
