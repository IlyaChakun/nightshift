import { readFileSync } from "node:fs";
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
  await expect(thread.getByRole("button", { name: "Approve", exact: true })).toBeVisible();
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

test("Chat adds a task without a sign-in, opens its thread and replies", async ({ page }) => {
  await serveFixtures(page);
  const sent = await serveDoor(page, (path) =>
    path.endsWith("/tasks") ? { status: 201, body: { task: 7 } } : { status: 204 },
  );
  await page.goto("/t/example-solo/chat");
  await expect(page.getByLabel(/token/i)).toHaveCount(0);
  await page.getByRole("textbox", { name: "New task for Lead" }).fill("Add a health page");
  await page.getByRole("button", { name: "Send to Lead" }).click();
  await expect(page).toHaveURL(/\/t\/example-solo\/chat\?task=7$/);
  await expect(page.getByRole("textbox", { name: "New task for Lead" })).toHaveValue("");
  const reply = page.getByRole("textbox", { name: "Reply to Lead" });
  await reply.fill("Yes, with the database");
  await page.getByRole("button", { name: "Reply" }).click();
  await expect(reply).toHaveValue("");
  await reply.fill("Two lines");
  await reply.press("Shift+Enter");
  await reply.pressSequentially("then send");
  await reply.press("Enter");
  await expect(reply).toHaveValue("");
  expect(sent.map((s) => `${s.method} ${s.path} ${JSON.stringify(s.body)}`)).toEqual([
    'POST /door/v1/tenants/example-solo/tasks {"text":"Add a health page"}',
    'POST /door/v1/tenants/example-solo/tasks/7/reply {"text":"Yes, with the database"}',
    'POST /door/v1/tenants/example-solo/tasks/7/reply {"text":"Two lines\\nthen send"}',
  ]);
});

test("a draft reply stays with its task when another task is opened", async ({ page }) => {
  await serveFixtures(page);
  const seven = JSON.parse(
    readFileSync(new URL("./fixtures/tenants_example-solo_chat_7.json", import.meta.url), "utf8"),
  );
  await page.route("**/api/v1/tenants/example-solo/chat/5", (route) => {
    const body = { ...seven, entries: [] };
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({ ...body, task: { ...body.task, id: 5, title: "Fix the footer" }, open: true }),
    });
  });
  // Task 5 is read first, so its thread comes from the cache, with no loading step in between.
  await page.goto("/t/example-solo/chat?task=5");
  await expect(page.getByRole("heading", { name: "#5 Fix the footer" })).toBeVisible();
  await page.getByRole("link", { name: "#7 Add a health page" }).click();
  await page.getByRole("textbox", { name: "Reply to Lead" }).fill("meant for seven");
  await page.getByRole("link", { name: "#5 Fix the footer" }).click();
  await expect(page.getByRole("heading", { name: "#5 Fix the footer" })).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Reply to Lead" })).toHaveValue("");
});

test("a merged task that waits for Promote says so, not that it is finished", async ({ page }) => {
  await serveFixtures(page);
  const seven = JSON.parse(
    readFileSync(new URL("./fixtures/tenants_example-solo_chat_7.json", import.meta.url), "utf8"),
  );
  await page.route("**/api/v1/tenants/example-solo/chat/7", (route) =>
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        ...seven,
        task: { ...seven.task, state: "released", waits: "local" },
        open: false,
      }),
    }),
  );
  await page.goto("/t/example-solo/chat?task=7");
  await expect(page.getByText(/waits for Promote or Hold before local/)).toBeVisible();
  await expect(page.getByText(/This task is finished/)).toHaveCount(0);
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
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({ write: false, threads: [], messages: [] }),
    }),
  );
  await page.goto("/t/example-solo/chat");
  await expect(page.getByText("Writing is off for example-solo")).toBeVisible();
  await expect(page.locator("form, textarea")).toHaveCount(0);
});

/** A thread whose last card waits with the given buttons. */
function threadWith(buttons: string[], production = false) {
  const label = (a: string) => (a === "cancel_task" ? "Cancel" : a[0]?.toUpperCase() + a.slice(1));
  return {
    task: {
      id: 7,
      title: "Add a health page",
      state: "spec",
      repo: "example/app",
      updated: "2026-12-01T10:00:00Z",
    },
    open: true,
    write: true,
    entries: [
      {
        at: "2026-12-01T11:00:00Z",
        who: "lead",
        text: "Decision needed",
        key: "c2",
        card: {
          kind: "decision_needed",
          version: 4,
          buttons: buttons.map((a) => ({ action: a, label: label(a) })),
          waiting: true,
          decided: false,
          production,
        },
      },
    ],
  };
}

