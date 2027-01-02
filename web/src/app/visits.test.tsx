import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { fromMenu } from "@/test/menu";
import { entrypoint, startServer, visits } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;

beforeEach(() => {
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
  server.entrypoints.push(entrypoint({ name: "web-in" }));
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
const region = (name: string) => page.getByRole("region", { name, exact: true });
const text = (words: string | RegExp) => page.getByText(words, { exact: true });

test("counts the visits in one click", async () => {
  visit("/traffic/web-in");
  await page.getByRole("link", { name: "Visites", exact: true }).click();
  await expect.element(text("Les visites ne sont pas comptées")).toBeVisible();
  await accessible();
  await button("Compter les visites").click();
  await expect.element(text("Aucune visite sur cette période")).toBeVisible();
  expect(server.changes).toEqual([{ visits: true }]);
});

test("shows who came, from where, and what they saw", async () => {
  Object.assign(server.entrypoints[0] ?? {}, { visits: true });
  server.visits["web-in"] = visits();
  visit("/traffic/web-in?view=visits");
  await expect.element(text("2 aujourd'hui, 4 par venue")).toBeVisible();
  await expect.element(text(/^5 de robots, 1 en erreur, 1.234 pour des fichiers$/)).toBeVisible();
  const chart = page.getByRole("slider", { name: "Visites par jour, 30 jours" });
  await expect.element(chart).toHaveAttribute("aria-valuetext", "7 janv. 2099, Pages vues 7, Visiteurs 1");
  await expect.element(region("Pays").getByRole("rowheader", { name: "France" })).toBeVisible();
  await expect.element(region("Pays").getByRole("rowheader", { name: "Inconnu" })).toBeVisible();
  await expect.element(region("Villes").getByText("Paris, France")).toBeVisible();
  await expect.element(page.getByRole("link", { name: "IP Geolocation by DB-IP" })).toBeVisible();
  await expect
    .element(page.getByRole("link", { name: "exemple.fr/.virtualfleet/visits" }))
    .toHaveAttribute("href", "https://exemple.fr/.virtualfleet/visits");
  await accessible();

  // The first ten pages, then all of them, or only those that are searched for.
  const pages = () => region("Pages").getByRole("rowheader").elements().length;
  await expect.poll(pages).toBe(10);
  await button("Tout afficher (12)").click();
  await expect.poll(pages).toBe(12);
  await page.getByLabelText("Rechercher une page").fill("PAGE-11");
  await expect.poll(pages).toBe(1);
  await page.getByLabelText("Rechercher une page").fill("nowhere");
  await expect.element(text("Aucune page ne correspond.")).toBeVisible();

  await button("Parcours du visiteur 5f1d6c2a").click();
  const dialog = page.getByRole("dialog");
  await expect.element(dialog.getByText("/page-2")).toBeVisible();
  await expect
    .element(dialog.getByText(/^2 venues, 9 pages vues\. Première venue le 6 janv\./))
    .toBeVisible();
  await accessible();
  await userEvent.keyboard("{Escape}");

  await button("90 jours").click();
  expect(localStorage.getItem("virtualfleet.visits")).toBe("90d");
});

test.each(["visits", "configuration"])("only the page scrolls, never the document: %s", async (view) => {
  await page.viewport(1654, 992);
  Object.assign(server.entrypoints[0] ?? {}, { visits: true });
  server.visits["web-in"] = visits();
  visit(`/traffic/web-in?view=${view}`);
  await expect.element(region(view === "visits" ? "Pays" : "Visiteurs")).toBeVisible();
  const main = document.querySelector("main");
  expect(main?.scrollHeight).toBeGreaterThan(main?.clientHeight ?? 0);
  expect(document.documentElement.scrollHeight).toBe(innerHeight);
});

test("erases the visits, and stops counting them", async () => {
  Object.assign(server.entrypoints[0] ?? {}, { visits: true });
  server.visits["web-in"] = visits();
  visit("/traffic/web-in?view=visits");
  await button("Ne plus compter").click();
  await expect.element(text("Les visites ne sont plus comptées")).toBeVisible();
  await button("Effacer les visites").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Effacer les visites" }).click();
  await expect.element(text("Les visites ne sont pas comptées")).toBeVisible();
  expect(server.requests).toContain("DELETE /entrypoints/web-in/visits");
});

test("shows the volume of what is no site", async () => {
  server.entrypoints = [
    entrypoint({ name: "base-in", protocol: "tcp", host: "", certificate: undefined, visits: true }),
  ];
  const count = { visitors: 1, visits: 2, views: 0, in: 2048, out: 1024 ** 2 };
  const week = visits();
  server.visits["base-in"] = visits({
    total: count,
    today: count,
    pages: [],
    latest: [],
    days: week.days.map((d) => ({ ...d, count })),
    countries: [{ place: { country: "local" }, count }],
    places: { wanted: true, failure: "no route to host" },
    full: true,
  });
  visit("/traffic/base-in?view=visits");
  await expect.element(text("Il n'y a plus de place pour compter les visites")).toBeVisible();
  await expect.element(text(/no route to host/)).toBeVisible();
  await expect.element(text("2 Ko aujourd'hui")).toBeVisible();
  await expect.element(region("Pays").getByText("Réseau local")).toBeVisible();
  await expect.element(text("Pages vues")).not.toBeInTheDocument();
  await accessible();
});

test("says who is not counted, and which relays are believed", async () => {
  visit("/traffic/web-in?view=configuration");
  const card = region("Visiteurs");
  await card.getByRole("checkbox", { name: "Compter les visites" }).click();
  await card.getByLabelText(/^Adresses à ne pas compter/).fill("203.0.113.7 2001:db8::/48");
  await card.getByRole("checkbox", { name: "Un relais se trouve devant ce point d'entrée" }).click();
  await expect.element(card.getByText("Cochez Cloudflare, ou donnez l'adresse du relais.")).toBeVisible();
  await card.getByRole("checkbox", { name: "Cloudflare" }).click();
  await expect
    .element(
      text(/vfctl set entrypoint web-in visits=on uncounted=203.0.113.7,2001:db8::\/48 relays=cloudflare$/),
    )
    .toBeVisible();
  await accessible();
  await button("Appliquer").click();
  await expect.element(text("web-in est à jour")).toBeVisible();
  expect(server.changes).toEqual([
    { visits: true, uncounted: ["203.0.113.7", "2001:db8::/48"], relays: ["cloudflare"], visitor_limit: 0 },
  ]);
});

test("keeps the visits for as long as the settings say", async () => {
  visit("/settings");
  const card = region("Visites");
  await card.getByRole("combobox", { name: "Conserver les visites pendant" }).click();
  await page.getByRole("option", { name: "6 mois", exact: true }).click();
  await expect.element(text("Les visites plus anciennes seront effacées à l'enregistrement.")).toBeVisible();
  await card.getByRole("combobox", { name: "Place maximale" }).click();
  await page.getByRole("option", { name: "1 Go", exact: true }).click();
  await card.getByRole("checkbox", { name: /^Indiquer le pays/ }).click();
  await expect
    .element(text("vfctl settings visits-history=6mo visits-limit=1G visits-places=off"))
    .toBeVisible();
  await button("Enregistrer").click();
  await expect.element(text("Les réglages sont enregistrés")).toBeVisible();
  expect(server.changes).toEqual([
    { alerts: {}, visits_months: 6, visits_limit: 1024 ** 3, visits_places: false },
  ]);
});

test("shows a maintenance page instead of the site, then opens it again", async () => {
  visit("/traffic/web-in");
  await (await fromMenu("Mettre en maintenance")).click();
  const dialog = page.getByRole("dialog");
  const message = dialog.getByLabelText(/^Message aux visiteurs/);
  await message.fill("x".repeat(501));
  await expect.element(dialog.getByText("500 caractères au plus.")).toBeVisible();
  await dialog.getByRole("button", { name: "Mettre en maintenance" }).click();
  expect(server.changes).toEqual([]);
  await message.fill("De retour à 18 h");
  await expect
    .element(dialog.getByText("vfctl set entrypoint web-in maintenance=on 'message=De retour à 18 h'"))
    .toBeVisible();
  await accessible();
  await dialog.getByRole("button", { name: "Mettre en maintenance" }).click();
  await expect.element(text("Ce site est en maintenance")).toBeVisible();
  await expect.element(text("De retour à 18 h")).toBeVisible();
  await expect.element(page.getByRole("main").getByText("En maintenance", { exact: true })).toBeVisible();
  await accessible();
  await button("Rouvrir le site").click();
  await expect.element(text("Ce site est en maintenance")).not.toBeInTheDocument();
  expect(server.changes).toEqual([
    { maintenance: true, message: "De retour à 18 h" },
    { maintenance: false },
  ]);
});

test("limits the requests of each visitor", async () => {
  visit("/traffic/web-in?view=configuration");
  const card = region("Visiteurs");
  await card.getByRole("checkbox", { name: /^Limiter les requêtes/ }).click();
  const limit = card.getByLabelText(/^Requêtes par minute/);
  await expect.element(limit).toHaveValue("600");
  await limit.fill("5");
  await expect.element(card.getByText("Entre 10 et 100 000.")).toBeVisible();
  await limit.fill("300");
  await expect.element(text(/vfctl set entrypoint web-in visitor-limit=300$/)).toBeVisible();
  await accessible();
  await button("Appliquer").click();
  await expect.element(text("web-in est à jour")).toBeVisible();
  expect(server.changes).toEqual([{ visits: false, uncounted: [], relays: [], visitor_limit: 300 }]);
  // What is in place stays in the command, without the replicas that there are not.
  await expect.element(text(/vfctl set entrypoint web-in visitor-limit=300$/)).toBeVisible();
});
