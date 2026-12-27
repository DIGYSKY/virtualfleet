import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { instance, startServer } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;

beforeEach(async () => {
  await page.viewport(1440, 1000);
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
  server.instances = [
    instance({ name: "web" }),
    instance({ name: "vpn_1", ownership: "external", project: "maison" }),
    instance({ name: "media", ownership: "external", project: "maison", holder: "vpn_1" }),
    instance({ name: "nas", type: "vm", ownership: "external" }),
  ];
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

const dialog = () => page.getByRole("dialog");
const button = (name: string) => page.getByRole("button", { name, exact: true });
const inside = (name: string | RegExp) => dialog().getByRole("button", { name, exact: true });
const box = (name: string | RegExp) => dialog().getByRole("checkbox", { name });

/** The server moves on. */
function advance(change: (a: (typeof server.adoptions)[number]) => void) {
  const [a] = server.adoptions;
  if (!a) throw new Error("no adoption");
  const next = structuredClone(a);
  change(next);
  server.adoptions[0] = next;
  server.emit("adoption");
}

test("shows the plan, and keeps together what shares a network", async () => {
  visit("/instances");
  await button("Adopter des instances").click();
  await expect.element(dialog().getByText(/Choisissez au moins une instance/)).toBeVisible();
  await expect.element(inside("Adopter l'instance")).toBeDisabled();
  await accessible();
  await box("media").click();
  await expect
    .element(dialog().getByText(/media passe par le réseau de vpn_1. Il faut les adopter ensemble/))
    .toBeVisible();
  await expect.element(inside("Adopter l'instance")).toBeDisabled();
  await inside("Choisir aussi vpn_1").click();
  await expect.element(inside("Adopter 2 instances")).toBeEnabled();
  await expect
    .element(dialog().getByText("vpn_1 perdra 2 fichiers écrits hors de ses volumes"))
    .toBeVisible();
  await expect
    .element(dialog().getByRole("combobox", { name: "Groupe d'arrivée" }))
    .toHaveTextContent("maison");
  await expect.element(dialog().getByText(/vfctl adopt vpn_1 media group=maison --apply/)).toBeVisible();
  await expect.element(dialog().getByText("/srv/maison/docker-compose.yml")).toBeVisible();
  await accessible();
});

test("a new name must be free, and the plan accepted, before anything starts", async () => {
  visit("/instances");
  // The containers that share a network come together.
  await button("Adopter vpn_1").click();
  await expect.element(box("media")).toBeChecked();
  const name = dialog().getByLabelText("Nouveau nom de vpn_1");
  await expect.element(name).toHaveValue("vpn-1");
  await name.fill("web");
  await expect.element(dialog().getByText(/Le nom web, choisi pour vpn_1, est déjà pris/)).toBeVisible();
  await name.fill("vpn");
  await expect.element(inside("Adopter 2 instances")).toBeEnabled();
  await inside("Adopter 2 instances").click();
  await expect.element(dialog().getByText("Acceptez d'abord le plan.")).toBeVisible();
  await expect.element(box(/J'accepte/)).toHaveFocus();
  expect(server.requests).not.toContain("POST /adoptions");
  await userEvent.keyboard(" ");
  // Another plan is another agreement.
  await name.fill("tunnel");
  await expect.element(box(/J'accepte/)).not.toBeChecked();
  await expect.element(box(/J'accepte/)).toBeEnabled();
  await box(/J'accepte/).click();
  await inside("Adopter 2 instances").click();
  await expect.element(dialog().getByRole("heading", { name: "Adoption en cours" })).toBeVisible();
  expect(server.adoptions[0]?.items.map((i) => i.name)).toEqual(["tunnel", "media"]);
});

test("follows the steps, and offers a way out of a failure", async () => {
  visit("/instances");
  await button("Adopter media").click();
  await expect.element(box(/J'accepte/)).toBeEnabled();
  await box(/J'accepte/).click();
  await inside("Adopter 2 instances").click();
  await expect.element(dialog().getByText(/Vous pouvez fermer cette fenêtre/)).toBeVisible();
  advance((a) => {
    a.status = "paused";
    Object.assign(a.items[0] ?? {}, { status: "adopted" });
    Object.assign(a.items[1] ?? {}, { failure: "it did not answer within 60 seconds" });
  });
  await expect.element(dialog().getByRole("alert")).toBeVisible();
  await expect.element(dialog().getByText(/est déjà adopté et fonctionne/)).toBeVisible();
  await expect.element(dialog().getByText(/est intact, mais arrêté/)).toBeVisible();
  await accessible();
  // Whoever closes the window finds the choice again.
  await inside("Fermer").last().click();
  await expect.element(page.getByText("Adoption en pause")).toBeVisible();
  await accessible();
  await button("Voir le suivi").click();
  await inside("Tout remettre comme avant").click();
  await expect.element(dialog().getByRole("heading", { name: "Retour arrière en cours" })).toBeVisible();
  expect(server.requests).toContain("POST /adoptions/a1/undo");
  advance((a) => {
    a.status = "undone";
    for (const i of a.items) i.status = "released";
  });
  await expect.element(dialog().getByText("Tout est comme avant l'adoption.")).toBeVisible();
  await inside("Voir les instances").click();
  await expect.element(dialog()).not.toBeInTheDocument();
});

test("a VM stops for nothing, and only an administrator adopts", async () => {
  visit("/instances/nas?type=vm");
  await button("Adopter").click();
  await expect.element(dialog().getByText("Rien ne s'arrête.").first()).toBeVisible();
  await expect.element(box("J'accepte ce plan")).toBeEnabled();
  await inside("Annuler").click();
  root.unmount();
  server.role = "operator";
  visit("/instances");
  await expect.element(button("Adopter des instances")).toHaveAttribute("aria-disabled", "true");
});
