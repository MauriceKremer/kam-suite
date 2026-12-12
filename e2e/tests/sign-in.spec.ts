import { expect, test } from "@playwright/test";
import { signIn } from "./helpers";

// MON-AX-5: a wrong password keeps the visitor on the login page with one line, and the right one
// opens the monitor.
test("a wrong password is refused and the right one signs in", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Name").fill("admin");
  await page.getByLabel("Password").fill("wrong");
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page.getByRole("alert")).toHaveText("Wrong name or password.");
  await expect(page).toHaveURL(/\/login$/);

  await signIn(page);
  await expect(page.locator("#overview-metrics-live")).toBeVisible();
  await expect(page.getByRole("link", { name: "Automations" })).toBeVisible();
});

// MON-AX-11, D34: the server decides access, and a viewer asking for an administrator page gets
// the 403 page instead of its content (the route is not even served to them).
test("a viewer is sent the administrator page instead of the automations editor", async ({ page }) => {
  await signIn(page, "viewer", "viewer");
  await page.goto("/automations");

  await expect(page.getByText("This page is for the administrator.")).toBeVisible();
  await expect(page.locator("#script-editor")).toHaveCount(0);
});
