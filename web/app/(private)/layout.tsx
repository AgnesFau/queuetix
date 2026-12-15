import { Suspense } from "react";

import { RequireUser } from "@/components/require-user";
import { SiteHeader } from "@/components/site-header";

export default function PrivateLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <SiteHeader />
      <Suspense>
        <RequireUser>{children}</RequireUser>
      </Suspense>
    </>
  );
}
