import { expect, test } from "@playwright/test";
import { signIn } from "./helpers";

// MON-AU-13, 14: typing in the editor marks the script unsaved, a timeout above 5000 ms says it
// blocks the other scripts, and a save that KAM accepts clears the note. None of that is visible
// to a Go test: it is editor.js reading the form it was served.
test("the editor warns about unsaved changes and a long timeout", async ({ page }) => {
  await signIn(page);
  await page.goto("/automations?script=echo");

  const source = page.locator("#script-source");
  await expect(source).toHaveValue(/on_group_text/);
  const note = page.locator("#unsaved-note");
  await expect(note).toBeHidden();

  await source.fill('def on_group_text(message):\n    reply(message["channel"], "pong")\n# edited\n');
  await expect(note).toBeVisible();

  const timeout = page.locator("#script-timeout");
  await expect(page.locator("#timeout-note")).toBeHidden();
  await timeout.fill("6000");
  await expect(page.locator("#timeout-note")).toBeVisible();

  await timeout.fill("500");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.locator("#console")).toContainText("Saved revision");
  await expect(note).toBeHidden();
});
