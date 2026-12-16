"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useState } from "react";

import { Button, primaryButtonClass } from "@/components/button";
import { FormError } from "@/components/form-error";
import { formatRemaining, paymentDeadline } from "@/lib/countdown";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { cancelOrder, getOrder, type Order, orderStatusLabel, payOrder } from "@/lib/orders";
import { openSnap } from "@/lib/snap";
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
  const router = useRouter();
  const now = useNow();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState<"pay" | "cancel" | null>(null);
  const remaining = now === null ? null : paymentDeadline(order.expires_at) - now;
  const open = remaining !== null && remaining > 0;

  async function onPay() {
    setError(null);
    setPending("pay");
    try {
      const checkout = await payOrder(order.id);
      let finished = checkout.paid;
      if (!checkout.paid) {
        const result = await openSnap(checkout).catch(() => null);
        if (result === null) {
          window.location.assign(checkout.redirect_url);
          return;
        }
        if (result === "error") {
          setError("Pembayaran gagal. Coba lagi atau pakai metode lain.");
        }
        finished = result === "success" || result === "pending";
      }
      if (finished) {
        setPending(null);
        router.push(`/orders/${order.id}/result`);
        return;
      }
    } catch (err) {
      setError(errorMessage(err));
    }
    await onChange();
    setPending(null);
  }

  async function onCancel() {
    if (!window.confirm("Batalkan pesanan ini? Tiketnya akan dijual ke orang lain.")) {
      return;
    }
    setError(null);
    setPending("cancel");
    try {
      await cancelOrder(order.id);
    } catch (err) {
      setError(errorMessage(err));
    }
    await onChange();
    setPending(null);
  }

  return (
    <section aria-label="Status pesanan" className="flex flex-col items-start gap-4">
      {remaining !== null && remaining <= 0 ? (
        <p className="text-xl font-medium">Waktu pembayaran habis</p>
      ) : (
        <div className="flex flex-col gap-1">
          <p className="text-sm text-zinc-600 dark:text-zinc-400">{orderStatusLabel.PENDING}, selesaikan dalam</p>
          <p role="timer" className="min-h-10 text-4xl font-semibold tracking-tight tabular-nums">
            {remaining !== null && formatRemaining(remaining)}
          </p>
        </div>
      )}
      <FormError message={error} />
      <div className="flex flex-wrap gap-3">
        {open && (
          <button type="button" onClick={onPay} disabled={pending !== null} className={primaryButtonClass}>
            {pending === "pay" ? "Memproses..." : order.total_amount === 0 ? "Ambil tiket" : "Bayar sekarang"}
          </button>
        )}
        <Button onClick={onCancel} disabled={pending !== null}>
          {pending === "cancel" ? "Membatalkan..." : "Batalkan pesanan"}
        </Button>
      </div>
    </section>
  );
}
