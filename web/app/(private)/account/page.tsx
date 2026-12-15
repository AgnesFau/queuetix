import type { Metadata } from "next";

import { AccountPanel } from "./account-panel";

export const metadata: Metadata = { title: "Akun | QueueTix" };

export default function AccountPage() {
  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-6 px-6 py-12">
      <h1 className="text-2xl font-semibold tracking-tight">Akun kamu</h1>
      <AccountPanel />
    </main>
  );
}
