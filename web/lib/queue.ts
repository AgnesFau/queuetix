import { api } from "@/lib/api";

export function joinQueue(eventId: string): Promise<void> {
  return api(`/queue/${encodeURIComponent(eventId)}/join`, { method: "POST" });
}
