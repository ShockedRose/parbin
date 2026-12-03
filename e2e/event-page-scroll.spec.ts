import { expect, test, type Page, type Route } from "@playwright/test"

const longDescription = Array.from(
  { length: 6 },
  (_, index) =>
    `Párrafo ${index + 1}: hablamos de despliegues, observabilidad y costos en cargas de trabajo reales.`
).join("\n\n")

const events = Array.from({ length: 9 }, (_, index) => ({
  id: `evt_scroll_${index + 1}`,
  title: `Evento de prueba ${index + 1}`,
  description: longDescription,
  date: `2026-12-${String(10 + index).padStart(2, "0")}T18:30:00-05:00`,
  endDate: `2026-12-${String(10 + index).padStart(2, "0")}T21:00:00-05:00`,
  location: "Ciudad del Saber, Panamá",
  image:
    "https://images.unsplash.com/photo-1540575467063-178a50c2df87?w=1200&h=800&fit=crop",
  tags: ["Cloud", "DevOps"],
}))

const targetEvent = events[events.length - 1]

async function mockApi(page: Page) {
  await page.route("**/api/**", async (route: Route) => {
    const request = route.request()
    const url = new URL(request.url())
    const cors = {
      "access-control-allow-origin":
        request.headers()["origin"] ?? "http://localhost:5199",
      "access-control-allow-credentials": "true",
      "access-control-allow-methods": "GET,POST,OPTIONS",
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
      return json({ error: "unauthenticated" }, 401)
    }
    if (url.pathname === "/api/events") return json({ events })
    if (url.pathname === "/api/tags") return json({ tags: [] })

    return json({ error: `Unhandled ${url.pathname}` })
  })
}

async function openTargetEventFromFeed(page: Page) {
  await page.goto("/", { waitUntil: "domcontentloaded" })

  const card = page.locator(`[data-event-id="${targetEvent.id}"]`)
  await card.scrollIntoViewIfNeeded()
  await expect(card).toBeVisible()
  await expect
    .poll(() => page.evaluate(() => window.scrollY))
    .toBeGreaterThan(0)

  await card.click()
  await expect(page).toHaveURL(new RegExp(`/events/${targetEvent.id}$`))
  await expect(
    page.getByRole("heading", { name: targetEvent.title })
  ).toBeVisible()

  // The details page is tall enough that keeping the feed scroll position
  // would leave the window scrolled.
  await expect
    .poll(() =>
      page.evaluate(
        () => document.documentElement.scrollHeight - window.innerHeight
      )
    )
    .toBeGreaterThan(0)
}

test.describe("Event page scroll position", () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test("smoothly returns to the top when opening an event", async ({
    page,
  }) => {
    await mockApi(page)
    await openTargetEventFromFeed(page)

    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
    await page.waitForTimeout(800)
  })

  test("jumps to the top when reduced motion is preferred", async ({
    page,
  }) => {
    await page.emulateMedia({ reducedMotion: "reduce" })
    await mockApi(page)
    await openTargetEventFromFeed(page)

    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
    await page.waitForTimeout(800)
  })
})
