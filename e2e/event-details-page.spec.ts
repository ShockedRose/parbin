import { expect, test, type Page } from "@playwright/test"

const event = {
  id: "evt_e2e",
  title: "GDG Panamá: Cloud Run en producción",
  description:
    "Una noche para compartir cómo llevamos cargas de trabajo reales a Cloud Run.\n\nHablamos de despliegues, observabilidad y costos.",
  date: "2026-12-10T18:30:00-05:00",
  endDate: "2026-12-10T21:00:00-05:00",
  location: "Ciudad del Saber, Panamá",
  image:
    "https://images.unsplash.com/photo-1540575467063-178a50c2df87?w=1200&h=800&fit=crop",
  tags: ["Cloud", "DevOps"],
  sourceEventPage: "https://gdg.community.dev/events/details/cloud-run/",
}

async function mockApi(page: Page) {
  await page.route("**/api/**", async (route) => {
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

    const json = (body: unknown) =>
      route.fulfill({
        status: 200,
        headers: { ...cors, "content-type": "application/json" },
        body: JSON.stringify(body),
      })

    if (url.pathname === "/api/auth/me") {
      return route.fulfill({
        status: 401,
        headers: { ...cors, "content-type": "application/json" },
        body: JSON.stringify({ error: "unauthenticated" }),
      })
    }
    if (url.pathname === "/api/events") return json({ events: [event] })
    if (url.pathname === "/api/tags") return json({ tags: [] })

    return json({ error: `Unhandled ${url.pathname}` })
  })
}

test.describe("Event details page", () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test("renders the event full-bleed on mobile", async ({ page }) => {
    await mockApi(page)
    await page.goto(`/events/${event.id}`, { waitUntil: "domcontentloaded" })

    await expect(page.getByRole("heading", { name: event.title })).toBeVisible()

    const article = page.locator("main article")
    const metrics = await article.evaluate((element) => {
      const styles = getComputedStyle(element)
      return {
        width: element.getBoundingClientRect().width,
        viewportWidth: document.documentElement.clientWidth,
        borderRadius: styles.borderTopLeftRadius,
        borderWidth: styles.borderTopWidth,
        backgroundColor: styles.backgroundColor,
      }
    })

    // The card chrome is gone and the image spans the whole viewport.
    expect(metrics.borderRadius).toBe("0px")
    expect(metrics.borderWidth).toBe("0px")
    expect(metrics.backgroundColor).toBe("rgba(0, 0, 0, 0)")
    expect(Math.abs(metrics.width - metrics.viewportWidth)).toBeLessThan(1)

    // Hold on the hero and then scroll slowly so an E2E_VIDEO recording shows
    // the full page.
    await page.waitForTimeout(1200)
    for (let step = 0; step < 16; step += 1) {
      await page.mouse.wheel(0, 70)
      await page.waitForTimeout(140)
    }
    await page.waitForTimeout(600)
  })

  test("keeps the event unframed on desktop", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 })
    await mockApi(page)
    await page.goto(`/events/${event.id}`, { waitUntil: "domcontentloaded" })

    await expect(page.getByRole("heading", { name: event.title })).toBeVisible()

    const article = page.locator("main article")
    await expect(article).toHaveCSS("border-top-left-radius", "0px")
    await expect(article).toHaveCSS("border-top-width", "0px")
    await expect(article).toHaveCSS("background-color", "rgba(0, 0, 0, 0)")

    const width = await article.evaluate(
      (element) => element.getBoundingClientRect().width
    )
    expect(width).toBeLessThanOrEqual(896)
  })
})
