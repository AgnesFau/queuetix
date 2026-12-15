import type { FieldErrors } from "./validation.ts";

export type EventFields = {
  name: string;
  venue: string;
  starts_at: string;
  sale_opens_at: string;
  sale_closes_at: string;
  admission_rate: string;
};

export type EventPayload = Omit<EventFields, "admission_rate"> & { admission_rate: number };

const wibOffsetMs = 7 * 60 * 60 * 1000;

export function toWibInput(iso: string): string {
  return new Date(Date.parse(iso) + wibOffsetMs).toISOString().slice(0, 16);
}

export function fromWibInput(value: string): string | null {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value)) {
    return null;
  }
  const ms = Date.parse(`${value}:00+07:00`);
  return Number.isNaN(ms) ? null : new Date(ms).toISOString();
}

export function parseEventForm(input: EventFields): { errors: FieldErrors<keyof EventFields>; payload: EventPayload | null } {
  const errors: FieldErrors<keyof EventFields> = {};
  const name = input.name.trim();
  const venue = input.venue.trim();
  if (!name || [...name].length > 150) {
    errors.name = "Nama wajib diisi, maksimal 150 karakter.";
  }
  if (!venue || [...venue].length > 150) {
    errors.venue = "Venue wajib diisi, maksimal 150 karakter.";
  }

  const opens = fromWibInput(input.sale_opens_at);
  const closes = fromWibInput(input.sale_closes_at);
  const starts = fromWibInput(input.starts_at);
  if (!opens) {
    errors.sale_opens_at = "Waktu buka penjualan wajib diisi.";
  }
  if (!closes) {
    errors.sale_closes_at = "Waktu tutup penjualan wajib diisi.";
  } else if (opens && closes <= opens) {
    errors.sale_closes_at = "Penjualan harus ditutup setelah dibuka.";
  }
  if (!starts) {
    errors.starts_at = "Waktu konser wajib diisi.";
  } else if (closes && starts < closes) {
    errors.starts_at = "Konser tidak boleh mulai sebelum penjualan ditutup.";
  }

  const rate = Number(input.admission_rate);
  if (!/^\d+$/.test(input.admission_rate) || rate < 1 || rate > 10000) {
    errors.admission_rate = "Isi angka 1 sampai 10000.";
  }

  if (Object.keys(errors).length > 0 || !opens || !closes || !starts) {
    return { errors, payload: null };
  }
  return {
    errors,
    payload: { name, venue, starts_at: starts, sale_opens_at: opens, sale_closes_at: closes, admission_rate: rate },
  };
}
