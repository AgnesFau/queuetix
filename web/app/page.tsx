import { SiteHeader } from "@/components/site-header";

export default function Home() {
  return (
    <>
      <SiteHeader />
      <main className="flex flex-1 flex-col items-center justify-center gap-3 px-6 text-center">
        <h1 className="text-4xl font-semibold tracking-tight">QueueTix</h1>
        <p className="max-w-md text-lg text-zinc-600 dark:text-zinc-400">
          Platform penjualan tiket konser. Segera hadir.
        </p>
      </main>
    </>
  );
}
