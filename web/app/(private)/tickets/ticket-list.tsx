"use client";

import Link from "next/link";

import { Button, buttonClass } from "@/components/button";
import { FormError } from "@/components/form-error";
import { formatDateTime } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { groupByEvent } from "@/lib/ticket-groups";
import { listMyTickets, ticketStatusLabel } from "@/lib/tickets";
import { useLoad } from "@/lib/use-load";

export function TicketList() {
  const { data: tickets, error, reload } = useLoad(listMyTickets);

  if (!tickets) {
    return error ? (
      <div className="flex flex-col items-start gap-3">
        <FormError message={errorMessage(error)} />
        <Button onClick={() => void reload()}>Coba lagi</Button>
      </div>
    ) : (
      <p role="status">Memuat...</p>
    );
  }
  if (tickets.length === 0) {
    return (
      <div className="flex flex-col items-start gap-4">
        <p className="text-zinc-600 dark:text-zinc-400">Kamu belum punya tiket.</p>
        <Link href="/" className={buttonClass}>
          Cari konser
        </Link>
      </div>
    );
  }
  return groupByEvent(tickets).map(({ event, tickets }) => (
    <section key={event.id} aria-labelledby={`event-${event.id}`} className="flex flex-col gap-3">
      <div className="flex flex-col gap-1">
        <h2 id={`event-${event.id}`} className="text-lg font-medium break-words">
          {event.name}
        </h2>
        <p className="text-zinc-600 dark:text-zinc-400">{event.venue}</p>
        <p className="text-zinc-600 dark:text-zinc-400">{formatDateTime(event.starts_at)}</p>
      </div>
      <ul className="divide-y divide-zinc-200 border-y border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
        {tickets.map((ticket) => (
          <li key={ticket.id}>
            <Link
              href={`/tickets/${ticket.id}`}
              className="flex items-center justify-between gap-4 py-3 hover:bg-zinc-100 focus-visible:outline-2 focus-visible:outline-foreground dark:hover:bg-zinc-900"
            >
              <span className="flex min-w-0 flex-col">
                <span className="break-words underline underline-offset-4">{ticket.category_name}</span>
                <span className="font-mono text-sm text-zinc-600 dark:text-zinc-400">{ticket.code}</span>
              </span>
              <span className="shrink-0 text-sm">{ticketStatusLabel[ticket.status]}</span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  ));
}
