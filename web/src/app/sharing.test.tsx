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
}

const button = (name: string) => page.getByRole("button", { name, exact: true });
const text = (words: string) => page.getByText(words, { exact: true });

test("asks once, a week later, and shows what would leave", async () => {
  server.sharing = { ...server.sharing, ask: true };
  visit("/");
  await expect.element(text("Aidez VirtualFleet à avancer")).toBeVisible();
  await page.getByText("Voir ce qui part").click();
  await expect.element(text("déploiement depuis Git, sauvegardes planifiées")).toBeVisible();
  await expect.element(page.getByText(/"containers":"6-20"/)).toBeVisible();
  await accessible();

  // Both answers have the same look and the same size.
  const [yes, no] = [button("Partager"), button("Non merci")].map((b) => b.element());
  expect(yes?.className).toBe(no?.className);
  expect(yes?.getBoundingClientRect().width).toBeCloseTo(no?.getBoundingClientRect().width ?? 0, 2);
  expect(server.changes).toEqual([]);

  await button("Non merci").click();
  await expect.element(text("C'est noté, rien ne part")).toBeVisible();
  await expect.element(text("Aidez VirtualFleet à avancer")).not.toBeInTheDocument();
  expect(server.changes).toEqual([{ statistics: false }]);
});

test("shares after an agreement, and thanks for it", async () => {
  server.sharing = { ...server.sharing, ask: true };
  visit("/");
  await button("Partager").click();
  await expect.element(text("Merci pour votre aide")).toBeVisible();
  expect(server.changes).toEqual([{ statistics: true }]);
});

test("does not ask before its time, nor someone who cannot answer", async () => {
  visit("/");
  await expect.element(page.getByRole("heading", { name: "À traiter" })).toBeVisible();
  await expect.element(text("Aidez VirtualFleet à avancer")).not.toBeInTheDocument();
  root.unmount();
  document.body.innerHTML = "";

  server.role = "operator";
  server.sharing = { ...server.sharing, ask: true };
  visit("/");
  await expect.element(page.getByRole("heading", { name: "À traiter" })).toBeVisible();
  await expect.element(text("Aidez VirtualFleet à avancer")).not.toBeInTheDocument();
});

test("keeps both agreements apart, off until someone turns them on", async () => {
  visit("/settings/sharing");
  const statistics = page.getByRole("checkbox", {
    name: "Partager des statistiques anonymes chaque semaine",
  });
  const errors = page.getByRole("checkbox", { name: "Envoyer les erreurs automatiquement" });
  await expect.element(statistics).not.toBeChecked();
  await expect.element(errors).not.toBeChecked();
  await page.getByText("Voir un exemple d'envoi").click();
  await expect.element(text("internal/core/groups.go:120")).toBeVisible();
  await accessible();

  await errors.click();
  await expect.element(errors).toBeChecked();
  await expect.element(statistics).not.toBeChecked();
  expect(server.changes).toEqual([{ errors: true }]);

  server.sharing = { ...server.sharing, installations: 1280 };
  await statistics.click();
  await expect.element(page.getByText(/l'une des 1.280 installations/)).toBeVisible();
});

test("says that a version built by hand sends nothing", async () => {
  server.sharing = { ...server.sharing, published: false };
  visit("/settings/sharing");
  await expect.element(text("Cette version n'envoie rien")).toBeVisible();
});

test("sends a report that the person read and changed", async () => {
  visit("/report");
  const details = page.getByRole("textbox", { name: /Détails joints/ });
  await expect.element(details).toHaveValue(server.draft.details);
  await button("Envoyer").click();
  await expect.element(text("Écrivez au moins 10 caractères.")).toBeVisible();
  expect(server.changes).toEqual([]);

  await page.getByRole("textbox", { name: "Que s'est-il passé ?" }).fill("La restauration ne finit jamais.");
  await details.fill("rien");
  await page.getByRole("textbox", { name: /Votre e-mail/ }).fill("dora");
  await button("Envoyer").click();
  await expect.element(text("Cette adresse e-mail n'est pas valide.")).toBeVisible();
  await page.getByRole("textbox", { name: /Votre e-mail/ }).fill("dora@example.org");
  await accessible();

  server.refusal = "the site does not answer";
  await button("Envoyer").click();
  await expect.element(text("Le signalement n'est pas parti")).toBeVisible();
  await expect.element(details).toHaveValue("rien");
  server.refusal = "";
  await button("Envoyer").click();
  await expect.element(text("Merci, le signalement est arrivé")).toBeVisible();
  expect(server.changes.at(-1)).toEqual({
    message: "La restauration ne finit jamais.",
    details: "rien",
    email: "dora@example.org",
    language: "fr",
  });
});

test("leaves the report to administrators", async () => {
  server.role = "viewer";
  visit("/report");
  await expect.element(page.getByText(/administrateur/).first()).toBeVisible();
  await expect.element(button("Envoyer")).not.toBeInTheDocument();
});
