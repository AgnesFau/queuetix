import { api } from "@/lib/api";

export type TicketStatus = "VALID" | "USED";

export type Ticket = {
  id: string;
  order_id: string;
  code: string;
  status: TicketStatus;
  category_name: string;
  event: { id: string; slug: string; name: string; venue: string; starts_at: string };
};

export async function listMyTickets(): Promise<Ticket[]> {
  const { tickets } = await api<{ tickets: Ticket[] }>("/me/tickets");
  return tickets;
}

export const ticketStatusLabel: Record<TicketStatus, string> = {
  VALID: "Belum dipakai",
  USED: "Sudah dipakai",
};

export function ticketQRUrl(id: string): string {
  return `/api/tickets/${encodeURIComponent(id)}/qr`;
}
