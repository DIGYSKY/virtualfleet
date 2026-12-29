import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { app, domain, group, previews, release, startServer } from "@/test/server";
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
const field = (name: string) => dialog().getByRole("textbox", { name, exact: true });
const card = () => page.getByRole("region", { name: "Aperçus", exact: true });

const at = "2026-12-24T09:00:00Z";
const live = release({ number: 2, status: "live" });

function withApp(over: Parameters<typeof app>[0]) {
  const shop = app({ instance: "panier", state: "running", live, latest: live, ...over });
  server.projects = [{ name: "boutique", isolated: true, created_at: at, apps: [shop] }];
  server.releases = { [shop.name]: [live] };
  server.domains = [domain({ name: "exemple.fr" })];
  return shop;
}

/** Four pull requests: one online, one that failed, one of a fork, one without room. */
function withPreviews() {
  withApp({ name: "panier", forge: "github", previews: true });
  const child = (number: number, last: typeof live) =>
    app({
      name: `panier-pr-${number}`,
      branch: number === 12 ? "filtres" : "paiement",
      instance: `panier-pr-${number}`,
      state: "running",
      latest: last,
      live: last.status === "live" ? last : undefined,
      preview: {
        app: "panier",
        key: String(number),
        kind: "pull",
        number,
        title: "Filtrer par taille",
        url: `https://github.com/dora/panier/pull/${number}`,
        address: `https://panier-${number}.apercu.exemple.fr`,
      },
    });
  const pull = {
    kind: "pull",
    manual: false,
    waiting: false,
    author: "dora",
    commit: "0123456789abcdef",
    fork: false,
    updated_at: at,
  } as const;
  server.previews.panier = previews({
    enabled: true,
    domain: "apercu.exemple.fr",
    variables: ["API_URL"],
    group: "boutique-previews",
    looked_at: at,
    items: [
      {
        ...pull,
        key: "12",
        number: 12,
        title: "Filtrer par taille",
        branch: "filtres",
        url: "https://github.com/dora/panier/pull/12",
        app: child(12, live),
        address: "https://panier-12.apercu.exemple.fr",
        until: "2026-12-31T09:00:00Z",
      },
      {
        ...pull,
        key: "11",
        number: 11,
        title: "Payer en trois fois",
        branch: "paiement",
        url: "https://github.com/dora/panier/pull/11",
        app: child(11, release({ number: 1, status: "failed", error: "the build stopped" })),
        address: "https://panier-11.apercu.exemple.fr",
        until: "2026-12-30T09:00:00Z",
      },
      {
        ...pull,
        key: "10",
        number: 10,
        title: "Corrige une faute",
        branch: "main",
        author: "inconnu",
        fork: true,
        reason: "fork",
      },
      { ...pull, key: "9", number: 9, title: "Change la police", branch: "police", reason: "limit" },
    ],
  });
  server.releases["panier-pr-12"] = [live];
}

test("turns previews on, with values of their own for the variables", async () => {
  withApp({ name: "panier", forge: "github" });
  server.previews.panier = previews({ missing: ["DATABASE_PASSWORD", "MODE"] });
  visit("/apps/panier?view=previews");
  await button("Activer les aperçus").click();
  await expect.element(field("Adresse des aperçus")).toHaveValue("apercu");
  await expect.element(dialog().getByText(/panier-12\.apercu\.exemple\.fr/)).toBeVisible();
  await field("Aperçus en même temps").fill("50");
  await inside("Activer les aperçus").click();
  await expect.element(dialog().getByText("Entre 1 et 20.")).toBeVisible();
  await field("Aperçus en même temps").fill("5");
  await dialog().getByLabelText("DATABASE_PASSWORD", { exact: true }).fill("essai");
  await inside("Ajouter une variable").click();
  await field("Nom").fill("2x");
  await expect.element(dialog().getByText(/sans commencer par un chiffre/)).toBeVisible();
  await field("Nom").fill("DEBUG");
  await field("Valeur").fill("1");
  // A value never ends up in the history of a shell.
  const command =
    "vfctl previews panier on domain=apercu.exemple.fr max=5 secret-file.DATABASE_PASSWORD=DATABASE_PASSWORD.txt var.MODE= secret-file.DEBUG=DEBUG.txt";
  await expect.element(dialog().getByText(command)).toBeVisible();
  await accessible();
  await inside("Activer les aperçus").click();
  await expect.element(page.getByText("Les aperçus sont activés")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/apps/panier/previews",
    body: {
      enabled: true,
      domain: "apercu.exemple.fr",
      max: 5,
      variables: { DATABASE_PASSWORD: "essai", MODE: "", DEBUG: "1" },
    },
  });
  await expect.element(card().getByText("VirtualFleet n'a pas encore lu le dépôt.")).toBeVisible();
});

