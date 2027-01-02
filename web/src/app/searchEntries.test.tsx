import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { fr as t } from "@/i18n/fr";
import { isMac } from "@/lib/usKeyboard";
import { accessible } from "@/test/accessible";
import {
  app,
  approval,
  backup,
  databaseUser,
  destination,
  domain,
  entrypoint,
  forge,
  previews,
  routine,
  snapshot,
  startServer,
  subdomain,
} from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;
let router: ReturnType<typeof newRouter>;

const at = "2026-12-01T10:00:00Z";
const hidden = "ne-doit-jamais-sortir";

beforeEach(async () => {
  await page.viewport(1280, 900);
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
  const web = server.instances[0];
  if (web) {
    web.ports = [{ host: 8080, container: 80, protocol: "tcp" }];
    web.settings = { ...web.settings, env: { SECRET: hidden } };
  }
  server.projects = [
    {
      name: "boutique",
      description: "Vente en ligne",
      isolated: false,
      created_at: at,
      apps: [
        app({ name: "vitrine", previews: true, args: { SECRET: hidden } }),
        app({ name: "base", repository: "", template: "postgresql", state: "running" }),
      ],
    },
  ];
  server.databases.base = {
    app: "base",
    project: "boutique",
    engine: "postgresql",
    database: "app",
    users: [databaseUser({ name: "comptable", profile: "read", secret: "base.comptable" })],
    roles: [databaseUser({ name: "lecteurs", kind: "role", profile: "read" })],
  };
  server.previews.vitrine = previews({
    enabled: true,
    items: [
      {
        key: "pr-12",
        number: 12,
        title: "Panier plus clair",
        branch: "panier",
        kind: "pull",
        commit: "",
        fork: false,
        manual: false,
        waiting: false,
        updated_at: at,
      },
    ],
  });
  server.entrypoints = [entrypoint({ name: "vitrine-https", host: "vitrine.exemple.fr" })];
  server.domains = [domain({ name: "exemple.fr" })];
  server.subdomains = [subdomain({ host: "vitrine.exemple.fr" })];
  server.backups = [backup({ id: "b-web-1" })];
  server.snapshots = [snapshot({ name: "avant-travaux", instance: "domotique" })];
  server.destinations = [destination({ name: "coffre-distant" })];
  server.schedules = [
    {
      name: "chaque-nuit",
      destination: "coffre-distant",
      all: false,
      except: [],
      groups: ["maison"],
      instances: [],
      state: false,
      time: "03:00",
      days: [],
      keep: 7,
      keep_days: 0,
      paused: false,
      trial: false,
    },
  ];
  server.routines = [routine({ name: "menage", description: "Vide les vieux fichiers" })];
  server.bridges = {
    items: [
      { name: "br-maison", card: "enp3s0", manager: "networkd", files: [], networks: [], created_at: at },
    ],
  };
  server.scripts = [
    { name: "prepare-debian", description: "Premier démarrage", text: hidden, inputs: [], changed_at: at },
  ];
  server.secrets = [
    { name: "SMTP_PASSWORD", group: "maison", uses: [], value: hidden, created_at: at, changed_at: at },
  ];
  server.registries = [{ host: "registre.exemple.fr", username: "robot", changed_at: at }];
  server.forges = [forge({ name: "forge-maison" })];
  server.dnsAccesses = [{ name: "acces-ovh", type: "ovh", domains: ["exemple.fr"], changed_at: at }];
  server.channels = [
    {
      name: "salon-equipe",
      type: "discord",
      target: hidden,
      signed: false,
      kinds: [],
      only_new: false,
      paused: false,
      language: "fr",
    },
  ];
  server.accounts = [{ name: "dora", role: "viewer", state: "active", totp: false, created_at: at }];
  server.approvals = [approval({ id: "k3m9x2ab", target: "vieux-site", agent: "robot-ia" })];
  server.tokens = [{ name: "grafana", role: "viewer", created_at: at }];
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
  router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root.render(<App router={router} client={newQueryClient()} />);
}

const dialog = () => page.getByRole("dialog", { name: "Rechercher dans VirtualFleet" });
const field = () => dialog().getByRole("combobox");
const option = (name: string | RegExp) => dialog().getByRole("option", { name });
const shortcut = isMac() ? "{Meta>}k{/Meta}" : "{Control>}k{/Control}";
const lit = () => document.querySelector<HTMLElement>("[data-lit]");

async function ask(text: string) {
  if (!dialog().query()) {
    await expect.element(page.getByRole("heading", { level: 1 })).toBeVisible();
    await userEvent.keyboard(shortcut);
  }
  await field().fill(text);
}

/** Follows answers, and looks at what the page then shows. */
async function follow(
  cases: readonly (readonly [text: string, name: RegExp, address: string, spot?: string])[],
) {
  visit("/");
  for (const [text, name, address, spot] of cases) {
    await ask(text);
    await option(name).first().click();
    await expect.poll(() => router.state.location.href, { message: text }).toBe(address);
    if (spot) await expect.poll(() => lit()?.dataset.spot, { message: text }).toBe(spot);
    await expect.element(dialog()).not.toBeInTheDocument();
  }
}

test("finds the apps, the ports and the bridges", () =>
  follow([
    ["vente en ligne", /^boutique/, "/projects/boutique"],
    ["git.exemple.fr/moi", /^vitrine boutique/, "/apps/vitrine"],
    ["panier", /^Panier plus clair vitrine #12/, "/apps/vitrine?view=previews", "pr-12"],
    ["utilisateurs de la base base", /^Utilisateurs de la base base/, "/apps/base?view=users"],
    ["comptable", /^comptable base/, "/apps/base?view=users", "comptable"],
    ["lecteurs", /^lecteurs/, "/apps/base?view=users", "lecteurs"],
    ["8080", /^8080\/tcp web:80/, "/networks", "8080/tcp//ctr/web"],
    ["enp3s0", /^br-maison/, "/networks", "br-maison"],
  ]));

test("finds the disks, the images and the catalog", () =>
  follow([
    ["domotique.qcow2", /^domotique\.qcow2/, "/storage?q=domotique.qcow2", "libvirt/nvme/domotique.qcow2"],
    ["/srv/nvme", /^nvme/, "/storage?view=pools", "nvme"],
    ["site:dev", /^site:dev/, "/storage?view=images", "ctr/site:dev/ba9876543210"],
    ["vieux fichiers", /^menage/, "/routines/menage"],
    ["nextcloud", /^Nextcloud/, "/catalog", "nextcloud"],
  ]));

test("finds the names and the alerts", () =>
  follow([
    ["vitrine-https", /^vitrine-https/, "/traffic/vitrine-https"],
    ["exemple.fr", /^exemple\.fr/, "/domains", "exemple.fr"],
    ["vitrine.exemple", /^vitrine\.exemple\.fr Sous-domaine/, "/domains", "vitrine.exemple.fr"],
    ["sauvegarde arret", /sauvegarde/, "/alerts", "a1"],
    ["robot-ia", /^Suppression : vieux-site/, "/approvals", "k3m9x2ab"],
    ["bureau de camille", /^Autoriser : TCP 22/, "/firewall", "1"],
  ]));

test("finds the backups and where they go", () =>
  follow([
    ["b-web-1", /^web .*nas/, "/backups?q=web", "b-web-1"],
    ["avant-travaux", /^avant-travaux domotique/, "/instances/domotique?view=backups", "avant-travaux"],
    ["chaque-nuit", /^chaque-nuit/, "/backups?view=schedules", "chaque-nuit"],
    ["coffre", /^coffre-distant/, "/backups?view=destinations", "coffre-distant"],
  ]));

test("finds the accounts and the accesses", () =>
  follow([
    ["dora", /^dora/, "/settings/accounts", "dora"],
    ["grafana", /^grafana/, "/settings/tokens", "grafana"],
    ["salon", /^salon-equipe/, "/settings/notifications", "salon-equipe"],
    ["forge-maison", /^forge-maison/, "/projects", "forge-maison"],
    ["acces-ovh", /^acces-ovh/, "/domains", "acces-ovh"],
  ]));

test("finds the registries, the secrets and the scripts", () =>
  follow([
    ["registre.exemple", /^registre\.exemple\.fr/, "/storage?view=images", "registre.exemple.fr"],
    ["smtp", /^SMTP_PASSWORD/, "/settings/secrets", "maison/SMTP_PASSWORD"],
    ["prepare-debian", /^prepare-debian/, "/settings/scripts", "prepare-debian"],
  ]));

/** Every setting of a page, which must be there under the very name that the search gives. */
async function settings(address: string, labels: readonly string[]) {
  for (const label of labels) {
    await ask(label);
    await dialog().getByRole("group", { name: "Réglages" }).getByText(label, { exact: true }).first().click();
    await expect.poll(() => router.state.location.href, { message: label }).toBe(address);
    await expect.poll(() => lit()?.dataset.spot, { message: label }).toBe(label);
    await expect.element(dialog()).not.toBeInTheDocument();
  }
}

test("leads to the settings of the alerts", async () => {
  visit("/");
  await settings("/settings", [
    t.settings.storage,
    t.settings.memory,
    t.settings.minutes,
    t.databases.setting,
    t.settings.stopped,
    t.settings.health,
    t.settings.drift,
    t.settings.operation,
  ]);
});

test("leads to the other settings of VirtualFleet", async () => {
  visit("/");
  await settings("/settings", [
    t.settings.certificate,
    t.settings.entrypoint,
    t.backups.alertSetting,
    t.settings.image,
    t.security.alertSetting,
    t.settings.keep,
    t.settings.consoleIdle,
    t.access.title,
  ]);
  // The field is ready to be changed.
  await ask(t.settings.keep);
  await userEvent.keyboard("{Enter}");
  await expect.poll(() => lit()?.contains(document.activeElement)).toBe(true);
  expect(document.activeElement?.matches("input,button")).toBe(true);
});

test("leads to the settings of the other pages", async () => {
  visit("/");
  await settings("/settings", [t.visits.keep, t.visits.room, t.visits.places]);
  await settings("/settings/notifications", [t.heartbeat.title]);
  await settings("/settings/sharing", [t.sharing.statisticsLabel, t.sharing.errorsLabel]);
  await settings("/settings/updates", [t.updates.automatic, t.updates.installed, t.updates.about]);
});

test("leads to the settings that are elsewhere", async () => {
  visit("/");
  await settings("/storage?view=images", [t.buildCache.limit, t.registries.title]);
  await settings("/backups?view=destinations", [t.backupKey.title, t.backupKey.stateTitle]);
  await settings("/projects", [t.forges.title]);
  await settings("/domains", [t.dns.title]);
});

test("leads to one's own account, for who has one", async () => {
  visit("/");
  await ask(t.account.totp);
  await expect.element(option(new RegExp(`^${t.account.totp}`))).not.toBeInTheDocument();
  root.unmount();
  document.body.innerHTML = "";
  server.actor = { kind: "account", name: "lea" };
  visit("/");
  await settings("/account", [t.account.changePassword, t.account.totp]);
});

test("leads to the setting of an instance", async () => {
  visit("/");
  await ask("web memoire");
  await option(/^Configuration de web Mémoire/).click();
  await expect.poll(() => router.state.location.href).toBe("/instances/web?view=configuration");
  await expect.poll(() => lit()?.dataset.spot).toMatch(/^Mémoire/);
});

test("never shows a secret, and asks nothing that the role does not open", async () => {
  visit("/");
  await ask(hidden);
  await expect.element(dialog().getByText("Rien ne correspond.")).toBeVisible();
  for (const name of [/audit/, /activité/]) await expect.element(option(name)).toBeVisible();
  root.unmount();
  document.body.innerHTML = "";

  server.role = "viewer";
  server.actor = { kind: "account", name: "dora" };
  server.requests.length = 0;
  visit("/");
  for (const text of [
    "dora",
    "grafana",
    "robot-ia",
    "salon-equipe",
    "forge-maison",
    "acces-ovh",
    "registre.exemple",
    "SMTP_PASSWORD",
    "prepare-debian",
    "configuration de web",
    "battement",
  ]) {
    await ask(text);
    await expect.element(dialog().getByText("Rien ne correspond."), { message: text }).toBeVisible();
    await expect.element(option(/audit/)).not.toBeInTheDocument();
  }
  const closed =
    /\/(accounts|tokens|approvals|audit|channels|forges|dns-accesses|secrets|scripts|registries|sharing|security|firewall)(\?|$)/;
  expect(server.requests.filter((r) => closed.test(r))).toEqual([]);
  await ask("sécurité");
  await expect.element(option(/^Un point de sécurité grave/)).toBeVisible(); // a setting, which all may read
  await expect.element(option(/^Sécurité/)).not.toBeInTheDocument();
  // What is shared by everyone is still there.
  await ask("coffre");
  await expect.element(option(/^coffre-distant/)).toBeVisible();
});

test("shows a whole kind when asked, and searches what is past", async () => {
  server.volumes = Array.from({ length: 40 }, (_, n) => ({
    engine: "docker",
    name: `donnees-${n}`,
    kind: "volume",
    ownership: "managed",
    used_by: [],
  }));
  visit("/");
  await ask("donnees-");
  const volumes = () => dialog().getByRole("group", { name: "Volumes" }).getByRole("option");
  await expect.poll(() => volumes().elements().length).toBe(7);
  await option("Tout afficher (34 de plus)").click();
  await expect.poll(() => volumes().elements().length).toBe(40);
  await expect.element(field()).toHaveFocus();
  await accessible();
  // Another text starts again.
  await field().fill("donnees");
  await expect.poll(() => volumes().elements().length).toBe(7);
  await option("Chercher « donnees » dans l'activité").click();
  await expect.poll(() => router.state.location.href).toBe("/activity?q=donnees");
  await expect.element(dialog()).not.toBeInTheDocument();
  await ask("donnees");
  await option("Chercher « donnees » dans l'audit").click();
  await expect.poll(() => router.state.location.href).toBe("/activity?view=audit&q=donnees");
});

test("says when a part could not be read, and still answers with the rest", async () => {
  const served = window.fetch;
  window.fetch = async (input, init) =>
    new Request(input, init).url.includes("/pools")
      ? new Response("{}", { status: 500 })
      : served(input, init);
  visit("/");
  await ask("domotique");
  await expect.element(dialog().getByText(/Une partie n'a pas pu être lue/)).toBeVisible();
  await expect.element(option(/domotique VM/).first()).toBeVisible();
});

test("changes the theme and the language", async () => {
  visit("/");
  await ask("theme sombre");
  await userEvent.keyboard("{Enter}");
  await expect.poll(() => document.documentElement.dataset.theme).toBe("dark");
  await ask("english");
  await userEvent.keyboard("{Enter}");
  await expect.poll(() => document.documentElement.lang).toBe("en");
});

test("fits a phone with every kind", async () => {
  await page.viewport(375, 812);
  visit("/");
  await expect.element(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.getByRole("button", { name: "Rechercher", exact: true }).click();
  await field().fill("e");
  await expect.element(option(/^web/).first()).toBeVisible();
  await accessible();
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(375);
});
