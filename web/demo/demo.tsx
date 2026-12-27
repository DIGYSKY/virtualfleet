// The real interface with invented data, for the pictures of the README: see shoot.mjs.
// /demo/index.html?page=/instances
import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot } from "react-dom/client";
import type { CatalogApp, History, Schemas } from "@/api/client";
import { newQueryClient } from "@/api/queries";
import { App, newRouter } from "@/app/App";
import {
  app,
  backup,
  catalogApp,
  entrypoint,
  group,
  instance,
  previews,
  release,
  startServer,
} from "@/test/server";
import "@/styles/index.css";

const GiB = 1024 ** 3;
const now = Date.now();
const ago = (minutes: number) => new Date(now - minutes * 60_000).toISOString();
const french = localStorage.getItem("virtualfleet.locale") === "fr";
const say = (en: string, fr: string) => (french ? fr : en);

const server = startServer();
server.actor = { kind: "account", name: "camille" };
server.totp = true;

const ctr = (name: string, image: string, memory: number, over = {}) =>
  instance({
    name,
    image,
    vcpu: 1,
    memory: memory * GiB,
    group: "shop",
    started_at: ago(4000),
    created_at: ago(90000),
    ...over,
  });
const vm = (name: string, image: string, vcpu: number, memory: number, over = {}) =>
  instance({
    name,
    image,
    vcpu,
    memory: memory * GiB,
    type: "vm",
    group: "lab",
    started_at: ago(12000),
    created_at: ago(90000),
    ...over,
  });

server.instances = [
  ctr("storefront", "localhost/virtualfleet/storefront:42", 0.5, {
    addresses: ["10.84.0.10"],
    health: "healthy",
  }),
  ctr("storefront-replica-0", "localhost/virtualfleet/storefront:42", 0.5, {
    addresses: ["10.84.0.11"],
    health: "healthy",
  }),
  ctr("shop-db", "postgres:18", 2, { addresses: ["10.84.0.12"], health: "healthy" }),
  ctr("cache", "valkey/valkey:9", 0.25, { addresses: ["10.84.0.13"], health: "healthy" }),
  ctr("uptime", "louislam/uptime-kuma:2", 0.5, {
    group: "tools",
    addresses: ["10.85.0.10"],
    health: "healthy",
  }),
  vm("home-assistant", "debian-13", 2, 4, { addresses: ["192.168.122.65"], guest_agent: "ready" }),
  vm("build-runner", "ubuntu-24.04", 4, 8, { addresses: ["192.168.122.71"], guest_agent: "ready" }),
  vm("sandbox", "fedora-45", 2, 2, { state: "stopped", started_at: undefined }),
  ctr("media", "jellyfin/jellyfin:10", 0, {
    ownership: "external",
    group: "",
    project: "media",
    addresses: ["172.18.0.2"],
  }),
];
server.groups = [
  group({ name: "default" }),
  group({ name: "shop", project: true, isolated: true }),
  group({ name: "lab", max_vcpu: 12, max_memory: 24 * GiB }),
  group({ name: "tools" }),
];

const load = (name: string, type: "vm" | "ctr", cpu: number, memory: number, limit?: number) => ({
  name,
  type,
  cpu,
  memory: memory * GiB,
  resident: memory * GiB,
  ...(limit && { memory_limit: limit * GiB }),
});
server.load = {
  time: ago(0),
  node: {
    cores: 16,
    cpu: 4.6,
    memory: 21.4 * GiB,
    memory_total: 64 * GiB,
    network: { received: 5.2e6, sent: 9.8e6 },
    disk: { read: 2.1e6, written: 6.4e6 },
  },
  storage: [
    { name: "/", used: 118 * GiB, capacity: 460 * GiB, uses: [{ engine: "docker", name: "" }] },
    { name: "/srv/nvme", used: 800 * GiB, capacity: 930 * GiB, uses: [{ engine: "libvirt", name: "nvme" }] },
  ],
  instances: [
    load("storefront", "ctr", 0.62, 0.31, 0.5),
    load("storefront-replica-0", "ctr", 0.58, 0.29, 0.5),
    load("shop-db", "ctr", 0.41, 1.3, 2),
    load("cache", "ctr", 0.05, 0.08, 0.25),
    load("uptime", "ctr", 0.03, 0.14, 0.5),
    load("home-assistant", "vm", 0.34, 2.6, 4),
    load("build-runner", "vm", 1.9, 6.1, 8),
    load("media", "ctr", 0.44, 1.9),
  ],
};
server.alerts = [{ id: "a1", kind: "storage", since: ago(42), storage: "/srv/nvme" }];

