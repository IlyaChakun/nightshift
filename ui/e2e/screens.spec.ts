import { readFileSync } from "node:fs";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { expectReadOnly, serveFixtures } from "./fixtures";

const phone = { width: 390, height: 800 };

async function noOverflow(page: import("@playwright/test").Page) {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
  expect(wide, "the page scrolls sideways").toBe(false);
}

test("the root shows the whole factory, not one tenant", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/");
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole("heading", { name: "Factory: all tenants" })).toBeVisible();
  await expect(page.getByRole("row", { name: /example-team/ })).toBeVisible();
  await expect(page).toHaveTitle("All tenants · Nightshift");
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
  await expect(page.getByRole("navigation", { name: "Tenants" }).getByRole("link")).not.toHaveCount(0);
  await expect(page.getByRole("link", { name: "All tenants" })).toHaveAttribute("aria-current", "page");
  await page
    .getByRole("row", { name: /example-solo/ })
    .getByRole("link")
    .click();
  await expect(page).toHaveURL(/\/t\/example-solo\/overview$/);
  await expect(page.getByRole("navigation", { name: "Screens" })).toBeVisible();
  await expect(page).toHaveTitle("Overview · example-solo · Nightshift");
  await page.getByRole("link", { name: "All tenants" }).click();
  await expect(page).toHaveURL(/\/$/);
});

