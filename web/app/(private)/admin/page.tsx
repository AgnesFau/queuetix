import { EventTable } from "./event-table";

export default function AdminPage() {
  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">Kelola event</h1>
      <EventTable />
    </>
  );
}
