// The journeys against a real server: test/e2e/run starts it, then this.
import { defineConfig } from "playwright/test";

export default defineConfig({
  testDir: ".",
  outputDir: "../../bin/e2e",
  // One server and one account: the journeys follow each other.
  workers: 1,
  forbidOnly: !!process.env.CI,
  timeout: 5 * 60_000,
  globalTimeout: 12 * 60_000,
  expect: { timeout: 30_000 },
  reporter: [["list"]],
  use: {
    baseURL: process.env.VF_URL,
    ignoreHTTPSErrors: true, // the certificate of the server is its own
    viewport: { width: 1280, height: 900 },
    actionTimeout: 30_000,
    trace: "off",
  },
});