test("Overview answers what needs me, what runs, how the day went", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/overview");
  await expect(page.getByRole("heading", { name: "Overview · example-solo" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Waiting for you" })).toBeVisible();
  await expect(page.getByText("#8 Add search")).toBeVisible();
  await expect(page.getByText("this page only reads")).toBeVisible();
  // A card's text is chat text: its marks render, they are not shown (live round of 2026-12-09).
  await expect(page.getByRole("listitem").filter({ hasText: "AC-1: a query finds a title" })).toBeVisible();
  await expect(page.getByText("*Add search*")).toHaveCount(0);
  await expect(page.locator("em", { hasText: "I understood: find a task_title by words" })).toBeVisible();
  await expect(page.locator("em").getByRole("link", { name: "the note" })).toHaveAttribute(
    "href",
    "https://example.com/a_b",
  );
  await expect(page.getByText("Not __init__.py.")).toBeVisible();
  await expect(page.locator("code", { hasText: "search.go" })).toBeVisible();
  await expect(page.getByRole("link", { name: "its conversation" })).toHaveAttribute(
    "href",
    /\/t\/example-solo\/chat\?task=8$/,
  );
  await expect(page.getByRole("button", { name: /approve|reject|cancel/i })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Running now" })).toBeVisible();
  await expect(page.getByRole("rowheader", { name: "builder" })).toBeVisible();
  await expect(page.getByText("$4.50").first()).toBeVisible();
  await expect(page.getByText("cost at API prices", { exact: true })).toBeVisible();
  await expect(page.getByText("not a charge").first()).toBeVisible();
  await expect(page.getByTitle("Running version")).toHaveText("v0.1.0");
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

// Live round of 2026-12-09: /t/<tenant> alone showed an empty page under the header.
test("a tenant without a screen opens its Overview", async ({ page }) => {
  await serveFixtures(page);
  await page.goto("/t/example-solo");
  await expect(page).toHaveURL(/\/t\/example-solo\/overview$/);
  await expect(page.getByRole("heading", { name: "Overview · example-solo" })).toBeVisible();
});

test("a quiet tenant says where the work is", async ({ page }) => {
  await serveFixtures(page);
  await page.route("**/api/v1/tenants/example-team/overview", (route) =>
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        version: "",
        waiting: [],
        running: [],
        day: { tasks_created: 0, tasks_finished: 0, jobs: 0, tokens: 0, cost_usd: 0, limit_hits: 0 },
        lead: { specs: 0, clean: 0, edits: 0, revisits: 0, sent_back: 0 },
        ci: { repos: [], signals: [] },
      }),
    }),
  );
  await page.goto("/t/example-team/overview");
  await expect(page.getByRole("heading", { name: "Overview · example-team" })).toBeVisible();
  await expect(
    page.getByText("No work in example-team in the last 24 hours. example-solo: 9 runs."),
  ).toBeVisible();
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
  await expect(page.getByRole("link", { name: "pull request #12" })).toHaveAttribute(
    "href",
    "https://example.test/example/app/pull/12",
  );
  await expect(page.getByText("3 agent runs · $1.25 · 9 min")).toBeVisible();
  await expect(page.getByRole("heading", { name: "What Lead specified" })).toBeVisible();
  await expect(page.getByText("A health page.", { exact: true })).toBeVisible();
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
  await expect(page.getByText("*Morning digest*")).toHaveCount(0);
  await expect(page.getByText("Snapshot from")).toBeVisible();
  await expect(page.getByRole("link", { name: "example.test" })).toHaveAttribute(
    "href",
    "https://example.test/example/app/pull/12",
  );
  await expect(page.getByRole("listitem").filter({ hasText: "Needs you (2)" })).toBeVisible();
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
  await expect(page.getByText("subscription (API-price estimate)")).toBeVisible();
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
  await page.route("**/api/v1/overview", (route) =>
    route.fulfill({ contentType: "application/json", body: JSON.stringify({ version: "", tenants: [] }) }),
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

test("Memory shows facts, notes marked unverified, and a search", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/memory");
  await expect(page.getByRole("heading", { name: "Memory" })).toBeVisible();
  await expect(page.getByText("The owner reads Russian.")).toBeVisible();
  await expect(page.getByText("unverified")).toBeVisible();
  await page.getByLabel("Search earlier work").fill("health");
  await page.getByLabel("Search earlier work").press("Enter");
  await expect(page).toHaveURL(/q=health/);
  await expect(page.getByRole("heading", { name: "Results for “health”" })).toBeVisible();
  await expect(page.getByText("Shipped.")).toBeVisible();
  await page.getByRole("link", { name: "Memory", exact: true }).click();
  await expect(page.getByLabel("Search earlier work")).toHaveValue("");
  await expect(page.getByRole("heading", { name: "Results for “health”" })).toHaveCount(0);
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Rules lists cards per language with findings, and rules without a card", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/rules");
  await expect(page.getByRole("heading", { name: "Rules", exact: true })).toBeVisible();
  await expect(page.getByRole("rowheader", { name: "Go follows style.md" })).toBeVisible();
  await expect(page.getByText("in the last 30 days")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Rules without a card" })).toBeVisible();
  await expect(page.getByText("ci.failed")).toBeVisible();
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Environments shows what runs where, a waiting revision, and no button", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/environments");
  await expect(page.getByRole("heading", { name: "Environments", exact: true })).toBeVisible();
  const pilot = page.getByRole("row", { name: /^pilot/ });
  await expect(pilot.getByText("1b3d5e7")).toBeVisible();
  await expect(pilot.getByText("a person")).toBeVisible();
  await expect(pilot.getByRole("link", { name: "#7 Add CSV export" })).toBeVisible();
  await expect(pilot.getByText("· waits")).toBeVisible();
  await expect(page.getByRole("row", { name: /^prod/ }).getByText("nothing yet")).toBeVisible();
  await expect(page.getByText("production", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /promote|hold/i })).toHaveCount(0);
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Agents shows model, limits and the prompt as text", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/agents");
  await expect(page.getByRole("heading", { name: "lead", exact: true })).toBeVisible();
  await expect(page.getByText("claude: claude-opus-5-5")).toBeVisible();
  await expect(page.getByText("up to 20 min and 200,000 tokens a run")).toBeVisible();
  // A role with no pinned model says so, instead of showing nothing.
  await expect(page.getByText("model: the provider's default")).toBeVisible();
  await page.getByText("Prompt", { exact: true }).first().click();
  await expect(page.getByRole("heading", { name: "Lead", exact: true })).toBeVisible();
  await expect(page.getByText("Turn an idea into a spec.")).toBeVisible();
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Tools tells reads from decisions and who switched them off", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/tools");
  await expect(page.getByRole("heading", { name: "Tools", exact: true })).toBeVisible();
  await expect(page.getByRole("rowheader", { name: "approve" })).toBeVisible();
  await expect(page.getByText("takes a decision")).toBeVisible();
  await expect(page.getByRole("cell", { name: "example-solo" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "What each role reaches" })).toBeVisible();
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("Tenants shows how each tenant works and links to its repository once", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/tenants");
  await expect(page.getByRole("heading", { name: "example-solo" })).toBeVisible();
  await expect(page.getByText("merges itself")).toBeVisible();
  await expect(page.getByText("MCP door open")).toBeVisible();
  await expect(page.getByRole("link", { name: "open repository" })).toHaveAttribute(
    "href",
    "https://github.com/example/app",
  );
  await expectReadOnly(page, methods);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  await noOverflow(page);
});

