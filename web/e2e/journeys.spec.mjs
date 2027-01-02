// The essential journeys, in a browser, against a real Docker and a real libvirt. What
// the screens do in each case is tried by src/**/*.test.tsx, without a server: here,
// only that the interface and the server go together.
import { expect, test } from "playwright/test";

const { VF_URL, VF_CODE, VF_PREFIX, VF_BACKUPS, VF_VMS } = process.env;
const container = `${VF_PREFIX}-web`;
const vm = `${VF_PREFIX}-vm`;
const project = `${VF_PREFIX}-app`;
const saved = `${VF_PREFIX}-data`;
const destination = `${VF_PREFIX}-disk`;
const restored = `${VF_PREFIX}-back`;
const database = `${VF_PREFIX}-db`;
const shared = `${VF_PREFIX}-sql`;
const account = { name: "essai", password: "un long mot de passe d'essai" };

/** @type {import("playwright/test").Page} */
let page;

const button = (name, within = page) => within.getByRole("button", { name, exact: true });
const dialog = () => page.locator("[role=dialog], [role=alertdialog]").last();
const field = (name, within = dialog()) => within.getByRole("textbox", { name, exact: true });
const heading = (name) => page.getByRole("heading", { name, exact: true });

test.beforeAll(async ({ browser }) => {
  const context = await browser.newContext({
    baseURL: VF_URL,
    ignoreHTTPSErrors: true,
    locale: "fr-FR",
    viewport: { width: 1280, height: 900 },
  });
  page = await context.newPage();
});

// biome-ignore lint/correctness/noEmptyPattern: Playwright reads the fixtures in it
test.afterEach(async ({}, info) => {
  // The CI keeps no file: what was on screen goes to the log.
  if (info.status !== info.expectedStatus) {
    console.log(page.url());
    console.log(await page.locator("body").ariaSnapshot());
  }
});

test("creates the first account", async () => {
  await page.goto("/");
  await field("Code d'installation", page).fill(VF_CODE);
  await field("Nom du compte", page).fill(account.name);
  await field("Mot de passe, 12 caractères ou plus", page).fill(account.password);
  await button("Créer le compte").click();
  await button("Plus tard").click();
  await button("Voir le nœud").click();
  await expect(page.getByRole("region", { name: "Instances", exact: true })).toBeVisible();
});

/** Deleting is in the menu of the page. */
async function askToDelete() {
  await button("Autres actions").click();
  await page.getByRole("menuitem", { name: "Supprimer", exact: true }).click();
}

/** Leaves the page of the new container open, once it runs. */
async function createContainer(name) {
  await page.goto("/instances");
  await button("Créer", page.getByRole("banner")).click();
  await page.getByRole("menuitem", { name: /^Conteneur/ }).click();
  await field("Nom").fill(name);
  const image = dialog().getByRole("combobox", { name: "Image", exact: true });
  await image.fill("nginx:alpine");
  await image.press("Tab");
  await button("Créer le conteneur", dialog()).click();
  // The image is downloaded first.
  await expect(heading(name)).toBeVisible({ timeout: 120_000 });
  await expect(button("Arrêter")).toBeVisible();
}

test("creates a container, opens it and deletes it", async () => {
  await createContainer(container);
  await askToDelete();
  await field(`Pour confirmer, saisissez « ${container} »`).fill(container);
  await button("Supprimer", dialog()).click();
  await expect(page.getByText(`${container} est supprimée`, { exact: true })).toBeVisible();
});

test("creates a VM and opens its console", async () => {
  test.skip(VF_VMS === "no", "this machine has no libvirt");
  await page.goto("/instances");
  await button("Créer", page.getByRole("banner")).click();
  await page.getByRole("menuitem", { name: /^Machine virtuelle/ }).click();
  await field("Nom").fill(vm);
  await button("XS", dialog()).click();
  await button("Créer la VM", dialog()).click();
  // The image is downloaded if the machine has not got it yet.
  await expect(heading(vm)).toBeVisible({ timeout: 240_000 });
  await page.getByRole("link", { name: "Console", exact: true }).click();
  await expect(page.getByText("Connectée", { exact: true })).toBeVisible({ timeout: 60_000 });
  await askToDelete();
  await field(`Pour confirmer, saisissez « ${vm} »`).fill(vm);
  await button("Supprimer", dialog()).click();
  await expect(page.getByText(`${vm} est supprimée`, { exact: true })).toBeVisible({ timeout: 60_000 });
});

test("installs an app of the catalog", async () => {
  await page.goto("/catalog");
  await page.getByRole("button", { name: /^Valkey/ }).click();
  await field("Nom du nouveau projet").fill(project);
  await field("Nom").fill(project);
  await button("Installer", dialog()).click();
  // The summary has a title "En ligne" too, even while nothing is: only the version tells.
  await expect(page.getByRole("row", { name: /version 1 En ligne\b/ })).toBeVisible({ timeout: 120_000 });
});

