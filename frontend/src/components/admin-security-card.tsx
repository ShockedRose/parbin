import { useState, type FormEvent } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { useEventManagerContext } from "@/event-manager-context"
import { RefreshCw, ShieldCheck, ShieldOff } from "lucide-react"

type SecurityAction = "reset" | "disable"

export function AdminSecurityCard() {
  const { t } = useTranslation()
  const mgr = useEventManagerContext()
  const [action, setAction] = useState<SecurityAction | null>(null)
  const [code, setCode] = useState("")
  const [isSubmitting, setIsSubmitting] = useState(false)

  const busy = isSubmitting || mgr.isAuthenticating

  const closeDialog = () => {
    if (busy) {
      return
    }
    setAction(null)
    setCode("")
  }

  const handleSubmit = async (submitEvent: FormEvent) => {
    submitEvent.preventDefault()
    if (!action || code.length !== 6) {
      return
    }

    setIsSubmitting(true)
    const wasSuccessful =
      action === "reset" ? await mgr.resetMfa(code) : await mgr.disableMfa(code)
    setIsSubmitting(false)

    if (wasSuccessful) {
      setAction(null)
      setCode("")
    }
  }

  return (
    <section className="rounded-2xl border border-border bg-card p-6 sm:p-8 xl:col-span-2">
      <div className="mb-5">
        <h2 className="flex items-center gap-2 font-serif text-xl font-semibold">
          <ShieldCheck className="h-5 w-5" />
          {t("pages.admin.security.title")}
        </h2>
        <p className="mt-1 text-sm text-muted-foreground">
          {t("pages.admin.security.description")}
        </p>
      </div>

      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          className="rounded-xl px-4"
          onClick={() => setAction("reset")}
          disabled={busy}
        >
          <RefreshCw />
          {t("pages.admin.security.reset")}
        </Button>
        <Button
          variant="destructive"
          className="rounded-xl px-4"
          onClick={() => setAction("disable")}
          disabled={busy}
        >
          <ShieldOff />
          {t("pages.admin.security.disable")}
        </Button>
      </div>

      <Dialog
        open={action !== null}
        onOpenChange={(open) => {
          if (!open) {
            closeDialog()
          }
        }}
      >
        <DialogContent>
          <form className="space-y-4" onSubmit={handleSubmit}>
            <DialogHeader>
              <DialogTitle>
                {action === "disable"
                  ? t("pages.admin.security.disableTitle")
                  : t("pages.admin.security.resetTitle")}
              </DialogTitle>
              <DialogDescription>
                {action === "disable"
                  ? t("pages.admin.security.disableDescription")
                  : t("pages.admin.security.resetDescription")}
              </DialogDescription>
            </DialogHeader>

            <div className="space-y-2">
              <Label htmlFor="mfa-security-code">
                {t("pages.admin.security.code")}
              </Label>
              <Input
                id="mfa-security-code"
                type="text"
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                value={code}
                onChange={(e) =>
                  setCode(e.target.value.replace(/\D/g, "").slice(0, 6))
                }
                placeholder="123456"
              />
            </div>

            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={closeDialog}
                disabled={busy}
              >
                {t("common.cancel")}
              </Button>
              <Button
                type="submit"
                variant={action === "disable" ? "destructive" : "default"}
                disabled={busy || code.length !== 6}
              >
                {busy
                  ? t("common.working")
                  : action === "disable"
                    ? t("pages.admin.security.disableConfirm")
                    : t("pages.admin.security.resetConfirm")}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </section>
  )
}
