"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback } from "react";

import { FormError } from "@/components/form-error";
import {
  type EventStats,
  getEventStats,
  orderStatusLabel,
  percent,
  queueStateLabel,
  statsRefreshMs,
  type OrderStatusCounts,
} from "@/lib/admin-stats";
import { formatMoney } from "@/lib/format";
import { errorMessage } from "@/lib/messages";
import { usePoll } from "@/lib/use-poll";

const clock = new Intl.DateTimeFormat("id-ID", {
  timeZone: "Asia/Jakarta",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hourCycle: "h23",
});

const never = () => false;
const count = (n: number) => n.toLocaleString("id-ID");
const refresh = () => statsRefreshMs;

function Tile({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="flex flex-col gap-1 rounded-lg border border-zinc-200 p-4 dark:border-zinc-800">
      <dt className="text-sm text-zinc-600 dark:text-zinc-400">{label}</dt>
      <dd className="text-2xl font-semibold tabular-nums">{value}</dd>
      {hint && <dd className="text-sm text-zinc-600 dark:text-zinc-400">{hint}</dd>}
    </div>
  );
}

function Bar({ sold, pending, quota }: { sold: number; pending: number; quota: number }) {
  return (
    <div className="flex h-2 w-full overflow-hidden rounded-full bg-zinc-200 dark:bg-zinc-800" aria-hidden="true">
      <div className="bg-emerald-600" style={{ width: `${percent(sold, quota)}%` }} />
      <div className="bg-amber-500" style={{ width: `${percent(pending, quota)}%` }} />
    </div>
  );
}

function Totals({ stats }: { stats: EventStats }) {
  const { totals, queue } = stats;
  return (
    <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
      <Tile
        label="Terjual"
        value={count(totals.sold)}
        hint={`${percent(totals.sold, totals.quota)}% dari ${count(totals.quota)}`}
      />
      <Tile label="Menunggu bayar" value={count(totals.pending)} hint={`${count(queue.holds_active)} pesanan`} />
      <Tile label="Sisa stok" value={count(totals.available)} />
      <Tile label="Pendapatan" value={formatMoney(totals.revenue)} />
    </dl>
  );
}

function Categories({ stats }: { stats: EventStats }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-xl text-left">
        <thead className="border-b border-zinc-200 text-sm text-zinc-600 dark:border-zinc-800 dark:text-zinc-400">
          <tr>
            <th className="py-2 pr-4 font-medium">Kategori</th>
            <th className="py-2 pr-4 text-right font-medium">Terjual</th>
            <th className="py-2 pr-4 text-right font-medium">Menunggu</th>
            <th className="py-2 pr-4 text-right font-medium">Sisa</th>
            <th className="py-2 text-right font-medium">Pendapatan</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-zinc-200 dark:divide-zinc-800">
          {stats.categories.map((c) => (
            <tr key={c.id}>
              <td className="py-3 pr-4">
                <div className="flex flex-col gap-2">
                  <span className="font-medium break-words">{c.name}</span>
                  <Bar sold={c.sold} pending={c.pending} quota={c.quota} />
                </div>
              </td>
              <td className="py-3 pr-4 text-right tabular-nums">
                {count(c.sold)} / {count(c.quota)}
              </td>
              <td className="py-3 pr-4 text-right tabular-nums">{count(c.pending)}</td>
              <td className="py-3 pr-4 text-right tabular-nums">{c.available === null ? "–" : count(c.available)}</td>
              <td className="py-3 text-right tabular-nums">{formatMoney(c.revenue)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Queue({ stats }: { stats: EventStats }) {
  const statuses = Object.keys(orderStatusLabel) as (keyof OrderStatusCounts)[];
  return (
    <div className="grid gap-6 sm:grid-cols-2">
      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-semibold">Antrian</h2>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
          <dt className="text-zinc-600 dark:text-zinc-400">Menunggu</dt>
          <dd className="tabular-nums">{count(stats.queue.waiting)} orang</dd>
          <dt className="text-zinc-600 dark:text-zinc-400">Status</dt>
          <dd>{queueStateLabel[stats.queue.state]}</dd>
        </dl>
      </section>
      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-semibold">Pesanan</h2>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
          {statuses.map((s) => (
            <div key={s} className="contents">
              <dt className="text-zinc-600 dark:text-zinc-400">{orderStatusLabel[s]}</dt>
              <dd className="tabular-nums">{count(stats.orders[s] ?? 0)}</dd>
            </div>
          ))}
        </dl>
      </section>
    </div>
  );
}

export function SalesStats() {
  const { id } = useParams<{ id: string }>();
  const load = useCallback(() => getEventStats(id), [id]);
  const { data: stats, error } = usePoll(load, never, refresh);

  return (
    <>
      <div className="flex flex-col gap-1">
        <Link href={`/admin/events/${id}`} className="self-start text-sm underline underline-offset-4">
          Kembali ke event
        </Link>
        <h1 className="text-2xl font-semibold tracking-tight">Statistik penjualan</h1>
        {stats && (
          <p className="text-sm text-zinc-600 dark:text-zinc-400" aria-live="polite">
            Diperbarui otomatis, terakhir {clock.format(new Date(stats.updated_at))} WIB
          </p>
        )}
      </div>
      <FormError message={error ? errorMessage(error) : null} />
      {stats ? (
        <>
          <Totals stats={stats} />
          <Categories stats={stats} />
          <Queue stats={stats} />
        </>
      ) : (
        !error && <p role="status">Memuat...</p>
      )}
    </>
  );
}
