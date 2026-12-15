export const maxTickets = 4;

export type OrderItem = { category_id: string; quantity: number };
export type OrderRequest = { event_id: string; items: OrderItem[] };

export function buildOrder(eventId: string, quantities: Record<string, number>): OrderRequest | null {
  const items = Object.entries(quantities)
    .filter(([, quantity]) => quantity > 0)
    .map(([category_id, quantity]) => ({ category_id, quantity }));
  const total = items.reduce((sum, item) => sum + item.quantity, 0);
  return total > 0 && total <= maxTickets ? { event_id: eventId, items } : null;
}

export class CheckoutKey {
  private current: { key: string; request: string } | null = null;
  private readonly newKey: () => string;

  constructor(newKey: () => string) {
    this.newKey = newKey;
  }

  for(order: OrderRequest): string {
    const request = JSON.stringify(order);
    if (this.current?.request !== request) {
      this.current = { key: this.newKey(), request };
    }
    return this.current.key;
  }

  reset() {
    this.current = null;
  }
}
