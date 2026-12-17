"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { buttonClass } from "@/components/button";
import { FormError } from "@/components/form-error";
import { ApiError } from "@/lib/api";
import { formatRemaining } from "@/lib/countdown";
import type { EventDetail } from "@/lib/events";
import { formatWait } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { withNext } from "@/lib/next-path";
import { queueDelay } from "@/lib/polling";
import { getQueueStatus, type QueueStatus } from "@/lib/queue";
import { useNow } from "@/lib/use-now";
import { usePoll } from "@/lib/use-poll";

import { JoinButton } from "../join-button";

function isDone(status: QueueStatus): boolean {
  return status.state === "admitted" || status.state === "sold_out";
}

function delay(latest: QueueStatus | null, attempt: number): number {
  return queueDelay(latest?.retry_after, attempt, Math.random());
}

export function WaitingRoom({ event }: { event: EventDetail }) {
  const [round, setRound] = useState(0);
  return <Room key={round} event={event} onRejoin={() => setRound(round + 1)} />;
}

function Room({ event, onRejoin }: { event: EventDetail; onRejoin: () => void }) {
  const router = useRouter();
  const load = useCallback(() => getQueueStatus(event.id), [event.id]);
  const { data: status, error } = usePoll(load, isDone, delay);
  const code = error instanceof ApiError ? error.code : null;
  const admitted = status?.state === "admitted";

  useEffect(() => {
    if (admitted) {
      router.replace(`/events/${event.slug}/checkout`);
    } else if (code === "unauthorized") {
      router.replace(withNext("/login", `/events/${event.slug}/queue`));
    }
  }, [admitted, code, router, event.slug]);

  if (code === "not_in_queue") {
    return (
      <Message title="Kamu belum ada di antrian" text="Masuk antrian untuk mendapat giliran membeli tiket.">
        <JoinButton event={event} label="Masuk antrian" onJoined={onRejoin} />
      </Message>
    );
  }
  if (code === "sale_closed") {
    return (
      <Message title="Penjualan sudah ditutup" text="Antrian untuk konser ini sudah selesai.">
        <BackToEvent event={event} />
      </Message>
    );
  }
  if (!status) {
    return error && code !== "unauthorized" ? (
      <FormError message={errorMessage(error)} />
    ) : (
      <p role="status">Memuat...</p>
    );
  }
  return (
    <>
      <QueueState event={event} status={status} />
      <FormError message={error ? errorMessage(error) : null} />
    </>
  );
}

function QueueState({ event, status }: { event: EventDetail; status: QueueStatus }) {
  if (status.state === "waiting_open") {
    return <BeforeOpening opensAt={event.sale_opens_at} />;
  }
  if (status.state === "admitted") {
    return (
      <p role="status" className="text-xl font-medium">
        Giliran kamu. Membuka halaman pemesanan...
      </p>
    );
  }
  if (status.state === "sold_out") {
    return (
      <Message title="Tiket sudah habis" text="Semua tiket konser ini sudah terjual dan antrian ditutup.">
        <BackToEvent event={event} />
      </Message>
    );
  }
  if (status.state === "paused") {
    return (
      <Message
        title="Antrian dijeda sebentar"
        text="Semua tiket sedang ditahan pembeli lain yang belum membayar. Stok mungkin kembali, jadi tetap di halaman ini."
      >
        <p>
          Posisi kamu di antrian{" "}
          <span className="font-semibold tabular-nums">{status.position?.toLocaleString("id-ID")}</span>
        </p>
        <KeepOpen />
      </Message>
    );
  }
  return (
    <section aria-label="Status antrian" className="flex flex-col gap-6">
      <div role="status" className="flex flex-col gap-1">
        <p className="text-sm text-zinc-600 dark:text-zinc-400">Posisi kamu di antrian</p>
        <p className="text-5xl font-semibold tracking-tight tabular-nums">{status.position?.toLocaleString("id-ID")}</p>
        {status.estimated_wait !== null && <p>Perkiraan menunggu {formatWait(status.estimated_wait)}</p>}
      </div>
      <KeepOpen />
    </section>
  );
}

function BeforeOpening({ opensAt }: { opensAt: string }) {
  const now = useNow();
  const remaining = now === null ? null : Date.parse(opensAt) - now;
  return (
    <section aria-label="Status antrian" className="flex flex-col gap-6">
      {remaining !== null && remaining <= 0 ? (
        <p role="status" className="text-xl font-medium">
          Penjualan dibuka. Menghitung posisi kamu...
        </p>
      ) : (
        <div className="flex flex-col gap-1">
          <p className="text-sm text-zinc-600 dark:text-zinc-400">Kamu sudah di ruang tunggu. Penjualan dibuka dalam</p>
          <p role="timer" className="min-h-12 text-5xl font-semibold tracking-tight tabular-nums">
            {remaining !== null && formatRemaining(remaining)}
          </p>
          <p>Posisi semua orang di ruang tunggu diacak saat penjualan dibuka.</p>
        </div>
      )}
      <KeepOpen />
    </section>
  );
}

function KeepOpen() {
  return (
    <p className="text-sm text-zinc-600 dark:text-zinc-400">
      Biarkan halaman ini terbuka. Halaman diperbarui sendiri, dan posisi kamu tidak hilang kalau halaman dimuat ulang.
    </p>
  );
}

function BackToEvent({ event }: { event: EventDetail }) {
  return (
    <Link href={`/events/${event.slug}`} className={buttonClass}>
      Kembali ke halaman konser
    </Link>
  );
}

function Message({ title, text, children }: { title: string; text: string; children: React.ReactNode }) {
  return (
    <section aria-label="Status antrian" className="flex flex-col items-start gap-6">
      <div role="status" className="flex flex-col gap-2">
        <p className="text-xl font-medium">{title}</p>
        <p className="text-zinc-600 dark:text-zinc-400">{text}</p>
      </div>
      {children}
    </section>
  );
}
