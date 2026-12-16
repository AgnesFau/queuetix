"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback } from "react";

import { buttonClass, primaryButtonClass } from "@/components/button";
import { FormError } from "@/components/form-error";
import { formatRupiah } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { getOrder, type Order, type OrderStatus } from "@/lib/orders";
import { usePoll } from "@/lib/use-poll";

const results: Record<OrderStatus, { title: string; text: string }> = {
  PENDING: {
    title: "Menunggu pembayaran",
    text: "Halaman ini diperbarui sendiri setelah pembayaran kamu dikonfirmasi.",
  },
  PAID: { title: "Pembayaran berhasil", text: "Tiket kamu sudah terbit dan dikirim ke email kamu." },
  FAILED: { title: "Pembayaran gagal", text: "Pesanan ini ditutup dan tiketnya dijual kembali." },
  EXPIRED: { title: "Waktu pembayaran habis", text: "Pesanan ini ditutup dan tiketnya dijual kembali." },
  CANCELLED: { title: "Pesanan dibatalkan", text: "Tiketnya sudah dijual kembali." },
  PAID_LATE: {
    title: "Pembayaran terlambat",
    text: "Pembayaran kamu masuk setelah pesanan ditutup, jadi tiket tidak diterbitkan. Pengembalian dana akan diproses secara manual.",
  },
};

function isDone(order: Order): boolean {
  return order.status !== "PENDING";
}

export function PaymentResult() {
  const { id } = useParams<{ id: string }>();
  const load = useCallback(() => getOrder(id), [id]);
  const { data: order, error } = usePoll(load, isDone);

  if (!order) {
    return error ? <FormError message={errorMessage(error)} /> : <p role="status">Memuat...</p>;
  }
  const { title, text } = results[order.status];
  const canBuyAgain = order.status === "FAILED" || order.status === "EXPIRED" || order.status === "CANCELLED";
  return (
    <>
      <div role="status" className="flex flex-col gap-2">
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        <p className="text-zinc-600 dark:text-zinc-400">{text}</p>
      </div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-3">
        <dt className="text-zinc-600 dark:text-zinc-400">Konser</dt>
        <dd className="min-w-0 break-words">{order.event.name}</dd>
        <dt className="text-zinc-600 dark:text-zinc-400">Total</dt>
        <dd className="tabular-nums">{formatRupiah(order.total_amount)}</dd>
      </dl>
      <FormError message={error ? errorMessage(error) : null} />
      <div className="flex flex-wrap gap-3">
        {order.status === "PAID" && (
          <Link href="/tickets" className={primaryButtonClass}>
            Lihat tiket
          </Link>
        )}
        <Link href={`/orders/${order.id}`} className={buttonClass}>
          {order.status === "PENDING" ? "Kembali ke pembayaran" : "Lihat pesanan"}
        </Link>
        {canBuyAgain && (
          <Link href={`/events/${order.event.slug}`} className={buttonClass}>
            Pesan lagi
          </Link>
        )}
      </div>
    </>
  );
}
