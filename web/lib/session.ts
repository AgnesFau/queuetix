"use client";

import { useEffect, useSyncExternalStore } from "react";

import { ApiError } from "./api.ts";
import { fetchMe, logout, type User } from "./auth.ts";

export type Session =
  | { status: "idle" | "loading" | "anonymous" | "error"; user: null }
  | { status: "authenticated"; user: User };

const idle: Session = { status: "idle", user: null };

let session: Session = idle;
let version = 0;
const listeners = new Set<() => void>();

function update(next: Session) {
  session = next;
  version++;
  listeners.forEach((notify) => notify());
}

function subscribe(notify: () => void) {
  listeners.add(notify);
  return () => {
    listeners.delete(notify);
  };
}

export async function loadSession(): Promise<void> {
  update({ status: "loading", user: null });
  const started = version;
  let next: Session;
  try {
    next = { status: "authenticated", user: await fetchMe() };
  } catch (err) {
    const anonymous = err instanceof ApiError && err.code === "unauthorized";
    next = { status: anonymous ? "anonymous" : "error", user: null };
  }
  if (version === started) {
    update(next);
  }
}

export function setSessionUser(user: User) {
  update({ status: "authenticated", user });
}

export async function endSession(): Promise<void> {
  await logout();
  update({ status: "anonymous", user: null });
}

export function useSession(): Session {
  const current = useSyncExternalStore(
    subscribe,
    () => session,
    () => idle,
  );
  useEffect(() => {
    if (current.status === "idle") {
      void loadSession();
    }
  }, [current.status]);
  return current;
}
