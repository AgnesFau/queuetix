const timeZone = "Asia/Jakarta";

const rupiah = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
const date = new Intl.DateTimeFormat("id-ID", {
  timeZone,
  weekday: "long",
  day: "numeric",
  month: "long",
  year: "numeric",
});
const time = new Intl.DateTimeFormat("id-ID", { timeZone, hour: "2-digit", minute: "2-digit", hourCycle: "h23" });

export function formatRupiah(amount: number): string {
  return amount === 0 ? "Gratis" : formatMoney(amount);
}

export function formatMoney(amount: number): string {
  return rupiah.format(amount);
}

export function formatWait(seconds: number): string {
  return seconds < 60 ? "kurang dari 1 menit" : `sekitar ${Math.ceil(seconds / 60)} menit`;
}

export function formatDateTime(iso: string): string {
  const value = new Date(iso);
  return `${date.format(value)}, ${time.format(value)} WIB`;
}
