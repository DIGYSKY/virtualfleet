import { storybookTest } from "@storybook/addon-vitest/vitest-plugin";
import { playwright } from "@vitest/browser-playwright";
import { defineConfig } from "vitest/config";

// Chromium unless BROWSER names another: "make web-browsers" runs them all.
const browser = (process.env.BROWSER ?? "chromium") as "chromium" | "firefox" | "webkit";

// Every story runs twice, so that contrasts are checked in both themes.
const stories = (theme: "light" | "dark") => ({
  extends: "./vite.config.ts",
  plugins: [storybookTest({ configDir: ".storybook" })],
  test: {
    name: `stories-${theme}`,
    env: { VITE_STORY_THEME: theme },
    browser: {
      enabled: true,
      headless: true,
      provider: playwright(),
      instances: [{ browser }],
    },
  },
});

// The whole application, against a server simulated in the page.
const app = {
  extends: "./vite.config.ts",
  test: {
    name: "app",
    include: ["src/**/*.test.{ts,tsx}"],
    testTimeout: browser === "firefox" ? 40000 : 8000, // it types slowly
    browser: {
      enabled: true,
      headless: true,
      provider: playwright(),
      instances: [{ browser }],
      viewport: { width: 1280, height: 900 },
    },
  },
};

export default defineConfig({
  test: { projects: [stories("light"), stories("dark"), app] },
});