const traffic = (requests: number, active: number) => ({
  requests,
  errors: 0,
  active,
  waiting: 0,
  in: 0,
  out: 0,
  latency: 0.038,
});
server.entrypoints = [
  entrypoint({
    name: "shop-in",
    target: "storefront",
    target_port: 3000,
    host: "shop.example.org",
    traffic: traffic(186, 24),
    certificate: { auto: true, state: "valid", expires_at: new Date(now + 71 * 86_400_000).toISOString() },
    instances: [
      { name: "storefront", replica: false, state: "receiving", paused: false, traffic: traffic(95, 12) },
      {
        name: "storefront-replica-0",
        replica: true,
        state: "receiving",
        paused: false,
        traffic: traffic(91, 12),
      },
    ],
  }),
  entrypoint({ name: "status-in", target: "uptime", host: "status.example.org", traffic: traffic(3, 1) }),
];
server.scalings = {
  storefront: {
    instance: "storefront",
    instances: ["storefront", "storefront-replica-0"],
    measures: [],
    local_state: [],
  },
};

const messages = [
  say("Remember the cart between two visits", "Garder le panier entre deux visites"),
  say("Resize the pictures of the products", "Redimensionner les photos des produits"),
  say("Fix the total when a discount applies", "Corriger le total avec une remise"),
  say("Update the dependencies", "Mettre à jour les dépendances"),
];
const versions = messages.map((message, i) =>
  release({
    number: 42 - i,
    status: i ? "previous" : "live",
    message,
    commit: ["8c41f0e", "31b9d72", "f60a8c5", "0de47b1"][i]?.padEnd(40, "a"),
    created_at: ago(65 + i * 1500),
    started_at: ago(65 + i * 1500),
    finished_at: ago(63.6 + i * 1500),
  }),
);
const repository = "https://git.example.org/shop/storefront";
server.releases = { storefront: versions };
server.projects = [
  {
    name: "shop",
    description: say("The online shop", "La boutique en ligne"),
    isolated: true,
    created_at: ago(90000),
    apps: [
      app({
        name: "storefront",
        project: "shop",
        repository,
        port: 3000,
        domain: "shop.example.org",
        https: true,
        instance: "storefront",
        state: "running",
        dockerfile: "Dockerfile",
        secret_names: ["STRIPE_KEY"],
        previews: true,
        live: versions[0],
        latest: versions[0],
      }),
    ],
  },
];
const pull = (number: number, title: string, branch: string) => {
  const version = release({ number: 1, status: "live", branch, message: title, created_at: ago(30) });
  const name = `storefront-pr-${number}`;
  return {
    number,
    title,
    author: "camille",
    branch,
    url: `${repository}/pulls/${number}`,
    app: app({
      name,
      project: "shop",
      repository,
      branch,
      port: 3000,
      domain: `pr-${number}.shop.example.org`,
      https: true,
      instance: name,
      state: "running",
      live: version,
      latest: version,
    }),
  };
};
server.previews = {
  storefront: previews({
    enabled: true,
    domain: "shop.example.org",
    items: [
      pull(118, say("New page for the orders", "Nouvelle page des commandes"), "orders"),
      pull(121, say("Pay in three times", "Payer en trois fois"), "payments"),
    ] as unknown as Schemas["Previews"]["items"],
  }),
};
server.backups = ["shop-db", "home-assistant"].map((name, i) =>
  backup({ id: `b${i}`, instance: name, created_at: ago(700 + i), finished_at: ago(699) }),
);

server.operations = [
  ["change", "storefront", 63],
  ["start", "build-runner", 210],
].map(([action, name, minutes], i) => ({
  id: `op${i}`,
  action: action as "start",
  instance: String(name),
  type: i ? "vm" : "ctr",
  status: "succeeded",
  actor: { kind: "account", name: "camille" },
  created_at: ago(Number(minutes) + 1),
  finished_at: ago(Number(minutes)),
}));

