import { expect, Page } from "@playwright/test";

// signIn takes the demo node's own route: a real form post, a real session cookie (D1, MON-AX-5).
export async function signIn(page: Page, name = "admin", password = "admin") {
  await page.goto("/login");
  await page.getByLabel("Name").fill(name);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).not.toHaveURL(/\/login$/);
}

// A polled region of the overview page: one of the five that htmx refreshes every two seconds
// (MON-OV-11). Its text is what "the page is still live" looks like from the outside.
export const metrics = (page: Page) => page.locator("#overview-metrics-live");
