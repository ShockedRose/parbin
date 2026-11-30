import { Link, useNavigate } from "@tanstack/react-router"
import { useEffect } from "react"
import { useTranslation } from "react-i18next"

import { AdminMfaSetupCard } from "@/components/admin-mfa-setup-card"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { useEventManagerContext } from "@/event-manager-context"

export function AdminMfaSetupPage() {
  const { t } = useTranslation()
  const mgr = useEventManagerContext()
  const navigate = useNavigate()

  useEffect(() => {
    if (mgr.admin) {
      void navigate({ to: "/admin" })
    }
  }, [mgr.admin, navigate])

  if (!mgr.mfaChallenge?.setupRequired) {
    return (
      <div>
        <PageHeader
          title={t("pages.mfaSetup.missingTitle")}
          description={t("pages.mfaSetup.missingDescription")}
        />
        <div className="mx-auto max-w-lg rounded-2xl border border-border bg-card p-6 text-center sm:p-8">
          <Button asChild className="rounded-xl px-4">
            <Link to="/admin">{t("pages.mfaSetup.backToLogin")}</Link>
          </Button>
        </div>
      </div>
    )
  }

  return <AdminMfaSetupCard />
}
