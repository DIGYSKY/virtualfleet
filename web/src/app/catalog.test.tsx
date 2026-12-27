import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { fr } from "@/i18n/fr";
import { accessible } from "@/test/accessible";
import { app, catalogApp, destination, image, outline, release, startServer } from "@/test/server";
import { App, newRouter } from "./App";
import { checkLinks, findApps, freeName, shortName } from "./catalog";
import { type LinkDraft, newApp, toAppCreate } from "./projects";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;

beforeEach(async () => {
  await page.viewport(1280, 1000);
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
  server.projects = [{ name: "boutique", isolated: true, created_at: "2026-12-20T10:00:00Z", apps: [] }];
});
afterEach(() => {
  root?.unmount();
  document.body.innerHTML = "";
  document.documentElement.removeAttribute("data-theme");
  server.stop();
});

function visit(address: string) {
  const container = document.createElement("div");
  container.id = "root";
  document.body.append(container);
  root = createRoot(container);
  const router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root.render(<App router={router} client={newQueryClient()} />);
  return router;
}

const dialog = () => page.getByRole("dialog");
const button = (name: string) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const choice = (title: string) => dialog().getByRole("button", { name: new RegExp(`^${title} `) });
const box = (name: string) => dialog().getByRole("checkbox", { name });
const field = (name: string) =>
  dialog().getByRole("textbox", { name: new RegExp(`^${name}( ?\\(?facultatif\\)?)?$`) });

/** A database of the catalog, online, and a site next to it. */
function installed(over: Parameters<typeof app>[0] | object = {}) {
  const live = release({ number: 1, status: "live", commit: "", message: "", branch: "18", tag: "18.6" });
  const base = app({
    name: "base",
    repository: "",
    branch: "",
    trigger: "manual",
    template: "postgresql",
    line: "18",
    args: { DB_NAME: "app", POOL: "false" },
    port: 5432,
    state: "running",
    live,
    latest: live,
    ...over,
  });
  const online = release({ number: 1, status: "live" });
  const site = app({ name: "site", state: "running", live: online, latest: online });
  server.projects = [{ name: "boutique", isolated: true, created_at: live.created_at, apps: [base, site] }];
  server.releases = { base: [live], site: [online] };
  return { base, site };
}

test("installs an app of the catalog with its version and its answers", async () => {
  const router = visit("/projects/boutique");
  await button("Installer une application").click();
  await expect.element(dialog().getByRole("heading", { name: "Bases de données" })).toBeVisible();
  await accessible();
  await choice("PostgreSQL").click();
  await expect.element(field("Nom")).toHaveValue("postgresql");
  await field("Nom").fill("base");
  await dialog().getByRole("combobox", { name: "Version" }).click();
  await page.getByRole("option", { name: "19.0" }).click();
  await box("Partager les connexions (PgBouncer)").click();
  await expect
    .element(
      dialog().getByText("vfctl add app base project=boutique template=postgresql version=19 var.POOL=true"),
    )
    .toBeVisible();
  await accessible();
  await inside("Installer").click();
  await expect.element(page.getByText("PostgreSQL s'installe")).toBeVisible();
  expect(router.state.location.pathname).toBe("/apps/base");
  expect(server.asked.at(-1)).toEqual({
    path: "/projects/boutique/installations",
    body: { name: "base", template: "postgresql", line: "19", answers: { DB_NAME: "app", POOL: "true" } },
  });
});

