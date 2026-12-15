"use client";

import { type FormEvent, useState } from "react";

import { FormError } from "@/components/form-error";
import { SubmitButton } from "@/components/submit-button";
import { TextField } from "@/components/text-field";
import type { AdminEvent } from "@/lib/admin-events";
import { type EventFields, type EventPayload, parseEventForm, toWibInput } from "@/lib/event-form";
import { errorMessage } from "@/lib/messages";
import type { FieldErrors } from "@/lib/validation";

type Props = {
  event?: AdminEvent;
  submitLabel: string;
  onSave: (payload: EventPayload) => Promise<void>;
};

export function EventForm({ event, submitLabel, onSave }: Props) {
  const [errors, setErrors] = useState<FieldErrors<keyof EventFields>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [pending, setPending] = useState(false);
  const datesLocked = event !== undefined && event.status !== "DRAFT";

  async function onSubmit(submit: FormEvent<HTMLFormElement>) {
    submit.preventDefault();
    const data = new FormData(submit.currentTarget);
    const field = (name: keyof EventFields) => String(data.get(name) ?? "");
    const { errors: found, payload } = parseEventForm({
      name: field("name"),
      venue: field("venue"),
      starts_at: field("starts_at"),
      sale_opens_at: field("sale_opens_at"),
      sale_closes_at: field("sale_closes_at"),
      admission_rate: field("admission_rate"),
    });
    setErrors(found);
    setFormError(null);
    setSaved(false);
    if (!payload) {
      return;
    }
    if (datesLocked) {
      payload.starts_at = event.starts_at;
      payload.sale_opens_at = event.sale_opens_at;
      payload.sale_closes_at = event.sale_closes_at;
    }
    setPending(true);
    try {
      await onSave(payload);
      setSaved(true);
    } catch (err) {
      setFormError(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  const dateField = (name: "sale_opens_at" | "sale_closes_at" | "starts_at", label: string) => (
    <TextField
      name={name}
      label={`${label} (WIB)`}
      type="datetime-local"
      defaultValue={event && toWibInput(event[name])}
      readOnly={datesLocked}
      error={errors[name]}
    />
  );

  return (
    <form method="post" onSubmit={onSubmit} noValidate className="flex max-w-xl flex-col gap-4">
      <FormError message={formError} />
      <TextField name="name" label="Nama event" defaultValue={event?.name} error={errors.name} />
      <TextField name="venue" label="Venue" defaultValue={event?.venue} error={errors.venue} />
      {dateField("sale_opens_at", "Penjualan dibuka")}
      {dateField("sale_closes_at", "Penjualan ditutup")}
      {dateField("starts_at", "Konser mulai")}
      {datesLocked && (
        <p className="text-sm text-zinc-600 dark:text-zinc-400">Tanggal tidak bisa diubah setelah event terbit.</p>
      )}
      <TextField
        name="admission_rate"
        label="User yang diloloskan dari antrian per detik"
        inputMode="numeric"
        defaultValue={event?.admission_rate ?? 200}
        error={errors.admission_rate}
      />
      <div className="flex items-center gap-4">
        <SubmitButton pending={pending}>{submitLabel}</SubmitButton>
        <p role="status">{saved && "Tersimpan."}</p>
      </div>
    </form>
  );
}
