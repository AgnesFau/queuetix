"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { createEvent } from "@/lib/admin-events";

import { EventForm } from "../../event-form";

export function NewEvent() {
  const router = useRouter();
  const [formKey, setFormKey] = useState(0);
  return (
    <EventForm
      key={formKey}
      submitLabel="Buat event"
      onSave={async (payload) => {
        const created = await createEvent(payload);
        router.replace(`/admin/events/${created.id}`);
        setFormKey((key) => key + 1);
      }}
    />
  );
}