test("the catalog has its page, and makes the first project", async () => {
  server.projects = [];
  const router = visit("/projects");
  await page.getByRole("link", { name: "Voir le catalogue" }).click();
  const tab = page.getByRole("navigation", { name: "Rubriques du nœud" });
  await expect.element(tab.getByRole("link", { name: "Catalogue" })).toHaveAttribute("aria-current", "page");
  // All the tabs are on one line.
  expect(tab.element().clientHeight).toBeLessThan(60);
  await expect.element(page.getByRole("heading", { name: "Bases de données" })).toBeVisible();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/catalogue.png" });
  await page.getByRole("button", { name: /^PostgreSQL / }).click();
  await expect.element(field("Nom du nouveau projet")).toHaveValue("postgresql");
  await field("Nom du nouveau projet").fill("Maison");
  await inside("Installer").click();
  expect(server.asked).toEqual([]);
  await field("Nom du nouveau projet").fill("maison");
  await expect.element(dialog().getByText(/^vfctl add project maison/)).toBeVisible();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/catalogue-installer.png" });
  await inside("Installer").click();
  await expect.element(page.getByText("PostgreSQL s'installe")).toBeVisible();
  expect(server.asked.map((a) => a.path)).toEqual(["/projects", "/projects/maison/installations"]);
  expect(router.state.location.pathname).toBe("/apps/postgresql");
});

test("the catalog asks which project when there are several", async () => {
  const [shop] = server.projects;
  if (!shop) throw new Error("no project");
  const vm = { name: "labo-vm", state: "running" as const, runs_vms: true };
  server.projects = [shop, { ...shop, name: "labo", vm }];
  visit("/catalog");
  await page.getByRole("button", { name: /^PostgreSQL / }).click();
  await inside("Installer").click();
  await expect.element(dialog().getByText("Choisissez un projet.")).toBeVisible();
  await dialog().getByRole("combobox", { name: "Projet" }).click();
  await page.getByRole("option", { name: "labo (dans sa VM labo-vm)" }).click();
  await inside("Installer").click();
  await expect.element(page.getByText("PostgreSQL s'installe")).toBeVisible();
  expect(server.asked.map((a) => a.path)).toEqual(["/projects/labo/installations"]);
});

test("a refused app does not make its project twice", async () => {
  server.projects = [];
  visit("/catalog");
  await page.getByRole("button", { name: /^Nextcloud / }).click();
  await field("Domaine").fill("nuage.exemple.fr");
  server.installRefusal = "the domain is taken";
  await inside("Installer").click();
  await expect.element(dialog().getByText("L'application n'a pas été installée")).toBeVisible();
  server.installRefusal = "";
  await inside("Installer").click();
  await expect.element(page.getByText("Nextcloud s'installe")).toBeVisible();
  expect(server.requests.filter((r) => r === "POST /projects")).toHaveLength(1);
});

test("only an administrator installs from the catalog", async () => {
  server.role = "operator";
  visit("/catalog");
  await expect.element(page.getByRole("button", { name: /^PostgreSQL / })).toBeDisabled();
  await accessible();
});

test("an app that needs a domain says so, and always asks for HTTPS", async () => {
  visit("/projects/boutique");
  await button("Installer une application").click();
  await choice("Nextcloud").click();
  await inside("Installer").click();
  await expect.element(dialog().getByText("Nextcloud a besoin d'un domaine.")).toBeVisible();
  expect(server.asked).toEqual([]);
  await accessible();
  await field("Domaine").fill("nuage.exemple.fr");
  await inside("Installer").click();
  await expect.element(page.getByText("Nextcloud s'installe")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    name: "nextcloud",
    template: "nextcloud",
    line: "35",
    answers: { ADMIN: "admin" },
    domain: "nuage.exemple.fr",
    https: true,
  });
});

test("a refusal keeps what was typed", async () => {
  visit("/projects/boutique");
  await button("Installer une application").click();
  await choice("PostgreSQL").click();
  await field("Nom").fill("base");
  server.refusal = "the volumes of an older app are still there";
  await inside("Installer").click();
  await expect.element(dialog().getByText("L'application n'a pas été installée")).toBeVisible();
  await expect.element(field("Nom")).toHaveValue("base");
});

test("the passwords only show when they are asked for", async () => {
  installed({ used_by: ["site"] });
  visit("/apps/base");
  await expect.element(page.getByRole("heading", { name: "Connexion" })).toBeVisible();
  await expect.element(page.getByRole("link", { name: "site", exact: true })).toBeVisible();
  expect(server.requests.some((r) => r.includes("/access"))).toBe(false);
  await button("Afficher les mots de passe").click();
  await expect.element(page.getByText("s3cr3t-0123", { exact: true })).toBeVisible();
  await expect.element(page.getByText("postgresql://app:s3cr3t-0123@base:5432/app")).toBeVisible();
  await accessible();
  await button("Masquer").click();
  await expect.element(page.getByText("s3cr3t-0123", { exact: true })).not.toBeInTheDocument();
});

