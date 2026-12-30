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

const dialog = () => page.getByRole("dialog");
const button = (name: string) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const field = (name: string) => dialog().getByLabelText(name, { exact: true });

test("adds a Discord channel, tests it, changes it and removes it", async () => {
  visit("/settings/notifications");
  await expect.element(page.getByText("Personne n'est prévenu")).toBeVisible();
  await button("Ajouter un canal").click();
  await field("Nom").fill("equipe");
  await field("Adresse du webhook").fill("https://example.org/x");
  await inside("Essayer et ajouter").click();
  await expect
    .element(dialog().getByText("Elle commence par https://discord.com/api/webhooks/"))
    .toBeVisible();
  await field("Adresse du webhook").fill("https://discord.com/api/webhooks/1/abc");
  await dialog().getByText("Choisir les sortes d'alertes").click();
  await dialog().getByText("Sauvegarde en échec").click();
  await expect
    .element(dialog().getByText("vfctl add channel equipe type=discord url-file=… alerts=backup language=fr"))
    .toBeVisible();
  await accessible();
  server.refusal = "nothing is kept: discord.com does not know this webhook (404 Not Found)";
  await inside("Essayer et ajouter").click();
  await expect.element(dialog().getByText("Le canal n'a pas été enregistré")).toBeVisible();
  server.refusal = "";
  await inside("Essayer et ajouter").click();
  await expect.element(page.getByText("1 sorte")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    type: "discord",
    url: "https://discord.com/api/webhooks/1/abc",
    language: "fr",
    kinds: ["backup"],
    only_new: false,
    paused: false,
  });
  await accessible();

  await button("Essayer en envoyant un message par equipe").click();
  await expect.element(page.getByText("Le message d'essai est parti par equipe")).toBeVisible();

  await button("Modifier le canal equipe").click();
  await dialog().getByText("En pause").click();
  await inside("Enregistrer").click();
  await expect.element(page.getByRole("cell", { name: "En pause" })).toBeVisible();
  expect(server.asked.at(-1)?.body).not.toHaveProperty("url");

  await button("Retirer le canal equipe").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Retirer" }).click();
  await expect.element(page.getByText("Personne n'est prévenu")).toBeVisible();
});

test("adds a mail server, and asks for the password again when it changes", async () => {
  server.channels = [
    {
      name: "mail",
      type: "email",
      target: "b@example.org",
      signed: false,
      kinds: [],
      only_new: false,
      paused: false,
      language: "fr",
      error: "the mail server smtp.example.org: refused",
      mail: {
        host: "smtp.example.org",
        port: 465,
        security: "tls",
        username: "me",
        from: "a@example.org",
        to: ["b@example.org"],
      },
    },
  ];
  visit("/settings/notifications");
  await expect.element(page.getByText("Les messages ne passent plus")).toBeVisible();
  await button("Modifier le canal mail").click();
  await field("Destinataires").fill("b@example.org, c@example.org");
  await accessible();
  await field("Serveur SMTP").fill("smtp.example.com");
  await inside("Enregistrer").click();
  await expect.element(dialog().getByText("Un compte demande un mot de passe.")).toBeVisible();
  await field("Serveur SMTP").fill("smtp.example.org");
  await inside("Enregistrer").click();
  // Not the dialog itself: the message that follows is one too, and stays for 5 seconds.
  await expect.element(inside("Enregistrer")).not.toBeInTheDocument();
  expect(server.asked.at(-1)?.body).toMatchObject({
    mail: { host: "smtp.example.org", port: 465, username: "me", to: ["b@example.org", "c@example.org"] },
  });
});

