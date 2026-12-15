import Link from "next/link";

import { buttonClass } from "@/components/button";

import { EventTable } from "./event-table";

export default function AdminPage() {
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-2xl font-semibold tracking-tight">Kelola event</h1>
        <Link href="/admin/events/new" className={buttonClass}>
          Event baru
        </Link>
      </div>
      <EventTable />
    </>
  );
}
