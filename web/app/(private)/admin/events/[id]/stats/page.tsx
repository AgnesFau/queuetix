import { Suspense } from "react";

import { SalesStats } from "./sales-stats";

export default function EventStatsPage() {
  return (
    <Suspense fallback={<p role="status">Memuat...</p>}>
      <SalesStats />
    </Suspense>
  );
}
