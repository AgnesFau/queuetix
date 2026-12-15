import { Suspense } from "react";

import { EventEditor } from "./event-editor";

export default function EditEventPage() {
  return (
    <Suspense fallback={<p role="status">Memuat...</p>}>
      <EventEditor />
    </Suspense>
  );
}
