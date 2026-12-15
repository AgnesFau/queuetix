import { ApiError } from "./api.ts";

const messages: Record<string, string> = {
  email_taken: "Email ini sudah terdaftar. Silakan masuk.",
  invalid_credentials: "Email atau password salah.",
  invalid_request: "Data yang dikirim tidak valid. Periksa lagi isian kamu.",
  forbidden: "Kamu tidak punya akses ke halaman ini.",
  event_not_found: "Event tidak ditemukan.",
  category_not_found: "Kategori tiket tidak ditemukan.",
  category_has_orders: "Kategori yang sudah punya pesanan tidak bisa dihapus.",
  last_category: "Event yang sudah terbit harus punya minimal satu kategori.",
  quota_below_held: "Kuota tidak boleh lebih kecil dari tiket yang sudah terjual atau sedang dibayar.",
  quota_below_sold: "Kuota tidak boleh lebih kecil dari tiket yang sudah terjual.",
  event_already_published: "Event ini sudah terbit.",
  event_has_no_categories: "Tambahkan minimal satu kategori tiket sebelum menerbitkan.",
  event_published: "Bagian ini tidak bisa diubah setelah event terbit.",
  unauthorized: "Sesi kamu sudah berakhir. Silakan masuk lagi.",
  unavailable: "Layanan sedang tidak tersedia. Coba lagi sebentar lagi.",
  network_error: "Tidak bisa terhubung ke server. Periksa koneksi kamu.",
};

const fallback = "Terjadi kesalahan. Coba lagi sebentar lagi.";

const googleMessages: Record<string, string> = {
  google_unavailable: "Login Google belum tersedia. Gunakan email dan password.",
  google_denied: "Login Google dibatalkan.",
  google_state: "Login Google kedaluwarsa. Silakan coba lagi.",
  google_email_unverified: "Email akun Google kamu belum terverifikasi.",
  google_account_conflict: "Email ini sudah terhubung ke akun Google lain.",
};

export function googleErrorMessage(code: string | null): string | null {
  return code && (googleMessages[code] ?? "Login Google gagal. Silakan coba lagi.");
}

export function errorMessage(err: unknown): string {
  return (err instanceof ApiError && messages[err.code]) || fallback;
}