test("adds a topic of ntfy", async () => {
  visit("/settings/notifications");
  await button("Ajouter un canal").click();
  await field("Type").click();
  await page.getByRole("option", { name: "ntfy" }).click();
  await field("Nom").fill("telephone");
  await field("Adresse du sujet").fill("https://ntfy.sh");
  await inside("Essayer et ajouter").click();
  await expect
    .element(dialog().getByText("Indiquez l'adresse du sujet, comme https://ntfy.sh/mon-sujet"))
    .toBeVisible();
  await field("Adresse du sujet").fill("https://ntfy.sh/alertes");
  await dialog()
    .getByLabelText(/^Jeton/)
    .fill("tk_secret");
  await expect
    .element(dialog().getByText("vfctl add channel telephone type=ntfy url-file=… token-file=… language=fr"))
    .toBeVisible();
  await accessible();
  await inside("Essayer et ajouter").click();
  await expect.element(page.getByRole("cell", { name: /^ntfy/ })).toBeVisible();
  expect(server.asked.at(-1)?.body).toMatchObject({
    type: "ntfy",
    url: "https://ntfy.sh/alertes",
    secret: "tk_secret",
  });
});

test("adds a bot of Telegram, and keeps its token", async () => {
  visit("/settings/notifications");
  await button("Ajouter un canal").click();
  await field("Type").click();
  await page.getByRole("option", { name: "Telegram" }).click();
  await field("Nom").fill("robot");
  await inside("Essayer et ajouter").click();
  await expect.element(dialog().getByText("Il ressemble à 123456789:AAH…")).toBeVisible();
  await field("Jeton").fill("123456:abcdefghijkl");
  await field("Discussion").fill("-1001234");
  await accessible();
  await inside("Essayer et ajouter").click();
  await expect.element(page.getByRole("cell", { name: /^Telegram/ })).toBeVisible();
  expect(server.asked.at(-1)?.body).toMatchObject({
    type: "telegram",
    chat: "-1001234",
    secret: "123456:abcdefghijkl",
  });
  expect(server.asked.at(-1)?.body).not.toHaveProperty("url");

  // The token is kept when it is not given again.
  await button("Modifier le canal robot").click();
  await expect.element(field("Discussion")).toHaveValue("-1001234");
  await inside("Enregistrer").click();
  await expect.element(inside("Enregistrer")).not.toBeInTheDocument();
  expect(server.asked.at(-1)?.body).not.toHaveProperty("secret");
});

test("adds a webhook of Slack", async () => {
  visit("/settings/notifications");
  await button("Ajouter un canal").click();
  await field("Type").click();
  await page.getByRole("option", { name: "Slack" }).click();
  await field("Nom").fill("chantier");
  await field("Adresse du webhook").fill("https://hooks.slack.com/services/T0/B0/x");
  await inside("Essayer et ajouter").click();
  await expect.element(page.getByRole("cell", { name: /^Slack/ })).toBeVisible();
});

test("turns the sign of life on, shows a refusal, and turns it off", async () => {
  visit("/settings/notifications");
  await button("Allumer").click();
  await inside("Essayer et enregistrer").click();
  await expect.element(dialog().getByText("Indiquez une adresse en https:// ou http://")).toBeVisible();
  await field("Adresse à appeler").fill("https://hc.example.org/ping/abc");
  await expect
    .element(dialog().getByText("vfctl settings heartbeat-file=… heartbeat-every=5m"))
    .toBeVisible();
  await accessible();
  await inside("Essayer et enregistrer").click();
  await expect.element(page.getByText("Appel de hc.example.org toutes les 5 min")).toBeVisible();
  expect(server.changes.at(-1)).toEqual({
    heartbeat: { url: "https://hc.example.org/ping/abc", every_minutes: 5 },
  });
  server.settings.heartbeat = {
    host: "hc.example.org",
    every_minutes: 5,
    error: "hc.example.org refuses the call (404 Not Found)",
    failing_since: new Date().toISOString(),
  };
  await button("Modifier le signal").click();
  await inside("Essayer et enregistrer").click();
  await expect.element(page.getByText("hc.example.org refuses the call (404 Not Found)")).toBeVisible();
  expect(server.changes.at(-1)).toEqual({ heartbeat: { every_minutes: 5 } });
  await accessible();
  await button("Éteindre").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Éteindre" }).click();
  await expect.element(button("Allumer")).toBeVisible();
});
