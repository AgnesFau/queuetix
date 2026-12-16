import { primaryButtonClass } from "@/components/button";

type Props = { pending: boolean; children: React.ReactNode };

export function SubmitButton({ pending, children }: Props) {
  return (
    <button type="submit" disabled={pending} className={primaryButtonClass}>
      {pending ? "Memproses..." : children}
    </button>
  );
}
