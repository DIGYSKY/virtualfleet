import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { fr } from "@/i18n/fr";
import { accessible } from "@/test/accessible";
import { startServer } from "@/test/server";
import { App, newRouter } from "./App";
import { checkRedirect, checkRule, familyOf, sameConfig, tidyRule } from "./firewall";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root | undefined;

beforeEach(async () => {
  await page.viewport(1280, 1000);
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
  server.actor = { kind: "account", name: "camille" };
});
afterEach(() => {
  root?.unmount();
  root = undefined;
  document.body.innerHTML = "";
  server.stop();
});

function visit() {
  const container = document.createElement("div");
  container.id = "root";
  document.body.append(container);
  root = createRoot(container);
  const router = newRouter(createMemoryHistory({ initialEntries: ["/firewall"] }));
  root.render(<App router={router} client={newQueryClient()} />);
}

const button = (name: string | RegExp) => page.getByRole("button", { name, exact: true });
const row = (name: RegExp) => page.getByRole("row", { name });
const choose = async (label: string, option: RegExp) => {
  await page.getByRole("combobox", { name: label }).click();
  await page.getByRole("option", { name: option }).click();
};
const action = async (n: number, name: string) => {
  await button(`Actions de la règle ${n}`).click();
  await page.getByRole("menuitem", { name }).click();
};
const attempt = async () => {
  await button("Essayer").click();
  const dialog = page.getByRole("dialog", { name: "Essayer ces modifications ?" });
  await dialog.getByLabelText("Mot de passe", { exact: true }).fill(server.password);
  return dialog;
};

test("shows the rules, those of the others and the log", async () => {
  visit();
  await expect.element(row(/^1 Autoriser TCP 22/).getByText("192.168.1.0/24")).toBeVisible();
  await expect.element(row(/^3 Bloquer/).getByText("Désactivée")).toBeVisible();
  await expect.element(row(/^4 Règle propre à UFW/).getByText(/^allow vrrp/)).toBeVisible();
  await expect.element(page.getByRole("heading", { name: "Redirections" })).not.toBeInTheDocument();
  await page.getByRole("button", { name: "Docker" }).click();
  await expect.element(page.getByText(/^DOCKER: iifname/)).toBeVisible();
  await button("Lire le journal").click();
  await expect.element(page.getByText("3306/tcp")).toBeVisible();
  await accessible();
  await page.viewport(390, 844);
  await accessible();
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(390);
});

test("tries a rule, then keeps it through a new connection", async () => {
  visit();
  await button("Ajouter une règle").click();
  const dialog = page.getByRole("dialog", { name: "Ajouter une règle" });
  await dialog.getByLabelText("Ports", { exact: false }).first().fill("80000");
  await dialog.getByLabelText("Depuis", { exact: false }).first().fill("maison");
  await button("Ajouter aux modifications").click();
  await expect.element(dialog.getByText(/^Écrivez des ports comme/)).toBeVisible();
  await expect.element(dialog.getByText(/^Écrivez une adresse ou un réseau/)).toBeVisible();
  await accessible();
  await dialog.getByLabelText("Ports", { exact: false }).first().fill("8000-8010, 9000");
  await dialog.getByLabelText("Depuis", { exact: false }).first().fill("10.0.0.0/8");
  await button("Ajouter aux modifications").click();
  await expect.element(dialog).not.toBeInTheDocument();
  await expect.element(row(/^5 Autoriser TCP 8000:8010, 9000/)).toBeVisible();
  await expect.element(page.getByText("Rien n'a encore changé sur le serveur.")).toBeVisible();
  expect(server.changes).toEqual([]);

  server.firewallPlan = {
    session: true,
    outgoing: false,
    closes: [{ protocol: "tcp", port: 22, families: ["ipv6"], role: "ssh", partly: true }],
  };
  server.oldConnections = 3;
  const trial = await attempt();
  await expect.element(trial.getByText("Vous ne pourriez plus revenir d'où vous êtes")).toBeVisible();
  await expect.element(trial.getByText(/^SSH, pour administrer/)).toBeVisible();
  await expect.element(trial.getByText(/22\/tcp, pour une partie des adresses en IPv6/)).toBeVisible();
  await accessible();
  await button("Essayer pendant 2 minutes").click();
  await expect.element(page.getByText("Garder ces règles ?")).toBeVisible();
  await expect.element(page.getByText(/Il reste 1\d\d s/)).toBeVisible();
  expect(server.changes).toMatchObject([
    { rules: [{}, {}, {}, {}, { action: "allow", ports: "8000:8010,9000", from: "10.0.0.0/8" }] },
  ]);
  // Nothing else can change meanwhile.
  await expect.element(button("Ajouter une règle")).toBeDisabled();
  await accessible();
  await button("Garder").click();
  await expect.element(page.getByText("Le pare-feu garde ces règles")).toBeVisible();
  await expect.element(page.getByText("Garder ces règles ?")).not.toBeInTheDocument();
  expect(server.requests.filter((r) => r.includes("/firewall/keep"))).toHaveLength(4);
});

