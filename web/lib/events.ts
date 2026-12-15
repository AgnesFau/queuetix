import { cacheLife } from "next/cache";

import { api, ApiError } from "@/lib/api";

export type EventSummary = {
  id: string;
  slug: string;
  name: string;
  venue: string;
  starts_at: string;
  sale_opens_at: string;
  sale_closes_at: string;
};

export type TicketCategory = { id: string; name: string; price: number };

export type EventDetail = EventSummary & { categories: TicketCategory[] };

const isBuild = process.env.NEXT_PHASE === "phase-production-build";

export async function getEvents(): Promise<EventSummary[]> {
  "use cache";
  if (isBuild) {
    cacheLife({ stale: 30, revalidate: 1, expire: 300 });
    return [];
  }
  cacheLife({ stale: 30, revalidate: 10, expire: 3600 });
  const { events } = await api<{ events: EventSummary[] }>("/events");
  return events;
}

export async function getEvent(slug: string): Promise<EventDetail | null> {
  "use cache";
  cacheLife({ stale: 30, revalidate: 10, expire: 3600 });
  if (isBuild || !/^[a-z0-9-]+$/.test(slug)) {
    return null;
  }
  try {
    return await api<EventDetail>(`/events/${slug}`);
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) {
      return null;
    }
    throw err;
  }
}
