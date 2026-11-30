import { expect, test, type Route } from "@playwright/test"

const admin = {
  id: "adm_e2e",
  email: "admin@parbin.local",
  mfaEnabled: true,
  createdAt: "2026-01-01T12:00:00Z",
}

const totpSecret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"

test.describe("Admin MFA", () => {
  test("forces enrollment, then requires a code on later sign-ins and can reset the authenticator", async ({
    page,
  }) => {
    let loginAttempts = 0
    let sessionActive = false

    await page.route("**/api/**", async (route: Route) => {
      const request = route.request()
      const url = new URL(request.url())
      const cors = {
        "access-control-allow-origin":
          request.headers()["origin"] ?? "http://localhost:5199",
        "access-control-allow-credentials": "true",
        "access-control-allow-methods": "GET,POST,PUT,OPTIONS",
        "access-control-allow-headers": "content-type",
      }

      if (request.method() === "OPTIONS") {
        await route.fulfill({ status: 204, headers: cors })
        return
      }

      const json = (body: unknown, status = 200) =>
        route.fulfill({
          status,
          headers: { ...cors, "content-type": "application/json" },
          body: JSON.stringify(body),
        })

      const empty = () => route.fulfill({ status: 204, headers: cors })

      if (url.pathname === "/api/auth/me") {
        return sessionActive
          ? json({ admin })
          : json({ error: "authentication required" }, 401)
      }

      if (url.pathname === "/api/auth/login") {
        loginAttempts += 1
        return json({
          mfaToken: `login-token-${loginAttempts}`,
          mfaSetupRequired: loginAttempts === 1,
          expiresAt: "2026-01-01T12:05:00Z",
        })
      }

      if (url.pathname === "/api/auth/mfa/setup") {
        return json({
          secret: totpSecret,
          otpauthUrl: `otpauth://totp/Parbin:${admin.email}?secret=${totpSecret}&issuer=Parbin`,
        })
      }

      if (url.pathname === "/api/auth/mfa/setup/confirm") {
        sessionActive = true
        return json({ admin })
      }

      if (url.pathname === "/api/auth/mfa/verify") {
        sessionActive = true
        return json({ admin })
      }

      if (url.pathname === "/api/auth/mfa/reset") {
        sessionActive = false
        return json({
          mfaToken: "reset-token",
          mfaSetupRequired: true,
          expiresAt: "2026-01-01T12:05:00Z",
        })
      }

      if (url.pathname === "/api/auth/logout") {
        sessionActive = false
        return empty()
      }

      if (url.pathname === "/api/events") return json({ events: [] })
      if (url.pathname === "/api/tags") return json({ tags: [] })
      if (url.pathname === "/api/admin/event-suggestions") {
        return json({ suggestions: [] })
      }

      return json({ error: `Unhandled ${url.pathname}` })
    })

    await page.goto("/admin", { waitUntil: "domcontentloaded" })

    // Password step.
    await expect(
      page.getByRole("heading", { name: "Iniciar sesión" })
    ).toBeVisible()
    await page.getByLabel("Correo electrónico").fill(admin.email)
    await page.getByLabel("Contraseña").fill("change-me-123")
    await page.getByRole("button", { name: "Iniciar sesión" }).click()

    // An admin without MFA is redirected to the setup screen.
    await expect(page).toHaveURL(/\/admin\/mfa-setup$/)
    await expect(
      page.getByRole("heading", {
        name: "Configura la autenticación de dos factores",
      })
    ).toBeVisible()
    await expect(page.getByText("Escanea este código QR")).toBeVisible()
    await expect(page.getByText(totpSecret.slice(0, 4))).toBeVisible()

    // Confirm enrollment with the authenticator code.
    await page.getByLabel("Código de autenticación").fill("123456")
    await page
      .getByRole("button", { name: "Confirmar e iniciar sesión" })
      .click()

    await expect(page).toHaveURL(/\/admin$/)
    await expect(
      page.getByRole("heading", { name: "Autenticación de dos factores" })
    ).toBeVisible()
    await expect(
      page.getByText(`Sesión iniciada como ${admin.email}.`)
    ).toBeVisible()

    // Sign out and sign in again: now a code is required instead of setup.
    await page.getByRole("button", { name: "Cerrar sesión" }).click()
    await expect(
      page.getByRole("heading", { name: "Iniciar sesión" })
    ).toBeVisible()

    await page.getByLabel("Correo electrónico").fill(admin.email)
    await page.getByLabel("Contraseña").fill("change-me-123")
    await page.getByRole("button", { name: "Iniciar sesión" }).click()

    await expect(
      page.getByRole("heading", { name: "Autenticación de dos factores" })
    ).toBeVisible()
    await page.getByLabel("Código de autenticación").fill("654321")
    await page.getByRole("button", { name: "Verificar" }).click()

    await expect(page).toHaveURL(/\/admin$/)
    await expect(
      page.getByRole("heading", { name: "Autenticación de dos factores" })
    ).toBeVisible()

    // Reset the authenticator: the admin is sent back through enrollment.
    await page.getByRole("button", { name: "Restablecer autenticador" }).click()
    const dialog = page.getByRole("dialog")
    await expect(dialog).toBeVisible()
    await dialog.getByLabel("Código de autenticación actual").fill("111111")
    await dialog
      .getByRole("button", { name: "Restablecer", exact: true })
      .click()

    await expect(page).toHaveURL(/\/admin\/mfa-setup$/)
    await expect(
      page.getByRole("heading", {
        name: "Configura la autenticación de dos factores",
      })
    ).toBeVisible()
  })
})
