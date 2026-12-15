import { api } from "@/lib/api";

export type AdminCategory = { id: string; name: string; price: number; quota: number; sold: number };

export type AdminEvent = {
  id: string;
  slug: string;
  name: string;
  venue: string;
  starts_at: string;
  sale_opens_at: string;
  sale_closes_at: string;
  admission_rate: number;
  status: "DRAFT" | "PUBLISHED" | "CLOSED";
  categories: AdminCategory[];
};

export const statusLabel: Record<AdminEvent["status"], string> = {
  DRAFT: "Draft",
  PUBLISHED: "Terbit",
  CLOSED: "Ditutup",
};

export async function listAdminEvents(): Promise<AdminEvent[]> {
  const { events } = await api<{ events: AdminEvent[] }>("/admin/events");
  return events;
}