for (const c of [
  { buttons: ["approve", "edit", "reject"], press: "Approve" },
  { buttons: ["approve", "edit", "reject"], press: "Edit", note: "Check the database too" },
  { buttons: ["approve", "edit", "reject"], press: "Reject", note: "" },
  { buttons: ["continue", "revisit", "cancel_task"], press: "Continue" },
  { buttons: ["continue", "revisit", "cancel_task"], press: "Revisit", note: "Split it in two" },
  { buttons: ["continue", "revisit", "cancel_task"], press: "Cancel" },
  { buttons: ["promote", "hold"], press: "Promote" },
  { buttons: ["promote", "hold"], press: "Hold" },
]) {
  test(`a card's ${c.press} button reaches the door with the card's version`, async ({ page }) => {
    await serveFixtures(page);
    await page.route("**/api/v1/tenants/example-solo/chat/7", (route) =>
      route.fulfill({ contentType: "application/json", body: JSON.stringify(threadWith(c.buttons)) }),
    );
    const sent = await serveDoor(page, () => ({ status: 204 }));
    await page.goto("/t/example-solo/chat?task=7");
    await page.getByRole("button", { name: c.press, exact: true }).click();
    if (c.note !== undefined) {
      const field = page.getByRole("textbox", { name: `${c.press}: note for Lead` });
      await field.fill(c.note);
      await page.getByRole("button", { name: `Send ${c.press}` }).click();
      await expect(field).toHaveCount(0);
    }
    await expect.poll(() => sent.length).toBe(1);
    const action = c.buttons.find(
      (a) => (a === "cancel_task" ? "Cancel" : a[0]?.toUpperCase() + a.slice(1)) === c.press,
    );
    expect(sent[0]).toEqual({
      method: "POST",
      path: "/door/v1/tenants/example-solo/tasks/7/decide",
      body: { action, card: 4, note: c.note ?? "" },
    });
  });
}

test("Edit needs a note before it is sent", async ({ page }) => {
  await serveFixtures(page);
  await serveDoor(page, () => ({ status: 204 }));
  await page.goto("/t/example-solo/chat?task=7");
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(page.getByRole("button", { name: "Send Edit" })).toBeDisabled();
});

test("a click on a replaced card shows the door's reason", async ({ page }) => {
  await serveFixtures(page);
  await serveDoor(page, () => ({
    status: 409,
    body: { detail: "task 7 waits on card 3, not 2; read the inbox again" },
  }));
  await page.goto("/t/example-solo/chat?task=7");
  await page.getByRole("button", { name: "Approve", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText(/read the inbox again/);
});

test("a production promotion card has no buttons and says where it is answered", async ({ page }) => {
  await serveFixtures(page);
  await page.route("**/api/v1/tenants/example-solo/chat/7", (route) =>
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify(threadWith(["promote", "hold"], true)),
    }),
  );
  await page.goto("/t/example-solo/chat?task=7");
  await expect(page.getByText(/promoted only from chat/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Promote" })).toHaveCount(0);
});

test("the channel shows the tenant's own messages", async ({ page }) => {
  await serveFixtures(page);
  await page.goto("/t/example-solo/chat");
  const own = page.getByRole("region", { name: "From Nightshift" });
  await expect(own.getByText("Morning digest")).toBeVisible();
});

test("a notification comes when more cards wait in the same tenant, not when the tenant changes", async ({
  page,
}) => {
  await page.addInitScript(() => {
    const shown: string[] = [];
    (window as unknown as { shown: string[] }).shown = shown;
    class Fake {
      static permission = "granted";
      static requestPermission = async () => "granted";
      constructor(title: string) {
        shown.push(title);
      }
    }
    (window as unknown as { Notification: unknown }).Notification = Fake;
  });
  await serveFixtures(page);
  let waiting = 0;
  const channel = (t: string) =>
    page.route(`**/api/v1/tenants/${t}/chat`, (route) =>
      route.fulfill({
        contentType: "application/json",
        body: JSON.stringify({
          write: false,
          messages: [],
          threads: Array.from({ length: t === "example-team" ? 2 : waiting }, (_, i) => ({
            task: {
              id: i + 1,
              title: `T${i}`,
              state: "spec",
              repo: "example/app",
              updated: "2026-12-01T10:00:00Z",
            },
            last: "2026-12-01T10:00:00Z",
            waiting: true,
          })),
        }),
      }),
    );
  await channel("example-solo");
  await channel("example-team");
  await page.goto("/t/example-solo/chat");
  await expect(page.getByText("No tasks yet.")).toBeVisible();
  waiting = 1;
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { shown: string[] }).shown.length), {
      timeout: 12_000,
    })
    .toBe(1);
  await page.evaluate(() => {
    history.pushState({}, "", "/t/example-team/chat");
    dispatchEvent(new PopStateEvent("popstate"));
  });
  await expect(page.getByRole("heading", { name: "Chat · example-team" })).toBeVisible();
  await page.waitForTimeout(500);
  expect(await page.evaluate(() => (window as unknown as { shown: string[] }).shown.length)).toBe(1);
});
