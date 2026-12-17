"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";

import { FormError } from "@/components/form-error";
import { SubmitButton } from "@/components/submit-button";
import { ApiError } from "@/lib/api";
import { buildOrder, CheckoutKey, maxTickets } from "@/lib/checkout";
import { salePhase } from "@/lib/countdown";
import type { EventDetail } from "@/lib/events";
import { formatRupiah } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { withNext } from "@/lib/next-path";
import { createOrder, findPendingOrder } from "@/lib/orders";
import { useNow } from "@/lib/use-now";

export function OrderForm({ event, admissionToken }: { event: EventDetail; admissionToken: string }) {
  const router = useRouter();
  const now = useNow();
  const open = now !== null && salePhase(now, event.sale_opens_at, event.sale_closes_at) === "open";
  const [checkoutKey] = useState(() => new CheckoutKey(() => crypto.randomUUID()));
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [error, setError] = useState<string | null>(null);
  const [pendingOrderId, setPendingOrderId] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const count = Object.values(quantities).reduce((sum, n) => sum + n, 0);
  const total = event.categories.reduce((sum, c) => sum + c.price * (quantities[c.id] ?? 0), 0);

  async function onSubmit(submit: FormEvent<HTMLFormElement>) {
    submit.preventDefault();
    setPendingOrderId(null);
    const order = buildOrder(event.id, quantities);
    if (!order) {
      setError(count === 0 ? "Pilih minimal satu tiket." : `Maksimal ${maxTickets} tiket per akun.`);
      return;
    }
    setError(null);
    setPending(true);
    try {
      const { id } = await createOrder(order, checkoutKey.for(order), admissionToken);
      checkoutKey.reset();
      setQuantities({});
      router.push(`/orders/${id}`);
    } catch (err) {
      if (err instanceof ApiError && err.code === "unauthorized") {
        router.push(withNext("/login", `/events/${event.slug}/checkout`));
        return;
      }
      if (err instanceof ApiError && err.code === "admission_required") {
        router.replace(`/events/${event.slug}/queue`);
        return;
      }
      setError(errorMessage(err));
      if (err instanceof ApiError && err.code === "order_pending") {
        const existing = await findPendingOrder(event.id).catch(() => null);
        setPendingOrderId(existing?.id ?? null);
      }
    } finally {
      setPending(false);
    }
  }

  return (
    <form method="post" onSubmit={onSubmit} aria-label="Pesan tiket" className="flex flex-col gap-4">
      <ul className="divide-y divide-zinc-200 border-y border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
        {event.categories.map((category) => (
          <li key={category.id} className="flex min-h-16 items-center justify-between gap-4 py-2">
            <div className="flex min-w-0 flex-col">
              <span className="break-words">{category.name}</span>
              <span className="font-medium tabular-nums">{formatRupiah(category.price)}</span>
            </div>
            {open && (
              <select
                aria-label={`Jumlah tiket ${category.name}`}
                value={quantities[category.id] ?? 0}
                onChange={(change) => setQuantities({ ...quantities, [category.id]: Number(change.target.value) })}
                className="h-11 w-20 shrink-0 rounded-lg border border-zinc-300 bg-background px-3 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground dark:border-zinc-700"
              >
                {Array.from({ length: maxTickets + 1 }, (_, n) => (
                  <option key={n} value={n}>
                    {n}
                  </option>
                ))}
              </select>
            )}
          </li>
        ))}
      </ul>
      {open && (
        <>
          <FormError message={error} />
          {pendingOrderId && (
            <Link href={`/orders/${pendingOrderId}`} className="self-start font-medium underline underline-offset-4">
              Lihat pesanan yang belum selesai
            </Link>
          )}
          <div className="flex flex-wrap items-center justify-between gap-4">
            <p>
              Total <span className="text-xl font-semibold tabular-nums">{count === 0 ? "Rp 0" : formatRupiah(total)}</span>
            </p>
            <SubmitButton pending={pending}>Pesan tiket</SubmitButton>
          </div>
        </>
      )}
    </form>
  );
}
