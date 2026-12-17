import { api } from "@/lib/api";

export function joinQueue(eventId: string): Promise<void> {
  return api(`/queue/${encodeURIComponent(eventId)}/join`, { method: "POST" });
}

export type QueueStatus = {
  state: "waiting_open" | "waiting" | "admitted" | "paused" | "sold_out";
  position: number | null;
  estimated_wait: number | null;
  retry_after: number | null;
  admission_token?: string;
};

export function getQueueStatus(eventId: string): Promise<QueueStatus> {
  return api(`/queue/${encodeURIComponent(eventId)}/status`);
}
