import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, type Page } from "@playwright/test";

const dir = join(dirname(fileURLToPath(import.meta.url)), "fixtures");

/** Answers every /api call from the fixtures the Go tests write, and notes each request's method. */
export async function serveFixtures(page: Page): Promise<string[]> {
  const methods: string[] = [];
  await page.route("**/api/**", (route) => {
    const req = route.request();
    methods.push(req.method());
    const url = new URL(req.url());
    let path = url.pathname.replace("/api/v1/", "").replaceAll("/", "_");
    if (path.endsWith("_search")) path += `_${url.searchParams.get("q")}`; // search fixtures are named by query
    return route.fulfill({
      contentType: "application/json",
      body: readFileSync(join(dir, `${path}.json`), "utf8"),
    });
  });
  return methods;
}

/** The checks every screen shares: GET only, no form, no raw JSON on the page. */
export async function expectReadOnly(page: Page, methods: string[]) {
  expect(methods.length).toBeGreaterThan(0);
  expect(new Set(methods)).toEqual(new Set(["GET"]));
  await expect(page.locator("form, input[type=submit], textarea")).toHaveCount(0);
  const text = (await page.locator("main").textContent()) ?? "";
  expect(text).not.toMatch(/[{[]\s*"/);
}
