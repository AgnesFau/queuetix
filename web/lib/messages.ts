import { ApiError } from "./api.ts";

const messages: Record<string, string> = {
  email_taken: "Email ini sudah terdaftar. Silakan masuk.",
  invalid_credentials: "Email atau password salah.",
  invalid_request: "Data yang dikirim tidak valid. Periksa lagi isian kamu.",
  unauthorized: "Sesi kamu sudah berakhir. Silakan masuk lagi.",
  unavailable: "Layanan sedang tidak tersedia. Coba lagi sebentar lagi.",
  network_error: "Tidak bisa terhubung ke server. Periksa koneksi kamu.",
};

const fallback = "Terjadi kesalahan. Coba lagi sebentar lagi.";

export function errorMessage(err: unknown): string {
  return (err instanceof ApiError && messages[err.code]) || fallback;
}
