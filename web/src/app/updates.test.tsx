import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { page as ownPage } from "@/lib/page";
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
  vi.restoreAllMocks();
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
    installable: false,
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

const start = page.getByRole("button", { name: "Mettre à jour" });
const submit = page.getByRole("button", { name: "Installer la version 1.1.0" });
const password = page.getByLabelText("Mot de passe", { exact: true });
const code = page.getByLabelText("Code à usage unique, ou code de secours");

/** An administrator, in front of a new version. */
function late() {
  server.actor = { kind: "account", name: "camille" };
  server.updates = { ...server.updates, latest: "1.1.0", available: true };
  return vi.spyOn(ownPage, "reload").mockImplementation(() => {});
}

test("installs a new version, with the password and a code", async () => {
  const reload = late();
  server.totp = true;
  visit("/settings/updates");
  await expect.element(text(update)).toBeVisible();
  await start.click();
  await expect.element(text("VirtualFleet passe de la version 1.0.1 à la version 1.1.0.")).toBeVisible();
  await expect.element(password).toHaveFocus();
  await expect
    .element(page.getByRole("dialog").getByRole("link", { name: "Voir les nouveautés" }))
    .toHaveAttribute("href", "https://github.com/DIGYSKY/virtualfleet/releases/tag/v1.1.0");
  await accessible();
  await submit.click();
  await expect.element(text("Saisissez le mot de passe.")).toBeVisible();
  await expect.element(password).toHaveFocus();
  expect(server.requests.filter((r) => !r.includes("dry_run"))).toEqual([]);

  await password.fill("wrong");
  await code.fill("000000");
  await submit.click();
  await expect.element(text("Ce n'est pas le mot de passe actuel.")).toBeVisible();
  await password.fill(server.password);
  await submit.click();
  await expect.element(text("Ce code est faux, ou a déjà servi.")).toBeVisible();
  await code.fill("123456");
  await userEvent.keyboard("{Enter}");

  await expect.element(text("Téléchargement de la version 1.1.0")).toBeVisible();
  await expect.element(start).not.toBeInTheDocument();
  await accessible();
  const { attempt } = server.updates;
  if (!attempt) throw new Error("nothing began");
  attempt.phase = "installing";
  await expect.element(text("Installation de la version 1.1.0")).toBeVisible();
  server.down = true;
  await expect
    .element(text("Le serveur ne répond pas pour le moment, c'est normal pendant une mise à jour."))
    .toBeVisible();
  expect(reload).not.toHaveBeenCalled();

  server.down = false;
  server.updates = {
    ...server.updates,
    version: "v1.1.0",
    available: false,
    attempt: { ...attempt, phase: "done" },
  };
  await expect.element(text("La version 1.1.0 est installée")).toBeVisible();
  await expect.element(text("VirtualFleet est à jour")).toBeVisible();
  await vi.waitFor(() => expect(reload).toHaveBeenCalledOnce());
  await accessible();
}, 30_000);

test("says what keeps the update from beginning, until nothing does", async () => {
  late();
  server.working = "backup";
  visit("/settings/updates");
  await start.click();
  await expect.element(text("Une sauvegarde est en cours. Attendez qu'elle se termine.")).toBeVisible();
  await expect.element(submit).toBeDisabled();
  server.working = "";
  await expect.element(submit, { timeout: 8000 }).toBeEnabled();
}, 20_000);

test("offers the button to an administrator with an account only", async () => {
  late();
  server.role = "operator";
  visit("/settings/updates");
  await expect.element(text(update)).toBeVisible();
  await expect.element(start).not.toBeInTheDocument();
  root.unmount();
  document.body.innerHTML = "";

  server.role = "admin";
  server.actor = { kind: "admin_token" };
  visit("/settings/updates");
  await expect.element(start).toBeDisabled();
  await start.click({ force: true });
  await expect.element(page.getByRole("dialog").getByText(/^Connectez-vous avec un compte/)).toBeVisible();
  await expect.element(submit).not.toBeInTheDocument();
  root.unmount();
  document.body.innerHTML = "";

  server.actor = { kind: "account", name: "camille" };
  server.updates = { ...server.updates, installable: false };
  visit("/settings/updates");
  await expect.element(text("Sur le serveur :")).toBeVisible();
  await expect.element(start).not.toBeInTheDocument();
});

for (const [phase, cause, title, hint] of [
  ["failed", "download", "La version 1.1.0 n'a pas été installée", /ne porte pas la bonne signature/],
  ["returned", "silent", "Retour à la version 1.0.1", /n'a pas répondu à temps/],
  ["broken", "interrupted", "La mise à jour s'est arrêtée avant la fin", /VirtualFleet a besoin de vous/],
] as const) {
  test(`explains an update that did not work: ${phase}`, async () => {
    late();
    server.updates.attempt = {
      from: "1.0.1",
      to: "1.1.0",
      phase,
      cause,
      message: "E: no route to host",
      started_at: "2026-12-29T10:00:00Z",
    };
    visit("/settings/updates");
    await expect.element(text(title)).toBeVisible();
    await expect.element(page.getByText(hint)).toBeVisible();
    await expect.element(page.getByText(/E: no route to host/)).toBeVisible();
    await expect.element(start).toBeVisible(); // to try again
    await accessible();
  });
}

test("follows the update on every page, and offers the new interface", async () => {
  const reload = late();
  const began = "2026-12-29T10:00:00Z";
  server.updates.attempt = { from: "1.0.1", to: "1.1.0", phase: "installing", started_at: began };
  visit("/instances");
  await expect.element(text("Installation de la version 1.1.0")).toBeVisible();
  server.updates = { ...server.updates, version: "v1.1.0", available: false, attempt: undefined };
  await expect.element(text("VirtualFleet est passé à la version 1.1.0")).toBeVisible();
  expect(reload).not.toHaveBeenCalled(); // someone may be writing
  await page.getByRole("button", { name: "Recharger la page" }).click();
  expect(reload).toHaveBeenCalledOnce();
}, 20_000);
