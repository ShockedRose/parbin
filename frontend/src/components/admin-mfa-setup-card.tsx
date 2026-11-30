import { useNavigate } from "@tanstack/react-router"
import { useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"
import { QRCodeSVG } from "qrcode.react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { useEventManagerContext } from "@/event-manager-context"
import { ArrowLeft, Check, Copy, ShieldCheck } from "lucide-react"

function groupSecret(secret: string) {
  return secret.match(/.{1,4}/g)?.join(" ") ?? secret
}

export function AdminMfaSetupCard() {
  const { t } = useTranslation()
  const mgr = useEventManagerContext()
  const navigate = useNavigate()
  const startedRef = useRef(false)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (startedRef.current) {
      return
    }
    startedRef.current = true

    if (mgr.mfaSetup === null) {
      void mgr.beginMfaSetup()
    }
    // Only start the enrollment once; later state changes are handled below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    if (mgr.admin) {
      void navigate({ to: "/admin" })
    }
  }, [mgr.admin, navigate])

  const copySecret = () => {
    if (!mgr.mfaSetup) {
      return
    }

    void navigator.clipboard.writeText(mgr.mfaSetup.secret).then(() => {
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    })
  }

  return (
    <div className="mx-auto max-w-lg rounded-2xl border border-border bg-card p-6 sm:p-8">
      <h2 className="font-serif text-xl font-semibold">
        {t("pages.mfaSetup.title")}
      </h2>
      <p className="mt-1 text-sm text-muted-foreground">
        {t("pages.mfaSetup.description")}
      </p>

      {mgr.mfaSetup === null ? (
        <div className="mt-6 rounded-xl border border-border px-4 py-10 text-center text-sm text-muted-foreground">
          {t("pages.mfaSetup.loading")}
        </div>
      ) : (
        <div className="mt-6 space-y-6">
          <div className="space-y-3">
            <p className="text-sm font-medium">{t("pages.mfaSetup.scan")}</p>
            <div className="flex justify-center rounded-xl border border-border bg-white p-4">
              <QRCodeSVG value={mgr.mfaSetup.otpauthUrl} size={192} />
            </div>
          </div>

          <div className="space-y-2">
            <p className="text-sm font-medium">
              {t("pages.mfaSetup.manualKey")}
            </p>
            <div className="flex items-center gap-2">
              <code className="min-w-0 flex-1 rounded-lg border border-border bg-background px-3 py-2 font-mono text-sm break-all">
                {groupSecret(mgr.mfaSetup.secret)}
              </code>
              <Button
                type="button"
                variant="outline"
                size="icon"
                onClick={copySecret}
                aria-label={t("pages.mfaSetup.copy")}
              >
                {copied ? <Check /> : <Copy />}
              </Button>
            </div>
            {copied ? (
              <p className="text-xs text-muted-foreground">
                {t("pages.mfaSetup.copied")}
              </p>
            ) : null}
          </div>

          <form
            className="space-y-5"
            onSubmit={(submitEvent) => {
              submitEvent.preventDefault()
              void mgr.confirmMfaSetup()
            }}
          >
            <div className="space-y-2">
              <Label htmlFor="mfa-setup-code">{t("pages.mfaSetup.code")}</Label>
              <Input
                id="mfa-setup-code"
                type="text"
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                value={mgr.mfaCode}
                onChange={(e) => mgr.updateMfaCode(e.target.value)}
                placeholder="123456"
              />
            </div>

            <Button
              type="submit"
              className="h-11 w-full rounded-xl text-[15px]"
              disabled={mgr.isAuthenticating || mgr.mfaCode.length !== 6}
            >
              <ShieldCheck />
              {mgr.isAuthenticating
                ? t("pages.mfaSetup.confirming")
                : t("pages.mfaSetup.confirm")}
            </Button>
          </form>
        </div>
      )}

      <Button
        type="button"
        variant="ghost"
        className="mt-4 w-full"
        onClick={() => {
          mgr.resetMfaFlow()
          void navigate({ to: "/admin" })
        }}
        disabled={mgr.isAuthenticating}
      >
        <ArrowLeft />
        {t("pages.mfaSetup.backToLogin")}
      </Button>
    </div>
  )
}
