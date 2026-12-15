"use client";

import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";

import { FormError } from "@/components/form-error";
import { SubmitButton } from "@/components/submit-button";
import { TextField } from "@/components/text-field";
import { login, register } from "@/lib/auth";
import { errorMessage } from "@/lib/messages";
import { safeNext, withNext } from "@/lib/next-path";
import { setSessionUser } from "@/lib/session";
import { type FieldErrors, type RegisterFields, validateRegister } from "@/lib/validation";

export function RegisterForm() {
  const router = useRouter();
  const [errors, setErrors] = useState<FieldErrors<keyof RegisterFields>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const input: RegisterFields = {
      name: String(data.get("name") ?? ""),
      email: String(data.get("email") ?? ""),
      password: String(data.get("password") ?? ""),
    };

    const found = validateRegister(input);
    setErrors(found);
    setFormError(null);
    const firstInvalid = Object.keys(found)[0];
    if (firstInvalid) {
      form.querySelector<HTMLInputElement>(`[name="${firstInvalid}"]`)?.focus();
      return;
    }

    setPending(true);
    try {
      await register(input);
    } catch (err) {
      setFormError(errorMessage(err));
      setPending(false);
      return;
    }
    form.reset();
    const next = safeNext(new URLSearchParams(window.location.search).get("next"));
    try {
      setSessionUser(await login(input));
      router.replace(next);
    } catch {
      router.replace(withNext("/login", next));
    } finally {
      setPending(false);
    }
  }

  return (
    <form method="post" onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
      <FormError message={formError} />
      <TextField name="name" label="Nama" autoComplete="name" required error={errors.name} />
      <TextField name="email" label="Email" type="email" autoComplete="email" required error={errors.email} />
      <TextField
        name="password"
        label="Password (minimal 8 karakter)"
        type="password"
        autoComplete="new-password"
        required
        error={errors.password}
      />
      <SubmitButton pending={pending}>Daftar</SubmitButton>
    </form>
  );
}
