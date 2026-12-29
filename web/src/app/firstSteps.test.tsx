import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { startServer } from "@/test/server";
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

const steps = () => page.getByRole("region", { name: "Premiers pas" });

test("an empty node says where to begin", async () => {
  server.instances = [];
  server.alerts = [];
  const router = visit("/");
  await expect.element(page.getByRole("heading", { level: 1 })).toHaveTextContent("noeud-1 est prêt");
  await expect.element(steps().getByText(/Par où commencer/)).toBeVisible();
  await expect
    .element(steps().getByText("Rien n'existe sur ce nœud en dehors de VirtualFleet."))
    .toBeVisible();
  await expect.element(page.getByText("Dernières tâches")).not.toBeInTheDocument();
  await accessible();
  await steps().getByRole("button", { name: "Relier un dépôt" }).click();
  await expect.element(page.getByRole("dialog", { name: "Dans quel projet ?" })).toBeVisible();
  await page.getByRole("dialog").getByRole("button", { name: "Annuler" }).click();
  await steps().getByRole("button", { name: "Créer une VM" }).click();
  await expect.element(page.getByRole("dialog", { name: "Créer une VM" })).toBeVisible();
  await page.getByRole("dialog").getByRole("button", { name: "Annuler" }).click();
  await steps().getByRole("link", { name: "Ouvrir le catalogue" }).click();
  await expect.poll(() => router.state.location.pathname).toBe("/catalog");
});

test("what was there before is offered for adoption", async () => {
  server.instances = server.instances.filter((i) => i.ownership !== "managed" && !i.parent);
  const n = server.instances.length;
  expect(n).toBeGreaterThan(0);
  const router = visit("/");
  await expect.element(steps().getByText(/déjà sur ce nœud, sans VirtualFleet/)).toBeVisible();
  await steps()
    .getByRole("link", { name: n > 1 ? `Voir les ${n} instances` : "Voir l'instance" })
    .click();
  await expect.poll(() => router.state.location.href).toBe("/instances?show=external");
});

test("whoever may not create still reads the first steps", async () => {
  server.role = "viewer";
  server.instances = [];
  visit("/");
  await expect
    .element(steps().getByRole("button", { name: /^Relier un dépôt/ }))
    .toHaveAttribute("aria-disabled", "true");
  await accessible();
});

test("the usual home is back with the first instance", async () => {
  visit("/");
  await expect.element(page.getByText("Dernières tâches")).toBeVisible();
  await expect.element(steps()).not.toBeInTheDocument();
});
