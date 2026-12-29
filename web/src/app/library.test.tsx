import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import type { Script } from "@/api/client";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { create } from "@/test/menu";
import { instance, startServer } from "@/test/server";
import { App, newRouter } from "./App";
import { newDraft, toCommand, toRequest } from "./draft";
import { inputsOf, templates } from "./library";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root | undefined;

beforeEach(async () => {
  await page.viewport(1280, 1000);
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
});
afterEach(() => {
  root?.unmount();
  root = undefined;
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
const docker: Script = {
  name: "docker",
  description: "Installe Docker",
  text: "echo",
  changed_at: at,
  inputs: [],
};
const site: Script = {
  name: "site",
  text: "echo",
  changed_at: at,
  inputs: [
    { name: "DOMAIN", description: "Domaine du site", required: true, secret: false },
    { name: "PORT", description: "Port d'écoute", default: "80", required: false, secret: false },
    { name: "TOKEN", description: "Jeton d'accès", required: true, secret: true },
  ],
};

const dialog = () => page.getByRole("dialog");
const button = (name: string) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const field = (name: string) => dialog().getByRole("textbox", { name: new RegExp(`^${name}`) });

test("two scripts that ask for the same value share it", () => {
  const other = { inputs: [{ name: "PORT", required: true, secret: false }] };
  expect(inputsOf([site, other]).map((i) => [i.name, i.required, i.default])).toEqual([
    ["DOMAIN", true, undefined],
    ["PORT", true, "80"],
    ["TOKEN", true, undefined],
  ]);
});

test("the command never shows a secret, and forgets the values that nobody asks for", () => {
  const draft = {
    ...newDraft("vm"),
    name: "web",
    scripts: [docker, site],
    values: { DOMAIN: "a.fr", TOKEN: "hunter2", OLD: "x" },
  };
  expect(toRequest(draft)).toMatchObject({
    scripts: ["docker", "site"],
    values: { DOMAIN: "a.fr", TOKEN: "hunter2" },
  });
  expect(toRequest(draft).values).not.toHaveProperty("OLD");
  const command = toCommand(toRequest(draft), draft.scripts);
  expect(command).toContain("script=docker script=site value.DOMAIN=a.fr value-file.TOKEN=TOKEN_FILE");
  expect(toRequest({ ...draft, settings: { source: "iso" } })).not.toHaveProperty("scripts");
});

test("the templates only ask for values that a script may ask for", () => {
  for (const locale of ["fr", "en"] as const)
    for (const { name, text } of Object.values(templates(locale))) {
      expect(name).toMatch(/^[a-z][a-z0-9-]*[a-z0-9]$/);
      expect(text.startsWith("#!/bin/sh\n")).toBe(true);
      for (const [, asked] of text.matchAll(/^# VirtualFleet-(?:input|secret) (.*)$/gm))
        expect(asked).toMatch(/^[A-Z_]+(=\S*)?: \S/);
    }
});

test("adds a script from a template, edits it, then deletes it", async () => {
  visit("/settings/scripts");
  await expect.element(page.getByText("Aucun script enregistré")).toBeVisible();
  await button("Ajouter un script").click();
  await inside("Enregistrer le script").click();
  await expect.element(field("Nom")).toHaveFocus();
  await dialog().getByRole("combobox", { name: "Partir d'un modèle" }).click();
  await page.getByRole("option", { name: "Installer Docker" }).click();
  await expect.element(field("Nom")).toHaveValue("docker");
  await expect
    .element(dialog().getByText("vfctl add script docker file=… 'about=Installer Docker'"))
    .toBeVisible();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/script-dialog.png" });
  await field("Texte du script").fill("echo bonjour");
  await expect.element(dialog().getByRole("combobox", { name: "Partir d'un modèle" })).toBeDisabled();
  await inside("Enregistrer le script").click();
  await expect.element(page.getByText("Le script docker est enregistré")).toBeVisible();
  expect(server.scripts).toMatchObject([
    { name: "docker", text: "echo bonjour", description: "Installer Docker" },
  ]);

  await button("Modifier le script docker").click();
  await expect.element(field("Texte du script")).toHaveValue("echo bonjour");
  server.refusal = "the script asks for PORT twice";
  await inside("Enregistrer le script").click();
  await expect.element(dialog().getByText("Le script n'a pas été enregistré")).toBeVisible();
  server.refusal = "";
  await inside("Annuler").click();
  await accessible();
  await button("Supprimer le script docker").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("Aucun script enregistré")).toBeVisible();
});

test("an operator does not see the scripts", async () => {
  server.role = "operator";
  visit("/settings/scripts");
  await expect.element(page.getByText(/administrateur/).first()).toBeVisible();
  expect(server.requests).not.toContain("GET /scripts");
});

test("a new VM runs the chosen scripts, in the chosen order", async () => {
  server.scripts = [docker, site];
  visit("/instances");
  await create("Machine virtuelle");
  await dialog().getByRole("textbox", { name: "Nom", exact: true }).fill("neuve");
  await dialog().getByRole("checkbox", { name: "docker" }).click();
  await dialog().getByRole("checkbox", { name: "site" }).click();
  await inside("Exécuter site plus tôt").click();
  await expect.element(inside("Exécuter site plus tard")).toHaveFocus();
  await inside("Créer la VM").click();
  await expect.element(field("Domaine du site")).toHaveFocus();
  await expect.element(dialog().getByText("Cette valeur est obligatoire.").first()).toBeVisible();
  await field("Domaine du site").fill("a.fr");
  await dialog().getByLabelText("Jeton d'accès").fill("hunter2");
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/script-choice.png" });
  await expect.element(dialog().getByText(/value-file.TOKEN=TOKEN_FILE/)).toBeVisible();
  await expect.element(dialog().getByText(/hunter2/)).not.toBeInTheDocument();
  await inside("Créer la VM").click();
  await expect.element(page.getByRole("heading", { name: "neuve" })).toBeVisible();
  expect(server.created.at(-1)).toMatchObject({
    scripts: ["site", "docker"],
    values: { DOMAIN: "a.fr", TOKEN: "hunter2" },
  });
});

test("a VM shows its scripts, their log, and runs again the one that failed", async () => {
  server.instances.push(
    instance({
      name: "neuve",
      type: "vm",
      scripts: [
        { number: 1, script: "docker", status: "succeeded", started_at: at, finished_at: at },
        { number: 2, script: "site", status: "failed", error: "it ended with code 3", started_at: at },
        { number: 3, script: "fin", status: "skipped" },
      ],
      events: [{ time: at, kind: "instance", action: "script site failed", instance: "neuve", type: "vm" }],
    }),
  );
  server.alerts = [{ id: "s1", kind: "script", since: at, instance: "neuve", type: "vm", script: "site" }];
  visit("/instances/neuve");
  await expect.element(page.getByText("Le script site a échoué").first()).toBeVisible();
  await expect.element(page.getByText("Script site : en échec")).toBeVisible();
  await expect.element(button("Journal du script fin")).toBeDisabled();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/script-page.png" });
  await button("Journal du script site").click();
  await expect.poll(() => server.streams()).toContain("/api/v1/instances/neuve/scripts/2/log?follow=true");
  server.log({ text: "pas de réseau" });
  await expect.element(dialog().getByText("pas de réseau")).toBeVisible();
  await accessible();
  await inside("Fermer").click();
  await button("Relancer").click();
  await expect.element(page.getByText("Les scripts reprennent là où ils se sont arrêtés")).toBeVisible();
  await expect.element(page.getByText("En attente").first()).toBeVisible();
  await expect.element(button("Relancer")).not.toBeInTheDocument();
});
