import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import type { Account, AuditEntry, Role } from "@/api/client";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { fromMenu } from "@/test/menu";
import { approval, entrypoint, startServer } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;

beforeEach(() => {
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
});
afterEach(async () => {
  await page.viewport(1280, 900);
  root.unmount();
  document.body.innerHTML = "";
  server.stop();
});

function visit(address: string) {
  const container = document.createElement("div");
  container.id = "root";
  document.body.append(container);
  const router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root = createRoot(container);
  root.render(<App router={router} client={newQueryClient()} />);
  return router;
}

const at = "2026-12-22T12:00:00Z";
const button = (name: string | RegExp) => page.getByRole("button", { name, exact: true });
const heading = (name: string | RegExp) => page.getByRole("heading", { name, exact: true });
const field = (name: string) => page.getByLabelText(name, { exact: true });
const text = (words: string | RegExp) => page.getByText(words);
const option = (name: string) => page.getByRole("option", { name, exact: true });

const account = (name: string, role: Role, over: Partial<Account> = {}): Account => ({
  name,
  role,
  state: "active",
  totp: false,
  created_at: at,
  last_login_at: at,
  ...over,
});

const as = (name: string, role: Role) => {
  Object.assign(server, { actor: { kind: "account", name }, role });
  if (!server.accounts.length) server.accounts = [account(name, role)];
};