test("keeps the question on screen, and tells when the server is away or went back", async () => {
  await page.viewport(1280, 500);
  visit();
  await action(1, "Désactiver");
  await attempt();
  await button("Essayer pendant 2 minutes").click();
  await expect.element(button("Garder")).toBeInViewport();
  const asked = server.firewall;
  server.down = true;
  await expect
    .element(page.getByText("Le serveur ne répond plus d'ici"), { timeout: 12_000 })
    .toBeInViewport();
  await expect.element(page.getByText("Garder ces règles ?")).not.toBeInTheDocument();
  await accessible();
  server.down = false;
  server.firewall = {
    ...asked,
    trial: { id: "t1", phase: "undone", cause: "expired", started: asked.trial?.started ?? "" },
  };
  const said = page.getByRole("dialog", { name: "Le dernier changement a été annulé" });
  await expect.element(said.getByText("Personne ne l'a gardé à temps."), { timeout: 12_000 }).toBeVisible();
});

test("moves, turns off and deletes rules, and forgets it all", async () => {
  visit();
  await action(2, "Monter");
  await expect.element(row(/^1 Autoriser TCP 80, 443/)).toBeVisible();
  await action(1, "Désactiver");
  await expect.element(row(/^1 Autoriser/).getByText("Désactivée")).toBeVisible();
  await action(4, "Supprimer");
  await expect.element(row(/^4 /)).not.toBeInTheDocument();
  await button("Oublier").click();
  await expect.element(row(/^1 Autoriser TCP 22/)).toBeVisible();
  await expect.element(row(/^4 Règle propre à UFW/)).toBeVisible();
  await expect.element(button("Essayer")).not.toBeInTheDocument();
  await button("Actions de la règle 4").click();
  await expect
    .element(page.getByRole("menuitem", { name: /Modifier/ }))
    .toHaveAttribute("aria-disabled", "true");
});

test("changes the program, and says what it loses", async () => {
  visit();
  await choose("Programme", /^nftables/);
  await expect.element(page.getByText("nftables ne sait pas reprendre ces règles")).toBeVisible();
  await expect.element(row(/^4 /)).not.toBeInTheDocument();
  await button("Ajouter une redirection").click();
  const dialog = page.getByRole("dialog", { name: "Ajouter une redirection" });
  await button("Ajouter aux modifications").click();
  await expect.element(dialog.getByText("Écrivez un port, de 1 à 65535.")).toBeVisible();
  await accessible();
  await dialog.getByLabelText("Port du serveur").fill("2222");
  await dialog.getByLabelText("Vers").fill("192.168.1.20:22");
  await button("Ajouter aux modifications").click();
  await expect.element(row(/^2222\/tcp 192\.168\.1\.20:22/)).toBeVisible();
  await choose("Ce qui entre", /^Refuser/);
  await accessible();
  const trial = await attempt();
  await expect.element(trial.getByText("Aucun port utilisé ne se ferme")).toBeVisible();
  await button("Essayer pendant 2 minutes").click();
  await expect.element(page.getByText("Garder ces règles ?")).toBeVisible();
  expect(server.changes).toMatchObject([
    { driver: "nftables", defaults: { in: "reject" }, redirects: [{ port: 2222, to: "192.168.1.20:22" }] },
  ]);
  await button("Annuler maintenant").click();
  await expect.element(page.getByText("Le dernier changement a été annulé")).toBeVisible();
});

