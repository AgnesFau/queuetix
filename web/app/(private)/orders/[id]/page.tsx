import type { Metadata } from "next";
import { Suspense } from "react";

import { OrderSummary } from "./order-summary";

export const metadata: Metadata = { title: "Pesanan | QueueTix" };

export default function OrderPage() {
  return (
    <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-8 px-6 py-10">
      <Suspense fallback={<p role="status">Memuat...</p>}>
        <OrderSummary />
      </Suspense>
    </main>
  );
}
