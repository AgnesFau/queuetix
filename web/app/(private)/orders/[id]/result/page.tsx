import type { Metadata } from "next";
import { Suspense } from "react";

import { PaymentResult } from "./payment-result";

export const metadata: Metadata = { title: "Hasil pembayaran | QueueTix" };

export default function PaymentResultPage() {
  return (
    <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-8 px-6 py-10">
      <Suspense fallback={<p role="status">Memuat...</p>}>
        <PaymentResult />
      </Suspense>
    </main>
  );
}
