import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { create } from "@/test/menu";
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

const dialog = () => page.getByRole("dialog");
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const section = (name: string) => dialog().getByRole("region", { name, exact: true });

test("one button creates everything", async () => {
  visit("/");
  const open = page.getByRole("banner").getByRole("button", { name: "Créer", exact: true });
  await open.click();
  await expect.element(page.getByRole("menuitem", { name: /^Machine virtuelle/ })).toBeVisible();
  await expect.poll(() => page.getByRole("menuitem").elements().length).toBe(11);
  await accessible();
  await page.getByRole("menuitem", { name: /^Machine virtuelle/ }).click();
  await expect.element(page.getByRole("dialog", { name: "Créer une VM" })).toBeVisible();
  await inside("Annuler").click();
});

test.each([
  ["Groupe", "Créer le groupe"],
  ["Application du catalogue", "Annuler"],
  ["Point d'entrée", "Créer le point d'entrée"],
  ["Domaine", "Annuler"],
  ["Réseau", "Créer le réseau"],
  ["Volume", "Annuler"],
  ["Sauvegarde planifiée", "Annuler"],
  ["Routine", "Annuler"],
])("opens the window for: %s", async (what, action) => {
  visit("/");
  await create(what);
  await expect.element(inside(action)).toBeVisible();
  await inside("Annuler").click();
  await expect.element(dialog()).not.toBeInTheDocument();
});

test("an app from Git asks for its project first, and makes one", async () => {
  server.projects = [];
  visit("/");
  await create("Application depuis Git");
  await inside("Continuer").click();
  await expect
    .element(dialog().getByRole("textbox", { name: "Nom du nouveau projet" }))
    .toHaveAttribute("aria-invalid", "true");
  await dialog().getByRole("textbox", { name: "Nom du nouveau projet" }).fill("boutique");
  await accessible();
  await inside("Continuer").click();
  await expect.element(dialog().getByLabelText("Adresse du dépôt")).toBeVisible();
  expect(server.asked.at(-1)).toMatchObject({ path: "/projects", body: { name: "boutique" } });
});

test("whoever may not create is told why, without a menu", async () => {
  server.role = "operator";
  visit("/");
  const open = page.getByRole("banner").getByRole("button", { name: /^Créer/ });
  await expect.element(open).toHaveAttribute("aria-disabled", "true");
  await open.click({ force: true });
  await expect.element(page.getByRole("menuitem")).not.toBeInTheDocument();
});

test("the advanced settings are folded, each section with its summary", async () => {
  visit("/");
  await create("Machine virtuelle");
  await inside("Avancé").click();
  await expect.element(section("Identité").getByRole("textbox", { name: "Nom" })).toBeVisible();
  await expect.element(section("Ressources").getByText("2 vCPU, 2 Go de mémoire")).toBeVisible();
  await expect.element(section("Accès").getByText("Ni clé ni mot de passe")).toBeVisible();
  await expect.element(section("Démarrage").getByRole("checkbox").first()).not.toBeInTheDocument();
  await expect.element(dialog().getByText("Modifié")).not.toBeInTheDocument();
  await accessible();

  await section("Ressources").getByRole("button", { name: "Ressources" }).click();
  await section("Ressources").getByRole("button", { name: "L", exact: true }).click();
  await expect.element(section("Ressources").getByText("4 vCPU, 4 Go de mémoire")).toBeVisible();
  await expect.element(section("Ressources").getByText("Modifié")).toBeVisible();

  // The mistake is in a section that is closed: it opens, with the cursor in the field.
  await dialog().getByRole("textbox", { name: "Nom" }).fill("labo");
  await section("Accès").getByRole("button", { name: "Accès" }).click();
  await dialog().getByLabelText("Clés SSH publiques").fill("pas une clé");
  await section("Accès").getByRole("button", { name: "Accès" }).click();
  await expect.element(dialog().getByLabelText("Clés SSH publiques")).not.toBeVisible();
  await inside("Créer la VM").click();
  await expect.element(dialog().getByLabelText("Clés SSH publiques")).toHaveFocus();
  await expect.element(section("Accès").getByText("À corriger")).toBeVisible();
  await accessible();
  // It does not close under the cursor once it is right.
  await dialog().getByLabelText("Clés SSH publiques").fill("");
  await expect.element(section("Accès").getByText("À corriger")).not.toBeInTheDocument();
  await expect.element(dialog().getByLabelText("Clés SSH publiques")).toBeVisible();
  await inside("Tout déplier").click();
  await expect.element(section("Démarrage").getByRole("checkbox").first()).toBeVisible();
  await accessible();
});