test("every route of the contract is used by some screen", async ({ page }) => {
  const used = new Set<string>();
  await serveFixtures(page);
  page.on("request", (r) => {
    const p = new URL(r.url()).pathname;
    if (p.startsWith("/api/")) used.add(p);
  });
  const screens = [
    "overview",
    "tasks",
    "tasks/7",
    "chat?task=7",
    "activity",
    "decisions",
    "spend",
    "environments",
    "health",
    "memory?q=health",
    "rules",
    "agents",
    "tools",
    "tenants",
  ];
  for (const s of screens) {
    await page.goto(`/t/example-solo/${s}`);
    await page.waitForLoadState("networkidle");
  }
  const contract = readFileSync(new URL("../../schemas/readapi.yaml", import.meta.url), "utf8")
    .split("\n")
    .map((l) => /^ {2}(\/api\/v1\/\S+):$/.exec(l)?.[1])
    .filter((p): p is string => !!p);
  expect(contract.length).toBeGreaterThan(10);
  for (const route of contract) {
    const re = new RegExp(`^${route.replace(/\{[^}]+\}/g, "[^/]+")}$`);
    expect(
      [...used].some((u) => re.test(u)),
      `no screen uses ${route}`,
    ).toBe(true);
  }
});

test("Spend asks for the selected tenant unless all tenants is switched on", async ({ page }) => {
  await serveFixtures(page);
  const queries: string[] = [];
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/v1/spend") queries.push(new URL(r.url()).search);
  });
  await page.goto("/t/example-solo/spend");
  await expect(page.getByText("total, 7 days")).toBeVisible();
  await page.getByRole("switch", { name: "All tenants" }).click();
  await expect(page).toHaveURL(/all=true/);
  await expect.poll(() => queries.some((q) => q.includes("tenant=example-solo"))).toBe(true);
  await expect.poll(() => queries.some((q) => !q.includes("tenant="))).toBe(true);
});

test("times read in 24 hours with the zone named", async ({ page }) => {
  await serveFixtures(page);
  await page.goto("/t/example-solo/activity");
  await expect(page.getByText(/\b\d{2}:\d{2}\b/).first()).toBeVisible();
  await expect(page.locator("main")).not.toContainText(/\b(AM|PM)\b/);
});

test("Activity names a task once for its consecutive rows", async ({ page }) => {
  await serveFixtures(page);
  await page.goto("/t/example-solo/activity");
  await expect(page.getByRole("link", { name: "#7 Add a health page" })).toHaveCount(1);
  await expect(page.getByText("job 4 done")).toBeVisible();
});

test("Task says where it stands and how it ended", async ({ page }) => {
  await serveFixtures(page);
  await page.goto("/t/example-solo/tasks/7");
  await expect(page.getByRole("status")).toContainText("It is released after merging");
  await expect(page.getByText("Now:")).toBeVisible();
});

test("Task of a merged revision that waits for Promote reads as waiting, not released", async ({ page }) => {
  await serveFixtures(page);
  const seven = JSON.parse(
    readFileSync(new URL("./fixtures/tenants_example-solo_tasks_7.json", import.meta.url), "utf8"),
  );
  await page.route("**/api/v1/tenants/example-solo/tasks/7", (route) =>
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({ ...seven, task: { ...seven.task, state: "released", waits: "local" } }),
    }),
  );
  await page.goto("/t/example-solo/tasks/7");
  await expect(page.getByText("Now: merged, waits for Promote before local")).toBeVisible();
  await expect(page.getByText("Now: released")).toHaveCount(0);
});

test("Health lists what is not recorded in one line", async ({ page }) => {
  await serveFixtures(page);
  await page.goto("/t/example-solo/health");
  await expect(page.getByText("Not recorded yet: Code host: last contact.")).toBeVisible();
});
