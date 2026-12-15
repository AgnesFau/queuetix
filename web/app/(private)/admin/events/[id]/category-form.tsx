"use client";

import { type FormEvent, useId, useState } from "react";

import { Button } from "@/components/button";
import { FormError } from "@/components/form-error";
import { TextField } from "@/components/text-field";
import type { AdminCategory } from "@/lib/admin-events";
import { type CategoryFields, type CategoryPayload, parseCategoryForm } from "@/lib/category-form";
import { errorMessage } from "@/lib/messages";
import type { FieldErrors } from "@/lib/validation";

type Props = {
  category?: AdminCategory;
  priceLocked?: boolean;
  submitLabel: string;
  onSave: (payload: CategoryPayload) => Promise<void>;
  onDelete?: () => Promise<void>;
};

export function CategoryForm({ category, priceLocked, submitLabel, onSave, onDelete }: Props) {
  const id = useId();
  const [errors, setErrors] = useState<FieldErrors<keyof CategoryFields>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function run(action: () => Promise<void>): Promise<boolean> {
    setFormError(null);
    setPending(true);
    try {
      await action();
      return true;
    } catch (err) {
      setFormError(errorMessage(err));
      return false;
    } finally {
      setPending(false);
    }
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const { errors: found, payload } = parseCategoryForm({
      name: String(data.get("name") ?? ""),
      price: String(data.get("price") ?? ""),
      quota: String(data.get("quota") ?? ""),
    });
    setErrors(found);
    if (payload && (await run(() => onSave(payload))) && !category) {
      form.reset();
    }
  }

  return (
    <form method="post" onSubmit={onSubmit} noValidate aria-label={category?.name ?? "Kategori baru"} className="flex flex-col gap-3 py-4">
      <FormError message={formError} />
      <div className="grid gap-3 sm:grid-cols-[2fr_1fr_1fr]">
        <TextField id={`${id}-name`} name="name" label="Nama kategori" defaultValue={category?.name} error={errors.name} />
        <TextField
          id={`${id}-price`}
          name="price"
          label="Harga (Rp)"
          inputMode="numeric"
          defaultValue={category?.price}
          readOnly={priceLocked}
          error={errors.price}
        />
        <TextField id={`${id}-quota`} name="quota" label="Kuota" inputMode="numeric" defaultValue={category?.quota} error={errors.quota} />
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" disabled={pending}>
          {submitLabel}
        </Button>
        {onDelete && (
          <Button
            disabled={pending}
            onClick={() => {
              if (window.confirm(`Hapus kategori ${category?.name}?`)) {
                void run(onDelete);
              }
            }}
          >
            Hapus
          </Button>
        )}
        {category && <p className="text-sm text-zinc-600 dark:text-zinc-400">Terjual {category.sold}</p>}
      </div>
    </form>
  );
}
