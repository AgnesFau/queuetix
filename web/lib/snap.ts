import type { Checkout } from "@/lib/orders";

type SnapCallbacks = {
  onSuccess: () => void;
  onPending: () => void;
  onError: () => void;
  onClose: () => void;
};

declare global {
  interface Window {
    snap?: { pay: (token: string, callbacks: SnapCallbacks) => void };
  }
}

export type SnapResult = "success" | "pending" | "error" | "closed";

function loadSnap(checkout: Checkout): Promise<NonNullable<Window["snap"]>> {
  if (window.snap) {
    return Promise.resolve(window.snap);
  }
  return new Promise((resolve, reject) => {
    const script = document.createElement("script");
    const fail = () => {
      script.remove();
      reject(new Error("snap.js could not be loaded"));
    };
    script.src = checkout.script_url;
    script.dataset.clientKey = checkout.client_key;
    script.onload = () => (window.snap ? resolve(window.snap) : fail());
    script.onerror = fail;
    document.head.append(script);
  });
}

export async function openSnap(checkout: Checkout): Promise<SnapResult> {
  const snap = await loadSnap(checkout);
  return new Promise((resolve) => {
    snap.pay(checkout.token, {
      onSuccess: () => resolve("success"),
      onPending: () => resolve("pending"),
      onError: () => resolve("error"),
      onClose: () => resolve("closed"),
    });
  });
}
