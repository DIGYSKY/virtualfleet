import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { app, databaseUser, release, startServer } from "@/test/server";
import { App, newRouter } from "./App";
import { userCommand } from "./databaseUsers";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;
const at = "2026-12-20T10:00:00Z";

beforeEach(async () => {
  await page.viewport(1280, 1000);
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
  const live = release({ number: 1, status: "live", tag: "18.6" });
  const online = { state: "running" as const, live, latest: live };
  const base = app({ ...online, name: "base", repository: "", template: "postgresql", line: "18" });
  const site = app({
    ...online,
    name: "site",
    links: [{ app: "base", user: "lea", variables: ["DATABASE_URL"] }],
  });
  server.projects = [{ name: "boutique", isolated: true, created_at: at, apps: [base, site] }];
  server.releases = { base: [live], site: [live] };
  server.databases.base = {
    app: "base",
    project: "boutique",
    engine: "postgresql",
    database: "ventes",
    users: [
      databaseUser({ name: "app", kind: "main", profile: "owner" }),
      databaseUser({ name: "lea", profile: "write", secret: "base.lea", apps: ["site"] }),
      databaseUser({
        name: "ancien",
        owns: 3,
        rights: [
          { kind: "table", on: "public.clients", privileges: ["SELECT", "INSERT"] },
          { kind: "table", on: "public.factures", privileges: ["SELECT"] },
          { kind: "schema", on: "public", privileges: ["USAGE"] },
          { kind: "member", on: "pg_monitor", privileges: [] },
        ],
      }),
    ],
    roles: [databaseUser({ name: "lecteurs", kind: "role", profile: "read" })],
  };
  server.secrets = [
    {
      name: "base.lea",
      group: "boutique",
      uses: [{ app: "site", variables: ["DATABASE_URL"], stale: false }],
      value: "mot-de-passe-de-lea",
      created_at: at,
      changed_at: at,
    },
  ];
});
afterEach(() => {
  root?.unmount();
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

const users = "/apps/base?view=users";
const button = (name: string) => page.getByRole("button", { name, exact: true });
const window = (name: string | RegExp) => page.getByRole("dialog", { name });
const question = () => page.getByRole("alertdialog");
const row = (name: string) => page.getByRole("row", { name: new RegExp(`^${name}`) });
const pick = async (who: string, what: string) => {
  await button(`Actions de ${who}`).click();
  await page.getByRole("menuitem", { name: what }).click();
};
const last = () => server.asked.at(-1);

test("shows who may do what, those made by hand included", async () => {
  visit(users);
  await expect.element(row("app").getByText("Principal")).toBeVisible();
  await expect.element(row("app").getByText("Nécessaire à la base")).toBeVisible();
  await expect.element(row("lea").getByText("Lecture et écriture")).toBeVisible();
  await expect.element(row("lea").getByRole("link", { name: "site" })).toBeVisible();
  await expect.element(row("ancien").getByText("SELECT, INSERT : table public.clients")).toBeVisible();
  await expect.element(row("ancien").getByText("membre du rôle pg_monitor")).not.toBeInTheDocument();
  await accessible();
  await button("Voir les 4 droits de ancien").click();
  await expect.element(row("ancien").getByText("membre du rôle pg_monitor")).toBeVisible();
  await page.viewport(390, 800);
  await accessible();
});

test("adds a user with a profile and a role", async () => {
  visit(users);
  await button("Ajouter un utilisateur").click();
  const dialog = window("Ajouter un utilisateur");
  await dialog.getByRole("textbox", { name: "Nom" }).fill("Léa");
  await dialog.getByRole("button", { name: "Ajouter un utilisateur" }).click();
  await expect.element(dialog.getByText(/^Des minuscules sans accent/)).toBeVisible();
  await dialog.getByRole("textbox", { name: "Nom" }).fill("lea");
  await expect.element(dialog.getByText("La base a déjà un utilisateur ou un rôle lea.")).toBeVisible();
  await dialog.getByRole("textbox", { name: "Nom" }).fill("tom");
  await dialog.getByRole("checkbox", { name: "lecteurs" }).click();
  await expect.element(dialog.getByText("vfctl database add-user base tom roles=lecteurs")).toBeVisible();
  await accessible();
  await dialog.getByRole("button", { name: "Ajouter un utilisateur" }).click();
  await expect.element(page.getByText("Son mot de passe est dans le secret base.tom.")).toBeVisible();
  expect(last()).toEqual({
    path: "/apps/base/database/users",
    body: { name: "tom", profile: "none", roles: ["lecteurs"] },
  });
  await expect.element(row("tom").getByText("Par ses rôles : lecteurs")).toBeVisible();
  await expect.element(row("lecteurs").getByText("tom")).toBeVisible();
});

test("changes the rights, the password, and gives it to the apps", async () => {
  visit(users);
  await pick("lea", "Modifier les droits");
  const dialog = window("Modifier les droits de lea");
  await dialog.getByRole("combobox", { name: "Droits sur toute la base" }).click();
  await page.getByRole("option", { name: /^Lecture ?Lire/ }).click();
  await expect.element(dialog.getByText("vfctl database set-user base lea profile=read")).toBeVisible();
  await dialog.getByRole("button", { name: "Enregistrer" }).click();
  await expect.element(page.getByText("Les droits de lea sont enregistrés")).toBeVisible();
  expect(last()?.body).toEqual({ profile: "read", roles: [] });

  await pick("lea", "Voir le mot de passe");
  await expect.element(window("Valeur de boutique/base.lea").getByText("mot-de-passe-de-lea")).toBeVisible();
  await window("Valeur de boutique/base.lea").getByRole("button", { name: "Fermer" }).last().click();

  await pick("lea", "Changer le mot de passe");
  await expect.element(question().getByText("À déployer de nouveau ensuite : site")).toBeVisible();
  await question().getByRole("button", { name: "Changer le mot de passe" }).click();
  const relaunch = window("Donner la nouvelle valeur de base.lea");
  await expect.element(relaunch.getByRole("checkbox", { name: "application site" })).toBeChecked();
  await relaunch.getByRole("button", { name: "Relancer (1)" }).click();
  await expect.element(page.getByText("La relance a commencé")).toBeVisible();
  expect(last()?.body).toEqual({ instances: [], apps: ["site"] });
});

test("disables a user, and gives what it owned to someone else", async () => {
  visit(users);
  await pick("ancien", "Désactiver");
  await question().getByRole("button", { name: "Désactiver" }).click();
  await expect.element(row("ancien").getByText("Désactivé")).toBeVisible();
  await pick("ancien", "Réactiver");
  await expect.element(row("ancien").getByText("Désactivé")).not.toBeInTheDocument();

  await pick("ancien", "Supprimer");
  await expect.element(question().getByText("Il possède 3 tables ou autres objets.")).toBeVisible();
  await question().getByRole("combobox", { name: "Donner ce qu'il possède à" }).click();
  await page.getByRole("option", { name: /^lea/ }).click();
  await question().getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("ancien est supprimé")).toBeVisible();
  expect(last()?.path).toBe("/apps/base/database/users/ancien?give_to=lea");

  await pick("lecteurs", "Supprimer");
  await question().getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("Aucun rôle")).toBeVisible();
  expect(last()?.path).toBe("/apps/base/database/roles/lecteurs");
});

