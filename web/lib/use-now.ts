"use client";

import { useSyncExternalStore } from "react";

function subscribe(notify: () => void) {
  const timer = setInterval(notify, 250);
  return () => clearInterval(timer);
}

export function useNow(): number | null {
  return useSyncExternalStore(
    subscribe,
    () => Math.floor(Date.now() / 1000) * 1000,
    () => null,
  );
}
