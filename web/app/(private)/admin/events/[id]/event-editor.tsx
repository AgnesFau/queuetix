"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback } from "react";

import { Button } from "@/components/button";
import { FormError } from "@/components/form-error";
import { getAdminEvent, statusLabel, updateEvent } from "@/lib/admin-events";
import { errorMessage } from "@/lib/messages";
import { useLoad } from "@/lib/use-load";

import { EventForm } from "../../event-form";
import { PublishButton } from "../../publish-button";
import { CategoryManager } from "./category-manager";

export function EventEditor() {
  const { id } = useParams<{ id: string }>();
  const load = useCallback(async () => ({ event: await getAdminEvent(id) }), [id]);
  const { data, error, reload } = useLoad(load);

  if (!data) {
    return error ? (
      <div className="flex flex-col items-start gap-3">
        <FormError message={errorMessage(error)} />
        <Button onClick={() => void reload()}>Coba lagi</Button>
      </div>
    ) : (
      <p role="status">Memuat...</p>
    );
  }
  const { event } = data;
  if (!event) {
    return <p>Event tidak ditemukan.</p>;
  }
  return (
    <>
      <div className="flex flex-col gap-1">
        <Link href="/admin" className="self-start text-sm underline underline-offset-4">
          Semua event
        </Link>
        <h1 className="text-2xl font-semibold tracking-tight break-words">{event.name}</h1>
        <p className="text-zinc-600 dark:text-zinc-400">Status: {statusLabel[event.status]}</p>
        {event.status === "PUBLISHED" && (
          <Link href={`/admin/events/${event.id}/stats`} className="self-start underline underline-offset-4">
            Lihat statistik penjualan
          </Link>
        )}
      </div>
      <EventForm
        key={`${event.id}-${event.status}`}
        event={event}
        submitLabel="Simpan"
        onSave={async (payload) => {
          await updateEvent(event.id, payload);
          await reload();
        }}
      />
      <CategoryManager event={event} onChange={reload} />
      <PublishButton event={event} onPublished={reload} />
    </>
  );
}
