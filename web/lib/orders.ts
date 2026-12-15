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

export function createOrder(order: OrderRequest, idempotencyKey: string): Promise<{ id: string }> {
  return api("/orders", { method: "POST", body: order, headers: { "Idempotency-Key": idempotencyKey } });
}

export async function listMyOrders(): Promise<Order[]> {
  const { orders } = await api<{ orders: Order[] }>("/me/orders");
  return orders;
}
