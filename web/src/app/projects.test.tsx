import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { fromMenu } from "@/test/menu";
import {
  app,
  domain,
  entrypoint,
  forge,
  group,
  image,
  instance,
  outline,
  release,
  startServer,
} from "@/test/server";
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
const alertDialog = () => page.getByRole("alertdialog");
const button = (name: string) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const region = (name: string) => page.getByRole("region", { name, exact: true });
/** An optional one says so after its name. */
const field = (name: string) =>
  dialog().getByRole("textbox", { name: new RegExp(`^${name}( ?\\(?facultatif\\)?)?$`) });

/** A project with an app online, whose second version replaced the first. */
function withApp() {
  const live = release({ number: 2, status: "live", message: "Ajoute la recherche" });
  const shop = app({
    name: "panier",
    instance: "panier",
    state: "running",
    live,
    latest: live,
    secret_names: ["NPM_TOKEN"],
  });
  server.projects = [
    {
      name: "boutique",
      description: "Le site de vente",
      isolated: true,
      created_at: live.created_at,
      apps: [shop],
    },
  ];
  server.releases = { panier: [live, release({ number: 1 })] };
  server.instances.push(instance({ name: "panier", group: "boutique" }));
  server.entrypoints = [entrypoint({ name: "panier-in", target: "panier", host: "panier.exemple.fr" })];
  return shop;
}

test("creates a project", async () => {
  const router = visit("/projects");
  await expect.element(page.getByText("Aucun projet")).toBeVisible();
  await accessible();
  await button("Créer un projet").click();
  await inside("Créer le projet").click();
  await expect.element(field("Nom")).toHaveFocus();
  await field("Nom").fill("default");
  await expect.element(dialog().getByText(/celui du groupe par défaut/)).toBeVisible();
  await field("Nom").fill("boutique");
  await field("Description").fill("Le site de vente");
  await expect
    .element(dialog().getByText("vfctl add project boutique 'desc=Le site de vente'"))
    .toBeVisible();
  await inside("Créer le projet").click();
  await expect.element(page.getByText("Aucune application dans ce projet")).toBeVisible();
  expect(router.state.location.pathname).toBe("/projects/boutique");
});

test("shows what was put in the group of a project by hand", async () => {
  withApp();
  server.projects.push({ name: "labo", isolated: true, created_at: "2026-12-27T10:00:00Z", apps: [] });
  server.instances.push(
    instance({ name: "test-vm", type: "vm", group: "labo" }),
    instance({ name: "outil", group: "boutique" }),
  );
  visit("/projects");
  const table = page.getByRole("region", { name: "Autres instances de labo" });
  await expect.element(table.getByRole("link", { name: "test-vm" })).toBeVisible();
  await expect.element(page.getByText("Aucune application, 1 autre instance")).toBeVisible();
  await expect.element(page.getByText("Aucune application dans ce projet")).not.toBeInTheDocument();
  await accessible();
  root.unmount();

  // Its own page has everything of the group, apps included.
  visit("/projects/boutique");
  const all = region("VM et conteneurs");
  await expect.element(all.first().getByRole("link", { name: "outil" })).toBeVisible();
  await expect.element(all.first().getByRole("link", { name: "panier" })).toBeVisible();
  await accessible();
});

