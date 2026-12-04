import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, test } from "@playwright/test";
import { serveFixtures } from "./fixtures";

const phone = { width: 390, height: 800 };

type Sent = { method: string; path: string; body: unknown };

/** Answers /door/ calls with the given status per path suffix, and notes each request. */
async function serveDoor(
  page: Page,
  answer: (path: string, n: number) => { status: number; body?: unknown },
) {
  const sent: Sent[] = [];
  await page.route("**/door/**", (route) => {
    const req = route.request();
    const path = new URL(req.url()).pathname;
    sent.push({ method: req.method(), path, body: req.postDataJSON() });
    const a = answer(path, sent.filter((s) => s.path === path).length);
    return route.fulfill({
      status: a.status,
      contentType: a.status >= 400 ? "application/problem+json" : "application/json",
      body: a.body === undefined ? "" : JSON.stringify(a.body),
    });
  });
  return sent;
}

test("Chat shows a tenant's tasks as threads and a task's conversation", async ({ page }) => {
  const methods = await serveFixtures(page);
  await page.goto("/t/example-solo/chat?task=7");
  await expect(page.getByRole("heading", { name: "Chat · example-solo" })).toBeVisible();
  await expect(page).toHaveTitle("Chat · example-solo · Nightshift");
  const threads = page.getByRole("region", { name: "Tasks" });
  await expect(threads.getByRole("link", { name: "#7 Add a health page" })).toBeVisible();
  await expect(threads.getByText("waits for you")).toHaveCount(1);
  const thread = page.getByRole("region", { name: "#7 Add a health page" });
  await expect(thread.getByText("Should /health check the database?")).toBeVisible();
  await expect(thread.getByText("via chat")).toBeVisible();
  await expect(thread.getByText(/Approve, Edit, Reject: answer it in chat/)).toBeVisible();
  const link = thread.getByRole("link", { name: "example.test" });
  await expect(link).toHaveAttribute("target", "_blank");
  await expect(page.getByRole("form", { name: "Reply to Lead" })).toBeVisible();
  await expect(page.getByRole("form", { name: "New task for Lead" })).toBeVisible();
  expect(new Set(methods)).toEqual(new Set(["GET"]));
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.setViewportSize(phone);
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
  expect(wide, "the page scrolls sideways").toBe(false);
});

test("Chat asks for the door token, keeps the text, then adds the task and opens its thread", async ({
  page,
}) => {
  await serveFixtures(page);
  let signedIn = false;
  const sent = await serveDoor(page, (path) => {
    if (path === "/door/v1/session") {
      signedIn = true;
      return { status: 204 };
    }
    if (!signedIn) return { status: 401, body: { detail: "sign in with the door token" } };
    if (path.endsWith("/tasks")) return { status: 201, body: { task: 7 } };
    return { status: 204 };
  });
  await page.goto("/t/example-solo/chat");
  await page.getByRole("textbox", { name: "New task for Lead" }).fill("Add a health page");
  await page.getByRole("button", { name: "Send to Lead" }).click();
  await page.getByLabel("Door token").fill("door-token-from-secrets");
  await expect(page.getByRole("alert")).toHaveText("Sign in above, then send it again.");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByLabel("Door token")).toHaveCount(0);
  await expect(page.getByRole("textbox", { name: "New task for Lead" })).toHaveValue("Add a health page");
  await page.getByRole("button", { name: "Send to Lead" }).click();
  await expect(page).toHaveURL(/\/t\/example-solo\/chat\?task=7$/);
  await page.getByRole("textbox", { name: "Reply to Lead" }).fill("Yes, with the database");
  await page.getByRole("button", { name: "Reply" }).click();
  await expect(page.getByRole("textbox", { name: "Reply to Lead" })).toHaveValue("");
  expect(sent.map((s) => `${s.method} ${s.path} ${JSON.stringify(s.body)}`)).toEqual([
    'POST /door/v1/tenants/example-solo/tasks {"text":"Add a health page"}',
    'POST /door/v1/session {"token":"door-token-from-secrets"}',
    'POST /door/v1/tenants/example-solo/tasks {"text":"Add a health page"}',
    'POST /door/v1/tenants/example-solo/tasks/7/reply {"text":"Yes, with the database"}',
  ]);
});

test("Chat shows why the door refused a reply", async ({ page }) => {
  await serveFixtures(page);
  await serveDoor(page, () => ({
    status: 409,
    body: { detail: "task 7 is in released and reads no more messages; add a new task instead" },
  }));
  await page.goto("/t/example-solo/chat?task=7");
  await page.getByRole("textbox", { name: "Reply to Lead" }).fill("one more thing");
  await page.getByRole("button", { name: "Reply" }).click();
  await expect(page.getByRole("alert")).toHaveText(/reads no more messages/);
  await expect(page.getByRole("textbox", { name: "Reply to Lead" })).toHaveValue("one more thing");
});

test("Chat has no composer for a tenant that does not let the browser write", async ({ page }) => {
  await serveFixtures(page);
  await page.route("**/api/v1/tenants/example-solo/chat", (route) =>
    route.fulfill({ contentType: "application/json", body: JSON.stringify({ write: false, threads: [] }) }),
  );
  await page.goto("/t/example-solo/chat");
  await expect(page.getByText("Writing is off for example-solo")).toBeVisible();
  await expect(page.locator("form, textarea")).toHaveCount(0);
});