test("says what previews need", async () => {
  withApp({ name: "panier" });
  visit("/apps/panier?view=previews");
  await expect.element(card().getByText(/Il faut un accès à la forge/)).toBeVisible();
  await expect.element(button("Activer les aperçus")).not.toBeInTheDocument();
  root.unmount();
  document.body.innerHTML = "";

  withApp({ name: "panier", forge: "github" });
  server.domains = [];
  visit("/apps/panier?view=previews");
  await button("Activer les aperçus").click();
  await expect.element(dialog().getByText("Il faut un domaine géré par VirtualFleet")).toBeVisible();
  await expect.element(inside("Activer les aperçus")).toBeDisabled();
});

test("lists the pull requests, and acts on their previews", async () => {
  withPreviews();
  visit("/apps/panier?view=previews");
  await expect.element(card().getByText("2 sur 3, 7 jours sans commit au plus")).toBeVisible();
  await expect
    .element(card().getByRole("link", { name: "panier-12.apercu.exemple.fr" }))
    .toHaveAttribute("href", "https://panier-12.apercu.exemple.fr");
  await expect.element(card().getByText("the build stopped")).toBeVisible();
  await expect.element(card().getByText(/elle vient d'un autre dépôt/)).toBeVisible();
  await expect.element(card().getByText(/autant d'aperçus que permis/)).toBeVisible();
  await expect.element(button("Créer l'aperçu de la pull request 10")).not.toBeInTheDocument();
  await expect.element(card().getByRole("link", { name: "panier-pr-11" })).toBeVisible();
  await accessible();

  await button("Redéployer l'aperçu de la pull request 11").click();
  await expect.element(page.getByText("L'aperçu de la pull request 11 se prépare")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/apps/panier/previews/11", body: "POST" });

  await button("Supprimer l'aperçu de la pull request 12").click();
  await alertDialog().getByRole("button", { name: "Supprimer", exact: true }).click();
  await expect.element(card().getByText("Aperçu supprimé, jusqu'au prochain commit.")).toBeVisible();

  await button("Arrêter").click();
  await expect.element(alertDialog().getByText(/1 aperçu disparaît avec ses volumes/)).toBeVisible();
  await alertDialog().getByRole("button", { name: "Arrêter", exact: true }).click();
  await expect.element(button("Activer les aperçus")).toBeVisible();
});

test("changes the settings of the previews, and warns when they move", async () => {
  withPreviews();
  visit("/apps/panier?view=previews");
  await button("Régler").click();
  await expect.element(inside("Enregistrer")).toBeDisabled();
  await expect
    .element(dialog().getByText("Valeur gardée. Saisissez-en une autre pour la remplacer."))
    .toBeVisible();
  await inside("Retirer API_URL").click();
  await field("Adresse des aperçus").fill("essais");
  await expect.element(dialog().getByText(/les aperçus en ligne disparaissent/)).toBeVisible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("Les réglages des aperçus sont enregistrés")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ domain: "essais.exemple.fr", variables: { API_URL: null } });
});

test("chooses what the databases of the previews begin with", async () => {
  withPreviews();
  const database = { engine: "postgresql", mode: "empty", renew: true, limit: 5 * 1024 ** 3 } as const;
  Object.assign(server.previews.panier ?? {}, {
    databases: [
      { ...database, name: "donnees" },
      { ...database, name: "compose/db" },
    ],
  });
  server.projects[0]?.apps.push(
    app({ name: "donnees", template: "postgresql" }),
    app({ name: "recette", template: "postgresql" }),
    app({ name: "cache", template: "valkey" }),
  );
  visit("/apps/panier?view=previews");
  await button("Régler").click();
  const choose = async (label: RegExp, option: string) => {
    await dialog().getByRole("combobox", { name: label }).click();
    await page.getByRole("option", { name: option, exact: true }).click();
  };
  // Staging data cannot replace a service of the file of Compose.
  await dialog()
    .getByRole("combobox", { name: /^Base db/ })
    .click();
  await expect
    .element(page.getByRole("option", { name: "Copie de la production", exact: true }))
    .toBeVisible();
  await expect
    .element(page.getByRole("option", { name: "Recette commune", exact: true }))
    .not.toBeInTheDocument();
  await page.getByRole("option", { name: "Copie de la production", exact: true }).click();
  await expect.element(dialog().getByText("Les aperçus contiendront de vraies données")).toBeVisible();
  await field("Taille maximale").fill("0");
  await choose(/^Base donnees/, "Recette commune");
  await inside("Enregistrer").click();
  await expect.element(dialog().getByText("Choisissez la base de recette.")).toBeVisible();
  await expect.element(dialog().getByText("Entre 0,1 et 1024.")).toBeVisible();
  await field("Taille maximale").fill("2");
  await dialog()
    .getByRole("combobox", { name: /^Base de recette/ })
    .click();
  await expect.element(page.getByRole("option", { name: "cache", exact: true })).not.toBeInTheDocument();
  await page.getByRole("option", { name: "recette", exact: true }).click();
  await accessible();
  await expect
    .element(
      dialog().getByText(
        "vfctl previews panier set db.donnees=staging db-from.donnees=recette db.compose/db=production db-limit.compose/db=2147483648",
      ),
    )
    .toBeVisible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("Les réglages des aperçus sont enregistrés")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    databases: [
      { name: "donnees", mode: "staging", from: "recette" },
      { name: "compose/db", mode: "production", limit: 2 * 1024 ** 3 },
    ],
  });

  await button("Repartir de zéro pour l'aperçu de la pull request 12").click();
  await alertDialog().getByRole("button", { name: "Repartir de zéro", exact: true }).click();
  await expect.element(page.getByText("L'aperçu de la pull request 12 se prépare")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/apps/panier/previews/12", body: "POST?fresh=true" });
});

test("chooses what gets a preview", async () => {
  withPreviews();
  visit("/apps/panier?view=previews");
  await button("Régler").click();
  const check = (name: string) => dialog().getByRole("checkbox", { name, exact: true });
  await check("Même les brouillons").click();
  await field("Avec cette étiquette seulement").fill("preview");
  await field("Branches").fill("develop, feat x");
  await field("Tags").fill("v*-rc*");
  await check("Mettre à jour à chaque commit").click();
  await inside("Enregistrer").click();
  await expect.element(dialog().getByText("Un nom sans espace, de 100 caractères au plus.")).toBeVisible();
  await field("Branches").fill("develop, feat/*");
  await expect
    .element(
      dialog().getByText(
        "vfctl previews panier set drafts=no label=preview 'branches=develop,feat/*' 'tags=v*-rc*' follow=no",
      ),
    )
    .toBeVisible();
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("Les réglages des aperçus sont enregistrés")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    triggers: {
      drafts: false,
      label: "preview",
      branches: ["develop", "feat/*"],
      tags: "v*-rc*",
      follow: false,
    },
  });
  await button("Régler").click();
  await check("Chaque pull request ouverte").click();
  await expect.element(check("Même les brouillons")).not.toBeInTheDocument();
});