test("does not delete the user of an app, nor shows a password that nobody knows", async () => {
  visit(users);
  await button("Actions de lea").click();
  await expect
    .element(page.getByRole("menuitem", { name: /^Supprimer/ }))
    .toHaveAttribute("aria-disabled", "true");
  await page.getByRole("menuitem", { name: "Modifier les droits" }).click();
  await window("Modifier les droits de lea").getByRole("button", { name: "Annuler" }).click();
  await button("Actions de ancien").click();
  await expect
    .element(page.getByRole("menuitem", { name: /^Voir le mot de passe/ }))
    .toHaveAttribute("aria-disabled", "true");
});

test("has one role at most in MariaDB", async () => {
  const base = server.databases.base;
  if (base) base.engine = "mariadb";
  visit(users);
  await pick("ancien", "Modifier les droits");
  const dialog = window("Modifier les droits de ancien");
  await dialog.getByRole("combobox", { name: "Rôle" }).click();
  await page.getByRole("option", { name: /^lecteurs/ }).click();
  await dialog.getByRole("button", { name: "Enregistrer" }).click();
  await expect.element(row("ancien").getByText("Par ses rôles : lecteurs")).toBeVisible();
  expect(last()?.body).toEqual({ profile: "none", roles: ["lecteurs"] });
});

test("links an app as one of the users", async () => {
  visit("/apps/site?view=configuration");
  await expect.element(page.getByText("comme lea")).toBeVisible();
  await button("Relier").click();
  const dialog = window("Relier site");
  await expect.element(dialog.getByRole("combobox", { name: "Se connecter comme" })).toBeVisible();
  await accessible();
  await dialog.getByRole("combobox", { name: "Se connecter comme" }).click();
  await page.getByRole("option", { name: "Utilisateur principal" }).click();
  await dialog.getByRole("button", { name: "Enregistrer" }).click();
  await expect.element(page.getByText("Les liaisons sont enregistrées")).toBeVisible();
  expect(last()?.body).toEqual({ links: [{ app: "base" }] });
  await button("Relier").click();
  await dialog.getByRole("combobox", { name: "Se connecter comme" }).click();
  await page.getByRole("option", { name: /^lea/ }).click();
  await expect.element(dialog.getByText("vfctl set app site link=lea@base")).toBeVisible();
  await dialog.getByRole("button", { name: "Enregistrer" }).click();
  await expect.poll(() => last()?.body).toEqual({ links: [{ app: "base", user: "lea" }] });
});

test("is only for administrators, and for a database that runs", async () => {
  server.role = "operator";
  visit("/apps/base");
  await expect.element(page.getByRole("link", { name: "Points d'entrée" }).first()).toBeVisible();
  await expect.element(page.getByRole("link", { name: "Utilisateurs", exact: true })).not.toBeInTheDocument();
  root.unmount();
  document.body.innerHTML = "";
  server.role = "admin";
  const base = server.projects[0]?.apps[0];
  if (base) base.state = "stopped";
  visit(users);
  await expect.element(page.getByText(/^La base est arrêtée/)).toBeVisible();
});

test("writes the command", () => {
  const none = { profile: "none", roles: [] } as const;
  expect(userCommand("add", "user", "base", "", none)).toBe("vfctl database add-user base NAME");
  expect(userCommand("add", "role", "base", "equipe", { ...none, profile: "write" })).toBe(
    "vfctl database add-role base equipe profile=write",
  );
  expect(userCommand("set", "user", "base", "lea", none, { profile: "read", roles: ["a"] })).toBe(
    "vfctl database set-user base lea profile=none roles=none",
  );
});
