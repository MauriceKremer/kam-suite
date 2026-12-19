import { expect, test } from "@playwright/test";
import { metrics, signIn } from "./helpers";

// MON-OV-11: the pause control stops the automatic rounds so rows can be read, and resuming
// refreshes at once instead of waiting for the next tick. The region's own text is the evidence:
// a paused page keeps the same numbers, a resumed one moves on.
test("pause holds the live regions still and resume catches them up", async ({ page }) => {
  await signIn(page);
  const strip = metrics(page);
  await expect(strip).toBeVisible();

  const pause = page.locator("#pause");
  await expect(pause).toHaveAttribute("aria-pressed", "false");
  await expect(pause).toContainText("Pause");

  const before = await strip.innerText();
  await pause.click();
  await expect(pause).toHaveAttribute("aria-pressed", "true");
  await expect(pause).toContainText("Resume");
  await expect(pause).toHaveAttribute("title", "Live refresh is paused; click to resume");

  // Well past two polling rounds: the generated traffic would have changed the numbers.
  await page.waitForTimeout(5000);
  expect(await strip.innerText()).toBe(before);

  await pause.click();
  await expect(pause).toHaveAttribute("aria-pressed", "false");
  await expect
    .poll(async () => strip.innerText(), { timeout: 10_000, message: "the strip refreshes again" })
    .not.toBe(before);
});