test("gives a database a user of its own", async () => {
  await page.goto(`/projects/${project}`);
  await button("Installer une application").first().click();
  await dialog()
    .getByRole("button", { name: /^PostgreSQL / })
    .click();
  await field("Nom").fill(shared);
  await button("Installer", dialog()).click();
  await expect(page.getByRole("row", { name: /version 1 En ligne\b/ })).toBeVisible({ timeout: 180_000 });

  await page.goto(`/apps/${shared}?view=users`);
  await button("Ajouter un rôle").click();
  await field("Nom").fill("lecteurs");
  await button("Ajouter un rôle", dialog()).click();
  await expect(page.getByRole("row", { name: /^lecteurs Lecture Personne/ })).toBeVisible();
  await button("Ajouter un utilisateur").click();
  await field("Nom").fill("lea");
  await dialog().getByRole("checkbox", { name: "lecteurs" }).click();
  await button("Ajouter un utilisateur", dialog()).click();
  await expect(page.getByRole("row", { name: /^lea Par ses rôles : lecteurs/ })).toBeVisible();

  await button("Actions de lea").click();
  await page.getByRole("menuitem", { name: "Voir le mot de passe", exact: true }).click();
  await expect(dialog().getByText(/^[A-Z2-7]{26}$/)).toBeVisible();
  await page.goto(`/apps/${shared}?view=users`);
  await button("Actions de lea").click();
  await page.getByRole("menuitem", { name: "Supprimer", exact: true }).click();
  await button("Supprimer", dialog()).click();
  await expect(page.getByText("lea est supprimé", { exact: true })).toBeVisible();
});

test("backs a container up and restores it beside", async () => {
  await page.goto("/backups?view=destinations");
  await button("Ajouter une destination").first().click();
  await field("Nom").fill(destination);
  await field("Dossier du nœud").fill(VF_BACKUPS);
  await button("Ajouter la destination", dialog()).click();
  await expect(page.getByText(`La destination ${destination} est prête`, { exact: true })).toBeVisible();
  await createContainer(saved);
  await page.goto(`/instances/${saved}?view=backups`);
  await button("Sauvegarder").first().click();
  await button("Sauvegarder", dialog()).click();
  const backups = page.getByRole("region", { name: "Sauvegardes", exact: true }).first();
  await expect(backups.getByRole("cell", { name: /^Réussie/ })).toBeVisible({ timeout: 120_000 });

  await page.getByRole("button", { name: /^Restaurer la sauvegarde/ }).click();
  await field("Nom de la nouvelle instance").fill(restored);
  await button("Restaurer", dialog()).click();
  await expect(heading(restored)).toBeVisible({ timeout: 120_000 });
  await expect(button("Arrêter")).toBeVisible();
});

test("exports a database, then loads only that, and puts one file back", async () => {
  // Made without the interface: only the databases of the catalog are exported at once.
  const made = await page.evaluate(
    async (body) => {
      const answer = await fetch("/api/v1/instances", { method: "POST", body: JSON.stringify(body) });
      return answer.status;
    },
    {
      name: database,
      type: "ctr",
      image: "postgres:18-alpine",
      env: { POSTGRES_HOST_AUTH_METHOD: "trust" },
      volumes: [{ source: `${database}-data`, target: "/var/lib/postgresql" }],
    },
  );
  expect(made).toBe(202);
  await page.goto(`/instances/${database}?view=backups`);
  // On the machine of the server, the browser drops its requests when Docker adds a network
  // card (ERR_NETWORK_CHANGED): a container that has just started does that.
  await expect(async () => {
    await button("Exporter avant chaque sauvegarde").click({ timeout: 60_000 });
    await expect(
      page.getByText(`${database} : la prochaine sauvegarde aura un export`, { exact: true }),
    ).toBeVisible({ timeout: 10_000 });
  }).toPass({ timeout: 120_000 });

  await button("Sauvegarder").first().click();
  await button("Sauvegarder", dialog()).click();
  const backups = page.getByRole("region", { name: "Sauvegardes", exact: true }).first();
  await expect(backups.getByRole("cell", { name: /^Réussie/ })).toBeVisible({ timeout: 120_000 });
  await page.getByRole("button", { name: /^Restaurer la sauvegarde/ }).click();
  await dialog().getByText("Seulement la base de données", { exact: true }).click();
  await button("Remplacer la base", dialog()).click();
  await expect(page.getByText(/est restaurée/).first()).toBeVisible({ timeout: 120_000 });

  await page.goto(`/instances/${database}?view=backups`); // the messages go away too
  await page
    .getByRole("button", { name: /^Actions pour la sauvegarde/ })
    .last()
    .click();
  await page.getByRole("menuitem", { name: "Parcourir les fichiers", exact: true }).click();
  await button("/var/lib/postgresql/", dialog()).click();
  await button("18/", dialog()).click();
  await button("docker/", dialog()).click();
  const file = "/var/lib/postgresql/18/docker/PG_VERSION";
  await button(`Remettre en place ${file}`, dialog()).click();
  await button("Remettre en place", dialog()).click();
  await expect(page.getByText(/est restaurée/).first()).toBeVisible({ timeout: 120_000 });
});
