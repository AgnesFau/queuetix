export function pollDelay(attempt: number): number {
  return attempt < 10 ? 2000 : 5000;
}