test("logs in with an account, then with its code", async () => {
  server.session = false;
  server.totp = true;
  server.accounts = [account("camille", "admin")];
  visit("/instances");
  await expect.element(heading("Se connecter à noeud-1")).toBeVisible();
  await accessible();
  await button("Continuer").click();
  await expect.element(text("Saisissez le nom du compte.")).toBeVisible();
  await expect.element(field("Nom du compte")).toHaveFocus();
  await field("Nom du compte").fill("camille");
  await field("Mot de passe").fill("wrong");
  await userEvent.keyboard("{Enter}");
  await expect.element(text("Nom ou mot de passe incorrect.")).toBeVisible();
  await field("Mot de passe").fill(server.password);
  await userEvent.keyboard("{Enter}");
  await expect.element(heading("Code à usage unique")).toBeVisible();
  await expect.element(field("Code")).toHaveFocus();
  await accessible();
  await field("Code").fill("999999");
  await userEvent.keyboard("{Enter}");
  await expect.element(text(/Ce code n'est pas le bon/)).toBeVisible();
  await button("Utiliser un code de secours").click();
  await field("Code de secours").fill("aaaa-bbbb");
  await button("Se connecter").click();
  await expect.element(heading("Instances")).toBeVisible();
  await expect.element(button("camille")).toBeVisible();
});

test("the first visit creates the first account, turns its codes on, then shows the node", async () => {
  server.session = false;
  server.setup = "ABCD-EFGH-JKLM";
  visit("/");
  await expect.element(heading("Créer le compte administrateur")).toBeVisible();
  await accessible();
  await field("Code d'installation").fill("nope");
  await field("Nom du compte").fill("Camille");
  await field("Mot de passe, 12 caractères ou plus").fill("court");
  await button("Créer le compte").click();
  await expect.element(text(/Le nom commence par une lettre/)).toBeVisible();
  await expect.element(text("Il manque 7 caractères au mot de passe.")).toBeVisible();
  await field("Nom du compte").fill("camille");
  await field("Mot de passe, 12 caractères ou plus").fill(server.password);
  await button("Créer le compte").click();
  await expect.element(text(/Ce code n'est pas le bon/)).toBeVisible();
  await field("Code d'installation").fill(server.setup);
  await button("Créer le compte").click();

  await expect.element(heading("Activer la double authentification")).toBeVisible();
  await expect.element(page.getByRole("img", { name: "Code QR de la clé" })).toBeVisible();
  await accessible();
  await field("Code à 6 chiffres").fill("000000");
  await button("Activer").click();
  await expect.element(text(/Vérifiez l'heure du téléphone/)).toBeVisible();
  await field("Code à 6 chiffres").fill("123 456");
  await button("Activer").click();
  await expect.element(text(/abcd-efg0/)).toBeVisible();
  await accessible();
  await button("J'ai noté ces codes").click();
  await expect.element(heading("1 conteneur trouvé, laissé intact")).toBeVisible();
  expect(text(/n'est pas activée/).elements()).toHaveLength(0);
  await button("Voir le nœud").click();
  await expect.element(button("camille")).toBeVisible();
});

test("the first visit can wait: the administration token still opens the node", async () => {
  server.session = false;
  server.setup = "ABCD-EFGH-JKLM";
  visit("/instances");
  await button("Se connecter avec le jeton d'administration").click();
  await field("Jeton d'administration").fill("secret");
  await userEvent.keyboard("{Enter}");
  await expect.element(heading("Instances")).toBeVisible();
});

test("an invitation opens the account that it names", async () => {
  server.session = false;
  server.invitation = "TICKET";
  const router = visit("/invitation#TICKET");
  await expect.element(heading("Bienvenue, dora")).toBeVisible();
  await accessible();
  await field("Mot de passe, 12 caractères ou plus").fill("dora-dora");
  await button("Ouvrir le compte").click();
  await expect.element(text("Il manque 3 caractères au mot de passe.")).toBeVisible();
  await field("Mot de passe, 12 caractères ou plus").fill("a much better one");
  await button("Ouvrir le compte").click();
  await expect.element(heading("Activer la double authentification")).toBeVisible();
  expect(router.state.location.hash).toBe("");
  await button("Plus tard").click();
  await expect.element(button("dora Opérateur")).toBeVisible();
  expect(router.state.location.pathname).toBe("/");
});

test("an invitation that was used says so", async () => {
  server.session = false;
  visit("/invitation#OLD");
  await expect.element(heading("Ce lien ne fonctionne plus")).toBeVisible();
  await accessible();
  await button("Aller à la connexion").click();
  await expect.element(heading("Se connecter à noeud-1")).toBeVisible();
});

test("a read-only account sees everything and can change nothing", async () => {
  as("eve", "viewer");
  server.entrypoints = [entrypoint({ name: "site-in" })];
  visit("/instances");
  const stop = button("Arrêter web");
  await expect.element(stop).toHaveAttribute("aria-disabled", "true");
  await expect.element(stop).toHaveAccessibleDescription(/Il faut le rôle Opérateur/);
  await stop.click({ force: true });
  await expect
    .element(
      page
        .getByRole("dialog")
        .getByText(/Rôle actuel : Lecture seule/)
        .first(),
    )
    .toBeVisible();
  await accessible();
  await userEvent.keyboard("{Escape}");
  root.unmount();

  visit("/instances/web?view=console");
  await expect.element(heading("La console demande le rôle Opérateur")).toBeVisible();
  await expect.element(await fromMenu("Supprimer")).toHaveAttribute("aria-disabled", "true");
  await userEvent.keyboard("{Escape}");
  await accessible();
  root.unmount();

  visit("/traffic/site-in?view=configuration");
  await expect.element(text("Cette page est en consultation, rôle Lecture seule")).toBeVisible();
  await expect.element(button("Appliquer")).toBeDisabled();
  await expect.element(await fromMenu("Supprimer")).toHaveAttribute("aria-disabled", "true");
  await userEvent.keyboard("{Escape}");
  await accessible();
  root.unmount();

  visit("/settings");
  await expect.element(page.getByRole("checkbox").first()).toHaveAttribute("aria-disabled", "true");
  await accessible();
  root.unmount();

  for (const address of ["/settings/accounts", "/settings/tokens", "/approvals", "/activity?view=audit"]) {
    visit(address);
    await expect.element(text(/Il faut le rôle Administrateur.*peut changer votre rôle/)).toBeVisible();
    root.unmount();
  }
  visit("/alerts");
  await expect.element(button(/^Vu/)).toHaveAttribute("aria-disabled", "true");
  expect(server.requests).toEqual([]);
});

test("an operator operates, without creating nor deleting", async () => {
  as("dora", "operator");
  visit("/instances/web");
  await expect.element(await fromMenu("Supprimer")).toHaveAttribute("aria-disabled", "true");
  await userEvent.keyboard("{Escape}");
  await button("Arrêter").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Arrêter" }).click();
  await expect.poll(() => server.requests).toEqual(["POST /instances/web/stop?type=ctr"]);
});

test("a role that changes takes effect at once", async () => {
  as("dora", "operator");
  visit("/instances");
  await expect.element(button("dora Opérateur")).toBeVisible();
  server.role = "viewer";
  server.cut();
  server.reconnect();
  await expect.element(button("dora Lecture seule")).toBeVisible();
  await expect.element(button("Arrêter web")).toHaveAttribute("aria-disabled", "true");
});

test("manages the accounts", async () => {
  server.accounts = [
    account("camille", "admin", { totp: true }),
    account("dora", "viewer"),
    account("eve", "operator", { state: "expired", last_login_at: undefined }),
  ];
  as("camille", "admin");
  visit("/settings/accounts");
  await expect.element(text("Votre compte")).toBeVisible();
  await expect.element(text("Il faut garder au moins un administrateur.")).toBeVisible();
  await expect.element(button("Retirer camille")).toBeDisabled();
  await accessible();

  await page.getByRole("combobox", { name: "Rôle de dora" }).click();
  await option("Administrateur").click();
  await expect.element(text("dora a maintenant le rôle Administrateur")).toBeVisible();
  await expect.element(button("Retirer camille")).toBeEnabled();

  await field("Nom du compte").fill("dora");
  await button("Créer le lien").click();
  await expect.element(text("Ce nom est déjà pris.")).toBeVisible();
  await field("Nom du compte").fill("franz");
  await button("Créer le lien").click();
  await expect
    .element(
      page
        .getByRole("dialog")
        .getByText(/\/invitation#LINK/)
        .first(),
    )
    .toBeVisible();
  await accessible();
  await button("J'ai copié").click();
  await expect.element(button("Retirer franz")).toBeVisible();

  server.tokens = [{ name: "ci", role: "viewer", owner: "dora", created_at: at }];
  server.emit("operation");
  await button("Retirer dora").click();
  const question = page.getByRole("alertdialog");
  await expect.element(question.getByText(/Ses jetons d'API sont révoqués : ci\./).first()).toBeVisible();
  await question.getByRole("button", { name: "Retirer" }).click();
  await expect.element(text("dora est retiré")).toBeVisible();
  await expect.poll(() => server.accounts.map((a) => a.name)).toEqual(["camille", "eve", "franz"]);
});

test("asks before someone lowers their own role", async () => {
  server.accounts = [account("camille", "admin"), account("dora", "admin")];
  as("camille", "admin");
  visit("/settings/accounts");
  await page.getByRole("combobox", { name: "Rôle de camille" }).click();
  await option("Lecture seule").click();
  expect(server.requests).toEqual([]);
  await button("Changer mon rôle").click();
  await expect.element(text(/Il faut le rôle Administrateur.*peut changer votre rôle/)).toBeVisible();
});

test("creates a token that shows once, and revokes it", async () => {
  visit("/settings/tokens");
  await expect.element(text("Aucun jeton pour l'instant")).toBeVisible();
  await field("Nom").fill("ci");
  await page.getByRole("combobox", { name: "Durée" }).click();
  await option("Sans expiration").click();
  await expect.element(text("Ce jeton restera valable jusqu'à sa révocation.")).toBeVisible();
  await expect.element(text(/le révoquer à la main/)).toBeVisible();
  await page.getByRole("combobox", { name: "Droits" }).click();
  await option("Administrateur").click();
  await expect.element(text(/un accès complet et durable/)).toBeVisible();
  await accessible();
  await button("Créer le jeton").click();
  await expect
    .element(
      page
        .getByRole("dialog")
        .getByText(/virtualfleet_SECRET/)
        .first(),
    )
    .toBeVisible();
  await accessible();
  await button("J'ai copié").click();
  await expect.element(text("N'expire jamais")).toBeVisible();
  expect(document.body.textContent).not.toContain("virtualfleet_SECRET");
  expect(server.changes).toEqual([{ name: "ci", role: "admin", days: 0 }]);
  await button("Révoquer ci").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Révoquer" }).click();
  await expect.element(text("Le jeton ci est révoqué")).toBeVisible();
});

test("creates the token of an agent, and says how it connects", async () => {
  visit("/settings/tokens");
  await field("Nom").fill("claude");
  await page.getByRole("checkbox", { name: "Pour un agent IA" }).click();
  await expect.element(text("Il lit, et rien d'autre.")).toBeVisible();
  await expect
    .element(page.getByRole("checkbox", { name: "Demander aussi l'accord pour déployer" }))
    .not.toBeInTheDocument();
  await page.getByRole("combobox", { name: "Droits" }).click();
  await option("Administrateur").click();
  await page.getByRole("checkbox", { name: "Demander aussi l'accord pour déployer" }).click();
  await page
    .getByRole("checkbox", { name: "Demander aussi l'accord pour démarrer, arrêter et redémarrer" })
    .click();
  await accessible();
  await button("Créer le jeton").click();
  await expect
    .element(
      text(/^claude mcp add --transport http virtualfleet http.+\/mcp --header "Authorization: Bearer/),
    )
    .toBeVisible();
  await accessible();
  await button("J'ai copié").click();
  expect(server.changes).toEqual([
    {
      name: "claude",
      role: "admin",
      days: 90,
      agent: true,
      ask_to_deploy: true,
      ask_to_operate: true,
    },
  ]);
  await expect.element(text("Agent IA, accord aussi pour déployer et arrêter")).toBeVisible();
});

test("answers what the agents ask for", async () => {
  as("camille", "admin");
  server.approvals = [
    approval({ id: "a1" }),
    approval({
      id: "a2",
      action: "changeInstance",
      method: "PATCH",
      body: { memory: 1024 ** 3, command: ["sh", "-c", "curl exemple.fr"] },
      plan: {
        actions: ["change the container web"],
        changes: [{ setting: "memory", before: 512 * 1024 ** 2, after: 1024 ** 3, effect: "live" }],
      },
    }),
    approval({ id: "a3", target: "changed", plan: { actions: ["x"] }, method: "POST" }),
    approval({ id: "a4", target: "ancien", status: "expired" }),
  ];
  visit("/approvals");
  await expect.element(heading("Suppression : web")).toBeVisible();
  await expect.element(text(/curl exemple\.fr/)).toBeVisible();
  await expect.element(page.getByRole("row", { name: /Mémoire.*512.*1/ })).toBeVisible();
  await expect.element(page.getByRole("row", { name: /ancien.*Expirée/ })).toBeVisible();
  await accessible();

  await button("Refuser : Modification : web").click();
  await accessible();
  await field("Raison").fill("pas ce soir");
  await page.getByRole("dialog").getByRole("button", { name: "Refuser" }).click();
  await expect.element(page.getByRole("row", { name: /Modification.*Refusée.*pas ce soir/ })).toBeVisible();

  await button("Accepter : Suppression : changed").click();
  await expect.element(text(/l'agent doit la refaire/)).toBeVisible();

  await button("Accepter : Suppression : web").click();
  expect(server.approvals[0]?.status).toBe("waiting");
  await page.getByRole("alertdialog").getByRole("button", { name: "Accepter" }).click();
  await expect.element(text("La demande est acceptée")).toBeVisible();
  await expect.element(text("Aucun agent n'attend de réponse")).toBeVisible();
  await expect.element(page.getByRole("row", { name: /Suppression : web.*Acceptée.*camille/ })).toBeVisible();
});

test("changes a password, and turns the double authentication on then off", async () => {
  as("camille", "admin");
  visit("/account");
  await field("Mot de passe actuel").fill("wrong");
  await field("Nouveau mot de passe, 12 caractères ou plus").fill("another good password");
  await button("Changer le mot de passe").click();
  await expect.element(text("Ce n'est pas le mot de passe actuel.")).toBeVisible();
  await field("Mot de passe actuel").fill(server.password);
  await button("Changer le mot de passe").click();
  await expect.element(text(/Le mot de passe est changé/)).toBeVisible();
  await accessible();

  await button("Activer").click();
  await field("Mot de passe actuel").last().fill(server.password);
  await button("Continuer").click();
  await field("Code à 6 chiffres").fill("123456");
  await button("Activer").click();
  await button("J'ai noté ces codes").click();
  await expect.element(text(/10 codes de secours restants/)).toBeVisible();
  await button("Désactiver").click();
  await field("Mot de passe actuel").last().fill(server.password);
  await button("Désactiver").click();
  await expect.element(text("Pas encore activée")).toBeVisible();
});

const audited = (over: Partial<AuditEntry> & Pick<AuditEntry, "id" | "action">): AuditEntry => ({
  time: at,
  actor: { kind: "account", name: "camille" },
  role: "admin",
  result: "done",
  via: "web",
  address: "192.168.1.20",
  ...over,
});

test("tells who did what, and finds it again", async () => {
  server.audit = [
    audited({
      id: 9,
      action: "stopInstance",
      target: "web",
      actor: { kind: "account", name: "eve" },
      role: "viewer",
      result: "refused",
      code: "forbidden",
    }),
    audited({
      id: 8,
      action: "scale",
      target: "api",
      actor: { kind: "token", name: "ci" },
      via: "api",
      details: { replicas: "3" },
    }),
    audited({
      id: 7,
      action: "changeAccount",
      target: "dora",
      details: { from: "viewer", role: "operator" },
    }),
    audited({
      id: 6,
      action: "closeConsole",
      target: "web",
      details: { mode: "shell", lasted: "6m0s" },
    }),
    ...Array.from({ length: 60 }, (_, i) => audited({ id: 5 - i, action: "closeSession" })),
  ];
  const router = visit("/activity?view=audit");
  await expect.element(button("Refus 1")).toBeVisible();
  await button(/Détails : Arrêt web/).click();
  await expect.element(text("Le rôle Lecture seule ne permet pas : arrêt.")).toBeVisible();
  await expect.element(text("Interface web, 192.168.1.20")).toBeVisible();
  await button(/Détails : Changement de capacité api/).click();
  await expect.element(text("API, Jeton ci, 192.168.1.20")).toBeVisible();
  await button(/Détails : Changement de rôle dora/).click();
  await expect.element(text("Lecture seule devient Opérateur.")).toBeVisible();
  await button(/Détails : Fermeture de la console web/).click();
  await expect.element(text(/Session de 6 min 00/)).toBeVisible();
  await accessible();

  await button("Afficher la suite").click();
  await expect.poll(() => page.getByRole("row").elements().length).toBe(1 + 64 + 4);

  await page.getByRole("searchbox").fill("capacité");
  await expect.poll(() => page.getByRole("row").elements().length).toBe(3);
  expect(server.auditSearches.at(-1)).toContain("action=scale");
  await page.getByRole("searchbox").fill("rien du tout");
  await button("Effacer les filtres").click();
  await page.getByRole("combobox", { name: "Auteur" }).click();
  await option("Jeton ci").click();
  await expect.poll(() => page.getByRole("row").elements().length).toBe(3);
  expect(router.state.location.search).toEqual({ view: "audit", who: "token:ci" });
});

test("everyone sees the activity, on a phone too", async () => {
  as("eve", "viewer");
  const done = { type: "ctr" as const, created_at: at, finished_at: at };
  server.operations = [
    {
      ...done,
      id: "a",
      action: "stop",
      instance: "web",
      status: "succeeded",
      actor: { kind: "local", name: "root" },
    },
    { ...done, id: "b", action: "start", instance: "tableur", status: "failed", error: "no room left" },
  ];
  await page.viewport(390, 800);
  visit("/activity");
  await button("Échecs 1").click();
  await button(/tableur/).click();
  await expect.element(page.getByText("no room left").first()).toBeVisible();
  await expect.poll(() => document.documentElement.scrollWidth).toBeLessThanOrEqual(390);
  await accessible();
});

test("on a phone, a table shows all of each row, with its headers", async () => {
  as("camille", "admin");
  await page.viewport(390, 800);
  visit("/settings/accounts");
  const table = page.getByRole("table", { name: "Comptes" }).or(page.getByRole("table")).first();
  await expect.element(table.getByRole("row").first()).toBeVisible();
  const box = page.getByRole("region", { name: "Comptes" }).last().element();
  expect(box.scrollWidth).toBeLessThanOrEqual(box.clientWidth);
  const role = document.querySelector("td[data-label]");
  expect(role && getComputedStyle(role, "::before").content).toBe('"Rôle"');
  await accessible();
});

test("a bad invitation does not log out whoever opens it", async () => {
  visit("/invitation#OLD");
  await expect.element(heading("Ce lien ne fonctionne plus")).toBeVisible();
  await button("Aller à la connexion").click();
  await expect.element(button("Jeton d'administration")).toBeVisible();
});

test("the first visit gives way when someone else was faster", async () => {
  server.session = false;
  server.setup = "ABCD-EFGH-JKLM";
  visit("/");
  await field("Code d'installation").fill("ABCD-EFGH-JKLM");
  await field("Nom du compte").fill("dora");
  await field("Mot de passe, 12 caractères ou plus").fill(server.password);
  server.setup = "";
  await button("Créer le compte").click();
  await expect.element(heading("Se connecter à noeud-1")).toBeVisible();
});

test("tells the refusals that are not about a role", async () => {
  server.audit = [
    audited({
      id: 2,
      action: "createToken",
      target: "x",
      result: "refused",
      code: "forbidden",
      details: { needs: "person" },
    }),
    audited({
      id: 1,
      action: "openSession",
      target: "camille",
      result: "refused",
      code: "code_required",
      role: undefined,
    }),
  ];
  visit("/activity?view=audit");
  await button(/Détails : Création d'un jeton/).click();
  await expect.element(text(/ne gère ni les comptes ni les jetons/)).toBeVisible();
  await button(/Détails : Connexion camille/).click();
  await expect.element(text(/aucun code n'a suivi/)).toBeVisible();
});
