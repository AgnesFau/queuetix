"use client";

import { useState } from "react";

import { Button } from "@/components/button";
import { FormError } from "@/components/form-error";
import { type AdminEvent, publishEvent } from "@/lib/admin-events";
import { errorMessage } from "@/lib/messages";

type Props = { event: AdminEvent; onPublished: () => Promise<void> };

export function PublishButton({ event, onPublished }: Props) {
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onClick() {
    if (!window.confirm(`Terbitkan ${event.name}? Tanggal dan harga tidak bisa diubah lagi.`)) {
      return;
    }
    setError(null);
    setPending(true);
    try {
      await publishEvent(event.id);
      await onPublished();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  if (event.status !== "DRAFT") {
    return null;
  }
  return (
    <div className="flex flex-col items-start gap-2">
      <Button onClick={onClick} disabled={pending} aria-label={`Terbitkan ${event.name}`}>
        {pending ? "Menerbitkan..." : "Terbitkan"}
      </Button>
      <FormError message={error} />
    </div>
  );
}
