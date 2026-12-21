"use client";

import Link from "next/link";

import { Button } from "@/components/button";
import { FormError } from "@/components/form-error";
import { type AdminEvent, listAdminEvents, statusLabel } from "@/lib/admin-events";
import { formatDateTime } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { useLoad } from "@/lib/use-load";

import { PublishButton } from "./publish-button";

function SoldCount({ event }: { event: AdminEvent }) {
  return (
    <>
      {event.categories.reduce((sum, c) => sum + c.sold, 0)} / {event.categories.reduce((sum, c) => sum + c.quota, 0)}
    </>
  );
}

export function EventTable() {
  const { data: events, error, reload } = useLoad(listAdminEvents);

  if (error) {
    return (
      <div className="flex flex-col items-start gap-3">
        <FormError message={errorMessage(error)} />
        <Button onClick={() => void reload()}>Coba lagi</Button>
      </div>
    );
  }
  if (!events) {
    return <p role="status">Memuat...</p>;
  }
  if (events.length === 0) {
    return <p className="text-zinc-600 dark:text-zinc-400">Belum ada event.</p>;
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-2xl text-left">
        <thead className="border-b border-zinc-200 text-sm text-zinc-600 dark:border-zinc-800 dark:text-zinc-400">
          <tr>
            <th className="py-2 pr-4 font-medium">Event</th>
            <th className="py-2 pr-4 font-medium">Penjualan dibuka</th>
            <th className="py-2 pr-4 font-medium">Terjual</th>
            <th className="py-2 pr-4 font-medium">Status</th>
            <th className="py-2">
              <span className="sr-only">Aksi</span>
            </th>
          </tr>
        </thead>
        <tbody className="divide-y divide-zinc-200 dark:divide-zinc-800">
          {events.map((event) => (
            <tr key={event.id}>
              <td className="max-w-64 py-3 pr-4 font-medium break-words">
                <Link href={`/admin/events/${event.id}`} className="underline underline-offset-4">
                  {event.name}
                </Link>
              </td>
              <td className="py-3 pr-4">{formatDateTime(event.sale_opens_at)}</td>
              <td className="py-3 pr-4 tabular-nums">
                {event.status === "PUBLISHED" ? (
                  <Link href={`/admin/events/${event.id}/stats`} className="underline underline-offset-4">
                    <SoldCount event={event} />
                  </Link>
                ) : (
                  <SoldCount event={event} />
                )}
              </td>
              <td className="py-3 pr-4">{statusLabel[event.status]}</td>
              <td className="py-3">
                <PublishButton event={event} onPublished={reload} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
