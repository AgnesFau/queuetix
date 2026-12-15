"use client";

import { useRouter } from "next/navigation";

import { createEvent } from "@/lib/admin-events";

import { EventForm } from "../../event-form";

export function NewEvent() {
  const router = useRouter();
  return (
    <EventForm
      submitLabel="Buat event"
      onSave={async (payload) => {
        const created = await createEvent(payload);
        router.replace(`/admin/events/${created.id}`);
      }}
    />
  );
}
