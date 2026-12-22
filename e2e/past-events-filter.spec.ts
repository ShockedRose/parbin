import { expect, test, type Page } from "@playwright/test"

const pastEvents = [
  {
    id: "evt_past_cloud",
    title: "GDG Panamá: Cloud Run en producción",
    description: "Charla sobre Cloud Run.",
    date: "2026-12-10T18:30:00-05:00",
    endDate: "2026-12-10T21:00:00-05:00",
    location: "Ciudad del Saber, Panamá",
    image: "",
    tags: ["Cloud", "DevOps"],
  },
  {
    id: "evt_past_react",
    title: "React Panamá: Server Components",
    description: "Novedades de React.",
    date: "2026-11-20T18:30:00-05:00",
    endDate: "2026-11-20T21:00:00-05:00",
    location: "Ciudad del Saber, Panamá",
    image: "",
    tags: ["React", "Frontend"],
  },
  {
    id: "evt_past_cloud_2",
    title: "GDG Panamá: Kubernetes sin dolor",
    description: "Cluster local y despliegues.",
    date: "2026-10-15T18:30:00-05:00",
    endDate: "2026-10-15T21:00:00-05:00",
    location: "Ciudad del Saber, Panamá",
    image: "",
    tags: ["Cloud", "Kubernetes"],
  },
]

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
    if (url.pathname === "/api/events") return json({ events: [] })
    if (url.pathname === "/api/events/past") return json({ events: pastEvents })
    if (url.pathname === "/api/tags") return json({ tags: [] })

    return route.fulfill({
      status: 404,
      headers: { ...cors, "content-type": "application/json" },
      body: JSON.stringify({ error: `Unhandled ${url.pathname}` }),
    })
  })
}

test.describe("Past events tag filter", () => {
  // Warm Vite's dependency optimizer before the recorded test page is created,
  // otherwise recordings open on several seconds of blank white frames.
  test.beforeAll(async ({ browser }) => {
    const baseURL = test.info().project.use.baseURL
    const context = await browser.newContext({ baseURL })
    const page = await context.newPage()
    await page.goto("/", { waitUntil: "domcontentloaded" })
    await page.getByRole("heading", { name: "Próximos eventos" }).waitFor()
    await context.close()
  })

  test("filters past events by the selected tag", async ({ page }) => {
    await mockApi(page)
    await page.goto("/past-events", { waitUntil: "domcontentloaded" })

    for (const event of pastEvents) {
      await expect(page.getByText(event.title)).toBeVisible()
    }
    await expect(page.getByRole("status")).toHaveCount(0)

    await page
      .getByRole("combobox", { name: "Filtrar eventos pasados por etiqueta" })
      .click()
    await page.getByRole("option", { name: "Cloud" }).click()

    await expect(
      page.getByText("GDG Panamá: Cloud Run en producción")
    ).toBeVisible()
    await expect(
      page.getByText("GDG Panamá: Kubernetes sin dolor")
    ).toBeVisible()
    await expect(
      page.getByText("React Panamá: Server Components")
    ).toHaveCount(0)

    await page
      .getByRole("combobox", { name: "Filtrar eventos pasados por etiqueta" })
      .click()
    await page.getByRole("option", { name: "Todas las etiquetas" }).click()

    for (const event of pastEvents) {
      await expect(page.getByText(event.title)).toBeVisible()
    }
  })
})
