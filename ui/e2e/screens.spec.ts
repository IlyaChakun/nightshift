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
  await expect(page.getByText("builder")).toBeVisible();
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
  await expect(page.getByText("building")).toBeVisible();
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
