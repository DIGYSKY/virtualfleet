import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import type { InstanceDetail } from "@/api/client";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { startServer } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

const GiB = 1024 ** 3;
let server: ReturnType<typeof startServer>;
let root: Root;

beforeEach(async () => {
  await page.viewport(1280, 900);
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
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
  const router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root.render(<App router={router} client={newQueryClient()} />);
}

const settings = (name: string, over: InstanceDetail["settings"]) =>
  Object.assign(server.instances.find((i) => i.name === name) ?? {}, { settings: over });
const tab = () => page.getByRole("link", { name: "Configuration" });
const text = (words: string | RegExp) => page.getByText(words);

test("shows the settings of a container, and the values of its variables once asked", async () => {
  settings("web", {
    image: "nginx:1.29",
    nics: ["labo"],
    env: { TZ: "Europe/Paris", CLE: "tres-secret", RIEN: "" },
    env_secrets: { DB_PASSWORD: "db-password" },
    file_secrets: { "/run/secrets/api-key": "api-key" },
    command: ["nginx", "-g", "daemon off;"],
    volumes: [{ source: "pages", target: "/pages", read_only: true }],
    stop_timeout: 90,
    log_size: 0,
    ulimits: ["nofile=1024:4096"],
    no_new_privileges: true,
  });
  visit("/instances/web");
  await tab().click();
  await expect.element(text("pages → /pages (lecture seule)")).toBeVisible();
  await expect.element(page.getByRole("definition").filter({ hasText: "labo" })).toBeVisible();
  await expect.element(text("nofile=1024:4096")).toBeVisible();
  await expect.element(text("90")).toBeVisible();
  await expect.element(text("Secret partagé db-password")).toBeVisible();
  await expect.element(text("/run/secrets/api-key")).toBeVisible();
  await expect.element(text("Fichier, secret partagé api-key")).toBeVisible();
  await expect.element(text("tres-secret")).not.toBeInTheDocument();
  await expect.element(text("Europe/Paris")).not.toBeInTheDocument();
  await page.getByRole("button", { name: "Afficher CLE" }).click();
  await expect.element(text("tres-secret")).toBeVisible();
  await expect.element(text("Europe/Paris")).not.toBeInTheDocument();
  await page.getByRole("button", { name: "Afficher CLE" }).click();
  await expect.element(text("tres-secret")).not.toBeInTheDocument();
  await accessible();

  // What nobody chose stays aside.
  await expect.element(text("Interdire l'élévation de privilèges")).not.toBeInTheDocument();
  await page.getByRole("checkbox", { name: "Afficher aussi les réglages par défaut" }).click();
  await expect.element(text("Interdire l'élévation de privilèges")).toBeVisible();
  await accessible();
});

test("shows what a VM only read at its creation", async () => {
  settings("domotique", {
    image: "debian-13",
    vcpu: 2,
    memory: 4 * GiB,
    disk: 20 * GiB,
    hostname: "maison.lan",
    firewall: true,
    open: ["22"],
    ssh_keys: ["ssh-ed25519 AAAA camille@portable"],
    cloud_config: "#cloud-config\nruncmd: [mot-de-passe]\n",
  });
  visit("/instances/domotique?view=configuration");
  await expect.element(text("maison.lan")).toBeVisible();
  await expect.element(text("Lu à la création seulement").first()).toBeVisible();
  await expect.element(page.getByText("Actif", { exact: true })).toBeVisible();
  await expect.element(text(/mot-de-passe/)).not.toBeInTheDocument();
  await page.getByRole("button", { name: "Afficher Configuration cloud-init" }).click();
  await expect.element(text(/mot-de-passe/)).toBeVisible();
  await page.viewport(375, 812);
  await accessible();
});

test("keeps the settings for the administrators", async () => {
  settings("web", undefined); // the server leaves them out for the others
  visit("/instances/web?view=configuration");
  await expect.element(page.getByRole("link", { name: "Mesures" })).toBeVisible();
  await expect.element(tab()).not.toBeInTheDocument();
  await expect.element(page.getByRole("heading", { name: "Réseau et stockage" })).toBeVisible();
});