test("updates an app after a backup, or without one when it is asked", async () => {
  const { base } = installed({ updates: [{ line: "18", version: "18.7" }] });
  server.destinations = [destination({ name: "nas" }), destination({ name: "usb" })];
  visit("/apps/base");
  await expect.element(page.getByText("La version 18.7 est disponible")).toBeVisible();
  await button("Mettre à jour vers la version 18.7").click();
  await expect.element(dialog().getByText("vfctl update base to=nas")).toBeVisible();
  await expect.element(dialog().getByText(/nouvelle version majeure/)).not.toBeInTheDocument();
  await accessible();
  await box("Continuer sans sauvegarder les données").click();
  await expect.element(dialog().getByText("vfctl update base backup=no")).toBeVisible();
  await box("Continuer sans sauvegarder les données").click();
  await inside("Mettre à jour").click();
  await expect.element(page.getByText("La version 2 est demandée")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/apps/base/update", body: { destination: "nas" } });
  expect(base.updates).toEqual([]);
});

test("a major update warns, and needs a destination or an agreement", async () => {
  installed({ template: "nextcloud", line: "34", updates: [{ line: "35", version: "35.0.1" }] });
  visit("/apps/base");
  await button("Mettre à jour vers la version 35.0.1").click();
  await expect.element(dialog().getByText(/nouvelle version majeure/)).toBeVisible();
  await expect
    .element(dialog().getByText("Aucune destination de sauvegarde n'est configurée."))
    .toBeVisible();
  await expect.element(inside("Mettre à jour")).toBeDisabled();
  await box("Continuer sans sauvegarder les données").click();
  await inside("Mettre à jour").click();
  await expect.element(page.getByText("La version 2 est demandée")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ line: "35", without_backup: true });
});

test("the settings that only count for the first start are not offered again", async () => {
  installed();
  visit("/apps/base");
  await button("Modifier les réglages").click();
  await expect.element(box("Partager les connexions (PgBouncer)")).toBeVisible();
  await expect.element(field("Base de données")).not.toBeInTheDocument();
  await expect.element(inside("Enregistrer")).toBeDisabled();
  await box("Partager les connexions (PgBouncer)").click();
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("Les réglages sont enregistrés")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/apps/base", body: { args: { POOL: "true" } } });
});

test("links a site to its database, then takes the link away", async () => {
  installed();
  visit("/apps/site");
  await button("Relier").click();
  await box("base").click();
  await field("Préfixe des variables").fill("stats");
  await expect.element(dialog().getByText(/Des majuscules/)).toBeVisible();
  await field("Préfixe des variables").fill("STATS_");
  await expect.element(dialog().getByText("STATS_DATABASE_URL, STATS_PGHOST")).toBeVisible();
  await expect.element(dialog().getByText("vfctl set app site link=base:STATS_")).toBeVisible();
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("Les liaisons sont enregistrées")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ links: [{ app: "base", prefix: "STATS_" }] });
  await expect.element(page.getByText("STATS_DATABASE_URL, STATS_PGHOST")).toBeVisible();

  await button("Relier").click();
  await box("base").click();
  await inside("Enregistrer").click();
  await expect.poll(() => server.asked.at(-1)?.body).toEqual({ links: [] });
});

test("a new site is linked to its database from its first version", async () => {
  installed();
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/panier");
  await box("base").click();
  await field("Préfixe des variables").fill("1");
  await inside("Ajouter et déployer").click();
  await expect.element(dialog().getByText(/Des majuscules/)).toBeVisible();
  await field("Préfixe des variables").fill("");
  await expect.element(dialog().getByText(/link=base$/)).toBeVisible();
  await accessible();
  await inside("Ajouter et déployer").click();
  await expect.element(page.getByText("La version 1 est demandée")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/projects/boutique/apps",
    body: { name: "panier", repository: "https://git.exemple.fr/moi/panier", links: [{ app: "base" }] },
  });
});

