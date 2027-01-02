import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import type { Alert } from "@/api/client";
import { newQueryClient } from "@/api/queries";
import { en } from "@/i18n/en";
import { fr } from "@/i18n/fr";
import { accessible } from "@/test/accessible";
import { startServer } from "@/test/server";
import { App, newRouter } from "./App";
import { pointText, type SecurityPoint } from "./security";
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

const text = (words: string) => page.getByText(words, { exact: true });
const card = (name: string) => page.getByRole("region", { name, exact: true }).first();
const database = "La base PostgreSQL de base est joignable depuis Internet";

test("shows what to correct, what is open and what protects the node", async () => {
  visit("/security");
  await expect.element(text(database)).toBeVisible();
  await expect.element(card("À corriger").getByText("Grave")).toBeVisible();
  await expect.element(text("Aucun pare-feu ne protège la VM bureau")).toBeVisible();
  await expect
    .element(
      text("VirtualFleet ne gère pas cette VM : adoptez-la, ou installez un pare-feu dans son système."),
    )
    .toBeVisible();
  await expect
    .element(page.getByRole("link", { name: "Voir les comptes" }))
    .toHaveAttribute("href", "/settings/accounts");
  await expect
    .element(card("Acceptés").getByRole("link", { name: "Voir l'instance" }))
    .toHaveAttribute("href", "/instances/media?type=ctr");

  await expect.element(page.getByRole("row", { name: /^22\/tcp sshd/ }).getByText(/Internet/)).toBeVisible();
  await expect.element(page.getByRole("row", { name: /^3000\/tcp/ }).getByText(/en partie/)).toBeVisible();
  await expect
    .element(page.getByRole("row", { name: /^9000\/tcp/ }).getByText(/Bloqué par un pare-feu/))
    .toBeVisible();
  await expect.element(page.getByRole("row", { name: /^53\/udp/ })).not.toBeInTheDocument();
  await page.getByRole("checkbox", { name: /seul le serveur/ }).click();
  await expect.element(page.getByRole("row", { name: /^53\/udp/ }).getByText(/127\.0\.0\.53/)).toBeVisible();

  await expect.element(text("IPv6 : laisse tout entrer")).toBeVisible();
  await expect.element(text("bureau : sans pare-feu")).toBeVisible();
  await expect.element(page.getByText(/VirtualFleet déduit ces accès/)).toBeVisible();
  await accessible();

  await page.viewport(390, 844);
  await accessible();
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(390);
});

test("accepts a point with a reason, then no longer", async () => {
  visit("/security");
  await page.getByRole("button", { name: `Accepter : ${database}` }).click();
  const dialog = page.getByRole("dialog", { name: "Accepter ce point ?" });
  await dialog.getByRole("button", { name: "Accepter" }).click();
  await expect.element(dialog.getByText("Écrivez une raison.")).toBeVisible();
  await accessible();
  await dialog.getByLabelText("Pourquoi").fill("  Un client y accède ");
  await dialog.getByRole("button", { name: "Accepter" }).click();
  await expect.element(dialog).not.toBeInTheDocument();
  await expect.element(card("Acceptés").getByText("Un client y accède")).toBeVisible();
  expect(server.security.points[0]?.accepted?.reason).toBe("Un client y accède");

  await page.getByRole("button", { name: `Ne plus accepter : ${database}` }).click();
  await expect.element(card("À corriger").getByText(database)).toBeVisible();
});

test("says why a point came back, and what could not be read", async () => {
  const [point] = server.security.points;
  if (point)
    point.accepted = {
      reason: "Réseau de la maison",
      by: { kind: "account", name: "camille" },
      at: "2026-12-22T12:00:00Z",
      current: false,
    };
  server.security.problem = "no socket";
  visit("/security");
  await expect.element(page.getByText(/avait été accepté \(Réseau de la maison\)/)).toBeVisible();
  await expect.element(text("Les ports du serveur n'ont pas pu être lus")).toBeVisible();
  await expect.element(page.getByText("Ports ouverts")).not.toBeInTheDocument();
});

test("has nothing to correct", async () => {
  server.security = { ...server.security, points: [], ports: [], vms: [], networks: [] };
  visit("/security");
  await expect.element(text("Rien à corriger")).toBeVisible();
  await expect.element(text("Aucun port n'est joignable d'ailleurs que du serveur.")).toBeVisible();
});

test("is for the administrators only", async () => {
  server.role = "operator";
  visit("/security");
  await expect.element(page.getByText(/administrateur/i).last()).toBeVisible();
  await expect.element(page.getByText("À corriger")).not.toBeInTheDocument();
});

test("leads there from its alert, whose points only administrators read", async () => {
  const alert: Alert = { id: "s1", kind: "security", since: "2026-12-22T12:00:00Z" };
  server.alerts = [{ ...alert, points: ["database_exposed base", "docker_exposed dockerd"] }];
  visit("/alerts");
  await expect.element(text("Un point de sécurité est à corriger d'urgence")).toBeVisible();
  await expect
    .element(text("Base base joignable depuis Internet. Docker accepte des ordres d'autres machines."))
    .toBeVisible();
  await expect
    .element(page.getByRole("link", { name: /^Voir la sécurité/ }).first())
    .toHaveAttribute("href", "/security");
});

test("turns its alert off", async () => {
  visit("/settings");
  await page.getByRole("checkbox", { name: "Un point de sécurité grave apparaît" }).click();
  await expect.element(page.getByText(/security-alert=off/)).toBeVisible();
});

test("has words for every kind of point", () => {
  const kinds: SecurityPoint["kind"][] = [
    "database_exposed",
    "docker_exposed",
    "vm_unguarded",
    "container_control",
    "entrypoint_plain",
    "admin_without_totp",
    "token_endless",
    "update_available",
    "images_behind",
    "node_unfiltered",
  ];
  for (const t of [fr, en])
    for (const kind of kinds) {
      const said = pointText(t, { id: "", kind, severity: "high", zone: "internet" });
      expect(said.title).not.toContain(kind);
      expect(said.fix).not.toBe("");
    }
});