test("deploys a repository in a project", async () => {
  server.projects = [{ name: "boutique", isolated: true, created_at: "2026-12-20T10:00:00Z", apps: [] }];
  const router = visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await inside("Ajouter et déployer").click();
  await expect.element(field("Adresse du dépôt")).toHaveFocus();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/absent");
  await expect.element(dialog().getByText(/Ce dépôt n'a pas pu être lu/)).toBeVisible();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/panier.git");
  await expect.element(dialog().getByText("Dépôt trouvé, 2 branches.")).toBeVisible();
  await expect.element(field("Nom")).toHaveValue("panier");
  await dialog().getByRole("combobox", { name: "Branche" }).click();
  await page.getByRole("option", { name: "recette" }).click();
  await field("Domaine").fill("panier.exemple.fr");
  await expect.element(dialog().getByText(/Il faut le port de l'application/)).toBeVisible();
  await field("Port de l'application").fill("8080");
  await accessible();
  await inside("Ajouter et déployer").click();

  await expect.element(page.getByText("La version 1 se construit")).toBeVisible();
  expect(router.state.location.pathname).toBe("/apps/panier");
  expect(server.asked.at(-1)).toEqual({
    path: "/projects/boutique/apps",
    body: {
      name: "panier",
      repository: "https://git.exemple.fr/moi/panier.git",
      branch: "recette",
      port: 8080,
      domain: "panier.exemple.fr",
      https: true,
    },
  });
  await expect.element(page.getByText("panier.exemple.fr, dès la première version en ligne")).toBeVisible();
});

test("says who makes the record of a domain, before a name is given too", async () => {
  withApp();
  server.domains = [domain({ name: "exemple.fr" })];
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  const made = dialog().getByText(/VirtualFleet le crée chez votre fournisseur de domaine/);
  const byHand = dialog().getByText(/un enregistrement A doit mener/);
  await expect.element(made).toBeVisible();
  await expect.element(byHand).not.toBeInTheDocument();
  await field("Sous-domaine").fill("stock");
  await expect.element(made).toBeVisible();
  await dialog().getByRole("combobox", { name: "Domaine", exact: true }).click();
  await page.getByRole("option", { name: "Un autre domaine" }).click();
  await expect.element(byHand).toBeVisible();
  await expect.element(made).not.toBeInTheDocument();
});

test("says on an app that the Internet may not get to it", async () => {
  withApp();
  const [front] = server.entrypoints;
  if (!front) throw new Error("no entrypoint");
  front.reach = {
    state: "unconfirmed",
    addresses: ["203.0.113.2"],
    ports: [443],
    forward_to: "192.168.1.20",
    checked_at: "2026-12-24T13:00:00Z",
  };
  visit("/apps/panier");
  await expect
    .element(page.getByText("panier.exemple.fr : Accès depuis Internet non confirmé"))
    .toBeVisible();
  await expect.element(page.getByText(/souvent une box, doit y envoyer le port 443/)).toBeVisible();
  // It has its address: what makes it no longer matters.
  await expect.element(page.getByText(/un enregistrement A doit mener/)).not.toBeInTheDocument();
  await accessible();
});

test("creates an entrypoint from the page of an app, for the service that is chosen", async () => {
  Object.assign(withServices(), { port: 3000 });
  server.instances.push(
    instance({ name: "panier-web", group: "boutique" }),
    instance({ name: "panier-db", group: "boutique" }),
  );
  server.entrypoints = [entrypoint({ name: "panier-web-in", target: "web", host: "autre.exemple.fr" })];
  const router = visit("/apps/panier?view=entrypoints");
  const card = region("Points d'entrée");
  await expect.element(card.getByText("Aucun point d'entrée ne mène à cette application")).toBeVisible();
  await accessible();
  await button("Créer un point d'entrée").click();
  const target = dialog().getByRole("combobox", { name: "Instance" });
  await expect.element(target).toHaveTextContent("web (panier-web)");
  await expect.element(dialog().getByLabelText("Port de l'instance")).toHaveValue("3000");
  // The first name is taken by another entrypoint of the node.
  await expect.element(dialog().getByLabelText("Nom du point d'entrée")).toHaveValue("panier-web-in-2");
  await target.click();
  // Only what the app runs.
  await expect
    .poll(() =>
      page
        .getByRole("option")
        .elements()
        .map((o) => o.textContent),
    )
    .toEqual(["Choisir une instance", "web (panier-web)", "db (panier-db)"]);
  await page.getByRole("option", { name: "db (panier-db)" }).click();
  await dialog().getByLabelText("Port de l'instance").fill("5432");
  await dialog().getByRole("button", { name: "TCP" }).click();
  await dialog().getByLabelText("Port du nœud").fill("15432");
  await accessible();
  await inside("Créer le point d'entrée").click();
  await expect.element(card.getByRole("link", { name: "panier-db-in" })).toBeVisible();
  await expect.element(card.getByText("panier-db:5432")).toBeVisible();
  expect(router.state.location.pathname).toBe("/apps/panier");
  expect(server.changes.at(-1)).toMatchObject({
    name: "panier-db-in",
    entrypoint: { protocol: "tcp", port: 15432, target: "panier-db", target_port: 5432 },
  });
});

test("changes then deletes an entrypoint without leaving the page of the app", async () => {
  withApp();
  server.entrypoints.push(entrypoint({ name: "autre-in", target: "web", host: "autre.exemple.fr" }));
  const router = visit("/apps/panier?view=entrypoints");
  const card = region("Points d'entrée");
  await expect
    .element(card.getByRole("link", { name: "panier.exemple.fr" }))
    .toHaveAttribute("href", "https://panier.exemple.fr");
  await expect.element(card.getByText("Prêt")).toBeVisible();
  await expect.element(card.getByText("autre-in")).not.toBeInTheDocument();
  await accessible();

  await button("Modifier panier-in").click();
  await expect.element(inside("Appliquer")).toBeDisabled();
  await dialog().getByLabelText("Requêtes en cours au plus").fill("0");
  await inside("Appliquer").click();
  await expect.element(dialog().getByText("Un nombre entre 1 et 100 000.")).toBeVisible();
  await dialog().getByLabelText("Requêtes en cours au plus").fill("80");
  await accessible();
  await inside("Appliquer").click();
  await expect.element(page.getByText("panier-in est à jour")).toBeVisible();
  // What did not move is not asked again: neither the domain nor its certificate.
  expect(server.changes.at(-1)).toMatchObject({ max_active: 80 });
  expect(server.changes.at(-1)).not.toHaveProperty("host");
  expect(server.changes.at(-1)).not.toHaveProperty("certificate");

  await button("Modifier panier-in").click();
  await dialog().getByLabelText("Domaine").fill("achats.exemple.fr");
  await inside("Appliquer").click();
  await expect.element(card.getByRole("link", { name: "achats.exemple.fr" })).toBeVisible();
  expect(server.changes.at(-1)).toMatchObject({ host: "achats.exemple.fr", target: "panier" });
  expect(server.changes.at(-1)).not.toHaveProperty("max_active");

  await button("Supprimer panier-in").click();
  await expect.element(alertDialog().getByText(/panier reste en marche/)).toBeVisible();
  await alertDialog().getByRole("button", { name: "Supprimer" }).click();
  await expect.element(card.getByText("Aucun point d'entrée ne mène à cette application")).toBeVisible();
  expect(server.requests).toContain("DELETE /entrypoints/panier-in");
  expect(router.state.location.pathname).toBe("/apps/panier");
});

test("opens a private entrypoint to the Internet after a warning, and closes it again", async () => {
  withApp();
  server.entrypoints = [
    entrypoint({
      name: "panier-in",
      target: "panier",
      protocol: "http",
      address: "127.0.0.1",
      port: 8080,
      host: "",
      certificate: undefined,
    }),
  ];
  visit("/apps/panier?view=entrypoints");
  const card = region("Points d'entrée");
  await expect.element(card.getByText("Privé (ce serveur seulement)")).toBeVisible();
  await button("Modifier panier-in").click();
  await expect.element(inside("Privé (ce serveur seulement)")).toHaveAttribute("aria-pressed", "true");
  await inside("Public (Internet)").click();
  await expect.element(dialog().getByText("Ce point d'entrée va s'ouvrir à Internet")).toBeVisible();
  await accessible();
  // Not without the domain that its certificate is for.
  await inside("Ouvrir à Internet").click();
  await expect.element(dialog().getByText(/Indiquez un domaine complet/)).toBeVisible();
  await dialog().getByLabelText("Domaine").fill("panier.exemple.fr");
  await inside("Ouvrir à Internet").click();
  await expect.element(card.getByRole("link", { name: "panier.exemple.fr" })).toBeVisible();
  expect(server.changes.at(-1)).toMatchObject({
    address: "",
    protocol: "https",
    port: 443,
    host: "panier.exemple.fr",
    certificate: { auto: true },
    redirect: true,
  });

  await button("Modifier panier-in").click();
  await inside("Privé (ce serveur seulement)").click();
  await expect.element(dialog().getByText(/panier.exemple.fr ne mènera plus ici/)).toBeVisible();
  // Back to what is in place: nothing to apply.
  await inside("Public (Internet)").click();
  await expect.element(inside("Appliquer")).toBeDisabled();
  await inside("Privé (ce serveur seulement)").click();
  await inside("Appliquer").click();
  await expect.element(card.getByText("127.0.0.1:8080")).toBeVisible();
  expect(server.changes.at(-1)).toMatchObject({
    address: "127.0.0.1",
    protocol: "http",
    port: 8080,
    host: "",
  });
  expect(server.changes.at(-1)).not.toHaveProperty("certificate");
});

test("protects an entrypoint with a password and a list of addresses, then removes them", async () => {
  withApp();
  visit("/apps/panier?view=entrypoints");
  const card = region("Points d'entrée");
  await button("Modifier panier-in").click();
  await dialog().getByRole("checkbox", { name: "Demander un mot de passe aux visiteurs" }).click();
  await dialog().getByRole("checkbox", { name: "N'admettre que certaines adresses IP" }).click();
  await inside("Appliquer").click();
  await expect.element(dialog().getByText(/Entre 8 et 72 caractères/)).toBeVisible();
  await expect.element(dialog().getByText("Indiquez au moins une adresse.")).toBeVisible();
  await accessible();
  await dialog().getByLabelText("Mot de passe des visiteurs", { exact: true }).fill("sésame ouvre-toi");
  await dialog().getByLabelText("Adresses ou réseaux admis").fill("203.0.113.7\nchez-moi");
  await expect.element(dialog().getByText(/^chez-moi : ce n'est pas une adresse/)).toBeVisible();
  await dialog().getByLabelText("Adresses ou réseaux admis").fill("203.0.113.7\n2001:db8:1::/64");
  await expect
    .element(dialog().getByText("Seules les adresses IP indiquées pourront l'ouvrir, avec le mot de passe."))
    .toBeVisible();
  await inside("Appliquer").click();
  await expect
    .element(card.getByText("Mot de passe demandé. Réservé à 203.0.113.7, 2001:db8:1::/64"))
    .toBeVisible();
  expect(server.changes.at(-1)).toMatchObject({
    password: "sésame ouvre-toi",
    allow: ["203.0.113.7", "2001:db8:1::/64"],
  });

  // Another change asks for neither again.
  await button("Modifier panier-in").click();
  await expect.element(dialog().getByText(/l'actuel ne change pas/)).toBeVisible();
  await dialog().getByLabelText("Domaine").fill("achats.exemple.fr");
  await inside("Appliquer").click();
  await expect.element(card.getByRole("link", { name: "achats.exemple.fr" })).toBeVisible();
  expect(server.changes.at(-1)).not.toHaveProperty("password");
  expect(server.changes.at(-1)).not.toHaveProperty("allow");

  // Neither has a use in private, and HTTP would show the password.
  await button("Modifier panier-in").click();
  await inside("Privé (ce serveur seulement)").click();
  await expect
    .element(dialog().getByText(/Le mot de passe et la liste d'adresses seront retirés/))
    .toBeVisible();
  await inside("Appliquer").click();
  await expect.element(card.getByText("Privé (ce serveur seulement)")).toBeVisible();
  await expect.element(card.getByText(/Mot de passe demandé/)).not.toBeInTheDocument();
  expect(server.changes.at(-1)).toMatchObject({ address: "127.0.0.1", password: "", allow: [] });
});

test("leaves the password of a preview to the previews", async () => {
  server.entrypoints = [entrypoint({ name: "panier-pr-12", password: true, preview: true })];
  visit("/traffic/panier-pr-12");
  await expect.element(page.getByText("Mot de passe des aperçus demandé")).toBeVisible();
  await button("Modifier l'écoute").click();
  await expect.element(dialog().getByText(/C'est l'adresse d'un aperçu/)).toBeVisible();
  await expect.element(dialog().getByLabelText(/mot de passe des visiteurs/)).not.toBeInTheDocument();
});

test("keeps the entrypoints of an app for the administrators, and waits for a version", async () => {
  const shop = withApp();
  server.role = "operator";
  visit("/apps/panier?view=entrypoints");
  for (const name of ["Créer un point d'entrée", "Modifier panier-in", "Supprimer panier-in"]) {
    await expect.element(page.getByRole("button", { name })).toHaveAttribute("aria-disabled", "true");
  }
  root.unmount();
  document.body.innerHTML = "";
  Object.assign(shop, { instance: undefined, state: undefined, live: undefined, latest: undefined });
  visit("/apps/panier?view=entrypoints");
  await expect.element(page.getByText("Une version doit d'abord être en ligne.")).toBeVisible();
  await expect.element(button("Créer un point d'entrée")).not.toBeInTheDocument();
});

test("the rarer choices show with the advanced mode, and when one is wrong", async () => {
  withApp();
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/stock");
  await expect.element(field("Versions précédentes à garder")).not.toBeInTheDocument();
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await field("Versions précédentes à garder").fill("99");
  await inside("Ajouter un secret").click();
  await dialog().getByRole("group", { name: "Secret 1" }).getByLabelText("Nom").fill("NPM_TOKEN");
  await inside("Standard").click();
  await inside("Ajouter et déployer").click();
  await expect.element(dialog().getByText("Choisissez un nombre entre 0 et 50.")).toBeVisible();
  await expect.element(dialog().getByText("Donnez une valeur.")).toBeVisible();
  await accessible();
  // The image comes from the build, and the group from the project.
  await expect.element(field("Image")).not.toBeInTheDocument();
  await expect.element(field("Groupe")).not.toBeInTheDocument();
});

test("follows a version, then its log says that it is complete", async () => {
  withApp();
  visit("/apps/panier");
  await expect.element(region("En bref").getByRole("link", { name: "panier.exemple.fr" })).toBeVisible();
  await accessible();
  await page.getByRole("link", { name: "Journal", exact: true }).click();
  await expect.element(region("Journal de la version 2").first()).toBeVisible();
  await accessible();
  await button("Déployer").click();
  await expect.element(page.getByText("La version 3 est demandée")).toBeVisible();
  await expect.element(page.getByText("La version 2 reste en ligne en attendant.")).toBeVisible();
  await expect.element(region("Journal de la version 3").first()).toBeVisible();
  await expect.poll(() => server.streams()).toContain("/api/v1/apps/panier/releases/3/log?follow=true");
  server.log({ text: "Step 1/4 : FROM node" });
  await expect.element(page.getByText("Step 1/4 : FROM node")).toBeVisible();
  server.emit("end");
  await expect.poll(() => server.streams().some((url) => url.includes("/log"))).toBe(false);
  await expect.element(page.getByText("Step 1/4 : FROM node")).toBeVisible();

  await page.getByRole("link", { name: "Toutes les versions" }).click();
  await button("Annuler la version 3").click();
  await expect.element(page.getByText("La version 3 est annulée")).toBeVisible();
  await expect.element(page.getByText("La version 3 se construit")).not.toBeInTheDocument();
});

test("each view of an app has its address, and the summary only shows the last versions", async () => {
  withApp();
  server.releases = { panier: [5, 4, 3, 2, 1].map((number) => release({ number, status: "previous" })) };
  const router = visit("/apps/panier");
  const views = page.getByRole("navigation", { name: "Vues de l'application" });
  await expect.element(views.getByRole("link", { name: "Résumé" })).toHaveAttribute("aria-current", "page");
  await expect.element(region("Dernières versions").getByText("Version 3")).toBeVisible();
  await expect.element(page.getByText("Version 1", { exact: true })).not.toBeInTheDocument();
  await page.getByRole("link", { name: "Toutes les versions" }).click();
  await expect.element(region("Versions").getByText("Version 1", { exact: true })).toBeVisible();
  expect(router.state.location.href).toBe("/apps/panier?view=versions");
  await accessible();
  for (const [name, view] of [
    ["Aperçus", "previews"],
    ["Points d'entrée", "entrypoints"],
    ["Configuration", "configuration"],
  ] as const) {
    await views.getByRole("link", { name }).click();
    await expect.poll(() => router.state.location.href).toBe(`/apps/panier?view=${view}`);
    await expect.element(views.getByRole("link", { name })).toHaveAttribute("aria-current", "page");
    await accessible();
  }
  // A link of before still leads to the log of its version.
  router.history.push("/apps/panier?version=4");
  await expect.element(region("Journal de la version 4").first()).toBeVisible();
});

test("puts an earlier version back online, after a confirmation", async () => {
  withApp();
  visit("/apps/panier");
  await button("Remettre en ligne la version 1").click();
  await expect.element(alertDialog().getByText(/ses données restent ceux d'aujourd'hui/)).toBeVisible();
  await accessible();
  await alertDialog().getByRole("button", { name: "Remettre en ligne" }).click();
  await expect.element(page.getByText("Retour à la version 1")).toBeVisible();
  expect(server.requests).toContain("POST /apps/panier/releases/1/restore");
});

test("tells the versions that come back at once from those to build again", async () => {
  withApp();
  server.releases = {
    panier: [
      release({ number: 3, status: "live" }),
      release({ number: 2 }),
      release({ number: 1, image: undefined }),
    ],
  };
  visit("/apps/panier?view=versions");
  const row = (number: number) =>
    region("Versions")
      .getByRole("row")
      .filter({ hasText: `Version ${number}` });
  await expect.element(row(2).getByText("Retour immédiat")).toBeVisible();
  await expect.element(row(1).getByText("À reconstruire")).toBeVisible();
  await expect.element(row(3).getByText(/Retour immédiat|À reconstruire/)).not.toBeInTheDocument();
  await expect
    .element(
      page.getByText("Les 5 dernières versions précédentes sont gardées : elles reviennent tout de suite."),
    )
    .toBeVisible();
  await accessible();
  await button("Changer ce nombre").click();
  await expect
    .element(dialog().getByRole("textbox", { name: /^Versions précédentes à garder/ }))
    .toHaveValue("5");
});

test("says the same of the VMs of a script", async () => {
  const shop = withApp();
  shop.script = "deploy-vm.sh";
  server.releases = {
    panier: [
      release({ number: 3, status: "live" }),
      release({ number: 2 }),
      release({ number: 1, image: undefined }),
    ],
  };
  visit("/apps/panier?view=versions");
  await expect.element(region("Versions").getByText("Retour immédiat")).toBeVisible();
  await expect.element(region("Versions").getByText("VM à recréer")).toBeVisible();
});

test("leads to the container from the summary of an app", async () => {
  withApp();
  const router = visit("/apps/panier");
  await region("En bref").getByRole("link", { name: "panier", exact: true }).click();
  await expect.poll(() => router.state.location.href).toBe("/instances/panier");
});

test("does not add the container to the summary of a file of Compose, listed below", async () => {
  withApp().compose = "compose.yaml";
  visit("/apps/panier");
  await expect.element(region("En bref")).toBeVisible();
  await expect.element(region("En bref").getByText("Conteneur")).not.toBeInTheDocument();
});

test("says why a version failed, and what stays online", async () => {
  const shop = withApp();
  const failed = release({ number: 3, status: "failed", error: "the port 8080 does not answer" });
  shop.latest = failed;
  server.releases = { panier: [failed, ...(server.releases.panier ?? [])] };
  server.alerts = [{ id: "a1", kind: "deployment", app: "panier", release: 3, since: failed.created_at }];
  const router = visit("/alerts");
  await page.getByRole("link", { name: /^Voir l'application/ }).click();
  await expect.element(page.getByText("La version 3 n'a pas été mise en ligne")).toBeVisible();
  await expect.element(page.getByText("the port 8080 does not answer")).toBeVisible();
  await expect.element(page.getByText("La version 2 reste en ligne.")).toBeVisible();
  expect(router.state.location.href).toBe("/apps/panier?version=3");
  document.documentElement.dataset.theme = "dark";
  await accessible();
});

test("changes the build, without asking for the secrets again", async () => {
  withApp();
  visit("/apps/panier");
  await button("Modifier la construction").click();
  await expect.element(inside("Enregistrer")).toBeDisabled();
  await expect.element(dialog().getByText("Gardée, sauf si vous en donnez une autre.")).toBeVisible();
  await dialog()
    .getByRole("combobox", { name: /^Dockerfile/ })
    .fill("docker/web.Dockerfile");
  await expect
    .element(dialog().getByText("vfctl set app panier dockerfile=docker/web.Dockerfile"))
    .toBeVisible();
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("La construction est enregistrée")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/apps/panier",
    body: { dockerfile: "docker/web.Dockerfile" },
  });
});

/** A repository whose file of Compose has two services, a secret, and a device of the node. */
function withCompose() {
  server.outline = outline({
    compose_files: ["compose.yaml", "deploy/compose.yaml"],
    services: [
      { name: "db", image: "postgres:18", builds: false, ports: [] },
      { name: "web", builds: true, ports: [3000, 9000] },
    ],
    variables: [
      { name: "DB_PASSWORD", required: true },
      { name: "MODE", default: "live", required: false },
      { name: "SMTP_HOST", required: true },
    ],
    needs: [
      { right: "devices", service: "web", what: "/dev/dri" },
      { right: "node_ports", service: "web", what: "80:3000" },
    ],
    notes: [
      { code: "read_only", service: "db", what: "init.sql" },
      { code: "skipped", service: "adminer" },
    ],
  });
}

test("deploys a file of Compose, with its variables and the rights that it asks for", async () => {
  withApp();
  withCompose();
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/stock");
  await expect.element(inside("Docker Compose")).toHaveAttribute("aria-pressed", "true");
  await expect.element(dialog().getByText("construit depuis le dépôt, ports 3000, 9000")).toBeVisible();
  // The settings of the containers come from the file.
  await expect.element(dialog().getByText("Réglages des conteneurs")).toBeVisible();
  await dialog().getByText("Ce que VirtualFleet fait à sa façon (2)").click();
  await expect.element(dialog().getByText(/^db : init.sql vient du dépôt/)).toBeVisible();
  await inside("Ajouter et déployer").click();
  await expect
    .element(
      dialog()
        .getByText(/Donnez une valeur, ou choisissez/)
        .first(),
    )
    .toBeVisible();
  await expect
    .element(dialog().getByText("Sans ce droit, l'application ne peut pas être déployée."))
    .toBeVisible();
  await accessible();
  await dialog().getByLabelText("DB_PASSWORD", { exact: true }).fill("valeur-privée");
  await dialog().getByRole("combobox", { name: "Affichage de SMTP_HOST" }).click();
  await page.getByRole("option", { name: "Laissée vide" }).click();
  await dialog().getByRole("checkbox", { name: "Périphériques du nœud" }).click();
  await expect
    .element(dialog().getByText(/vfctl set project boutique rights\+=devices/))
    .toHaveTextContent(
      "vfctl set project boutique rights+=devices vfctl add app stock project=boutique repo=https://git.exemple.fr/moi/stock compose=compose.yaml listen=3000 var.SMTP_HOST= secret-file.DB_PASSWORD=SECRET_FILE",
    );
  await accessible();
  await inside("Ajouter et déployer").click();
  await expect.element(page.getByText("La version 1 se construit")).toBeVisible();
  expect(server.asked).toEqual([
    { path: "/projects/boutique", body: { rights: ["devices"] } },
    {
      path: "/projects/boutique/apps",
      body: {
        name: "stock",
        repository: "https://git.exemple.fr/moi/stock",
        compose: "compose.yaml",
        port: 3000,
        args: { SMTP_HOST: "" },
        secrets: { DB_PASSWORD: "valeur-privée" },
      },
    },
  ]);
});

/** An app online with two services. */
function withServices() {
  const shop = withApp();
  Object.assign(shop, {
    compose: "compose.yaml",
    instance: "panier-web",
    secret_names: ["DB_PASSWORD"],
    services: [
      { name: "db", instance: "panier-db", state: "running", health: "healthy" },
      { name: "web", instance: "panier-web", state: "running" },
    ],
  });
  return shop;
}

test("shows the services of an app, and grants what a version lacks", async () => {
  const shop = withServices();
  shop.latest = release({
    number: 3,
    status: "failed",
    error: "this version asks for rights that the project does not have: web: /dev/dri",
    missing: ["devices"],
  });
  visit("/apps/panier");
  await expect.element(region("Services").getByRole("link", { name: "panier-db" })).toBeVisible();
  await expect.element(region("Services").getByText("En bonne santé")).toBeVisible();
  await expect.element(page.getByText("La version 3 demande des droits que le projet n'a pas")).toBeVisible();
  await accessible();
  await button("Accorder et déployer").click();
  await expect.element(alertDialog().getByText(/Ils valent pour toutes les applications/)).toBeVisible();
  await accessible();
  await alertDialog().getByRole("button", { name: "Accorder et déployer" }).click();
  await expect.element(page.getByText("La version 3 est demandée")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/projects/boutique", body: { rights: ["devices"] } });
  expect(server.requests).toContain("POST /apps/panier/deploy");
});

test("changes a variable of a file of Compose, and keeps its secrets", async () => {
  withServices();
  withCompose();
  visit("/apps/panier");
  await button("Modifier la construction").click();
  await expect.element(dialog().getByText("Gardée, sauf si vous en donnez une autre.")).toBeVisible();
  const secret = dialog().getByLabelText("DB_PASSWORD", { exact: true });
  await secret.fill("neuf");
  await secret.fill("");
  await expect.element(dialog().getByText("Gardée, sauf si vous en donnez une autre.")).toBeVisible();
  await dialog().getByRole("textbox", { name: "SMTP_HOST" }).fill("mail");
  await dialog().getByRole("combobox", { name: "Service à publier" }).click();
  await page.getByRole("option", { name: "db" }).click();
  await expect
    .element(dialog().getByText("vfctl set app panier service=db var.SMTP_HOST=mail"))
    .toBeVisible();
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("La construction est enregistrée")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ service: "db", args: { SMTP_HOST: "mail" } });
});

test("changes the rights of a project", async () => {
  withApp();
  visit("/projects/boutique");
  await (await fromMenu("Modifier le projet")).click();
  await expect.element(inside("Enregistrer")).toBeDisabled();
  await dialog().getByRole("checkbox", { name: "Ports du nœud" }).click();
  await dialog().getByRole("checkbox", { name: "Docker du nœud" }).click();
  await expect
    .element(dialog().getByText("vfctl set project boutique rights=docker_socket,node_ports"))
    .toBeVisible();
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("Le projet est enregistré")).toBeVisible();
  await expect.element(page.getByText("Droits accordés")).toBeVisible();
  await accessible();
  expect(server.asked.at(-1)?.body).toEqual({ rights: ["docker_socket", "node_ports"] });
});

test("deletes an app with its data once its name is typed", async () => {
  withApp();
  const router = visit("/apps/panier");
  await (await fromMenu("Supprimer")).click();
  await expect.element(alertDialog().getByText(/panier-data/)).toBeVisible();
  const confirm = alertDialog().getByRole("button", { name: "Supprimer" });
  await expect.element(confirm).toBeDisabled();
  await alertDialog().getByRole("checkbox", { name: "Garder les volumes" }).click();
  await confirm.click();
  await expect.element(page.getByText("Aucune application dans ce projet")).toBeVisible();
  expect(router.state.location.pathname).toBe("/projects/boutique");
  expect(server.requests).toContain("DELETE /apps/panier?keep_volumes=true");
  await (await fromMenu("Supprimer le projet")).click();
  await alertDialog().getByRole("button", { name: "Supprimer le projet" }).click();
  await expect.element(page.getByText("Aucun projet")).toBeVisible();
});

test("an operator deploys but does not change, and the container leads to its app", async () => {
  withApp();
  server.role = "operator";
  visit("/instances/panier");
  await region("Utilisée par").getByRole("link", { name: "panier" }).click();
  await expect.element(button("Déployer")).toBeEnabled();
  await expect
    .element(page.getByRole("button", { name: /^Modifier la construction/ }))
    .toHaveAttribute("aria-disabled", "true");
});

/** An access to a forge, and two repositories that it opens. */
function withForge() {
  server.forges = [forge({ name: "perso", account: "camille" })];
  server.repositories = ["panier", "stock"].map((name) => ({
    address: `https://git.exemple.fr/moi/${name}`,
    name: `moi/${name}`,
    branch: "main",
    private: name === "stock",
  }));
}

test("keeps an access to a forge once it has a token, then removes it", async () => {
  visit("/projects");
  await button("Ajouter un accès").click();
  await dialog().getByRole("combobox", { name: "Forge" }).click();
  await page.getByRole("option", { name: "Gitea" }).click();
  await inside("Vérifier et garder").click();
  await expect.element(field("Nom")).toHaveFocus();
  await field("Nom").fill("perso");
  await field("Adresse").fill("http://git.exemple.fr");
  await expect.element(dialog().getByText(/le jeton circule en clair/)).toBeVisible();
  await field("Adresse").fill("https://git.exemple.fr");
  await dialog().getByLabelText("Jeton", { exact: true }).fill("valeur-privée");
  await accessible();
  await inside("Vérifier et garder").click();
  await expect.element(page.getByText("L'accès perso fonctionne")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/forges/perso",
    body: { type: "gitea", token: "valeur-privée", url: "https://git.exemple.fr" },
  });
  await accessible();
  await button("Retirer l'accès perso").click();
  await alertDialog().getByRole("button", { name: "Retirer" }).click();
  await expect.element(page.getByText("Aucun accès")).toBeVisible();
});

test("ends the creation of a GitHub App when the browser comes back", async () => {
  const left = vi.spyOn(window, "open").mockReturnValue(null);
  const router = visit("/projects?code=abc&state=etat");
  await expect.element(page.getByText("La GitHub App de l'accès hub est créée")).toBeVisible();
  // It is of no use until it is installed: the browser goes on to that page.
  expect(left).toHaveBeenCalledWith("https://github.com/apps/virtualfleet-x/installations/new", "_self");
  left.mockRestore();
  await expect
    .element(page.getByRole("link", { name: "Choisir les dépôts", exact: true }))
    .toHaveAttribute("href", "https://github.com/apps/virtualfleet-x/installations/new");
  expect(server.asked).toEqual([{ path: "/github-apps/finish", body: { code: "abc", state: "etat" } }]);
  // The code is no longer in the address: it would be sent again.
  expect(router.state.location.href).toBe("/projects");
  await accessible();
});

test("says that GitHub gave the repositories, once the App is installed", async () => {
  const router = visit("/projects?installation_id=12&setup_action=install");
  await expect.element(page.getByText("GitHub a donné les dépôts choisis")).toBeVisible();
  expect(router.state.location.href).toBe("/projects");
});

test("offers the repositories of the only access, and finds one by its name", async () => {
  withApp();
  withForge();
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  const repository = dialog().getByRole("combobox", { name: "Dépôt", exact: true });
  await expect
    .element(dialog().getByRole("combobox", { name: "Accès" }))
    .toHaveTextContent("perso (git.exemple.fr)");
  await expect.element(dialog().getByText(/^2 dépôts dans la liste/)).toBeVisible();
  await repository.click();
  await expect.element(page.getByRole("option", { name: /moi\/panier/ })).toBeVisible();
  await page.screenshot({ path: "../../.vitest/shots/depots.png" });
  await repository.fill("sto");
  await expect.element(page.getByRole("option", { name: /moi\/panier/ })).not.toBeInTheDocument();
  await page.getByRole("option", { name: /moi\/stock/ }).click();
  await expect.element(repository).toHaveValue("https://git.exemple.fr/moi/stock");
  await expect.element(field("Nom")).toHaveValue("stock");
  await accessible();
});

test("leads to GitHub when its App has no repository yet, or not this one", async () => {
  withApp();
  server.forges = [
    forge({
      name: "hub",
      type: "github",
      url: "https://github.com",
      app: true,
      install_url: "https://github.com/apps/virtualfleet-x/installations/new",
    }),
  ];
  server.repositories = [];
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await expect.element(dialog().getByText("Cet accès n'a encore aucun dépôt")).toBeVisible();
  await expect
    .element(dialog().getByRole("link", { name: "Choisir sur GitHub" }))
    .toHaveAttribute("href", "https://github.com/apps/virtualfleet-x/installations/new");
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/sans-depot.png" });

  // Back from GitHub, the list is read again.
  server.repositories = [
    { address: "https://github.com/moi/panier", name: "moi/panier", branch: "main", private: true },
  ];
  window.dispatchEvent(new Event("visibilitychange"));
  await expect.element(dialog().getByText(/^1 dépôt dans la liste/)).toBeVisible();
  await expect.element(dialog().getByText("Cet accès n'a encore aucun dépôt")).not.toBeInTheDocument();
});

test("adds several repositories of an account at once", async () => {
  withApp();
  withForge();
  visit("/projects/boutique");
  await (await fromMenu("Ajouter plusieurs dépôts")).click();
  await inside("Ajouter et déployer").click();
  await expect.element(dialog().getByText("Choisissez au moins un dépôt.")).toBeVisible();
  await expect.element(dialog().getByText("Déjà déployé : panier")).toBeVisible();
  await dialog().getByRole("checkbox", { name: "moi/panier" }).click();
  await dialog().getByRole("searchbox", { name: "Chercher un dépôt" }).fill("sto");
  await expect.element(dialog().getByRole("checkbox", { name: "moi/panier" })).not.toBeInTheDocument();
  await dialog().getByRole("checkbox", { name: "moi/stock" }).click();
  const first = dialog().getByRole("group", { name: "moi/panier" });
  await expect.element(first.getByText("Une application s'appelle déjà panier.")).toBeVisible();
  await first.getByRole("textbox", { name: "Nom" }).fill("panier-bis");
  await dialog()
    .getByRole("group", { name: "moi/stock" })
    .getByRole("textbox", { name: /^Port/ })
    .fill("3000");
  await accessible();
  await inside("Ajouter et déployer 2 dépôts").click();
  await expect.element(page.getByText("2 applications ajoutées")).toBeVisible();
  expect(server.asked.map((one) => one.body)).toEqual([
    { name: "panier-bis", repository: "https://git.exemple.fr/moi/panier", forge: "perso", branch: "main" },
    {
      name: "stock",
      repository: "https://git.exemple.fr/moi/stock",
      forge: "perso",
      branch: "main",
      port: 3000,
    },
  ]);
});

test("follows the tags of a private repository, with an agreement", async () => {
  withApp();
  withForge();
  visit("/apps/panier");
  await button("Modifier la construction").click();
  await dialog().getByRole("combobox", { name: "Déployer à chaque" }).click();
  await page.getByRole("option", { name: "Nouvelle release" }).click();
  await inside("Enregistrer").click();
  await expect.element(dialog().getByText(/choisissez un accès à la forge/)).toBeVisible();
  await dialog().getByRole("combobox", { name: "Accès" }).click();
  await page.getByRole("option", { name: /^perso/ }).click();
  await field("Tags à suivre").fill("v*");
  await dialog()
    .getByRole("checkbox", { name: /^Attendre mon accord/ })
    .click();
  await expect
    .element(dialog().getByText("vfctl set app panier forge=perso on=release 'tags=v*' approve=yes"))
    .toBeVisible();
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("À chaque release v*, avec accord")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    forge: "perso",
    trigger: "release",
    pattern: "v*",
    approve: true,
  });
});

test("deploys the version that waits for an agreement", async () => {
  const shop = withApp();
  shop.trigger = "tag";
  shop.approve = true;
  const offer = { tag: "v1.3", commit: "3a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d" };
  shop.offer = offer;
  server.alerts = [{ id: "a1", kind: "version", app: "panier", since: shop.created_at }];
  visit("/alerts");
  await expect.element(page.getByText("Une nouvelle version de panier attend votre accord")).toBeVisible();
  await page.getByRole("link", { name: /^Voir l'application/ }).click();
  await expect.element(page.getByText("Nouvelle version à accepter : v1.3 (3a2b3c4)")).toBeVisible();
  await accessible();
  await button("Déployer cette version").click();
  await expect.element(page.getByText("La version 3 est demandée")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/apps/panier/deploy", body: { commit: offer.commit } });
});

test("resumes the updates after a pause, and gives the address of the webhook", async () => {
  const shop = withApp();
  shop.paused = true;
  visit("/apps/panier?view=configuration");
  await expect.element(page.getByText("Les mises à jour automatiques sont en pause")).toBeVisible();
  await accessible();
  await button("Reprendre").click();
  await expect.element(page.getByText("Les mises à jour reprennent")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ paused: false });
  await expect.element(button("Mettre en pause")).toBeVisible();
  await button("Webhook").click();
  await expect.element(dialog().getByText(`${location.origin}/api/v1/hooks/SECRET`)).toBeVisible();
  await accessible();
});

test("says that a repository can no longer be read", async () => {
  const shop = withApp();
  shop.repository_error = "the token was refused";
  server.alerts = [{ id: "a1", kind: "repository", app: "panier", since: shop.created_at }];
  visit("/alerts");
  await expect.element(page.getByText("Le dépôt de panier ne peut plus être lu")).toBeVisible();
  await page.getByRole("link", { name: /^Voir l'application/ }).click();
  await expect.element(page.getByText("the token was refused")).toBeVisible();
});

const GiB = 1024 ** 3;

test("deploys a script in a VM, and shows what it asks for", async () => {
  withApp();
  server.outline = outline({
    dockerfiles: ["Dockerfile"],
    scripts: [
      { file: "deploy-vm.sh", image: "debian-13", vcpu: 2, memory: 2 * GiB, data: 20 * GiB, port: 8080 },
    ],
  });
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/stock");
  await expect.element(dialog().getByText("Ce dépôt permet aussi : Script dans une VM.")).toBeVisible();
  await inside("Script dans une VM").click();
  await expect
    .element(
      dialog().getByText(
        /Il demande : debian-13, 2 vCPU, 2\s*Go de mémoire, 20\s*Go de données gardées, port 8080/,
      ),
    )
    .toBeVisible();
  await expect.element(dialog().getByText(/l'application s'arrête pendant chaque mise à jour/)).toBeVisible();
  await expect.element(dialog().getByText("Réglages de la VM")).toBeVisible();
  await accessible();
  await inside("Avancé").click();
  await dialog().getByRole("combobox", { name: "Mémoire" }).click();
  await page.getByRole("option", { name: /^4\s*Go$/ }).click();
  await accessible();
  await inside("Ajouter et déployer").click();
  await expect.element(page.getByText("La version 1 se construit")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    name: "stock",
    repository: "https://git.exemple.fr/moi/stock",
    script: "deploy-vm.sh",
    vm: { memory: 4 * GiB },
  });
});

test("accepts that a script asks for a larger VM", async () => {
  const shop = withApp();
  Object.assign(shop, { script: "deploy-vm.sh", instance: "panier-v2", vm: { vcpu: 2 } });
  shop.latest = release({
    number: 3,
    status: "failed",
    error: "deploy-vm.sh asks for more than what you accepted: mem 8G instead of 2G",
    asks_more: true,
  });
  visit("/apps/panier?view=configuration");
  await expect
    .element(page.getByText("La version 3 demande une VM plus grande que celle acceptée"))
    .toBeVisible();
  await expect.element(region("Réglages").getByText("2 vCPU")).toBeVisible();
  await expect.element(region("Réglages").getByRole("link", { name: "panier-v2" })).toBeVisible();
  await accessible();
  await button("Accepter et déployer").click();
  await accessible();
  await alertDialog().getByRole("button", { name: "Accepter et déployer" }).click();
  await expect.element(page.getByText("La version 3 est demandée")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ accept: true });
});

test("a new project has a network of its own, unless its group was there", async () => {
  server.groups.push(group({ name: "maison" }));
  visit("/projects");
  await button("Créer un projet").click();
  await field("Nom").fill("maison");
  await expect.element(dialog().getByText(/Son réseau n'est pas isolé/)).toBeVisible();
  const own = dialog().getByRole("checkbox", { name: "Isoler son réseau" });
  await expect.element(own).not.toBeInTheDocument();
  await field("Nom").fill("boutique");
  await expect.element(own).toBeChecked();
  await own.click();
  await expect.element(dialog().getByText("vfctl add project boutique isolated=off")).toBeVisible();
  await accessible();
  await inside("Créer le projet").click();
  await expect.element(await fromMenu("Isoler ce projet")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ name: "boutique", description: "", isolated: false });
});

test("isolates a project that exists, once it is known what stops", async () => {
  withApp();
  server.projects[0].isolated = false;
  server.groups.push(group({ name: "boutique", project: true }));
  visit("/projects/boutique");
  await (await fromMenu("Isoler ce projet")).click();
  await expect.element(alertDialog().getByText("panier", { exact: true })).toBeVisible();
  await accessible();
  expect(server.asked).toEqual([]);
  await alertDialog().getByRole("button", { name: "Isoler et redémarrer" }).click();
  await expect.element(page.getByText("Réseau isolé", { exact: true })).toBeVisible();
  await expect.element(await fromMenu("Supprimer le projet")).toBeVisible();
  await expect.element(page.getByRole("menuitem", { name: "Isoler ce projet" })).not.toBeInTheDocument();
  expect(server.asked).toEqual([{ path: "/groups/boutique?restart=true", body: { isolated: true } }]);
});

test("gives a project a VM of its own, where nothing needs a right", async () => {
  visit("/projects");
  await button("Créer un projet").click();
  await field("Nom").fill("boutique");
  await dialog().getByRole("checkbox", { name: "Lui dédier une VM" }).click();
  await expect.element(dialog().getByText("vfctl add project boutique vm=yes")).toBeVisible();
  await dialog().getByRole("combobox", { name: "Mémoire" }).click();
  await page.getByRole("option", { name: /^8\s*Go$/ }).click();
  await field("Clés SSH publiques").fill("moi");
  await inside("Créer le projet").click();
  await expect.element(field("Clés SSH publiques")).toHaveFocus();
  await field("Clés SSH publiques").fill("");
  await expect.element(dialog().getByText("vfctl add project boutique vm.mem=8G")).toBeVisible();
  await accessible();
  await inside("Créer le projet").click();
  await expect.element(page.getByRole("link", { name: "boutique-vm" })).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    name: "boutique",
    description: "",
    isolated: true,
    vm: { vcpu: 2, memory: 8 * GiB, disk: 40 * GiB },
  });
  await accessible();

  server.instances.push(instance({ name: "panier", group: "default" })); // on the node: another one
  server.outline = outline({
    compose_files: ["compose.yaml"],
    needs: [{ right: "docker_socket", service: "web", what: "/var/run/docker.sock" }],
  });
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/panier");
  await inside("Docker Compose").click();
  await expect
    .element(dialog().getByRole("combobox", { name: "Fichier Compose" }))
    .toHaveTextContent("compose.yaml");
  await expect.element(dialog().getByText(/Droits demandés/)).not.toBeInTheDocument();
  await inside("Ajouter et déployer").click();
  await expect.element(page.getByRole("heading", { name: "panier" })).toBeVisible();
  expect(server.asked.filter((a) => a.path.endsWith("/boutique"))).toEqual([]);
});

test("says that the VM of a project cannot contain others, and what goes away with it", async () => {
  withApp();
  const [project] = server.projects;
  if (project) {
    project.apps = [];
    project.vm = { name: "boutique-vm", state: "running", runs_vms: false };
  }
  server.outline = outline({ scripts: [{ file: "deploy-vm.sh" }] });
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/stock");
  await inside("Script dans une VM").click();
  await expect
    .element(dialog().getByText("La VM boutique-vm ne peut pas en contenir d'autres"))
    .toBeVisible();
  await inside("Annuler").click();
  await (await fromMenu("Supprimer le projet")).click();
  await expect.element(alertDialog().getByText(/Sa VM boutique-vm disparaît avec lui/)).toBeVisible();
});

test("fills in what the Dockerfile asks for, and says where it comes from", async () => {
  withApp();
  server.volumes.push({ ...server.volumes[0], name: "stock-data", engine: "docker" });
  server.outline = outline({
    images: [
      image({
        args: [{ name: "REVISION", optional: false }],
        example: ".env.example",
        variables: [
          { name: "SITE", default: "https://exemple.fr", secret: false },
          { name: "API_KEY", secret: true },
        ],
      }),
    ],
  });
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/stock");
  await expect.element(field("Port de l'application")).toHaveValue("3000");
  await expect.element(dialog().getByText(/^Trouvé dans Dockerfile\. Une version/)).toBeVisible();
  await field("Argument REVISION").fill("r2");
  const line = (name: string) => dialog().getByRole("group", { name });
  await expect.element(line("Volume 1").getByText("Trouvé dans Dockerfile.")).toBeVisible();
  await expect.element(line("Variable 1").getByLabelText("Valeur")).toHaveValue("https://exemple.fr");
  await line("Variable 1").getByLabelText("Valeur").fill("https://stock.fr");
  await expect.element(line("Variable 2").getByText(/n'est jamais reprise/)).toBeVisible();
  await line("Variable 2").getByLabelText("Valeur", { exact: true }).fill("clé");
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/dockerfile.png" });
  await inside("Ajouter et déployer").click();
  await expect.element(page.getByText("La version 1 se construit")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    name: "stock",
    repository: "https://git.exemple.fr/moi/stock",
    port: 3000,
    args: { REVISION: "r2" },
    settings: {
      volumes: [{ source: "stock-data-2", target: "/data" }],
      env: { SITE: "https://stock.fr", API_KEY: "clé" },
    },
  });
});

test("types the variables as text, over what the repository gives", async () => {
  withApp();
  server.outline = outline({
    images: [
      image({
        example: ".env.example",
        variables: [
          { name: "SITE", default: "https://exemple.fr", secret: false },
          { name: "API_KEY", secret: true },
        ],
      }),
    ],
  });
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/stock");
  const line = (name: string) => dialog().getByRole("group", { name });
  await expect.element(line("Variable 1").getByLabelText("Valeur")).toHaveValue("https://exemple.fr");
  await inside("Texte").click();
  const text = dialog().getByRole("textbox", { name: "Variables d'environnement" });
  await expect.element(text).toHaveValue("SITE=https://exemple.fr\nAPI_KEY=");
  await text.fill("# Recette\nSITE=https://stock.fr\nAPI_KEY='a # b'\noups\nMODE=test");
  await expect.element(dialog().getByText("Ligne 4, « oups » : écrivez NOM=valeur.")).toBeVisible();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/variables.png" });
  const asked = server.asked.length;
  await inside("Ajouter et déployer").click();
  await expect.element(dialog().getByText("Un champ est à corriger.")).toBeVisible();
  expect(server.asked.length).toBe(asked);

  // The wrong line stays in the text, and is not forgotten.
  await inside("Lignes").click();
  await expect.element(dialog().getByText("Ligne à corriger dans le texte")).toBeVisible();
  await expect.element(line("Variable 1").getByText("Trouvé dans .env.example.")).toBeVisible();
  await expect.element(line("Variable 2").getByLabelText("Valeur", { exact: true })).toHaveValue("a # b");
  await line("Variable 3").getByLabelText("Valeur").fill("recette");
  await accessible();
  await inside("Texte").click();
  await expect
    .element(text)
    .toHaveValue("# Recette\nSITE=https://stock.fr\nAPI_KEY='a # b'\noups\nMODE=recette");
  await text.fill("# Recette\nSITE=https://stock.fr\nAPI_KEY='a # b'\nMODE=recette");
  await expect.element(dialog().getByText(/env-file=ENV_FILE/)).not.toHaveTextContent("stock.fr");
  await inside("Ajouter et déployer").click();
  await expect.element(page.getByText("La version 1 se construit")).toBeVisible();
  expect(server.asked.at(-1)?.body).toMatchObject({
    settings: { env: { SITE: "https://stock.fr", API_KEY: "a # b", MODE: "recette" } },
  });
});

test("says that a repository has no example of its variables", async () => {
  withApp();
  server.outline = outline({ images: [image({})] });
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/stock");
  await expect.element(dialog().getByText(/^Aucun fichier d'exemple des variables/)).toBeVisible();
  server.outline = outline({ images: [image({ example: ".env.example" })] });
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/autre");
  await expect.element(dialog().getByText(".env.example ne contient aucune variable.")).toBeVisible();
});

test("types the variables of a file of Compose as text, and keeps the secrets apart", async () => {
  withApp();
  withCompose();
  visit("/projects/boutique");
  await button("Ajouter un dépôt").click();
  await field("Adresse du dépôt").fill("https://git.exemple.fr/moi/stock");
  await dialog().getByLabelText("DB_PASSWORD", { exact: true }).fill("privée");
  await inside("Texte").click();
  const text = dialog().getByRole("textbox", { name: "Variables du fichier" });
  await expect.element(text).toHaveValue("# MODE=live\n# SMTP_HOST=\nDB_PASSWORD=privée");
  await inside("Ajouter et déployer").click();
  await expect.element(dialog().getByText(/^SMTP_HOST : Donnez une valeur/)).toBeVisible();
  await text.fill("SMTP_HOST=smtp.fr\nDB_PASSWORD=privée\nAPI_TOKEN=t\nTZ=UTC");
  await expect.element(dialog().getByText(/: DB_PASSWORD, API_TOKEN\.$/)).toBeVisible();
  await accessible();
  await dialog().getByRole("checkbox", { name: "Périphériques du nœud" }).click();
  await inside("Ajouter et déployer").click();
  await expect.element(page.getByText("La version 1 se construit")).toBeVisible();
  expect(server.asked.at(-1)?.body).toMatchObject({
    args: { SMTP_HOST: "smtp.fr", TZ: "UTC" },
    secrets: { DB_PASSWORD: "privée", API_TOKEN: "t" },
  });
});

test("applies what a new version of the Dockerfile asks for, or ignores it", async () => {
  const shop = withApp();
  shop.suggestions = [
    { kind: "port", value: "8080", before: "3000", file: "Dockerfile" },
    { kind: "variable", name: "API_KEY", secret: true, file: ".env.example" },
    { kind: "volume", name: "/cache", value: "panier-cache", file: "Dockerfile" },
  ];
  server.alerts = [{ id: "a1", kind: "suggestion", app: "panier", since: shop.created_at }];
  visit("/alerts");
  await expect.element(page.getByText("Le dépôt de panier demande de nouveaux réglages")).toBeVisible();
  await page.getByRole("link", { name: /^Voir l'application/ }).click();
  await expect.element(page.getByText("Port 8080 au lieu de 3000")).toBeVisible();
  await accessible();
  await button("Choisir les réglages").click();
  await dialog().getByRole("checkbox", { name: "Volume pour /cache" }).click();
  await inside("Appliquer et déployer").click();
  await expect.element(dialog().getByText("Donnez une valeur, ou décochez ce réglage.")).toBeVisible();
  await dialog().getByLabelText("Valeur de API_KEY").fill("clé");
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/reglages.png" });
  await inside("Appliquer et déployer").click();
  await expect.element(page.getByText("Les réglages sont appliqués")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/apps/panier/suggestions",
    body: {
      accept: [{ kind: "port" }, { kind: "variable", name: "API_KEY", value: "clé" }],
      ignore: [{ kind: "volume", name: "/cache" }],
    },
  });
  await expect.element(button("Choisir les réglages")).not.toBeInTheDocument();
});

test("ignores all that the repository suggests", async () => {
  const shop = withApp();
  shop.suggestions = [{ kind: "argument", name: "REVISION", file: "Dockerfile" }];
  visit("/apps/panier");
  await button("Tout ignorer").click();
  await expect.element(page.getByText("Les réglages proposés sont ignorés")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ ignore: [{ kind: "argument", name: "REVISION" }] });
});