/** The sheets of internal/catalog/apps. */
const sheet = (
  name: string,
  title: string,
  category: CatalogApp["category"],
  license: string,
  version: string,
  en: string,
  fr: string,
) => catalogApp({ name, title, category, license, summary: { en, fr }, lines: [{ line: version, version }] });
server.catalog = [
  sheet(
    "postgresql",
    "PostgreSQL",
    "database",
    "PostgreSQL",
    "18",
    "The relational database that most apps know.",
    "La base de données relationnelle que la plupart des applications connaissent.",
  ),
  sheet(
    "mariadb",
    "MariaDB",
    "database",
    "GPL-2.0",
    "12",
    "The database of the apps written for MySQL, such as WordPress.",
    "La base des applications écrites pour MySQL, comme WordPress.",
  ),
  sheet(
    "valkey",
    "Valkey",
    "database",
    "BSD-3-Clause",
    "9",
    "The free successor of Redis, for caches, sessions and queues.",
    "Le successeur libre de Redis, pour les caches, les sessions et les files d'attente.",
  ),
  sheet(
    "garage",
    "Garage",
    "storage",
    "AGPL-3.0",
    "2",
    "S3 storage, for the files that apps keep.",
    "Un stockage S3, pour les fichiers que gardent les applications.",
  ),
  sheet(
    "nextcloud",
    "Nextcloud",
    "tools",
    "AGPL-3.0",
    "35",
    "Files, calendars and contacts, shared between people and devices.",
    "Des fichiers, des agendas et des contacts, partagés entre personnes et appareils.",
  ),
  sheet(
    "gitea",
    "Gitea",
    "tools",
    "MIT",
    "1",
    "A forge for Git, with its pull requests and its tickets.",
    "Une forge Git, avec ses demandes de fusion et ses tickets.",
  ),
  sheet(
    "uptime-kuma",
    "Uptime Kuma",
    "tools",
    "MIT",
    "2",
    "Watches sites and services, and tells you when one goes down.",
    "Surveille des sites et des services, et prévient quand l'un d'eux tombe.",
  ),
  sheet(
    "vaultwarden",
    "Vaultwarden",
    "security",
    "AGPL-3.0",
    "1",
    "Passwords for a family or a team, with the apps of Bitwarden.",
    "Les mots de passe d'une famille ou d'une équipe, avec les applications de Bitwarden.",
  ),
];

// The simulated server only knows rising lines and a node of its own.
const waves: Record<string, [middle: number, swing: number]> = {
  cpu: [4.4, 1.6],
  memory: [21 * GiB, 1.2 * GiB],
  network_in: [5e6, 2e6],
  network_out: [9e6, 4e6],
  disk_read: [2e6, 1e6],
  disk_write: [6e6, 2e6],
  requests: [180, 60],
  errors: [0, 0],
  active: [22, 9],
  latency: [0.038, 0.008],
  used: [790 * GiB, 9 * GiB],
};
const simulated = globalThis.fetch;
globalThis.fetch = async (input, init) => {
  const request = new Request(input, init);
  const { pathname } = new URL(request.url);
  const answer = await simulated(request);
  if (pathname === "/api/v1/node")
    return Response.json({
      name: "atlas",
      version: "v1.0.0",
      engines: [
        { engine: "docker", available: true, version: "29.1" },
        { engine: "libvirt", available: true, version: "11.3" },
      ],
    });
  if (!pathname.endsWith("/history")) return answer;
  const body = (await answer.json()) as History;
  const count = 48;
  body.from = new Date(now - count * body.step * 1000).toISOString();
  for (const [n, one] of body.series.entries()) {
    const [middle, swing] = waves[one.metric] ?? [1, 0.2];
    one.mean = Array.from(
      { length: count },
      (_, i) =>
        middle + swing * (0.6 * Math.sin(i / 7 + n) + 0.3 * Math.sin(i / 2.3 + n) + 0.1 * Math.sin(i * 1.9)),
    );
    one.peak = one.mean.map((v) => v && v * 1.12);
  }
  return Response.json(body);
};

const address = new URLSearchParams(location.search).get("page") ?? "/";
const root = document.getElementById("root");
if (root)
  createRoot(root).render(
    <App router={newRouter(createMemoryHistory({ initialEntries: [address] }))} client={newQueryClient()} />,
  );
