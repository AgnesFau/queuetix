"use client";

import { useEffect, useState } from "react";

import { ApiError } from "@/lib/api";
import { pollDelay } from "@/lib/polling";

function isFinal(error: unknown): boolean {
  return error instanceof ApiError && error.status >= 400 && error.status < 500;
}

export function usePoll<T>(load: () => Promise<T>, isDone: (data: T) => boolean) {
  const [state, setState] = useState<{ data: T | null; error: unknown }>({ data: null, error: null });

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;

    async function poll(attempt: number) {
      let done = false;
      try {
        const data = await load();
        if (stopped) {
          return;
        }
        setState({ data, error: null });
        done = isDone(data);
      } catch (error) {
        if (stopped) {
          return;
        }
        setState((prev) => ({ data: prev.data, error }));
        done = isFinal(error);
      }
      if (!done) {
        timer = setTimeout(() => void poll(attempt + 1), pollDelay(attempt));
      }
    }

    void poll(0);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [load, isDone]);

  return state;
}
