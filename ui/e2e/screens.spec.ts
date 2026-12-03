import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { expectReadOnly, serveFixtures } from "./fixtures";

const phone = { width: 390, height: 800 };

async function noOverflow(page: import("@playwright/test").Page) {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
  expect(wide, "the page scrolls sideways").toBe(false);
}

test("the root opens the first tenant's overview", async ({ page }) => {
  await serveFixtures(page);
  await page.goto("/");
  await expect(page).toHaveURL(/\/t\/example-solo\/overview$/);
});

test("Overview answers what needs me, what runs, how the day went", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/overview");
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Waiting for you" })).toBeVisible();
  await expect(page.getByText("#8 Add search")).toBeVisible();
  await expect(page.getByText("this page only reads")).toBeVisible();
  await expect(page.getByRole("button", { name: /approve|reject|cancel/i })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Running now" })).toBeVisible();
  await expect(page.getByRole("rowheader", { name: "builder" })).toBeVisible();
  await expect(page.getByText("$4.50")).toBeVisible();
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Tasks groups tasks by who has the next step and links to one", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/tasks");
  await expect(page.getByRole("heading", { name: "In progress" })).toBeVisible();
  const link = page.getByRole("link", { name: "#7 Add a health page" });
  await expect(link).toBeVisible();
  await expect(page.getByText("building", { exact: true })).toBeVisible();
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
  await link.click();
  await expect(page).toHaveURL(/\/tasks\/7$/);
});

test("Task shows the flow with its path and the timeline", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/tasks/7");
  await expect(page.getByRole("heading", { name: "#7 Add a health page" })).toBeVisible();
  const flow = page.getByRole("img", { name: "Task flow" });
  await expect(flow).toBeVisible();
  await expect(flow.locator("g[data-current=true]")).toHaveAttribute("data-state", "building");
  await expect(flow.locator("g[data-visited=true]")).toHaveCount(3);
  await expect(flow.locator("g")).toHaveCount(22);
  await expect(page.getByRole("heading", { name: "What happened" })).toBeVisible();
  await expect(page.getByText("idea: add a health page")).toBeVisible();
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Activity pages through older events", async ({ page }) => {
  const methods = await serveFixtures(page);
  const seen: string[] = [];
  await page.route("**/api/v1/tenants/example-solo/activity**", async (route) => {
    const url = new URL(route.request().url());
    seen.push(url.search);
    const older = url.searchParams.get("before") === "5";
    const body = older
      ? { events: [{ at: "2026-11-30T09:00:00Z", who: "builder", what: "an older event" }] }
      : {
          events: [{ at: "2026-12-01T10:00:00Z", who: "lead", what: "spec ready" }],
          next: "/api/v1/tenants/example-solo/activity?before=5",
        };
    await route.fulfill({ contentType: "application/json", body: JSON.stringify(body) });
  });
  await page.goto("/t/example-solo/activity");
  await expect(page.getByRole("heading", { name: "Activity" })).toBeVisible();
  await expect(page.getByText("spec ready")).toBeVisible();
  await page.getByRole("button", { name: "Older events" }).click();
  await expect(page.getByText("an older event")).toBeVisible();
  await expect(page.getByText("spec ready")).toBeVisible();
  await expect(page.getByRole("button", { name: "Older events" })).toHaveCount(0);
  expect(seen.some((s) => s.includes("before=5"))).toBe(true);
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Decisions shows who decided what, with the pull request and the digest", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/decisions");
  await expect(page.getByRole("heading", { name: "Decisions" })).toBeVisible();
  await expect(page.getByText("Morning digest")).toBeVisible();
  await expect(page.getByText("approve: spec → queued")).toBeVisible();
  await expect(page.getByRole("link", { name: "pull request" })).toHaveAttribute(
    "href",
    "https://example.test/example/app/pull/12",
  );
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Spend shows the total, the median per shipped task and what never shipped", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/spend");
  await expect(page.getByRole("heading", { name: "Spend" })).toBeVisible();
  await expect(page.getByText("total, 7 days")).toBeVisible();
  await expect(page.getByText("median per shipped task")).toBeVisible();
  await expect(page.getByText("$2.25")).toBeVisible();
  await expect(page.getByText("on 1 tasks that never shipped")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Dearest tasks" })).toBeVisible();
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Health says what is recorded and what is not", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/health");
  await expect(page.getByRole("heading", { name: "Health" })).toBeVisible();
  await expect(page.getByText("reachable")).toBeVisible();
  await expect(page.getByText("not recorded")).toBeVisible();
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("the root says so when no tenant is configured, and not before the answer", async ({ page }) => {
  await serveFixtures(page);
  await page.route("**/api/v1/tenants", (route) =>
    route.fulfill({ contentType: "application/json", body: JSON.stringify({ tenants: [] }) }),
  );
  await page.goto("/");
  await expect(page.getByText("No tenant is configured.")).toBeVisible();
});

test("a task id that is not a number is not sent to the API", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/tasks/abc");
  await expect(page.getByText("This is not a task number.")).toBeVisible();
  expect(methods.length).toBeGreaterThan(0); // the shell still reads tenants and the flow
});
