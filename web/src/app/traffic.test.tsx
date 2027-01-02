import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import type { Entrypoint } from "@/api/client";
import { newQueryClient } from "@/api/queries";
import { fr } from "@/i18n/fr";
import { accessible } from "@/test/accessible";
import { fromMenu } from "@/test/menu";
import { entrypoint, instance, startServer, subdomain } from "@/test/server";
import { App, newRouter } from "./App";
import { reachOf } from "./Reach";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;

beforeEach(() => {
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
  server.instances.push(instance({ name: "web-replica-0", origin: "web" }));
  server.entrypoints.push(
    entrypoint({ name: "web-in" }),
    entrypoint({
      name: "base-in",
      target: "tableur",
      protocol: "tcp",
      port: 5432,
      host: "",
      certificate: undefined,
      traffic: { requests: 1, errors: 0, active: 12, waiting: 0, in: 0, out: 0 },
    }),
  );
  server.scalings.web = {
    instance: "web",
    instances: ["web", "web-replica-0"],
    measures: [
      { measure: "conn", value: 31 },
      { measure: "cpu", value: 82 },
    ],
    local_state: [],
    auto: {
      min: 1,
      max: 5,
      when: [
        { measure: "conn", value: 50 },
        { measure: "cpu", value: 70 },
      ],
      for: 60,
      down: 70,
      down_for: 300,
    },
  };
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
const region = (name: string) => page.getByRole("region", { name, exact: true });
const text = (words: string | RegExp) => page.getByText(words, { exact: true });

async function choose(field: string, option: string) {
  await page.getByRole("combobox", { name: field }).click();
  await page.getByRole("option", { name: option, exact: true }).click();
}

test("lists the entrypoints, those that need care first", async () => {
  const photos = entrypoint({ name: "photos-in", host: "photos.exemple.fr" });
  photos.certificate = {
    auto: true,
    state: "failed",
    reason: "domain",
    expires_at: new Date(Date.now() + 6 * 86_400_000).toISOString(),
  };
  server.entrypoints.push(photos);
  server.busyPorts.push({ port: 80, holder: "nginx" });
  const router = visit("/traffic");
  await expect.element(heading("Points d'entrée")).toBeVisible();
  await expect.element(text("Le port 80 est déjà utilisé par nginx")).toBeVisible();
  const names = () =>
    region("Points d'entrée")
      .getByRole("rowheader")
      .elements()
      .map((e) => e.textContent);
  await expect.poll(names).toEqual(["photos-in", "web-in", "base-in"]);
  await expect.element(text("2 sur 2 en bonne santé").first()).toBeVisible();
  await expect.element(text("12 connexions")).toBeVisible();
  await accessible();

  await button(/^À traiter/).click();
  await expect.poll(names).toEqual(["photos-in"]);
  expect(router.state.location.search).toEqual({ show: "attention" });
  await button("Réessayer photos-in").click();
  await expect.element(text("Aucun point d'entrée ne correspond")).toBeVisible();
  expect(server.requests).toEqual(["POST /entrypoints/photos-in/certificate"]);
  await button("Tout afficher").click();
  await page.getByLabelText("Rechercher un nom, un domaine, une cible").fill("5432");
  await expect.poll(names).toEqual(["base-in"]);
});

test("explains entrypoints when there is none", async () => {
  server.entrypoints = [];
  visit("/traffic");
  await expect.element(text("Aucun point d'entrée sur ce nœud")).toBeVisible();
  await accessible();
});

test("leads to a VM, which has no replicas", async () => {
  const router = visit("/instances/domotique");
  await button("Créer un point d'entrée").click();
  const dialog = page.getByRole("dialog");
  await expect.element(dialog.getByText("Celui où son service écoute, par exemple 80.")).toBeVisible();
  await expect.element(dialog.getByRole("heading", { name: "Capacité" })).not.toBeInTheDocument();
  await dialog.getByLabelText("Domaine").fill("maison.exemple.fr");
  await dialog.getByRole("button", { name: "Créer le point d'entrée" }).click();
  await expect.element(dialog.getByText("Donnez le port où écoute le service de la VM.")).toBeVisible();
  await accessible();
  await dialog.getByLabelText("Port de l'instance").fill("8123");
  await expect.element(dialog.getByText("domotique:8123")).toBeVisible();
  await expect.element(dialog.getByText(/vfctl scale/)).not.toBeInTheDocument();
  await dialog.getByRole("button", { name: "Créer le point d'entrée" }).click();
  await expect.element(heading("domotique-in")).toBeVisible();
  expect(router.state.location.pathname).toBe("/traffic/domotique-in");
  expect(server.changes[0]).not.toHaveProperty("scaling");
  await page.getByRole("link", { name: "Configuration" }).click();
  await expect.element(heading("Répartition et protection")).toBeVisible();
  await expect.element(heading("Capacité")).not.toBeInTheDocument();
  await accessible();
});

test("creates an entrypoint, with its certificate and its replicas", async () => {
  server.instances.push(instance({ name: "vitrine", ports: [{ container: 3000, host: 8080 }] }));
  const router = visit("/traffic");
  await button("Créer un point d'entrée").click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Créer le point d'entrée" }).click();
  await expect.element(dialog.getByText("Choisissez une instance.")).toBeVisible();
  await accessible();

  await choose("Instance", "vitrine");
  await expect.element(dialog.getByLabelText("Port de l'instance")).toHaveValue("3000");
  await expect.element(dialog.getByLabelText("Nom du point d'entrée")).toHaveValue("vitrine-in");
  await dialog.getByLabelText("Domaine").fill("Vitrine.exemple.fr");
  await expect.element(dialog.getByText("Bon : Port 443 libre")).toBeVisible();
  await expect.element(dialog.getByText("vitrine.exemple.fr:443")).toBeVisible();
  await expect.element(dialog.getByText("jusqu'à 5 instances")).toBeVisible();
  await expect.element(dialog.getByText(/vfctl scale vitrine min=1 max=5/)).toBeVisible();
  await accessible();

  await dialog.getByRole("button", { name: "Créer le point d'entrée" }).click();
  await expect.element(heading("vitrine-in")).toBeVisible();
  expect(router.state.location.pathname).toBe("/traffic/vitrine-in");
  expect(server.changes).toEqual([
    {
      name: "vitrine-in",
      entrypoint: {
        protocol: "https",
        port: 443,
        address: "",
        host: "vitrine.exemple.fr",
        target: "vitrine",
        target_port: 3000,
        certificate: { auto: true },
        redirect: true,
        algorithm: "least-conn",
        max_active: 50,
        over: "queue",
        queue: 100,
        check: { kind: "tcp", every: 10 },
      },
      scaling: {
        auto: {
          min: 1,
          max: 5,
          when: [
            { measure: "conn", value: 50 },
            { measure: "cpu", value: 70 },
          ],
          all: false,
          for: 60,
          down: 70,
          down_for: 300,
        },
      },
    },
  ]);
});

test("warns before replicas fill a database", async () => {
  server.scalings.tableur = {
    instance: "tableur",
    instances: ["tableur"],
    measures: [],
    local_state: [],
    databases: [{ app: "base", used: 26, limit: 100, own: 20, pooled: false }],
  };
  visit("/traffic");
  await button("Créer un point d'entrée").click();
  const dialog = page.getByRole("dialog");
  await choose("Instance", "tableur");
  await expect
    .element(dialog.getByText("La base base aurait environ 106 connexions, et elle en accepte 100"))
    .toBeVisible();
  await expect.element(dialog.getByText(/activez « Partager les connexions \(PgBouncer\) »/)).toBeVisible();
  await accessible();
  await dialog.getByLabelText("Au plus").fill("2");
  await expect.element(dialog.getByText(/La base base aurait/)).not.toBeInTheDocument();
});

test("asks before replicas share a volume", async () => {
  server.scalings.tableur = {
    instance: "tableur",
    instances: ["tableur"],
    measures: [],
    local_state: ["donnees"],
  };
  visit("/traffic");
  await button("Créer un point d'entrée").click();
  const dialog = page.getByRole("dialog");
  await choose("Instance", "tableur");
  await button("TCP").click();
  await dialog.getByLabelText("Port du nœud").fill("6000");
  // One instance is proposed, which is safe.
  await expect.element(dialog.getByRole("slider")).toHaveValue("1");
  await dialog.getByRole("button", { name: "Automatique", exact: true }).last().click();
  await expect.element(dialog.getByText("tableur garde ses données sur un volume")).toBeVisible();
  await dialog.getByRole("button", { name: "Créer le point d'entrée" }).click();
  await expect.element(dialog.getByText("Gardez une seule instance, ou acceptez le risque.")).toBeVisible();
  expect(server.changes).toEqual([]);
  await dialog.getByRole("checkbox", { name: "Créer les réplicas quand même" }).click();
  server.refusal = "too bad";
  await dialog.getByRole("button", { name: "Créer le point d'entrée" }).click();
  await expect
    .element(dialog.getByText("Les réplicas écriraient dans les mêmes volumes. too bad"))
    .toBeVisible();
  expect(server.changes).toMatchObject([{ scaling: { force: true } }]);
});

test("creates a UDP entrypoint", async () => {
  visit("/traffic");
  await button("Créer un point d'entrée").click();
  const dialog = page.getByRole("dialog");
  await choose("Instance", "tableur");
  await button("UDP").click();
  await expect.element(dialog.getByLabelText("Domaine")).not.toBeInTheDocument();
  await expect.element(button("Port UDP non refusé")).toBeVisible();
  await expect.element(dialog.getByLabelText("Sessions au plus")).toHaveValue("");
  await dialog.getByLabelText("Port du nœud").fill("53");
  await dialog.getByLabelText("Adresse du nœud").fill("192.0.2.4");
  await expect.element(button("Adresse 192.0.2.4")).toBeVisible();
  await dialog.getByRole("checkbox", { name: "N'admettre que certaines adresses IP" }).click();
  await expect.element(dialog.getByText(/En UDP, une adresse d'Internet peut être imitée/)).toBeVisible();
  await dialog.getByLabelText("Adresses ou réseaux admis").fill("203.0.113.7");
  await button("Port TCP ouvert").click();
  await accessible();
  await dialog.getByRole("button", { name: "Créer le point d'entrée" }).click();
  await expect
    .poll(() => server.changes)
    .toMatchObject([
      {
        entrypoint: {
          protocol: "udp",
          port: 53,
          address: "192.0.2.4",
          allow: ["203.0.113.7"],
          host: "",
          algorithm: "sticky",
          max_active: 0,
          check: { kind: "tcp", every: 10 },
        },
      },
    ]);
});

test("speaks of sessions in UDP", async () => {
  server.entrypoints.push(
    entrypoint({
      name: "dns-in",
      protocol: "udp",
      port: 53,
      host: "",
      certificate: undefined,
      check: { kind: "udp", every: 10 },
      traffic: { requests: 1, errors: 0, active: 7, waiting: 0, in: 0, out: 0 },
    }),
  );
  visit("/traffic");
  await expect.element(text("7 sessions")).toBeVisible();
  await page.getByRole("region", { name: "Points d'entrée" }).getByRole("link", { name: "dns-in" }).click();
  await expect.element(heading("dns-in")).toBeVisible();
  await expect.element(text("Sessions").first()).toBeVisible();
  await accessible();
});

test("shows an entrypoint, and takes an instance out", async () => {
  visit("/traffic/web-in");
  await expect.element(heading("web-in")).toBeVisible();
  await expect.element(text("sur 100 possibles")).toBeVisible();
  await expect.element(text("120 /s, 50 %").first()).toBeVisible();
  await accessible();

  await button("Retirer web-replica-0 du trafic").click();
  await expect.element(text("Termine ses requêtes")).toBeVisible();
  await expect.element(button("Retirer web du trafic")).toBeDisabled();
  await button("Remettre web-replica-0 dans le trafic").click();
  await expect.element(button("Retirer web du trafic")).toBeEnabled();

  await page.getByRole("link", { name: "Configuration" }).click();
  await expect.element(text("Dépassé : 82 %")).toBeVisible();
  await expect.element(text("Actuellement 31")).toBeVisible();
  await expect.element(text("exemple.fr, valable jusqu'au 14 mars 2099, renouvelé seul")).toBeVisible();
  await expect.element(text("À jour")).toBeVisible();
  await accessible();
});

test("changes the capacity and the balancing together", async () => {
  visit("/traffic/web-in?view=configuration");
  const most = page.getByLabelText("Au plus", { exact: true });
  await expect.element(most).toHaveValue("5");
  await most.fill("0");
  await expect.element(text("Au moins le minimum, et 50 au plus.")).toBeVisible();
  await button("Appliquer").click();
  expect(server.changes).toEqual([]);
  await most.fill("8");
  await choose("Algorithme", "Même visiteur, même instance");
  await expect.element(text("Modifications non appliquées")).toBeVisible();
  await expect.element(text(/vfctl set web-in algo=sticky/)).toBeVisible();
  await button("Appliquer").click();
  await expect.element(text("web-in est à jour")).toBeVisible();
  await expect.element(text("À jour")).toBeVisible();
  expect(server.changes).toMatchObject([{ algorithm: "sticky" }, { auto: { max: 8 } }]);

  await button("Nombre fixe").click();
  await button("Annuler les modifications").click();
  await expect.element(most).toHaveValue("8");
});

test("says why the redirect from HTTP does not work", async () => {
  Object.assign(server.entrypoints.find((e) => e.name === "web-in") ?? {}, {
    redirect: true,
    redirect_problem: "the port is used by another program",
  });
  visit("/traffic/web-in");
  await expect.element(text("La redirection de HTTP vers HTTPS ne marche pas")).toBeVisible();
  await expect.element(text("the port is used by another program")).toBeVisible();
  await accessible();
});

test("changes where it listens, then its certificate", async () => {
  visit("/traffic/web-in?view=configuration");
  await button("Modifier l'écoute").click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabelText("Domaine").fill("autre.exemple.fr");
  await dialog.getByRole("checkbox", { name: "Rediriger HTTP vers HTTPS" }).click();
  await accessible();
  await dialog.getByRole("button", { name: "Appliquer" }).click();
  await expect.element(text("autre.exemple.fr:443").first()).toBeVisible();
  // The certificate follows the domain without being asked for.
  expect(server.changes).toEqual([
    { port: 443, address: "", host: "autre.exemple.fr", target: "web", target_port: 80, redirect: true },
  ]);

  await button("Changer").click();
  await dialog.getByRole("button", { name: "Fourni" }).click();
  await dialog.getByRole("button", { name: "Appliquer" }).click();
  await expect
    .element(dialog.getByText("Choisissez un fichier PEM qui contient un certificat."))
    .toBeVisible();
  const file = (name: string, content: string) => new File([content], name);
  await userEvent.upload(
    dialog.getByLabelText("Certificat et chaîne, au format PEM"),
    file("a.pem", "-----BEGIN CERTIFICATE-----"),
  );
  await userEvent.upload(dialog.getByLabelText("Clé privée"), file("a.key", "-----BEGIN PRIVATE KEY-----"));
  await dialog.getByRole("button", { name: "Appliquer" }).click();
  // Not the dialog itself: the message that follows is one too, and stays for 5 seconds.
  await expect.element(dialog.getByLabelText("Clé privée")).not.toBeInTheDocument();
  expect(server.changes[1]).toMatchObject({
    certificate: { chain: "-----BEGIN CERTIFICATE-----", key: "-----BEGIN PRIVATE KEY-----" },
  });
});

test("starts what an entrypoint needs, and deletes it", async () => {
  const [base] = server.entrypoints.splice(1, 1);
  if (!base?.instances[0]) throw new Error("no entrypoint");
  base.state = "unavailable";
  base.instances = [{ ...base.instances[0], state: "down" }];
  server.entrypoints.push(base);
  const router = visit("/traffic/base-in");
  await button("Démarrer tableur").click();
  await expect.element(text("tableur est démarrée")).toBeVisible();
  await (await fromMenu("Supprimer")).click();
  await accessible();
  await page.getByRole("alertdialog").getByRole("button", { name: "Supprimer" }).click();
  await expect.element(text("base-in est supprimé")).toBeVisible();
  await expect.poll(() => router.state.location.pathname).toBe("/traffic");
});

test("tells on a container what leads to it, and what goes with it", async () => {
  visit("/instances/web");
  const card = region("Trafic et réplicas");
  await expect.element(card.getByRole("link", { name: "web-in" })).toBeVisible();
  await expect.element(card.getByText("2, entre 1 et 5 selon la charge")).toBeVisible();
  await (await fromMenu("Supprimer")).click();
  await expect
    .element(text("Son réplica part avec lui. Plus rien ne répondra sur exemple.fr:443."))
    .toBeVisible();
  await button("Annuler").click();
  await card.getByRole("link", { name: "web-replica-0" }).click();
  await expect.element(card.getByText("Réplica de")).toBeVisible();
  await accessible();
});

test("fits a phone", async () => {
  await page.viewport(375, 812);
  visit("/traffic/web-in?view=configuration");
  await expect.element(heading("Capacité")).toBeVisible();
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(375);
  await page
    .getByRole("navigation", { name: "Navigation principale" })
    .getByRole("link", { name: "Plus" })
    .click();
  await page.getByRole("link", { name: /^Points d'entrée/ }).click();
  await expect.element(heading("Points d'entrée")).toBeVisible();
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(375);
});

const seen = {
  addresses: ["203.0.113.2"],
  ports: [443, 80],
  checked_at: "2026-12-24T13:00:00Z",
};

test("says when the Internet may not get to an entrypoint, and what to do", async () => {
  const [web] = server.entrypoints;
  if (!web) throw new Error("no entrypoint");
  web.reach = { ...seen, state: "unconfirmed", found: "refused", forward_to: "192.168.1.20" };
  visit("/traffic");
  await expect.element(text("Prêt").first()).toBeVisible();
  await expect.element(text("Accès depuis Internet non confirmé")).toBeVisible();
  await page.getByRole("link", { name: "Voir web-in" }).click();
  await expect.element(page.getByText(/adresse privée, 192.168.1.20.*les ports 443 et 80\./)).toBeVisible();
  await expect.element(page.getByText(/203.0.113.2 refuse la connexion/)).toBeVisible();
  await accessible();
});

test("tells apart the reasons why the Internet does not come in", () => {
  const web = entrypoint({ name: "web-in" });
  const said = (reach: Entrypoint["reach"], over: Partial<Entrypoint> = {}) =>
    [reachOf({ ...web, ...over, reach }, fr)].flatMap((r) => (r ? [r.title, ...r.why] : [])).join(" ");
  expect(said(undefined)).toBe("");
  expect(said({ ...seen, state: "confirmed" })).toBe("");
  expect(said({ ...seen, state: "unconfirmed", ports: [443] })).toMatch(
    /^Accès .* ouvrez le port 443 dans le pare-feu/,
  );
  expect(said({ ...seen, state: "elsewhere" })).toMatch(/exemple.fr mène à 203.0.113.2, qui n'est pas/);
  const nowhere: Entrypoint["reach"] = { ...seen, addresses: [], state: "nowhere" };
  expect(said(nowhere)).toMatch(/aucune adresse dans le DNS/);
  expect(said(nowhere, { subdomain: subdomain({ host: "exemple.fr", state: "pending" }) })).toBe("");
  expect(said({ ...seen, state: "unconfirmed" }, { state: "closed" })).toBe("");
});

test("shows that someone came from the Internet", async () => {
  const [web] = server.entrypoints;
  if (!web) throw new Error("no entrypoint");
  web.reach = { ...seen, state: "confirmed", visited_at: new Date().toISOString() };
  visit("/traffic/web-in");
  await expect.element(page.getByText(/^Joignable depuis Internet, dernière visite à/)).toBeVisible();
});

test("fills the live bar when there is less than one request a second", async () => {
  const [web] = server.entrypoints;
  if (!web) throw new Error("no entrypoint");
  for (const i of web.instances) i.traffic.requests = 0.1 / web.instances.length;
  visit("/traffic/web-in");
  await expect.element(heading("web-in")).toBeVisible();
  const [first] = web.instances;
  const part = () => document.querySelector<HTMLElement>(`[title^="${first?.name}, "]`);
  await expect.poll(part).not.toBeNull();
  const bar = part()?.parentElement;
  const taken = [...(bar?.children ?? [])].reduce((n, c) => n + c.getBoundingClientRect().width, 0);
  expect(taken).toBeGreaterThan((bar?.getBoundingClientRect().width ?? 0) * 0.95);
});
