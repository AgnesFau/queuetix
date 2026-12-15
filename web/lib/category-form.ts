import type { FieldErrors } from "./validation.ts";

export type CategoryFields = { name: string; price: string; quota: string };
export type CategoryPayload = { name: string; price: number; quota: number };

function wholeNumber(value: string, min: number, max: number): number | null {
  const parsed = /^\d+$/.test(value.trim()) ? Number(value) : NaN;
  return parsed >= min && parsed <= max ? parsed : null;
}

export function parseCategoryForm(input: CategoryFields): {
  errors: FieldErrors<keyof CategoryFields>;
  payload: CategoryPayload | null;
} {
  const errors: FieldErrors<keyof CategoryFields> = {};
  const name = input.name.trim();
  const price = wholeNumber(input.price, 0, 1_000_000_000);
  const quota = wholeNumber(input.quota, 1, 1_000_000);
  if (!name || [...name].length > 60) {
    errors.name = "Nama wajib diisi, maksimal 60 karakter.";
  }
  if (price === null) {
    errors.price = "Isi harga dalam rupiah, tanpa titik.";
  }
  if (quota === null) {
    errors.quota = "Isi angka 1 sampai 1000000.";
  }
  if (errors.name || price === null || quota === null) {
    return { errors, payload: null };
  }
  return { errors, payload: { name, price, quota } };
}
