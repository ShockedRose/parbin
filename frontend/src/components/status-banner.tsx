import { AlertCircle } from "lucide-react"

export function StatusBanner({ message }: { message: string }) {
  return (
    <div
      className="mb-6 flex items-center gap-2.5 rounded-xl border border-accent/40 bg-accent/10 px-4 py-3 text-sm text-foreground"
      role="status"
    >
      <AlertCircle className="h-4 w-4 shrink-0 text-accent" aria-hidden />
      <span className="font-medium">{message}</span>
    </div>
  )
}
