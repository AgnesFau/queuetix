"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect } from "react";

import { Button } from "@/components/button";
import { FormError } from "@/components/form-error";
import { ApiError } from "@/lib/api";
import type { EventDetail } from "@/lib/events";
import { errorMessage } from "@/lib/messages";
import { withNext } from "@/lib/next-path";
import { getQueueStatus } from "@/lib/queue";
import { useLoad } from "@/lib/use-load";

import { OrderForm } from "./order-form";

const queueCodes = ["not_in_queue", "sale_closed"];

export function Checkout({ event }: { event: EventDetail }) {
  const router = useRouter();
  const load = useCallback(() => getQueueStatus(event.id), [event.id]);
  const { data: status, error, reload } = useLoad(load);

  const token = status?.admission_token;
  const code = error instanceof ApiError ? error.code : null;
  const loggedOut = code === "unauthorized";
  const notAdmitted = (status !== null && !token) || (code !== null && queueCodes.includes(code));

  useEffect(() => {
    if (loggedOut) {
      router.replace(withNext("/login", `/events/${event.slug}/checkout`));
    } else if (notAdmitted) {
      router.replace(`/events/${event.slug}/queue`);
    }
  }, [loggedOut, notAdmitted, router, event.slug]);

  if (token) {
    return (
      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-medium">Giliran kamu. Pilih tiket</h2>
        <OrderForm event={event} admissionToken={token} />
      </section>
    );
  }
  if (error && !loggedOut && !notAdmitted) {
    return (
      <div className="flex flex-col items-start gap-3">
        <FormError message={errorMessage(error)} />
        <Button onClick={() => void reload()}>Coba lagi</Button>
      </div>
    );
  }
  return <p role="status">Memuat...</p>;
}
