export function pollDelay(attempt: number): number {
  return attempt < 10 ? 2000 : 5000;
}

const jitterMs = 500;

export function queueDelay(retryAfter: number | null | undefined, attempt: number, random: number): number {
  const base = retryAfter ? retryAfter * 1000 : pollDelay(attempt);
  return base + Math.round((random * 2 - 1) * jitterMs);
}

export function isFinalStatus(status: number): boolean {
  return status >= 400 && status < 500 && status !== 429;
}
