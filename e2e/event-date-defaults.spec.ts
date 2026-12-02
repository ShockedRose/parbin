import { expect, test, type Page, type Route } from "@playwright/test"

const admin = {
  id: "adm_e2e",
  email: "admin@parbin.local",
  mfaEnabled: true,
  createdAt: "2026-01-01T12:00:00Z",
}

const hourInMs = 60 * 60 * 1000

async function mockApi(page: Page, isAdmin: boolean) {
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

    if (url.pathname === "/api/auth/me") {
      return isAdmin
        ? json({ admin })
        : json({ error: "authentication required" }, 401)
    }
    if (url.pathname === "/api/events") return json({ events: [] })
    if (url.pathname === "/api/tags") return json({ tags: [] })
    if (url.pathname === "/api/admin/event-suggestions") {
      return json({ suggestions: [] })
    }

    return json({ error: `Unhandled ${url.pathname}` })
  })
}

function dateTimeInputs(page: Page) {
  return page.locator('input[type="datetime-local"]')
}

async function expectDefaultAndSyncedDates(page: Page) {
  const startInput = dateTimeInputs(page).nth(0)
  const endInput = dateTimeInputs(page).nth(1)

  await expect(startInput).not.toHaveValue("")
  await expect(endInput).not.toHaveValue("")

  const defaultStart = new Date(await startInput.inputValue())
  const defaultEnd = new Date(await endInput.inputValue())

  // The start defaults to the next full hour and the end to one hour later.
  expect(defaultStart.getMinutes()).toBe(0)
  expect(defaultEnd.getTime() - defaultStart.getTime()).toBe(hourInMs)

  await page.waitForTimeout(600)

  // Editing the start always moves the end to one hour later.
  await startInput.fill("2030-05-14T19:45")
  await expect(endInput).toHaveValue("2030-05-14T20:45")
  await page.waitForTimeout(600)

  // Editing the end does not move the start.
  await endInput.fill("2030-05-14T23:30")
  await expect(endInput).toHaveValue("2030-05-14T23:30")
  await expect(startInput).toHaveValue("2030-05-14T19:45")
  await page.waitForTimeout(600)
}

test.describe("Event date defaults", () => {
  test("prefills the suggestion form and syncs the end with the start", async ({
    page,
  }) => {
    await mockApi(page, false)
    await page.goto("/suggest", { waitUntil: "domcontentloaded" })

    await expect(
      page.getByRole("heading", { name: "Sugerir un evento" })
    ).toBeVisible()
    await page.waitForTimeout(600)

    await expectDefaultAndSyncedDates(page)
  })

  test("prefills the admin form and syncs the end with the start", async ({
    page,
  }) => {
    await mockApi(page, true)
    await page.goto("/admin", { waitUntil: "domcontentloaded" })

    await expect(
      page.getByRole("heading", { name: "Crear un evento" })
    ).toBeVisible()
    await page.waitForTimeout(600)

    await expectDefaultAndSyncedDates(page)
  })
})
