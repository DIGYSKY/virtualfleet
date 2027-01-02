import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { create, fromMenu } from "@/test/menu";
import { entrypoint, group, instance, startServer } from "@/test/server";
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

const button = (name: string | RegExp) => page.getByRole("button", { name, exact: true });
const heading = (name: string) => page.getByRole("heading", { name, exact: true });

test("asks for the token, then opens the page that was asked for", async () => {
  server.session = false;
  visit("/instances");
  await expect.element(heading("Se connecter à noeud-1")).toBeVisible();
  await button("Se connecter avec le jeton d'administration").click();
  await accessible();
  await button("Se connecter").click();
  await expect.element(page.getByText("Saisissez le jeton d'administration.")).toBeVisible();
  const field = page.getByLabelText("Jeton d'administration");
  await field.fill("wrong");
  await userEvent.keyboard("{Enter}");
  await expect.element(page.getByText(/Ce jeton n'est pas le bon/)).toBeVisible();
  await field.fill(" secret ");
  await userEvent.keyboard("{Enter}");
  await expect.element(heading("Instances")).toBeVisible();
  await expect.element(page.getByRole("link", { name: "web" }).first()).toBeVisible();
});

test("comes back to the login when the session ends", async () => {
  visit("/");
  await expect.element(heading("À traiter")).toBeVisible();
  server.session = false;
  server.emit("instance");
  await expect.element(heading("Se connecter à noeud-1")).toBeVisible();
});

test("logs out", async () => {
  visit("/");
  await button("Jeton d'administration").click();
  await page.getByRole("menuitem", { name: "Se déconnecter" }).click();
  await expect.element(heading("Se connecter à noeud-1")).toBeVisible();
  expect(server.requests).toEqual(["DELETE /session"]);
});

test("changes language and keeps it", async () => {
  visit("/");
  await button("Jeton d'administration").click();
  await page.getByRole("menuitem", { name: "English" }).click();
  await expect.element(heading("Needs attention")).toBeVisible();
  expect(document.documentElement.lang).toBe("en");
  expect(localStorage.getItem("virtualfleet.locale")).toBe("en");
});

test("sums up the node", async () => {
  visit("/");
  await expect.element(heading("À traiter")).toBeVisible();
  await expect.element(page.getByText("no socket")).toBeVisible();
  await expect.element(page.getByRole("link", { name: "1 à traiter", exact: true })).toBeVisible();
  await expect.element(heading("noeud-1 tient la charge, une chose à traiter")).toBeVisible();
  await expect.element(page.getByText("8 cœurs, 2,8 utilisés")).toBeVisible();
  await expect.element(page.getByText("36 Mbit/s reçus, 12 Mbit/s envoyés")).toBeVisible();
  await expect.element(page.getByText("87 %, 87 Go sur 100 Go")).toBeVisible();
  await accessible();
  expect(document.title).toBe("Accueil · noeud-1 · VirtualFleet");
});

test("tells who takes the machine", async () => {
  visit("/");
  const parts = page.getByRole("region", { name: "Qui occupe la machine" }).getByRole("listitem");
  const texts = () => parts.elements().map((e) => e.getAttribute("title"));
  await expect
    .poll(texts)
    .toEqual(["domotique, 4 Go", "media, externe, 2,1 Go", "web, 205 Mo", "système, 5 Go", "libre, 4,7 Go"]);
  await button("Processeur").click();
  await expect.poll(texts).toEqual(["media, externe, 14 %", "domotique, 9 %", "web, 1 %", "système, 11 %"]);
});

test("reads a chart from the keyboard, and changes its period", async () => {
  visit("/");
  await button("1 h").click();
  const chart = page.getByRole("slider", { name: "Processeur sur 1 h" });
  (chart.element() as HTMLElement).focus();
  await userEvent.keyboard("{ArrowLeft}");
  await expect
    .element(chart)
    .toHaveAttribute("aria-valuetext", expect.stringMatching(/, 24 %, pointe à 29 %$/));
  // Where nothing was measured, nothing is made up.
  for (let i = 0; i < 24; i++) await userEvent.keyboard("{ArrowLeft}");
  await expect.element(chart).toHaveAttribute("aria-valuetext", expect.stringMatching(/pas de mesure$/));
  expect(localStorage.getItem("virtualfleet.period")).toBe("1h");
});

test("starts from the home page what has stopped, and counts once everywhere", async () => {
  visit("/");
  const waiting = page.getByRole("region", { name: "À traiter" });
  await expect.element(waiting.getByRole("link", { name: /^Voir les journaux : sauvegarde/ })).toBeVisible();
  const rail = page.getByRole("navigation", { name: "Rubriques" });
  await expect.element(rail.getByRole("link", { name: "Instances (1 à traiter)" })).toBeVisible();
  await expect.element(heading("Dernières tâches")).toBeVisible();
  await waiting.getByRole("button", { name: "Démarrer sauvegarde" }).click();
  await expect.poll(() => server.requests).toContain("POST /instances/sauvegarde/start?type=ctr");
});

test("hides an alert that was seen, and shows it again", async () => {
  visit("/alerts");
  await button(/^Vu : sauvegarde s'est arrêtée/).click();
  await expect.element(page.getByText("Rien à traiter.")).toBeVisible();
  await expect.element(page.getByRole("link", { name: "1 à traiter", exact: true })).not.toBeInTheDocument();
  await expect.poll(() => document.activeElement?.textContent).toBe("Rien à traiter.");
  await expect.element(heading("Déjà vues")).toBeVisible();
  await accessible();
  await button(/^Afficher à nouveau/).click();
  await expect.element(heading("Déjà vues")).not.toBeInTheDocument();
  expect(server.requests).toEqual(["PUT /alerts/a1/seen", "DELETE /alerts/a1/seen"]);
});

test("words every kind of alert", async () => {
  const since = "2026-12-22T12:00:00Z";
  server.alerts = [
    { id: "1", kind: "storage", since, storage: "/srv", percent: 87, threshold: 85 },
    { id: "2", kind: "memory", since, percent: 93, threshold: 90 },
    { id: "3", kind: "health", since, instance: "web", type: "ctr" },
    { id: "4", kind: "drift", since, instance: "domotique", type: "vm", drift: "renamed to other" },
    {
      id: "5",
      kind: "stopped",
      since,
      instance: "media",
      type: "ctr",
      reason: "error",
      exit_code: 3,
      restarted: true,
    },
    {
      id: "6",
      kind: "operation",
      since,
      instance: "nouvelle",
      type: "ctr",
      action: "create",
      error: "no such image",
    },
    { id: "7", kind: "operation", since, instance: "web", type: "ctr", action: "start", error: "port taken" },
    {
      id: "8",
      kind: "certificate",
      since,
      entrypoint: "boutique",
      error: "refused by the authority",
      critical: true,
    },
    { id: "9", kind: "certificate", since, entrypoint: "blog", expires_at: "2099-01-02T12:00:00Z" },
    { id: "10", kind: "entrypoint", since, entrypoint: "photos" },
    { id: "11", kind: "entrypoint", since, entrypoint: "films", error: "the port 80 is taken" },
  ];
  visit("/alerts");
  for (const text of [
    "Stockage « /srv » à 87 %",
    "Mémoire du nœud à 93 %",
    "Le contrôle de santé de web échoue",
    "domotique ne correspond plus à la demande",
    /media s'est arrêtée .*, puis a redémarré seule/,
    "Son programme s'est terminé sur une erreur (code 3).",
    "Création de nouvelle : échec",
    "Cette image ou cette version n'existe pas.",
    "Démarrage de web : échec",
    "Le point d'entrée boutique n'a pas de certificat",
    "Le certificat de blog expire le 2 janvier 2099",
    "Aucune instance ne répond derrière photos",
    "Le point d'entrée films n'écoute pas",
  ])
    await expect.element(page.getByText(text)).toBeVisible();
  // An external instance needs its type in the address.
  await expect
    .element(page.getByRole("link", { name: /^Voir les journaux : media/ }))
    .toHaveAttribute("href", "/instances/media?type=ctr&view=logs");
  await expect
    .element(page.getByRole("link", { name: /^Voir l'activité : Création de nouvelle/ }))
    .toHaveAttribute("href", "/activity");
  await expect
    .element(page.getByRole("link", { name: /^Voir le point d'entrée : .*photos/ }))
    .toHaveAttribute("href", "/traffic/photos");
  await accessible();
});

test("explains a stop for lack of memory", async () => {
  Object.assign(server.instances[1] ?? {}, { memory: 512 * 1024 ** 2, state: "stopped" });
  visit("/instances/sauvegarde");
  await expect.element(page.getByText(/^Arrêtée .* : la mémoire a manqué$/)).toBeVisible();
  await expect.element(page.getByText(/a atteint sa limite de 512 Mo/)).toBeVisible();
  await expect.element(heading("Mémoire avant l'arrêt")).toBeVisible();
  await expect.element(page.getByText("Limite 512 Mo")).toBeVisible();
  await accessible();
  await button("Vu").click();
  await expect.element(button("Vu")).not.toBeInTheDocument();
});

test("draws the measures of an instance", async () => {
  const router = visit("/instances/domotique");
  await page.getByRole("link", { name: "Mesures" }).click();
  await expect.element(page.getByRole("slider", { name: "Réseau sur 24 h" })).toBeInTheDocument();
  await expect.element(page.getByText("Reçu")).toBeVisible();
  await expect.element(page.getByText("Limite 4 Go")).toBeVisible();
  await expect.element(page.getByText("Pas de mesure sur cette période.")).toBeVisible();
  expect(router.state.location.search).toEqual({ view: "measures" });
  await accessible();
});

test("changes the settings", async () => {
  visit("/settings");
  const storage = page.getByLabelText("Stockage rempli à plus de");
  await storage.fill("120");
  await expect.element(page.getByText("Un seuil en pourcentage va de 1 à 99.")).toBeVisible();
  await expect.element(button("Enregistrer")).toBeDisabled();
  await accessible();
  await storage.fill("80");
  await page.getByRole("checkbox", { name: "Dérive détectée" }).click();
  await page.getByRole("combobox", { name: "Conserver l'historique pendant" }).click();
  await page.getByRole("option", { name: "1 mois" }).click();
  await expect.element(page.getByText(/plus anciennes seront effacées/)).toBeVisible();
  await expect.element(page.getByText("3 réglages modifiés")).toBeVisible();
  await expect
    .element(page.getByText("vfctl settings storage-alert=80% drift-alert=off history=30d"))
    .toBeVisible();
  await accessible();
  await button("Enregistrer").click();
  await expect.element(page.getByText("Les réglages sont enregistrés").first()).toBeVisible();
  expect(server.changes).toEqual([{ alerts: { storage_percent: 80, drift: false }, history_days: 30 }]);
  await expect.element(page.getByText("3 réglages modifiés")).not.toBeInTheDocument();
});

test("gives a domain to the interface", async () => {
  visit("/settings");
  await button("Choisir un domaine").click();
  const dialog = page.getByRole("dialog");
  const save = dialog.getByRole("button", { name: "Appliquer" });
  await dialog.getByLabelText("Domaine").fill("nas");
  await save.click();
  await expect.element(dialog.getByText("Indiquez un domaine complet", { exact: false })).toBeVisible();
  await accessible();
  await dialog.getByLabelText("Domaine").fill("virtualfleet.exemple.fr");
  await expect
    .element(dialog.getByText("vfctl settings domain=virtualfleet.exemple.fr tls=auto"))
    .toBeVisible();
  await save.click();
  await expect.element(page.getByRole("link", { name: "virtualfleet.exemple.fr" })).toBeVisible();
  expect(server.changes).toEqual([
    { interface: { host: "virtualfleet.exemple.fr", certificate: { auto: true } } },
  ]);
  await expect.element(page.getByText("Certificat en cours d'obtention", { exact: false })).toBeVisible();

  // Another domain keeps the way to get the certificate.
  await button("Changer").click();
  await dialog.getByLabelText("Domaine").fill("nas.exemple.fr");
  await save.click();
  await expect.element(page.getByRole("link", { name: "nas.exemple.fr" })).toBeVisible();
  expect(server.changes[1]).toEqual({ interface: { host: "nas.exemple.fr" } });
  await button("Changer").click();
  await dialog.getByLabelText("Domaine").clear();
  await save.click();
  await expect.element(page.getByText("Aucun domaine")).toBeVisible();
});

test("opens the interface to the Internet", async () => {
  server.settings.interface = {
    host: "virtualfleet.exemple.fr",
    source: "auto",
    open: false,
    certificate: { auto: true, state: "valid", expires_at: "2099-03-20T12:00:00Z" },
  };
  visit("/settings");
  await expect.element(page.getByText("Réservée au réseau local")).toBeVisible();
  await button("Changer").click();
  const dialog = page.getByRole("dialog");
  const choice = dialog.getByRole("checkbox", { name: "Ouvrir à Internet" });
  await expect.element(choice).not.toBeChecked();
  await dialog.getByText("Celui de VirtualFleet").click();
  await expect
    .element(dialog.getByText("Il faut un certificat que les navigateurs reconnaissent."))
    .toBeVisible();
  await expect.element(choice).toHaveAttribute("aria-disabled", "true");
  await dialog.getByText("Automatique").click();
  await choice.click();
  await expect.element(dialog.getByText("Tout Internet verra la page de connexion")).toBeVisible();
  await expect
    .element(dialog.getByText("vfctl settings domain=virtualfleet.exemple.fr internet=on"))
    .toBeVisible();
  await accessible();
  const save = dialog.getByRole("button", { name: "Appliquer" });
  server.refusal = "totp_required";
  await save.click();
  await expect
    .element(
      dialog.getByText("Activez d'abord la double authentification d'un compte administrateur", {
        exact: false,
      }),
    )
    .toBeVisible();
  server.refusal = "";
  server.settings.interface.reach = {
    state: "unconfirmed",
    addresses: ["203.0.113.7"],
    found: "refused",
    forward_to: "192.168.1.20",
    ports: [443],
    checked_at: "2026-12-24T12:00:00Z",
  };
  await save.click();
  await expect.element(page.getByText("Ouverte à Internet, avec la double authentification")).toBeVisible();
  await expect.element(page.getByText("Accès depuis Internet non confirmé")).toBeVisible();
  expect(server.changes.at(-1)).toEqual({ interface: { host: "virtualfleet.exemple.fr", open: true } });
  await accessible();
});

test("asks for the double authentication on an address open to the Internet", async () => {
  server.session = false;
  server.outside = true;
  server.accounts = [
    { name: "dora", role: "admin", state: "active", totp: false, created_at: "2026-12-22T12:00:00Z" },
  ];
  visit("/");
  await expect
    .element(page.getByText("la double authentification y est obligatoire", { exact: false }))
    .toBeVisible();
  await expect.element(page.getByText("noeud-1")).not.toBeInTheDocument();
  await expect.element(button("Se connecter avec le jeton d'administration")).not.toBeInTheDocument();
  await accessible();
  await page.getByLabelText("Nom du compte").fill("dora");
  await page.getByLabelText("Mot de passe").fill(server.password);
  await button("Continuer").click();
  await expect.element(page.getByText("il faut la double authentification", { exact: false })).toBeVisible();
});

test("says why the interface has no certificate", async () => {
  server.settings.interface = {
    host: "virtualfleet.exemple.fr",
    source: "auto",
    open: false,
    certificate: { auto: true, state: "failed", reason: "domain", failure: "no such host" },
  };
  server.alerts = [{ id: "i1", kind: "certificate", since: "2026-12-22T12:00:00Z", error: "no such host" }];
  visit("/settings");
  await expect.element(page.getByText("Le domaine ne mène pas à ce nœud.", { exact: false })).toBeVisible();
  await accessible();
  await button("Réessayer").click();
  await expect.poll(() => server.changes).toEqual([{ interface: { certificate: { auto: true } } }]);
  visit("/alerts");
  await expect.element(page.getByText("Le domaine de l'interface n'a pas de certificat")).toBeVisible();
});

test("keeps the main pages at the bottom of a phone", async () => {
  await page.viewport(390, 844);
  const router = visit("/");
  const bar = page.getByRole("navigation", { name: "Navigation principale" });
  await expect.element(bar.getByRole("link", { name: "À traiter 1" })).toBeVisible();
  await accessible();
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(390);
  await bar.getByRole("link", { name: "Plus" }).click();
  await expect.element(heading("Réseau")).toBeVisible();
  await accessible();
  await page.getByRole("main").getByRole("link", { name: "Général" }).click();
  await expect.poll(() => router.state.location.pathname).toBe("/settings");
  // Nothing takes more than the width, and what is open leads back to its list.
  await page.viewport(320, 640);
  for (const address of ["/instances", "/instances/web", "/traffic", "/storage", "/backups", "/more"]) {
    router.history.push(address);
    await expect.poll(() => router.state.location.pathname).toBe(address);
    await expect
      .poll(() => document.documentElement.scrollWidth, { message: address })
      .toBeLessThanOrEqual(320);
  }
  await page.viewport(1280, 900);
});

test("acts on an instance from the list of a phone", async () => {
  await page.viewport(390, 844);
  const router = visit("/instances");
  const list = page.getByRole("region", { name: "Instances", exact: true });
  await expect.element(list.getByRole("link", { name: /web En marche/ })).toBeVisible();
  await expect.element(page.getByRole("table")).not.toBeInTheDocument();
  for (const line of document.querySelectorAll("main li button"))
    expect((line as HTMLElement).offsetHeight, line.textContent ?? "").toBeGreaterThanOrEqual(44);
  await accessible();
  await list.getByRole("button", { name: "Arrêter web" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Arrêter" }).click();
  await expect.element(list.getByRole("button", { name: "Démarrer web" })).toBeVisible();
  await list.getByRole("button", { name: "Actions pour web" }).click();
  await page.getByRole("menuitem", { name: "Modifier" }).click();
  await expect.element(page.getByRole("dialog")).toBeVisible();
  await userEvent.keyboard("{Escape}");
  await list.getByRole("link", { name: /^\S+ web/ }).click();
  await expect.poll(() => router.state.location.pathname).toBe("/instances/web");
  await accessible();
  await page.getByRole("banner").getByRole("link", { name: "Instances" }).click();
  await expect.poll(() => router.state.location.pathname).toBe("/instances");
  await page.viewport(1280, 900);
});

test("opens an instance on what matters, then what happened to it", async () => {
  visit("/instances/web");
  const key = page.getByRole("region", { name: "En bref" });
  await expect.element(key.getByText("Dernière sauvegarde")).toBeVisible();
  await expect.element(key.getByText("Mémoire utilisée")).toBeVisible();
  await expect.element(page.getByRole("region", { name: "Tâches et événements" })).toBeVisible();
  await accessible();
});

test("lists instances by group, and filters them", async () => {
  const router = visit("/instances");
  for (const name of ["default", "maison", "Externes"]) await expect.element(heading(name)).toBeVisible();
  await expect.element(page.getByText("Externe", { exact: true })).toBeVisible();
  for (const card of document.querySelectorAll("main section")) {
    expect(card.scrollHeight, card.textContent ?? "").toBeLessThanOrEqual(card.clientHeight);
  }
  await accessible();

  await page
    .getByRole("main")
    .getByRole("button", { name: /À traiter/ })
    .click();
  await expect.element(heading("maison")).not.toBeInTheDocument();
  expect(router.state.location.search).toEqual({ show: "attention" });
  await page.getByRole("main").getByRole("searchbox").fill("nothing");
  await expect.element(page.getByText("Aucune instance ne correspond")).toBeVisible();
  await button("Tout afficher").click();
  await expect.element(heading("maison")).toBeVisible();

  await page
    .getByRole("navigation", { name: "Contenu : Instances" })
    .getByRole("link", { name: /maison/ })
    .click();
  await expect.element(page.getByText("Seul le groupe maison est affiché.")).toBeVisible();
  await expect.element(heading("default")).not.toBeInTheDocument();
});

/** Every stop asks first. */
const agree = (action = "Arrêter") =>
  page.getByRole("alertdialog").getByRole("button", { name: action }).click();

test("shows first what needs attention, with its cause, then the groups", async () => {
  const stopped = instance({ name: "tombee", group: "maison", state: "failed" });
  server.instances.push(stopped);
  server.alerts = [
    {
      id: "stopped/tombee",
      kind: "stopped",
      critical: false,
      instance: "tombee",
      type: "ctr",
      reason: "out_of_memory",
      since: new Date().toISOString(),
    },
  ];
  visit("/instances");
  const table = page.getByRole("main").getByRole("table");
  const rows = table.getByRole("row");
  await expect.element(table.getByText("Mémoire insuffisante")).toBeVisible();
  // One header for the columns, then what needs attention, above the first group.
  await expect.element(rows.nth(1).getByRole("link", { name: "tombee" })).toBeVisible();
  await expect.element(rows.nth(2).getByRole("heading", { name: "default" })).toBeVisible();
  await expect.element(table.getByText(/dont 1 à traiter plus haut/)).toBeVisible();
  await expect.element(table.getByRole("columnheader", { name: "Nom" })).toBeVisible();
  // A whole group is chosen from its line.
  await page.getByRole("checkbox", { name: "Tout sélectionner dans maison" }).click();
  await expect.element(page.getByRole("checkbox", { name: "Sélectionner tombee" })).not.toBeChecked();
  await expect.element(page.getByText(/sélectionnée/)).toBeVisible();
  // Sorted by name, the groups stay in place.
  await table.getByRole("button", { name: "Nom" }).click();
  await expect.element(rows.nth(1).getByRole("link", { name: "tombee" })).toBeVisible();
  await accessible();
});

test("stops an instance and tells the end", async () => {
  visit("/instances");
  await button("Arrêter web").click();
  const dialog = page.getByRole("alertdialog", { name: "Arrêter web ?" });
  await expect.element(dialog.getByText("Les données sont gardées.")).toBeVisible();
  await accessible();
  await dialog.getByRole("button", { name: "Annuler" }).click();
  await expect.element(dialog).not.toBeInTheDocument();
  expect(server.requests).toEqual([]);
  await button("Arrêter web").click();
  await agree();
  await expect.element(page.getByText("web est arrêtée").first()).toBeVisible();
  await expect.element(button("Démarrer web")).toBeVisible();
  expect(server.requests).toEqual(["POST /instances/web/stop?type=ctr"]);
  const tasks = page.getByRole("region", { name: "Tâches" }).first();
  await expect.element(tasks.getByRole("img", { name: "Réussie" })).toBeVisible();
});

test("says which entrypoints go down with an instance", async () => {
  server.entrypoints = [
    entrypoint({ name: "web-in", host: "site.example.org", port: 443, target: "web" }),
    entrypoint({ name: "other", host: "autre.example.org", port: 443, target: "domotique" }),
  ];
  visit("/instances");
  await button("Arrêter web").click();
  const dialog = page.getByRole("alertdialog", { name: "Arrêter web ?" });
  await expect
    .element(dialog.getByText("Plus rien ne répondra sur site.example.org:443 pendant l'arrêt."))
    .toBeVisible();
  await expect.element(dialog.getByText(/autre.example.org/)).not.toBeInTheDocument();
  await accessible();
});

test("the tasks stay on one line, and lead to what failed", async () => {
  const base = { instance: "web", type: "ctr", created_at: new Date().toISOString() } as const;
  server.operations = [
    { ...base, id: "op-1", action: "start", status: "succeeded" },
    { ...base, id: "op-2", action: "restart", status: "failed", error: "the engine refused" },
  ];
  visit("/instances");
  const tasks = page.getByRole("region", { name: "Tâches" }).first();
  await expect.element(tasks.getByRole("button", { name: "1 échec" })).toBeVisible();
  await expect.element(tasks.getByRole("table")).not.toBeInTheDocument();
  await tasks.getByRole("button", { name: "1 échec" }).click();
  await expect.element(tasks.getByRole("table")).toBeVisible();
  await expect.element(tasks.getByText("Redémarrage")).toBeVisible();
  await expect.element(tasks.getByText("Démarrage", { exact: true })).not.toBeInTheDocument();
  await accessible();
});

test("follows a task through a short cut", async () => {
  visit("/instances");
  await expect.element(button("Arrêter web")).toBeVisible();
  await button("Arrêter web").click();
  await expect.element(page.getByRole("alertdialog")).toBeVisible();
  server.cuts = 1;
  await agree();
  await expect.element(page.getByText("web est arrêtée").first()).toBeVisible();
});

test("keeps a very long name inside the table", async () => {
  const media = server.instances.find((i) => i.name === "media");
  if (media) media.name = `ACTIONS-TASK-88-${"0f".repeat(40)}`;
  await page.viewport(1366, 768);
  visit("/instances");
  await expect.element(page.getByText("Externe", { exact: true }).first()).toBeVisible();
  const [table, ...others] = document.querySelectorAll("main section[tabindex]");
  expect(others).toEqual([]);
  expect(table?.scrollWidth).toBeLessThanOrEqual(table?.clientWidth ?? 0);
  await page.viewport(1280, 900);
});

test("explains a failure", async () => {
  server.failure = "port 80 is already in use";
  visit("/instances/tableur");
  await button("Démarrer").click();
  await expect.element(page.getByText("Le démarrage de tableur a échoué").first()).toBeVisible();
  await expect.element(page.getByText("Dernière opération en échec : démarrage")).toBeVisible();
  await accessible();
});

const stopping = (created_at: string) => {
  const stop = {
    id: "slow",
    action: "stop",
    instance: "web",
    type: "ctr",
    status: "running",
    created_at,
  } as const;
  server.operations.unshift({ ...stop });
};

test("offers to force a stop that lasts", async () => {
  stopping(new Date(Date.now() - 60_000).toISOString());
  visit("/instances/web");
  await expect.element(page.getByText("L'arrêt prend du temps")).toBeVisible();
  await accessible();
  await button("Forcer l'arrêt").click();
  const dialog = page.getByRole("alertdialog", { name: "Forcer l'arrêt de web ?" });
  await expect.element(dialog.getByText(/leurs données peuvent être abîmées/)).toBeVisible();
  await accessible();
  await dialog.getByRole("button", { name: "Annuler" }).click();
  await expect.element(dialog).not.toBeInTheDocument();
  expect(server.requests).toEqual([]);
  await button("Forcer l'arrêt").click();
  await dialog.getByRole("button", { name: "Forcer l'arrêt" }).click();
  await expect.poll(() => server.requests).toEqual(["POST /instances/web/stop?type=ctr&timeout=0"]);
  await expect.element(page.getByText("web est arrêtée").first()).toBeVisible();
  await expect.element(page.getByText("L'arrêt prend du temps")).not.toBeInTheDocument();
});

test("waits before it talks of a slow stop, and offers to force one that failed", async () => {
  stopping(new Date().toISOString());
  visit("/instances/web");
  await expect.element(heading("web")).toBeVisible();
  await expect.element(page.getByText("L'arrêt prend du temps")).not.toBeInTheDocument();
  const [op] = server.operations;
  if (op) Object.assign(op, { status: "failed", error: "the engine refused" });
  const web = server.instances.find((i) => i.name === "web");
  if (web) web.operations = server.operations;
  server.emit("operation");
  await expect.element(page.getByText("Dernière opération en échec : arrêt")).toBeVisible();
  await button("Forcer l'arrêt").click();
  await expect.element(page.getByRole("alertdialog", { name: "Forcer l'arrêt de web ?" })).toBeVisible();
});

test("acts on several instances at once, but never on an external one", async () => {
  visit("/instances");
  await page.getByRole("checkbox", { name: "Sélectionner web" }).click();
  await page.getByRole("checkbox", { name: "Sélectionner domotique" }).click();
  await expect.element(page.getByRole("checkbox", { name: "Sélectionner ctr/media" })).toBeDisabled();
  await expect.element(page.getByText("2 instances sélectionnées")).toBeVisible();
  // None is stopped.
  await expect.element(button("Démarrer")).toHaveAttribute("aria-disabled", "true");
  await button("Arrêter").click();
  const dialog = page.getByRole("alertdialog", { name: "Arrêter 2 instances ?" });
  await dialog.getByRole("button", { name: "Annuler" }).click();
  await expect.element(dialog).not.toBeInTheDocument();
  expect(server.requests).toEqual([]);
  // The selection is still there.
  await button("Redémarrer").click();
  await page
    .getByRole("alertdialog", { name: "Redémarrer 2 instances ?" })
    .getByRole("button", { name: "Annuler" })
    .click();
  await button("Arrêter").click();
  await dialog.getByRole("button", { name: "Arrêter" }).click();
  await expect.element(button("Démarrer domotique")).toBeVisible();
  await expect.element(page.getByText("2 instances sélectionnées")).not.toBeInTheDocument();
  expect(server.requests.toSorted()).toEqual([
    "POST /instances/domotique/stop?type=vm",
    "POST /instances/web/stop?type=ctr",
  ]);
});

test("deletes only after the name was typed", async () => {
  const router = visit("/instances/domotique");
  await (await fromMenu("Supprimer")).click();
  const dialog = page.getByRole("alertdialog", { name: "Supprimer domotique ?" });
  await expect.element(dialog.getByRole("button", { name: "Supprimer" })).toBeDisabled();
  await expect.element(dialog.getByText("Sera effacé aussi : domotique-disk.qcow2.")).toBeVisible();
  await accessible();
  await dialog.getByRole("checkbox", { name: "Garder les disques" }).click();
  await expect.element(dialog.getByText("Sera gardé : domotique-disk.qcow2.")).toBeVisible();
  await dialog.getByRole("textbox").fill("domotique");
  await dialog.getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("domotique est supprimée").first()).toBeVisible();
  expect(server.requests).toEqual(["DELETE /instances/domotique?type=vm&keep_volumes=true"]);
  await expect.poll(() => router.state.location.pathname).toBe("/instances");
});

test("says that a deletion keeps what VirtualFleet did not create", async () => {
  server.owned = [];
  visit("/instances/domotique");
  await (await fromMenu("Supprimer")).click();
  const dialog = page.getByRole("alertdialog", { name: "Supprimer domotique ?" });
  await expect
    .element(dialog.getByText("Ses disques seront gardés : VirtualFleet ne les a pas créés."))
    .toBeVisible();
  await expect.element(dialog.getByRole("checkbox")).not.toBeInTheDocument();
  await accessible();
  await dialog.getByRole("textbox").fill("domotique");
  await dialog.getByRole("button", { name: "Supprimer" }).click();
  await expect
    .poll(() => server.requests)
    .toEqual(["DELETE /instances/domotique?type=vm&keep_volumes=false"]);
});

test("describes an instance", async () => {
  Object.assign(server.instances[0] ?? {}, {
    health: "healthy",
    ports: [{ host: 8080, container: 80, protocol: "tcp" }],
    volumes: [{ source: "data", target: "/data", read_only: true }],
    events: [{ time: "2026-12-22T12:00:00Z", kind: "instance", action: "die" }],
    restart: "unless-stopped",
  });
  visit("/instances/web");
  await expect.element(page.getByText("205 Mo sur 512 Mo")).toBeVisible();
  await expect.element(page.getByText("8080 → 80/tcp")).toBeVisible();
  await expect.element(page.getByText("Arrêt du processus")).toBeVisible();
  await expect.element(page.getByText("Sauf après un arrêt demandé")).toBeVisible();
  await accessible();
});

const looping = {
  name: "web",
  state: "restarting",
  restarts: 7,
  last_exit: { code: 0, at: "2026-12-22T12:00:00Z" },
} as const;

test("explains why a container restarts in a loop", async () => {
  server.instances = [instance(looping)];
  server.alerts = [
    {
      id: "a1",
      kind: "stopped",
      since: "2026-12-22T12:00:00Z",
      instance: "web",
      type: "ctr",
      restarted: true,
    },
  ];
  const router = visit("/instances?show=attention");
  await expect.element(button("Arrêter web")).toBeVisible();
  await router.navigate({ to: "/instances/$name", params: { name: "web" } });
  await expect.element(page.getByText("Le conteneur redémarre en boucle, déjà 7 fois")).toBeVisible();
  await expect.element(page.getByText(/attend sans doute une commande/)).toBeVisible();
  await expect.element(page.getByText(/code 0, sans erreur/)).toBeVisible();
  await accessible();

  // Between two attempts, Docker says that it runs, and forgets the last exit.
  server.instances = [
    instance({ name: "web", restarts: 8, started_at: new Date(Date.now() - 28_500).toISOString() }),
  ];
  server.emit("instance");
  await expect.element(page.getByText("Le conteneur redémarre en boucle, déjà 8 fois")).toBeVisible();
  await expect.element(page.getByText(/attend sans doute une commande/)).toBeVisible();
  // It has settled.
  await expect.element(page.getByText(/redémarre en boucle/), { timeout: 4000 }).not.toBeInTheDocument();
});

test.each([
  [{ code: 137, out_of_memory: true }, /a dépassé la mémoire autorisée/],
  [{ code: 127 }, /La commande est introuvable .*code 127/],
  [{ code: 3 }, /s'arrête sur une erreur \(code 3\)/],
])("explains the exit %j", async (exit, text) => {
  server.instances = [instance({ ...looping, last_exit: { ...looping.last_exit, ...exit } })];
  visit("/instances/web");
  await expect.element(page.getByText(text)).toBeVisible();
});

test("does not worry about a restart that was asked for", async () => {
  server.instances = [instance(looping)];
  server.operations = [
    {
      id: "op1",
      action: "restart",
      instance: "web",
      type: "ctr",
      status: "running",
      created_at: "2026-12-22T12:00:00Z",
    },
  ];
  visit("/instances/web");
  await expect.element(heading("web")).toBeVisible();
  await expect.element(page.getByText(/redémarre en boucle/)).not.toBeInTheDocument();
});

test("follows the logs of a container", async () => {
  const router = visit("/instances/web");
  await page.getByRole("link", { name: "Journaux" }).click();
  expect(router.state.location.search).toEqual({ view: "logs" });
  await expect.element(page.getByText("Le programme n'a encore rien écrit.")).toBeVisible();
  await expect.element(page.getByText("En direct")).toBeVisible();
  expect(server.streams().filter((s) => s.includes("logs"))).toEqual([
    "/api/v1/instances/web/logs?follow=true&tail=500",
  ]);

  const esc = String.fromCharCode(27);
  server.log(
    { text: `${esc}[32mprêt${esc}[0m` },
    { text: "<b>pas du HTML</b>" },
    { text: "raté", source: "stderr" },
  );
  const box = page.getByRole("region", { name: "Journaux de web" });
  await expect.element(box.getByText("prêt", { exact: true })).toBeVisible();
  await expect.element(box.getByText("<b>pas du HTML</b>")).toBeVisible();
  await expect.element(box.getByText("Erreur : raté")).toBeVisible();
  await accessible();

  // The end stays in view, unless the reader goes back up.
  const view = box.element() as HTMLElement;
  const fromEnd = () => view.scrollHeight - view.scrollTop - view.clientHeight;
  server.log(...Array.from({ length: 300 }, (_, n) => ({ text: `ligne ${n}` })));
  await expect.element(box.getByText("ligne 299")).toBeVisible();
  await expect.poll(fromEnd).toBeLessThan(2);
  view.scrollTop = 0;
  await expect.element(button("Aller à la fin")).toBeVisible();
  server.log({ text: "une de plus" });
  await expect.element(box.getByText("une de plus")).toBeInTheDocument();
  expect(view.scrollTop).toBe(0);
  await accessible();
  await button("Aller à la fin").click();
  await expect.poll(fromEnd).toBeLessThan(2);
  await expect.element(button("Aller à la fin")).not.toBeInTheDocument();

  // Only the latest lines are kept.
  server.log(...Array.from({ length: 2500 }, (_, n) => ({ text: `suite ${n}` })));
  await expect.element(box.getByText("suite 2499")).toBeVisible();
  expect(view.children.length).toBe(2000);
  await expect.element(page.getByText("Seules les 2000 dernières lignes sont affichées.")).toBeVisible();

  await page.getByRole("checkbox", { name: "Afficher l'heure" }).click();
  await expect.poll(() => view.querySelector("time")).toBeNull();
  server.cut();
  await expect.element(page.getByText("Connexion perdue, nouvel essai en cours")).toBeVisible();
  await page
    .getByRole("navigation", { name: "Vues de l'instance" })
    .getByRole("link", { name: "Résumé" })
    .click();
  await expect.element(heading("Réglages")).toBeVisible();
  expect(server.streams().filter((s) => s.includes("logs"))).toEqual([]);
});

test("keeps the application around a page that crashes", async () => {
  server.instances = [instance({ name: "web", image: { not: "a text" } as never })];
  visit("/instances/web");
  await expect.element(page.getByRole("alert").getByText("Cette page a rencontré une erreur")).toBeVisible();
  await expect.element(button("Recharger la page")).toBeVisible();
  await accessible();
  await page.getByRole("link", { name: /^VirtualFleet Core/ }).click();
  await expect.element(page.getByText("Cette page a rencontré une erreur")).not.toBeInTheDocument();
});

test("searches the logs, and downloads them", async () => {
  visit("/instances/web?view=logs");
  const box = page.getByRole("region", { name: "Journaux de web" });
  await expect.element(page.getByText("En direct")).toBeVisible();
  server.log(
    ...Array.from({ length: 200 }, (_, n) => ({ text: n % 50 ? `ligne ${n}` : `Échec (${n}) échec` })),
  );
  await expect.element(box.getByText("ligne 199")).toBeVisible();
  const search = page.getByRole("searchbox", { name: "Chercher dans les journaux" });
  // Nothing typed is taken for a pattern, nor breaks the page.
  await search.fill("a-b ^$.*+?()[]{}|/\\");
  await expect.element(page.getByText("Aucune ligne", { exact: true })).toBeVisible();
  await search.fill("échec (");
  await expect.element(page.getByText("4 lignes", { exact: true })).toBeVisible();
  await search.fill("échec");
  expect(box.element().querySelectorAll("mark").length).toBe(8);
  await accessible();
  const line = () => box.element().querySelector("[aria-current]")?.textContent;
  await search.click();
  await userEvent.keyboard("{Enter}");
  await expect.element(page.getByText("1 sur 4")).toBeVisible();
  expect(line()).toContain("(0)");
  await expect.element(box.getByText(/\(0\)/)).toBeVisible();
  await userEvent.keyboard("{Shift>}{Enter}{/Shift}");
  await expect.element(page.getByText("4 sur 4")).toBeVisible();
  await button("Ligne trouvée suivante").click();
  await expect.poll(line).toContain("(0)");
  await button("Ligne trouvée précédente").click();
  await expect.poll(line).toContain("(150)");
  await accessible();

  await page.getByRole("checkbox", { name: "Ces lignes seulement" }).click();
  await expect.poll(() => box.element().children.length).toBe(4);
  server.log({ text: "rien" }, { text: "encore un ÉCHEC" });
  await expect.poll(() => box.element().children.length).toBe(5);
  await search.fill("introuvable");
  await expect.element(page.getByText("Aucune ligne affichée ne contient ce texte.")).toBeVisible();
  await expect.element(button("Ligne trouvée suivante")).toBeDisabled();
  await search.fill("");
  await expect.element(box.getByText("ligne 199")).toBeInTheDocument();

  const file = page.getByRole("link", { name: "Télécharger tous les journaux" });
  await expect.element(file).toHaveAttribute("href", "/api/v1/instances/web/logs?download=true");
  await expect.element(file).toHaveAttribute("download");
});

test("says why the logs cannot be read", async () => {
  server.logsRefusal = "docker does not keep them";
  visit("/instances/media?type=ctr&view=logs");
  await expect.element(page.getByText("En direct")).toBeVisible();
  expect(server.streams().some((s) => s.endsWith("&type=ctr"))).toBe(true);
  server.cut(true);
  await expect.element(page.getByText(/docker does not keep them/)).toBeVisible();
  await accessible();
  server.logsRefusal = "";
  await button("Réessayer").click();
  await expect.element(page.getByText("En direct")).toBeVisible();
});

test("follows the serial log of a VM", async () => {
  visit("/instances/domotique?view=logs");
  await expect.element(page.getByText("La console série n'a encore rien affiché.")).toBeVisible();
  server.log({ text: "[    0.000000] Linux version 6.12" });
  await expect.element(page.getByText("[    0.000000] Linux version 6.12")).toBeVisible();
  await expect.element(page.getByRole("checkbox", { name: "Afficher l'heure" })).not.toBeInTheDocument();
  await accessible();
});

test("says when the serial log of a VM cannot be read yet", async () => {
  server.logsRefusal = "not recorded yet";
  visit("/instances/domotique?view=logs");
  await expect.element(page.getByText("En direct")).toBeVisible();
  server.cut(true);
  await expect.element(page.getByText("Les journaux ne peuvent pas être lus")).toBeVisible();
  await expect.element(page.getByText(/à partir du premier démarrage/)).toBeVisible();
});

test("follows changes, and says when the server is lost", async () => {
  visit("/instances");
  await expect.element(button("Arrêter web")).toBeVisible();
  server.instances.push({ ...server.instances[0], name: "nouvelle" } as never);
  server.emit("instance");
  await expect.element(page.getByRole("link", { name: "nouvelle" }).first()).toBeVisible();
  server.cut();
  await expect.element(page.getByText(/Connexion perdue/)).toBeVisible();
  await expect.element(button("Arrêter web")).toBeVisible(); // the last data stay
  server.reconnect();
  await expect.element(page.getByText(/Connexion perdue/)).not.toBeInTheDocument();
});

test("says what does not work", async () => {
  server.warnings = ["libvirt: no socket"];
  visit("/instances");
  await expect.element(page.getByText("Un moteur ne répond pas, la liste est incomplète")).toBeVisible();
  root.unmount();
  visit("/instances/nope");
  await expect.element(page.getByText("Cette page n'existe pas")).toBeVisible();
  root.unmount();
  visit("/nope");
  await expect.element(page.getByText("Cette page n'existe pas")).toBeVisible();
  root.unmount();
  server.down = true;
  visit("/");
  await expect.element(page.getByText("Le serveur ne répond pas."), { timeout: 10_000 }).toBeVisible();
  server.down = false;
  await button("Réessayer").click();
  await expect.element(heading("À traiter")).toBeVisible();
});

test("does not call an engine that is not installed a failure", async () => {
  visit("/");
  await expect.element(page.getByText("Ne répond pas")).toBeVisible();
  root.unmount();
  server.libvirt = false;
  visit("/");
  await expect.element(page.getByText("Non installé")).toBeVisible();
  await expect.element(page.getByText("Ne répond pas")).not.toBeInTheDocument();
  await expect.element(page.getByText("no socket")).not.toBeInTheDocument();
});

test("leads to every section from any page", async () => {
  const router = visit("/instances/web");
  const rail = page.getByRole("navigation", { name: "Rubriques" });
  await expect
    .element(rail.getByRole("link", { name: /^Instances/ }))
    .toHaveAttribute("aria-current", "true");
  const sections = {
    Accueil: "/",
    Applis: "/projects",
    Réseau: "/traffic",
    Données: "/storage",
    Suivi: "/alerts",
    Réglages: "/settings",
    Instances: "/instances",
  };
  for (const [name, address] of Object.entries(sections)) {
    await rail.getByRole("link", { name: new RegExp(`^${name}`) }).click();
    await expect.poll(() => router.state.location.pathname).toBe(address);
    await expect
      .element(rail.getByRole("link", { name: new RegExp(`^${name}`) }))
      .toHaveAttribute("aria-current", "page");
    // The home page lists nothing on the side.
    const tree = page.getByRole("navigation", { name: `Contenu : ${name}` });
    if (address === "/") await expect.element(tree).not.toBeInTheDocument();
    else await expect.element(tree).toBeVisible();
    await accessible();
  }
});

test("opens the tree on a tablet", async () => {
  await page.viewport(800, 1000);
  visit("/instances");
  const tree = page.getByRole("navigation", { name: "Contenu : Instances" });
  await expect.element(heading("Instances")).toBeVisible();
  await expect.element(tree).not.toBeInTheDocument();
  await button("Afficher le contenu de la rubrique").click();
  await tree.getByRole("link", { name: "En marche web" }).click();
  await expect.element(heading("web")).toBeVisible();
  await expect.element(tree).not.toBeInTheDocument();
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(800);
  await accessible();
  await page.viewport(1280, 900);
});

test("creates a container, once the mistakes are fixed", async () => {
  const router = visit("/");
  await create("Conteneur");
  const dialog = page.getByRole("dialog", { name: "Créer un conteneur" });
  const submit = dialog.getByRole("button", { name: "Créer le conteneur" });
  await submit.click();
  await expect.element(dialog.getByText("2 champs sont à corriger.")).toBeVisible();
  await expect.element(dialog.getByRole("textbox", { name: "Nom" })).toHaveFocus();
  await accessible();
  await dialog.getByRole("textbox", { name: "Nom" }).fill("blog");
  await dialog.getByRole("combobox", { name: "Image" }).fill("ghost");
  await expect.element(dialog.getByText(/Sans version/)).toBeVisible();
  await dialog.getByRole("combobox", { name: "Image" }).fill("ghost:6");
  await userEvent.keyboard("{Tab}"); // closes the suggestions

  await button("Avancé").click();

  await page.getByRole("button", { name: "Tout déplier" }).click();
  await dialog.getByRole("button", { name: "Ajouter un port" }).click();
  await expect.element(dialog.getByLabelText("Port du nœud")).toHaveFocus();
  await userEvent.keyboard("8080{Tab}2368");
  await dialog.getByRole("button", { name: "Ajouter un volume" }).click();
  await userEvent.keyboard("donnees{Tab}/data");
  await dialog.getByRole("checkbox", { name: "Lecture seule" }).click();
  await dialog.getByRole("button", { name: "Ajouter une variable" }).click();
  await dialog.getByRole("button", { name: "Retirer variable 1" }).click();
  await expect.element(dialog.getByRole("button", { name: "Ajouter une variable" })).toHaveFocus();
  await dialog.getByRole("combobox", { name: "Réseau" }).click();
  await page.getByRole("option", { name: "site-net, NAT" }).click();
  const command = "vfctl add ctr blog image=ghost:6 network=site-net port=8080:2368 volume=donnees:/data:ro";
  await expect.element(dialog.getByText(command)).toBeVisible();
  await accessible();

  server.refusal = "no space left";
  await submit.click();
  await expect.element(dialog.getByText(/no space left/)).toBeVisible();
  server.refusal = "";
  await submit.click();
  await expect.element(heading("blog")).toBeVisible();
  expect(router.state.location.pathname).toBe("/instances/blog");
  await expect.element(page.getByText("blog est créée").first()).toBeVisible();
  expect(server.created.at(-1)).toEqual({
    name: "blog",
    type: "ctr",
    image: "ghost:6",
    network: "site-net",
    ports: [{ host: 8080, container: 2368, protocol: "tcp" }],
    volumes: [{ source: "donnees", target: "/data", read_only: true }],
  });
});

test("creates a VM, and keeps what was typed when the window closes", async () => {
  visit("/");
  await create("Machine virtuelle");
  const dialog = page.getByRole("dialog", { name: "Créer une VM" });
  await expect.element(dialog.getByText(/Sans clé ni mot de passe, personne/)).toBeVisible();
  await dialog.getByRole("textbox", { name: "Nom" }).fill("essai");
  await userEvent.keyboard("{Escape}");
  await expect.element(dialog).not.toBeInTheDocument();
  await create("Machine virtuelle");
  await expect.element(dialog.getByRole("textbox", { name: "Nom" })).toHaveValue("essai");
  await dialog.getByRole("slider", { name: "Mémoire" }).fill("4");
  await dialog.getByLabelText("Clés SSH publiques").fill("ssh-ed25519 AAAA camille");
  await expect.element(dialog.getByText(/Sans clé ni mot de passe, personne/)).not.toBeInTheDocument();
  await expect.element(dialog.getByText(/la console de cette VM ne laissera entrer personne/)).toBeVisible();
  await dialog.getByLabelText("Clés SSH publiques").fill("");
  const password = dialog.getByRole("textbox", { name: /^Mot de passe administrateur/ });
  await button("Afficher le mot de passe").click();
  await password.fill("cheval correct");
  await expect.element(dialog.getByText(/Sans clé ni mot de passe, personne/)).not.toBeInTheDocument();
  await expect.element(dialog.getByText(/password-file=PASSWORD_FILE/)).toBeVisible();
  await button("Afficher le mot de passe").click();
  expect(document.querySelector("input[type=password]")).toHaveValue("cheval correct");
  await dialog.getByLabelText("Clés SSH publiques").fill("ssh-ed25519 AAAA camille");
  await expect.element(dialog.getByText(/ne laissera entrer personne/)).not.toBeInTheDocument();
  await accessible();
  await dialog.getByRole("button", { name: "Créer la VM" }).click();
  await expect.element(heading("essai")).toBeVisible();
  expect(server.created).toEqual([
    {
      name: "essai",
      type: "vm",
      image: "debian-13",
      vcpu: 2,
      memory: 4 * 1024 ** 3,
      disk: 20 * 1024 ** 3,
      ssh_keys: ["ssh-ed25519 AAAA camille"],
      password: "cheval correct",
    },
  ]);
});

test("suggests container images, then their versions", async () => {
  visit("/");
  await create("Conteneur");
  const dialog = page.getByRole("dialog", { name: "Créer un conteneur" });
  const image = dialog.getByRole("combobox", { name: "Image" });
  const option = (name: string | RegExp) => page.getByRole("option", { name });
  await image.click();
  await userEvent.keyboard("n");
  expect(server.searches.filter((s) => s.startsWith("ctr"))).toEqual([]);
  await userEvent.keyboard("g");
  await expect.element(option(/nginx.*Officielle.*Official build/)).toBeVisible();
  await expect.element(option("someone/ng")).toBeVisible();
  await accessible();
  // By keyboard only: the image, then its version.
  await userEvent.keyboard("{ArrowDown}{Enter}");
  await expect.element(image).toHaveValue("nginx:");
  await expect.element(option("nginx:1.31.2")).toBeVisible();
  await userEvent.keyboard("1.3");
  await expect.element(option("nginx:latest")).not.toBeInTheDocument();
  await option("nginx:1.30.9").click();
  await expect.element(image).toHaveValue("nginx:1.30.9");
  await expect.element(option("nginx:1.30.9")).not.toBeInTheDocument();
  expect(server.searches.filter((s) => s.startsWith("ctr"))).toEqual([
    "ctr ng",
    "ctr nginx:",
    "ctr nginx:1.3",
  ]);

  // Another registry is never searched, nor told to Docker Hub.
  await image.fill("ghcr.io/me/app:1");
  await expect.element(page.getByText(/La recherche se limite à Docker Hub/)).toBeVisible();
  server.searchDown = true;
  await image.fill("redis");
  await expect.element(page.getByText(/La recherche ne répond pas/)).toBeVisible();
  expect(server.searches.join()).not.toContain("ghcr");
  await userEvent.keyboard("{Escape}"); // closes the list, not the window
  await expect.element(page.getByText(/La recherche ne répond pas/)).not.toBeInTheDocument();
  await new Promise((done) => setTimeout(done, 300)); // the time to close
  await expect.element(dialog).toBeVisible();
  await expect.element(image).toHaveValue("redis");
  await userEvent.keyboard("{Escape}");
  await expect.element(dialog).not.toBeInTheDocument();
  await create("Conteneur");
  await expect.element(image).toHaveValue("redis");
  await image.fill("redis:");
  await userEvent.keyboard("{Tab}");
  await dialog.getByRole("button", { name: "Créer le conteneur" }).click();
  await expect.element(dialog.getByText("Choisissez une version, par exemple latest.")).toBeVisible();
  expect(server.created).toEqual([]);
});

test("offers the catalog for a VM, or an image of one's own", async () => {
  visit("/");
  await create("Machine virtuelle");
  const dialog = page.getByRole("dialog", { name: "Créer une VM" });
  const image = dialog.getByRole("combobox", { name: "Image" });
  await expect.element(dialog.getByText("Sans nom, le compte de l'image : debian.")).toBeVisible();
  await image.click();
  await expect.element(page.getByRole("option", { name: /Debian 13/ })).toBeVisible(); // all of it at first
  await page.getByRole("option", { name: /Rocky Linux 10/ }).click();
  await expect.element(image).toHaveValue("rocky-10");
  await expect.element(dialog.getByText("Sans nom, le compte de l'image : rocky.")).toBeVisible();

  await dialog.getByRole("textbox", { name: "Nom" }).fill("essai");
  await image.fill("http://nas.lan/moi.qcow2");
  await userEvent.keyboard("{Tab}");
  await dialog.getByRole("button", { name: "Créer la VM" }).click();
  await expect.element(dialog.getByText(/Une adresse http demande une empreinte/)).toBeVisible();
  await accessible();
  await dialog.getByRole("textbox", { name: "Empreinte SHA-256" }).fill("ab".repeat(32));
  await dialog.getByRole("button", { name: "Créer la VM" }).click();
  await expect.element(heading("essai")).toBeVisible();
  expect(server.created[0]?.image).toBe(`http://nas.lan/moi.qcow2#sha256=${"ab".repeat(32)}`);
});

test("explains a failed creation, and keeps the settings", async () => {
  visit("/");
  await create("Conteneur");
  const dialog = page.getByRole("dialog", { name: "Créer un conteneur" });
  await expect.element(dialog.getByRole("textbox", { name: "Nom" })).toHaveFocus();
  await userEvent.keyboard("blog");
  await dialog.getByRole("combobox", { name: "Image" }).fill("ghost:6");
  server.failure = "port 8080 is already in use";
  await userEvent.keyboard("{Enter}");
  await expect.element(page.getByText(/rouvrez la fenêtre de création/)).toBeVisible();
  await accessible();
  await create("Conteneur");
  await expect.element(dialog.getByRole("combobox", { name: "Image" })).toHaveValue("ghost:6");
  await dialog.getByRole("button", { name: "Créer le conteneur" }).click();
  await expect.element(heading("blog")).toBeVisible();
});

test("lists networks and volumes", async () => {
  visit("/networks");
  await expect.element(page.getByText(/172\.17\.0\.0\/16/)).toBeVisible();
  await accessible();
  await page.getByRole("navigation", { name: "Rubriques" }).getByRole("link", { name: "Données" }).click();
  const tree = page.getByRole("navigation", { name: "Contenu : Données" });
  await tree.getByRole("link", { name: "nvme" }).click();
  await expect.element(heading("Stockage et images")).toBeVisible();
  await expect.element(page.getByText("domotique.qcow2")).toBeVisible();
  await expect.element(page.getByText("donnees-blog")).not.toBeInTheDocument();
  await page.getByRole("main").getByRole("searchbox").fill("nothing");
  await expect.element(page.getByText("Aucun volume ne correspond")).toBeVisible();
  await button("Tout afficher").click();
  await expect.element(page.getByText("donnees-blog")).toBeVisible();
  await accessible();
});

test("keeps the tasks and the tree as they were left", async () => {
  visit("/instances");
  const tasks = page.getByRole("region", { name: "Tâches" }).first();
  const tree = page.getByRole("navigation", { name: "Contenu : Instances" });
  await tasks.getByRole("button", { name: "Afficher" }).click();
  await tree.getByRole("button", { name: "Replier maison" }).click();
  root.unmount();

  visit("/instances");
  await expect.element(tasks.getByRole("button", { name: "Réduire" })).toBeVisible();
  await tree.getByRole("button", { name: "Déplier maison" }).click();
  await tasks.getByRole("button", { name: "Réduire" }).click();
  root.unmount();

  visit("/instances");
  await expect.element(tasks.getByRole("button", { name: "Afficher" })).toBeVisible();
  await expect.element(tree.getByRole("button", { name: "Replier maison" })).toBeVisible();
});

test("says why a project is not among the networks", async () => {
  server.groups.push(
    group({ name: "commun", project: true }),
    group({ name: "neuf", project: true, isolated: true }),
  );
  visit("/networks");
  const card = page.getByRole("region", { name: "Projets et groupes sans réseau à eux" });
  await expect.element(card.getByText(/Sur le réseau commun/)).toBeVisible();
  await expect.element(card.getByText(/créé avec sa première VM/)).toBeVisible();
  await expect.element(card.getByText("maison")).not.toBeInTheDocument();
  await accessible();
});
