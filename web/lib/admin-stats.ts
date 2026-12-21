import { api } from "./api.ts";

export type QueueState = "OPEN" | "PAUSED" | "SOLD_OUT";

export type OrderStatusCounts = Record<"PENDING" | "PAID" | "EXPIRED" | "FAILED" | "CANCELLED" | "PAID_LATE", number>;

export type CategoryStats = {
  id: string;
  name: string;
  price: number;
  quota: number;
  sold: number;
  pending: number;
  available: number | null;
  revenue: number;
};

export type EventStats = {
  event_id: string;
  categories: CategoryStats[];
  totals: { quota: number; sold: number; pending: number; available: number; revenue: number };
  orders: OrderStatusCounts;
  queue: { waiting: number; state: QueueState; holds_active: number };
  updated_at: string;
};

export const queueStateLabel: Record<QueueState, string> = {
  OPEN: "Berjalan",
  PAUSED: "Dijeda (stok ditahan pembeli lain)",
  SOLD_OUT: "Habis",
};

export const orderStatusLabel: Record<keyof OrderStatusCounts, string> = {
  PENDING: "Menunggu bayar",
  PAID: "Lunas",
  EXPIRED: "Kedaluwarsa",
  FAILED: "Gagal",
  CANCELLED: "Dibatalkan",
  PAID_LATE: "Bayar terlambat",
};

export const statsRefreshMs = 3000;

export function getEventStats(id: string): Promise<EventStats> {
  return api(`/admin/events/${id}/stats`, { cache: "no-store" });
}

export function percent(part: number, whole: number): number {
  if (whole <= 0) {
    return 0;
  }
  return Math.min(100, Math.max(0, Math.round((part / whole) * 100)));
}
