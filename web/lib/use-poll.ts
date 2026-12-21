"use client";

import { useEffect, useState } from "react";

import { ApiError } from "@/lib/api";
import { isFinalStatus, pollDelay } from "@/lib/polling";

function isFinal(error: unknown): boolean {
  return error instanceof ApiError && isFinalStatus(error.status);
}

type Delay<T> = (latest: T | null, attempt: number) => number;

const defaultDelay: Delay<unknown> = (_, attempt) => pollDelay(attempt);

export function usePoll<T>(load: () => Promise<T>, isDone: (data: T) => boolean, delay: Delay<T> = defaultDelay) {
  const [state, setState] = useState<{ data: T | null; error: unknown }>({ data: null, error: null });

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let latest: T | null = null;

    async function poll(attempt: number) {
      let done = false;
      try {
        const data = await load();
        if (stopped) {
          return;
        }
        latest = data;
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
        timer = setTimeout(() => void poll(attempt + 1), delay(latest, attempt));
      }
    }

    void poll(0);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [load, isDone, delay]);

  return state;
}
