import { defineConfig, devices } from "@playwright/test";

// KAMmon's client-side behaviour, run against the demo node: a fake KAM with generated traffic,
// a fixed set of scripts and the two demo users (MONO-14). Nothing here touches a real radio.
export default defineConfig({
  testDir: "./tests",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? "github" : "list",
  use: {
    // The browser's language decides KAMmon's, unless a test picks one: en-US keeps the copy
    // these assertions read (D73).
    baseURL: "http://127.0.0.1:8080",
    locale: "en-US",
    trace: "on-first-retry",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "go run ./cmd/kammon -demo",
    cwd: "../kammon",
    url: "http://127.0.0.1:8080/login",
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
  },
});
