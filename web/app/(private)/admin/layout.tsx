import type { Metadata } from "next";

import { RequireAdmin } from "@/components/require-admin";

export const metadata: Metadata = { title: "Admin | QueueTix" };

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  return (
    <RequireAdmin>
      <main className="mx-auto flex w-full max-w-4xl flex-1 flex-col gap-8 px-6 py-10">{children}</main>
    </RequireAdmin>
  );
}
