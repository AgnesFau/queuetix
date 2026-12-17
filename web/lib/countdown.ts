export type SalePhase = "upcoming" | "open" | "closed";

export function salePhase(now: number, opensAt: string, closesAt: string): SalePhase {
  if (now < Date.parse(opensAt)) {
    return "upcoming";
  }
  return now < Date.parse(closesAt) ? "open" : "closed";
}

const preQueueMs = 15 * 60_000;

export function queueOpensAt(opensAt: string): number {
  return Date.parse(opensAt) - preQueueMs;
}

const paymentMarginMs = 60_000;

export function paymentDeadline(expiresAt: string): number {
  return Date.parse(expiresAt) - paymentMarginMs;
}

export function formatRemaining(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const days = Math.floor(total / 86400);
  const clock = [Math.floor((total % 86400) / 3600), Math.floor((total % 3600) / 60), total % 60]
    .map((part) => String(part).padStart(2, "0"))
    .join(":");
  return days > 0 ? `${days} hari ${clock}` : clock;
}
