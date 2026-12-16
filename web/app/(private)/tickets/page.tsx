import type { Metadata } from "next";

import { TicketList } from "./ticket-list";

export const metadata: Metadata = { title: "Tiket Saya | QueueTix" };

export default function TicketsPage() {
  return (
    <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-8 px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">Tiket Saya</h1>
      <TicketList />
    </main>
  );
}
