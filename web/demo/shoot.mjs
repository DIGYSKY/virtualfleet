// Takes the pictures of the README again: `pnpm pictures`, with Chrome and cwebp installed.
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";
import { createServer } from "vite";

const pages = {
  summary: "/",
  instances: "/instances",
  app: "/apps/storefront",
  traffic: "/traffic/shop-in",
  catalog: "/catalog",
};
const web = fileURLToPath(new URL("..", import.meta.url));

/** The sheets of a folder of internal/catalog: only what the list shows. */
function sheets(folder, prefix = "") {
  const root = `${web}../internal/catalog/${folder}`;
  const names = readdirSync(root).filter((name) => existsSync(`${root}/${name}/app.yaml`));
  return names.map((name) => {
    const text = readFileSync(`${root}/${name}/app.yaml`, "utf8");
    const read = (key) => text.match(new RegExp(`^ *${key}: "?(.*?)"?$`, "m"))?.[1];
    const line = text.match(/^lines:\n\s+- (?:\{ )?name: "?([^",}\n]+)/m)?.[1];
    return {
      name: prefix + name,
      title: read("title"),
      summary: { en: read("en"), fr: read("fr") ?? read("en") },
      category: read("category"),
      license: read("license") ?? "",
      logo: read("logo"),
      community: prefix !== "",
      lines: [{ line, version: line }],
    };
  });
}
const catalog = [...sheets("apps"), ...sheets("community", "community/")];

const vite = await createServer({ root: web, server: { proxy: {} } });
await vite.listen();
const [address] = vite.resolvedUrls.local; // another port when the first one is taken
const browser = await chromium.launch({ channel: "chrome" });

async function shoot(locale, theme) {
  const out = `${web}../docs/pictures/${locale}`;
  mkdirSync(out, { recursive: true });
  const context = await browser.newContext({
    viewport: { width: 1360, height: 850 },
    deviceScaleFactor: 2,
    locale,
    timezoneId: "Europe/Paris",
    reducedMotion: "reduce",
  });
  context.setDefaultTimeout(15_000);
  await context.addInitScript(
    ([l, t, c]) => {
      window.sheets = c;
      localStorage.setItem("virtualfleet.locale", l);
      localStorage.setItem("virtualfleet.theme", t);
    },
    [locale, theme, catalog],
  );
  const page = await context.newPage();
  page.on("pageerror", (error) => console.error(`${locale} ${theme}: ${error.message}`));
  for (const [name, path] of Object.entries(pages)) {
    await page.goto(`${address}demo/index.html?page=${encodeURIComponent(path)}`);
    await page.locator("h1").first().waitFor();
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(800); // the lists and the charts
    const file = `${out}/${name}-${theme}`;
    await page.screenshot({ path: `${file}.png` });
    execFileSync("cwebp", ["-quiet", "-q", "88", `${file}.png`, "-o", `${file}.webp`]);
    rmSync(`${file}.png`);
  }
  await context.close();
}

try {
  // The first page makes Vite prepare the dependencies, once for all.
  const first = await browser.newPage();
  await first.goto(`${address}demo/index.html`);
  await first.locator("h1").first().waitFor({ timeout: 20_000 });
  await first.close();
  await Promise.all(["en", "fr"].flatMap((l) => ["light", "dark"].map((t) => shoot(l, t))));
} finally {
  await browser.close();
  await vite.close();
}
