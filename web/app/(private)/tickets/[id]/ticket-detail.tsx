"use client";

import Image from "next/image";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";

import { Button } from "@/components/button";
import { FormError } from "@/components/form-error";
import { formatDateTime } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { listMyTickets, type Ticket, ticketQRUrl, ticketStatusLabel } from "@/lib/tickets";
import { useLoad } from "@/lib/use-load";

export function TicketDetail() {
  const { id } = useParams<{ id: string }>();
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
  const ticket = tickets.find((t) => t.id === id);
  return (
    <>
      {ticket ? <TicketCard ticket={ticket} onRetry={reload} /> : <p>Tiket tidak ditemukan.</p>}
      <Link href="/tickets" className="self-start font-medium underline underline-offset-4">
        Semua tiket
      </Link>
    </>
  );
}

function TicketCard({ ticket, onRetry }: { ticket: Ticket; onRetry: () => Promise<void> }) {
  const [failed, setFailed] = useState(false);

  async function retry() {
    await onRetry();
    setFailed(false);
  }

  return (
    <>
      <div className="flex flex-col gap-1">
        <h1 className="text-2xl font-semibold tracking-tight break-words">{ticket.event.name}</h1>
        <p className="text-zinc-600 dark:text-zinc-400">{ticket.event.venue}</p>
        <p className="text-zinc-600 dark:text-zinc-400">{formatDateTime(ticket.event.starts_at)}</p>
      </div>
      <section aria-label="Kode tiket" className="flex flex-col items-start gap-3">
        {failed ? (
          <>
            <FormError message="QR tiket tidak bisa dimuat." />
            <Button onClick={() => void retry()}>Coba lagi</Button>
          </>
        ) : (
          <Image
            src={ticketQRUrl(ticket.id)}
            alt={`QR tiket ${ticket.code}`}
            width={392}
            height={392}
            unoptimized
            priority
            onError={() => setFailed(true)}
            className="h-auto w-full max-w-80 rounded-lg border border-zinc-200 [image-rendering:pixelated] dark:border-zinc-800"
          />
        )}
        <p className="text-lg font-medium break-words">{ticket.category_name}</p>
        <p className="font-mono">{ticket.code}</p>
        <p className="text-zinc-600 dark:text-zinc-400">{ticketStatusLabel[ticket.status]}</p>
      </section>
      <p>Tunjukkan QR ini di pintu masuk. Jangan bagikan ke orang lain, karena satu QR hanya berlaku untuk satu kali masuk.</p>
    </>
  );
}
