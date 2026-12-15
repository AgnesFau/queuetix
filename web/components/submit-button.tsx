type Props = { pending: boolean; children: React.ReactNode };

export function SubmitButton({ pending, children }: Props) {
  return (
    <button
      type="submit"
      disabled={pending}
      className="h-11 rounded-lg bg-foreground px-4 font-medium text-background hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground disabled:opacity-60"
    >
      {pending ? "Memproses..." : children}
    </button>
  );
}