test("a reader sees the app, not its passwords", async () => {
  installed({ updates: [{ line: "18", version: "18.7" }] });
  server.role = "viewer";
  visit("/apps/base");
  await expect.element(page.getByRole("heading", { name: "Connexion" })).toBeVisible();
  for (const name of [
    "Afficher les mots de passe",
    "Mettre à jour vers la version 18.7",
    "Modifier les réglages",
  ]) {
    await expect.element(button(name)).toHaveAttribute("aria-disabled", "true");
  }
});

test("two links never give the same variable", () => {
  const link = (app: string, prefix = "") => ({ app, prefix, gives: ["DATABASE_URL"] });
  expect(checkLinks([link("un"), link("deux")], fr)).toEqual({
    deux: "un donne les mêmes variables : ajoutez un préfixe.",
  });
  expect(checkLinks([link("un"), link("deux", "B_")], fr)).toEqual({});
  expect(freeName("valkey", ["valkey", "valkey-2"])).toBe("valkey-3");
});

test("what a link gives comes before the example of the repository", () => {
  const variables = [
    { name: "DATABASE_URL", default: "postgresql://localhost/app", secret: false },
    { name: "MODE", default: "live", secret: false },
  ];
  const found = outline({ images: [image({ variables, example: ".env.example" })] });
  const draft = newApp();
  draft.build.repository = "https://git.exemple.fr/moi/panier";
  const env = (links: LinkDraft[]) => toAppCreate({ ...draft, links }, "boutique", found).settings?.env;
  expect(env([])).toEqual({ DATABASE_URL: "postgresql://localhost/app", MODE: "live" });
  expect(env([{ app: "base", prefix: "", gives: ["DATABASE_URL"] }])).toEqual({ MODE: "live" });
  expect(Object.keys(env([{ app: "base", prefix: "B_", gives: ["DATABASE_URL"] }]) ?? {})).toHaveLength(2);
});

test("the community has its own part, and says that nobody has tried it", async () => {
  visit("/catalog");
  await expect.element(page.getByRole("button", { name: /^PostgreSQL / })).toBeVisible();
  await expect.element(page.getByRole("button", { name: /^Ghost / })).not.toBeInTheDocument();
  await page.getByRole("searchbox", { name: "Chercher une application" }).fill("ghost");
  await button("Voir le résultat dans « Communauté »").click();
  await accessible();
  await page.getByRole("button", { name: /^Ghost / }).click();
  await expect
    .element(dialog().getByText("Personne n'a essayé cette application avec VirtualFleet"))
    .toBeVisible();
  await expect.element(dialog().getByText("mysql:8.0")).toBeVisible();
  await expect.element(dialog().getByRole("link", { name: "modèle d'origine" })).toBeVisible();
  await expect.element(dialog().getByText(/Un projet qui a sa propre VM/)).toBeVisible();
  await expect.element(field("Nom")).toHaveValue("ghost");
  await dialog().getByText("Réglages facultatifs (1)").click();
  await expect.element(field("MAILER")).toBeVisible();
  await accessible();
});

test("the apps are found without accents, in both languages", () => {
  const apps = [
    catalogApp({
      name: "a",
      title: "Paperless",
      summary: { fr: "Range vos papiers numérisés", en: "Files your papers" },
      category: "tools",
    }),
    catalogApp({ name: "community/b", title: "Ghost", community: true, category: "web" }),
  ];
  const names = (text: string, community = false, category: "all" | "web" = "all") =>
    findApps(apps, { community, category, text }).map((a) => a.name);
  expect(names("NUMERISES papiers")).toEqual(["a"]);
  expect(names("files")).toEqual(["a"]);
  expect(names("ghost")).toEqual([]);
  expect(names("ghost", true)).toEqual(["community/b"]);
  expect(names("", false, "web")).toEqual([]);
  expect(shortName("community/odoo_17")).toBe("odoo-17");
});