test("makes the preview of a branch or of a commit by hand", async () => {
  withPreviews();
  server.previews.panier?.items.push({
    key: "b-develop",
    kind: "branch",
    number: 0,
    title: "develop",
    branch: "develop",
    commit: "0123456789abcdef",
    fork: false,
    manual: true,
    waiting: true,
    updated_at: at,
    app: app({ name: "panier-b-develop" }),
  });
  visit("/apps/panier?view=previews");
  await expect.element(card().getByText("Branche, à la main")).toBeVisible();
  await expect.element(card().getByText(/Un commit plus récent attend/)).toBeVisible();
  await button("Redéployer l'aperçu de la branche develop").click();
  await expect.element(page.getByText("L'aperçu de la branche develop se prépare")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/apps/panier/previews/b-develop", body: "POST" });

  await button("Créer à la main").click();
  await inside("Créer").click();
  await expect.element(dialog().getByText("Donnez son nom.")).toBeVisible();
  await field("Nom").fill("essai");
  await accessible();
  await inside("Créer").click();
  await expect.element(page.getByText("L'aperçu de la branche essai se prépare")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/apps/panier/previews", body: { branch: "essai" } });

  await button("Créer à la main").click();
  await dialog().getByRole("combobox").click();
  await page.getByRole("option", { name: "Commit", exact: true }).click();
  await field("Commit, en entier").fill("abc");
  await inside("Créer").click();
  await expect.element(dialog().getByText("Donnez ses 40 caractères.")).toBeVisible();
});

test("says what stops the previews", async () => {
  withPreviews();
  Object.assign(server.previews.panier ?? {}, { missing: ["MODE"], error: "the forge does not answer" });
  visit("/apps/panier?view=previews");
  await expect.element(card().getByText("Le dépôt n'a pas pu être lu")).toBeVisible();
  await expect.element(card().getByText("Les aperçus n'ont pas de valeur pour MODE")).toBeVisible();
  await button("Donner une valeur").click();
  await field("MODE").fill("essai");
  await inside("Enregistrer").click();
  await expect.element(card().getByText("Les aperçus n'ont pas de valeur pour MODE")).not.toBeInTheDocument();
});

test("shows and changes the password", async () => {
  withPreviews();
  visit("/apps/panier?view=previews");
  await expect.element(card().getByText("s3same-ouvre")).not.toBeInTheDocument();
  await card().getByRole("button", { name: "Afficher", exact: true }).click();
  await expect.element(card().getByText("s3same-ouvre")).toBeVisible();
  await card().getByRole("button", { name: "Changer", exact: true }).click();
  await dialog()
    .getByLabelText(/^Nouveau mot de passe/)
    .fill("court");
  await expect.element(dialog().getByText("Au moins 8 caractères, ou rien.")).toBeVisible();
  await dialog()
    .getByLabelText(/^Nouveau mot de passe/)
    .fill("");
  await inside("Changer").click();
  await expect.element(card().getByText("choisi-par-virtualfleet")).toBeVisible();
});

test("a preview has its page, without the settings of an app", async () => {
  withPreviews();
  visit("/apps/panier-pr-12");
  await expect.element(page.getByText("Aperçu de la pull request 12 de panier")).toBeVisible();
  await expect
    .element(page.getByRole("link", { name: "Aller à panier" }))
    .toHaveAttribute("href", "/apps/panier");
  await expect.element(page.getByRole("link", { name: "panier-12.apercu.exemple.fr" })).toBeVisible();
  await expect.element(button("Mettre en pause")).not.toBeInTheDocument();
  await expect.element(button("Modifier la construction")).not.toBeInTheDocument();
  await expect.element(card()).not.toBeInTheDocument();
  await accessible();
});

test("the group of the previews stays isolated", async () => {
  server.groups.push(group({ name: "boutique-previews", isolated: true, previews: true }));
  visit("/groups");
  await expect.element(page.getByText("Aperçus", { exact: true })).toBeVisible();
});
