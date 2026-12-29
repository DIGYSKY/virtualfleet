import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { startServer } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;

beforeEach(async () => {
  await page.viewport(1280, 1000);
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
});
afterEach(() => {
  root.unmount();
  document.body.innerHTML = "";
  server.stop();
});

function visit(address: string) {
  const container = document.createElement("div");
  container.id = "root";
  document.body.append(container);
  root = createRoot(container);
  const router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root.render(<App router={router} client={newQueryClient()} />);
}

const text = (words: string) => page.getByText(words, { exact: true });
const dotted = page.getByRole("link", { name: "Réglages (mise à jour disponible)" });
const update = "sudo apt update && sudo apt install --only-upgrade virtualfleet";
const install = "curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh";

test("finds a new version, and says how to install it", async () => {
  visit("/settings/updates");
  await expect.element(text("VirtualFleet est à jour")).toBeVisible();
  await expect.element(dotted).not.toBeInTheDocument();
  await accessible();

  server.found = { latest: "1.1.0", available: true };
  await page.getByRole("button", { name: "Vérifier maintenant" }).click();
  await expect.element(text("La version 1.1.0 est disponible")).toBeVisible();
  await expect.element(text(update)).toBeVisible();
  await expect
    .element(page.getByRole("link", { name: "Voir les nouveautés" }))
    .toHaveAttribute("href", "https://github.com/DIGYSKY/virtualfleet/releases/tag/v1.1.0");
  await expect.element(dotted).toBeVisible();
  await accessible();
});

test("stops looking every day", async () => {
  visit("/settings/updates");
  const daily = page.getByRole("checkbox", { name: "Chercher une mise à jour chaque jour" });
  await expect.element(daily).toBeChecked();
  await daily.click();
  await expect.element(text("Le réglage est enregistré")).toBeVisible();
  await expect.element(daily).not.toBeChecked();
  expect(server.changes).toEqual([{ check_updates: false }]);
});

test("tells what it does not know", async () => {
  server.updates = {
    version: "91280a2",
    commit: "91280a2",
    published: false,
    available: false,
    repository: false,
    automatic: true,
    error: "apt.virtualfleet.fr does not answer: no route to host",
  };
  visit("/settings/updates");
  await expect.element(text("Cette version ne peut pas être comparée")).toBeVisible();
  await expect.element(text(install)).toBeVisible();
  await expect.element(text("Impossible de chercher une mise à jour")).toBeVisible();
  await expect.element(text("91280a2, installée à la main")).toBeVisible();
  await expect.element(text("Jamais")).toBeVisible();
  await accessible();
});

test("shows the dot only to who can install", async () => {
  server.updates = { ...server.updates, latest: "1.1.0", available: true };
  server.actor = { kind: "account", name: "lea" };
  server.role = "viewer";
  visit("/settings/updates");
  await expect.element(text("La version 1.1.0 est disponible")).toBeVisible();
  await expect.element(dotted).not.toBeInTheDocument();
  await expect.element(page.getByRole("checkbox")).toBeDisabled();
});

// A version installed by hand may be newer than the last published one.
for (const [locale, words] of [
  [
    "fr",
    {
      byHand: "Cette version ne peut pas être comparée",
      risk: /Revenir à une version plus ancienne peut empêcher la base de données de s'ouvrir.*sauvegardez/,
      current: "VirtualFleet est à jour",
      late: "La version 1.1.0 est disponible",
    },
  ],
  [
    "en",
    {
      byHand: "This version cannot be compared",
      risk: /Going back to an older version can stop the database from opening.*back up/,
      current: "VirtualFleet is up to date",
      late: "Version 1.1.0 is available",
    },
  ],
] as const) {
  test(`warns before the command on a version installed by hand only (${locale})`, async () => {
    localStorage.setItem("virtualfleet.locale", locale);
    const published = server.updates;
    server.updates = { ...published, version: "91280a2", published: false, latest: "1.0.1" };
    visit("/settings/updates");
    await expect.element(text(words.byHand)).toBeVisible();
    const risk = page.getByText(words.risk);
    await expect.element(risk).toBeVisible();
    const command = text(install).element();
    expect(risk.element().compareDocumentPosition(command)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    await accessible();
    root.unmount();
    document.body.innerHTML = "";

    server.updates = published;
    visit("/settings/updates");
    await expect.element(text(words.current)).toBeVisible();
    await expect.element(page.getByText(words.risk)).not.toBeInTheDocument();
    await expect.element(text(install)).not.toBeInTheDocument();
    root.unmount();
    document.body.innerHTML = "";

    server.updates = { ...published, latest: "1.1.0", available: true };
    visit("/settings/updates");
    await expect.element(text(words.late)).toBeVisible();
    await expect.element(text(update)).toBeVisible();
    await expect.element(page.getByText(words.risk)).not.toBeInTheDocument();
  });
}
