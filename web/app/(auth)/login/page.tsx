import type { Metadata } from "next";
import { Suspense } from "react";

import { LoginPanel } from "./login-panel";

export const metadata: Metadata = { title: "Masuk | QueueTix" };

export default function LoginPage() {
  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">Masuk</h1>
      <Suspense fallback={<div className="h-96" aria-hidden />}>
        <LoginPanel />
      </Suspense>
    </>
  );
}
