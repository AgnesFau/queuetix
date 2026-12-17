"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { primaryButtonClass } from "@/components/button";
import { FormError } from "@/components/form-error";
import { ApiError } from "@/lib/api";
import { queueOpensAt, salePhase } from "@/lib/countdown";
import type { EventDetail } from "@/lib/events";
import { errorMessage } from "@/lib/messages";
import { withNext } from "@/lib/next-path";
import { joinQueue } from "@/lib/queue";
import { useNow } from "@/lib/use-now";

type Props = { event: EventDetail; label?: string; onJoined?: () => void };

export function JoinButton({ event, label = "Beli tiket", onJoined }: Props) {
  const router = useRouter();
  const now = useNow();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  if (now === null || salePhase(now, event.sale_opens_at, event.sale_closes_at) === "closed") {
    return null;
  }
  const open = now >= queueOpensAt(event.sale_opens_at);

  async function onJoin() {
    setError(null);
    setPending(true);
    try {
      await joinQueue(event.id);
      if (onJoined) {
        onJoined();
      } else {
        router.push(`/events/${event.slug}/queue`);
      }
    } catch (err) {
      if (err instanceof ApiError && err.code === "unauthorized") {
        router.push(withNext("/login", `/events/${event.slug}`));
        return;
      }
      setError(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="flex flex-col items-start gap-3">
      <FormError message={error} />
      <button type="button" onClick={onJoin} disabled={!open || pending} className={primaryButtonClass}>
        {pending ? "Memproses..." : label}
      </button>
      {!open && (
        <p className="text-sm text-zinc-600 dark:text-zinc-400">
          Antrian dibuka 15 menit sebelum penjualan. Urutan di antrian awal diacak, jadi tidak perlu datang paling cepat.
        </p>
      )}
    </div>
  );
}
