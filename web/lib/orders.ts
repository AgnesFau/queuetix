import { api } from "@/lib/api";
import type { OrderRequest } from "@/lib/checkout";

export type OrderStatus = "PENDING" | "PAID" | "EXPIRED" | "FAILED" | "CANCELLED" | "PAID_LATE";

export type Order = {
  id: string;
  status: OrderStatus;
  total_amount: number;
  expires_at: string;
  created_at: string;
  event: { id: string; slug: string; name: string; venue: string; starts_at: string };
  items: { category_id: string; category_name: string; quantity: number; unit_price: number }[];
};

export function createOrder(
  order: OrderRequest,
  idempotencyKey: string,
  admissionToken: string,
): Promise<{ id: string }> {
  return api("/orders", {
    method: "POST",
    body: order,
    headers: { "Idempotency-Key": idempotencyKey, "X-Admission-Token": admissionToken },
  });
}

export async function listMyOrders(): Promise<Order[]> {
  const { orders } = await api<{ orders: Order[] }>("/me/orders");
  return orders;
}

export function getOrder(id: string): Promise<Order> {
  return api(`/orders/${encodeURIComponent(id)}`);
}

export function cancelOrder(id: string): Promise<Order> {
  return api(`/orders/${encodeURIComponent(id)}/cancel`, { method: "POST" });
}

export type Checkout = {
  token: string;
  redirect_url: string;
  script_url: string;
  client_key: string;
  paid: boolean;
};

export function payOrder(id: string): Promise<Checkout> {
  return api(`/orders/${encodeURIComponent(id)}/pay`, { method: "POST" });
}

export async function findPendingOrder(eventId: string): Promise<Order | null> {
  return (await listMyOrders()).find((order) => order.status === "PENDING" && order.event.id === eventId) ?? null;
}

export const orderStatusLabel: Record<OrderStatus, string> = {
  PENDING: "Menunggu pembayaran",
  PAID: "Lunas",
  EXPIRED: "Kedaluwarsa",
  FAILED: "Pembayaran gagal",
  CANCELLED: "Dibatalkan",
  PAID_LATE: "Dibayar terlambat",
};
