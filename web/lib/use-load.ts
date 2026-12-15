"use client";

import { useCallback, useEffect, useRef, useState } from "react";

type State<T> = { data: T | null; error: unknown };

export function useLoad<T>(load: () => Promise<T>) {
  const [state, setState] = useState<State<T>>({ data: null, error: null });
  const latest = useRef(0);

  const reload = useCallback(async () => {
    const run = ++latest.current;
    let next: (prev: State<T>) => State<T>;
    try {
      const data = await load();
      next = () => ({ data, error: null });
    } catch (error) {
      next = (prev) => ({ data: prev.data, error });
    }
    if (run === latest.current) {
      setState(next);
    }
  }, [load]);

  useEffect(() => {
    void reload();
    return () => {
      latest.current++;
    };
  }, [reload]);

  return { ...state, reload };
}
