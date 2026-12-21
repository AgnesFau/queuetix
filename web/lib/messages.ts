import { ApiError } from "./api.ts";

const messages: Record<string, string> = {
  email_taken: "Email ini sudah terdaftar. Silakan masuk.",
  invalid_credentials: "Email atau password salah.",
  invalid_request: "Data yang dikirim tidak valid. Periksa lagi isian kamu.",
  sold_out: "Tiket yang kamu pilih tidak cukup atau sudah habis.",
  event_sold_out: "Tiket konser ini sudah habis.",
  queue_not_open: "Antrian dibuka 15 menit sebelum penjualan.",
  not_in_queue: "Kamu belum ada di antrian.",
  admission_required: "Giliran kamu belum tiba atau sudah lewat. Masuk antrian dulu.",
  ticket_limit: "Maksimal 4 tiket per akun untuk setiap konser.",
  order_pending: "Kamu masih punya pesanan yang belum selesai untuk konser ini.",
  order_not_found: "Pesanan tidak ditemukan.",
  order_not_payable: "Pesanan ini sudah tidak bisa dibayar.",
  order_expired: "Waktu pembayaran untuk pesanan ini sudah habis.",
  payment_unavailable: "Pembayaran sedang tidak tersedia. Coba lagi sebentar lagi.",
  order_not_pending: "Pesanan ini sudah tidak bisa dibatalkan.",
  request_in_progress: "Pesanan kamu sedang diproses. Coba lagi sebentar.",
  sale_not_open: "Penjualan belum dibuka.",
  sale_closed: "Penjualan sudah ditutup.",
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
  rate_limited: "Terlalu banyak permintaan. Tunggu beberapa detik lalu coba lagi.",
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
