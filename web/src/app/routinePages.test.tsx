import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { fromMenu } from "@/test/menu";
import { routine, startServer } from "@/test/server";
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

const at = "2026-12-23T12:00:00Z";
const dialog = () => page.getByRole("dialog");
const button = (name: string) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const field = (name: string) => dialog().getByRole("textbox", { name: new RegExp(`^${name}`) });
const box = (name: string) => dialog().getByRole("checkbox", { name, exact: true });

test("writes a routine, runs it, reads its log, then deletes it", async () => {
  visit("/routines");
  await expect.element(page.getByText("Aucune routine")).toBeVisible();
  await button("Créer une routine").click();
  await inside("Enregistrer la routine").click();
  await expect.element(field("Nom")).toHaveFocus();
  await field("Nom").fill("menage");
  await field("Texte du script").fill("# vf-secret TOKEN: Jeton du site\nvfctl list");
  await dialog().getByLabelText("Jeton du site").fill("hunter2");
  await dialog().getByRole("combobox", { name: "Droits sur VirtualFleet" }).click();
  await page.getByRole("option", { name: "Opérateur" }).click();
  await expect.element(dialog().getByText(/Il ne peut ni créer, ni supprimer/)).toBeVisible();
  await box("Une alerte s'ouvre").click();
  await box("Arrêt imprévu").click();
  await expect.element(dialog().getByText("Routine en échec")).not.toBeInTheDocument();
  await field("Seulement pour").fill("web");
  await expect
    .element(
      dialog().getByText(
        "vfctl add routine menage file=… role=operator at=03:00 on=alert-opened only=web alerts=stopped value-file.TOKEN=TOKEN_FILE",
      ),
    )
    .toBeVisible();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/routine-dialog.png" });
  server.refusal = "the script asks for TOKEN twice";
  await inside("Enregistrer la routine").click();
  await expect.element(dialog().getByText("La routine n'a pas été enregistrée")).toBeVisible();
  server.refusal = "";
  await inside("Enregistrer la routine").click();
  await expect.element(page.getByRole("heading", { name: "menage" })).toBeVisible();
  expect(server.asked.at(-1)).toMatchObject({
    path: "/routines/menage",
    body: { role: "operator", events: ["alert_opened"], alerts: ["stopped"], values: { TOKEN: "hunter2" } },
  });
  await expect.element(page.getByText("Cette routine n'a encore jamais été lancée")).toBeVisible();

  await button("Lancer la routine menage").click();
  await expect.element(page.getByText("À la demande de lea")).toBeVisible();
  await expect.element(button("Lancer la routine menage")).toBeDisabled();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/routine-page.png" });
  await button("Journal de l'exécution 1").click();
  await expect.poll(() => server.streams()).toContain("/api/v1/routines/menage/executions/1/log?follow=true");
  server.log({ text: "bonjour" });
  await expect.element(dialog().getByText("bonjour")).toBeVisible();
  await accessible();
  await inside("Fermer").click();
  await button("Annuler l'exécution 1").click();
  await expect.element(page.getByText("Annulée")).toBeVisible();

  await (await fromMenu("Supprimer")).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("Aucune routine")).toBeVisible();
});

test("lists the routines, and changes one that ran in an instance", async () => {
  server.routines = [
    routine({
      name: "rappel",
      description: "Vide le cache",
      text: "# vf-secret TOKEN: Jeton\necho",
      inputs: [{ name: "TOKEN", required: true, secret: true }],
      instance: "web",
      image: undefined,
      schedule: { time: "04:30", days: ["saturday", "sunday"] },
      next_run_at: at,
    }),
    routine({ name: "perdue", text: "echo", gone: true, image: undefined, paused: true }),
  ];
  server.executions = {
    rappel: [{ number: 7, cause: "schedule", status: "missed", created_at: at }],
  };
  visit("/routines");
  await expect.element(page.getByText("À 04:30 (sam, dim)")).toBeVisible();
  await expect.element(page.getByText("Une instance supprimée")).toBeVisible();
  await expect.element(page.getByText("Manquée")).toBeVisible();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/routines.png" });

  await button("Modifier la routine rappel").click();
  await expect.element(dialog().getByText("Laissez vide pour garder la valeur actuelle.")).toBeVisible();
  await box("À heure fixe").click();
  await inside("Enregistrer la routine").click();
  await expect.element(page.getByText("Seulement à la demande").first()).toBeVisible();
  expect(server.asked.at(-1)?.body).toMatchObject({ instance: "web", values: {} });
  expect(server.asked.at(-1)?.body).not.toHaveProperty("schedule");

  await page.getByRole("main").getByRole("link", { name: "rappel" }).click();
  await expect.element(page.getByText("VirtualFleet était arrêté à cette heure.")).toBeVisible();
  await expect.element(button("Journal de l'exécution 7")).toBeDisabled();
});

test("an operator runs a routine but does not write one", async () => {
  server.role = "operator";
  server.routines = [routine({ name: "menage" })];
  visit("/routines");
  await expect.element(button("Lancer la routine menage")).toBeEnabled();
  await expect.element(button("Créer une routine")).toHaveAccessibleDescription(/Il faut le rôle Admin/);
  await expect
    .element(button("Modifier la routine menage"))
    .toHaveAccessibleDescription(/Il faut le rôle Admin/);
  await page.getByRole("main").getByRole("link", { name: "menage" }).click();
  await expect.element(page.getByRole("heading", { name: "Historique" })).toBeVisible();
  await expect.element(page.getByRole("heading", { name: "Script" })).not.toBeInTheDocument();
});

test("a routine that failed raises an alert that leads to it", async () => {
  server.routines = [routine({ name: "menage" })];
  server.executions = {
    menage: [
      {
        number: 1,
        cause: "event",
        event: "backup_failed",
        about: "web",
        status: "failed",
        error: "it ended with code 3",
        created_at: at,
        started_at: at,
        finished_at: "2026-12-23T12:01:05Z",
      },
    ],
  };
  server.alerts = [
    { id: "r1", kind: "routine", since: at, routine: "menage", execution: 1, error: "it ended with code 3" },
  ];
  visit("/alerts");
  await page.getByRole("link", { name: /^Voir la routine/ }).click();
  await expect.element(page.getByText("Une sauvegarde échoue : web")).toBeVisible();
  await expect.element(page.getByText("it ended with code 3")).toBeVisible();
  await expect.element(page.getByText("1 min 05")).toBeVisible();
});

test("a page that no longer exists says so", async () => {
  visit("/routines/fantome");
  await expect.element(page.getByText(/n'existe/).first()).toBeVisible();
});
