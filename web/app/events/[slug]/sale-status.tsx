"use client";

import { formatRemaining, salePhase } from "@/lib/countdown";
import { useNow } from "@/lib/use-now";

type Props = { opensAt: string; closesAt: string };

export function SaleStatus({ opensAt, closesAt }: Props) {
  const now = useNow();
  const phase = now === null ? null : salePhase(now, opensAt, closesAt);
  return (
    <section aria-label="Status penjualan" className="flex min-h-20 flex-col gap-1">
      {now !== null && phase === "upcoming" && (
        <>
          <p className="text-sm text-zinc-600 dark:text-zinc-400">Penjualan dibuka dalam</p>
          <p role="timer" className="text-4xl font-semibold tracking-tight tabular-nums">
            {formatRemaining(Date.parse(opensAt) - now)}
          </p>
        </>
      )}
      {phase === "open" && <p className="text-xl font-medium">Penjualan sedang dibuka</p>}
      {phase === "closed" && <p className="text-xl font-medium">Penjualan sudah ditutup</p>}
    </section>
  );
}
