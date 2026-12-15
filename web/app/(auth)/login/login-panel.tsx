"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { type FormEvent, useState } from "react";

import { FormError } from "@/components/form-error";
import { SubmitButton } from "@/components/submit-button";
import { TextField } from "@/components/text-field";
import { login } from "@/lib/auth";
import { errorMessage, googleErrorMessage } from "@/lib/messages";
import { safeNext, withNext } from "@/lib/next-path";
import { setSessionUser } from "@/lib/session";

export function LoginPanel() {
  const router = useRouter();
  const params = useSearchParams();
  const next = safeNext(params.get("next"));
  const [formError, setFormError] = useState<string | null>(null);
  const [submitted, setSubmitted] = useState(false);
  const [pending, setPending] = useState(false);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const email = String(data.get("email") ?? "").trim();
    const password = String(data.get("password") ?? "");

    setSubmitted(true);
    if (!email || !password) {
      setFormError("Email dan password wajib diisi.");
      return;
    }

    setFormError(null);
    setPending(true);
    try {
      setSessionUser(await login({ email, password }));
      form.reset();
      router.replace(next);
    } catch (err) {
      setFormError(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  return (
    <>
      <form method="post" onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
        <FormError message={submitted ? formError : googleErrorMessage(params.get("error"))} />
        <TextField name="email" label="Email" type="email" autoComplete="email" required />
        <TextField name="password" label="Password" type="password" autoComplete="current-password" required />
        <SubmitButton pending={pending}>Masuk</SubmitButton>
      </form>

      <div className="flex items-center gap-3 text-sm text-zinc-500">
        <span className="h-px flex-1 bg-zinc-200 dark:bg-zinc-800" />
        atau
        <span className="h-px flex-1 bg-zinc-200 dark:bg-zinc-800" />
      </div>

      <a
        href={withNext("/api/auth/google", next)}
        className="flex h-11 items-center justify-center rounded-lg border border-zinc-300 px-4 font-medium hover:bg-zinc-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground dark:border-zinc-700 dark:hover:bg-zinc-900"
      >
        Masuk dengan Google
      </a>

      <p className="text-sm text-zinc-600 dark:text-zinc-400">
        Belum punya akun?{" "}
        <Link href={withNext("/register", next)} className="font-medium text-foreground underline underline-offset-4">
          Daftar
        </Link>
      </p>
    </>
  );
}
