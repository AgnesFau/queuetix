import { api } from "@/lib/api";
import type { CategoryPayload } from "@/lib/category-form";
import type { EventPayload } from "@/lib/event-form";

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

export async function getAdminEvent(id: string): Promise<AdminEvent | null> {
  return (await listAdminEvents()).find((event) => event.id === id) ?? null;
}

export function createEvent(payload: EventPayload): Promise<AdminEvent> {
  return api("/admin/events", { method: "POST", body: payload });
}

export function updateEvent(id: string, payload: EventPayload): Promise<AdminEvent> {
  return api(`/admin/events/${id}`, { method: "PATCH", body: payload });
}

export function createCategory(eventId: string, payload: CategoryPayload): Promise<AdminCategory> {
  return api(`/admin/events/${eventId}/categories`, { method: "POST", body: payload });
}

export function updateCategory(id: string, payload: CategoryPayload): Promise<AdminCategory> {
  return api(`/admin/categories/${id}`, { method: "PATCH", body: payload });
}

export function deleteCategory(id: string): Promise<void> {
  return api(`/admin/categories/${id}`, { method: "DELETE" });
}

export function publishEvent(id: string): Promise<AdminEvent> {
  return api(`/admin/events/${id}/publish`, { method: "POST" });
}