test("asks for the password again, and says what the node refuses", async () => {
  visit();
  await page.getByRole("checkbox", { name: "Le pare-feu filtre ce qui passe" }).click();
  const dialog = await attempt();
  await dialog.getByLabelText("Mot de passe", { exact: true }).fill("hunter2");
  await button("Essayer pendant 2 minutes").click();
  await expect.element(dialog.getByText(fr.account.wrong)).toBeVisible();
  expect(server.changes).toEqual([]);
  await dialog.getByRole("button", { name: "Annuler" }).click();
  server.refusal = "rule 2: not so";
  await button("Essayer").click();
  await expect.element(page.getByText("Ces modifications ne conviennent pas")).toBeVisible();
  await expect.element(button("Essayer pendant 2 minutes")).toBeDisabled();
});

test("needs an account, not the administration token", async () => {
  server.actor = { kind: "admin_token" };
  visit();
  await expect.element(page.getByText(fr.firewall.needsAccount)).toBeVisible();
  await expect.element(button("Ajouter une règle")).toBeDisabled();
});

test("only shows what another program holds", async () => {
  server.firewall.blocker = "firewalld";
  visit();
  await expect.element(page.getByText("firewalld tient le pare-feu de ce serveur")).toBeVisible();
  await expect.element(button("Ajouter une règle")).not.toBeInTheDocument();
});

test("is closed to those who are not administrators", async () => {
  server.role = "operator";
  visit();
  await expect.element(page.getByText(/^Il faut le rôle Administrateur/).last()).toBeVisible();
  await expect.element(button("Ajouter une règle")).not.toBeInTheDocument();
  expect(server.requests.filter((r) => r.includes("/firewall"))).toEqual([]);
});

test("knows what a rule may be", () => {
  const rule = { action: "allow", direction: "in" } as const;
  for (const [text, family] of [
    ["10.0.0.1", 4],
    ["10.0.0.0/8", 4],
    ["fd00::/8", 6],
    ["10.0.0.256", undefined],
    ["10.0.0.0/33", undefined],
    ["exemple.fr", undefined],
  ] as const)
    expect(familyOf(text), text).toBe(family);
  expect(checkRule(fr, { ...rule, ports: "80,443" }).ports).toBe(fr.firewall.errors.severalPorts);
  expect(checkRule(fr, { ...rule, protocol: "tcp", ports: "90:80" }).ports).toBe(fr.firewall.errors.ports);
  expect(checkRule(fr, { ...rule, from: "10.0.0.1", to: "fd00::1" }).to).toBe(fr.firewall.errors.families);
  expect(checkRule(fr, { ...rule, enter: "eth0 x" }).enter).toBe(fr.firewall.errors.card);
  expect(
    tidyRule({ ...rule, protocol: "icmp", ports: "22", leave: "eth0", from: " 10.0.0.1 ", family: "ipv4" }),
  ).toEqual({
    ...rule,
    protocol: "icmp",
    from: "10.0.0.1",
  });
  for (const to of ["8080", "192.168.1.20:80", "[fd00::1]:80"])
    expect(checkRedirect(fr, { port: "80", to, from: "" }), to).toEqual({});
  for (const to of ["", "192.168.1.20", "maison:80", "192.168.1.0/24:80", "fd00::1"])
    expect(checkRedirect(fr, { port: "80", to, from: "" }).to, to).toBe(fr.firewall.errors.target);
  const config = server.firewall.config;
  expect(sameConfig(config, { ...config, redirects: [] })).toBe(true);
  expect(sameConfig(config, { ...config, rules: config.rules?.slice(1) })).toBe(false);
});
