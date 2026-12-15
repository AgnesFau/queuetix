"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback, useState } from "react";

import { Button } from "@/components/button";
import { FormError } from "@/components/form-error";
import { formatRemaining } from "@/lib/countdown";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { cancelOrder, getOrder, type Order, orderStatusLabel } from "@/lib/orders";
import { useLoad } from "@/lib/use-load";
import { useNow } from "@/lib/use-now";

export function OrderSummary() {
  const { id } = useParams<{ id: string }>();
  const load = useCallback(() => getOrder(id), [id]);
  const { data: order, error, reload } = useLoad(load);

  if (!order) {
    return error ? (
      <div className="flex flex-col items-start gap-3">
        <FormError message={errorMessage(error)} />
        <Button onClick={() => void reload()}>Coba lagi</Button>
      </div>
    ) : (
      <p role="status">Memuat...</p>
    );
  }
  return (
    <>
      <div className="flex flex-col gap-1">
        <h1 className="text-2xl font-semibold tracking-tight break-words">{order.event.name}</h1>
        <p className="text-zinc-600 dark:text-zinc-400">{order.event.venue}</p>
        <p className="text-zinc-600 dark:text-zinc-400">{formatDateTime(order.event.starts_at)}</p>
      </div>
      {order.status === "PENDING" ? (
        <PendingOrder order={order} onChange={reload} />
      ) : (
        <p className="text-xl font-medium">{orderStatusLabel[order.status]}</p>
      )}
      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-medium">Rincian</h2>
        <ul className="divide-y divide-zinc-200 border-y border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
          {order.items.map((item) => (
            <li key={item.category_id} className="flex items-baseline justify-between gap-4 py-3">
              <span className="min-w-0 break-words">
                {item.quantity} x {item.category_name}
              </span>
              <span className="shrink-0 tabular-nums">{formatRupiah(item.quantity * item.unit_price)}</span>
            </li>
          ))}
        </ul>
        <p className="flex items-baseline justify-between gap-4 text-lg font-semibold">
          <span>Total</span>
          <span className="tabular-nums">{formatRupiah(order.total_amount)}</span>
        </p>
      </section>
      <Link href={`/events/${order.event.slug}`} className="self-start font-medium underline underline-offset-4">
        Kembali ke halaman konser
      </Link>
    </>
  );
}

function PendingOrder({ order, onChange }: { order: Order; onChange: () => Promise<void> }) {
  const now = useNow();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const remaining = now === null ? null : Date.parse(order.expires_at) - now;

  async function onCancel() {
    if (!window.confirm("Batalkan pesanan ini? Tiketnya akan dijual ke orang lain.")) {
      return;
    }
    setError(null);
    setPending(true);
    try {
      await cancelOrder(order.id);
    } catch (err) {
      setError(errorMessage(err));
    }
    await onChange();
    setPending(false);
  }

  return (
    <section aria-label="Status pesanan" className="flex flex-col items-start gap-4">
      {remaining !== null && remaining <= 0 ? (
        <p className="text-xl font-medium">Waktu pembayaran habis</p>
      ) : (
        <div className="flex flex-col gap-1">
          <p className="text-sm text-zinc-600 dark:text-zinc-400">{orderStatusLabel.PENDING}, tiket ditahan selama</p>
          <p role="timer" className="min-h-10 text-4xl font-semibold tracking-tight tabular-nums">
            {remaining !== null && formatRemaining(remaining)}
          </p>
        </div>
      )}
      <FormError message={error} />
      <Button onClick={onCancel} disabled={pending}>
        {pending ? "Membatalkan..." : "Batalkan pesanan"}
      </Button>
    </section>
  );
}
