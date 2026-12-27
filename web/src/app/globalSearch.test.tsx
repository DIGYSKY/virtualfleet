import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { isMac } from "@/lib/usKeyboard";
import { accessible } from "@/test/accessible";
import { startServer } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;
let router: ReturnType<typeof newRouter>;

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
  router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root.render(<App router={router} client={newQueryClient()} />);
}

const dialog = () => page.getByRole("dialog", { name: "Rechercher dans VirtualFleet" });
const field = () => dialog().getByRole("combobox");
const option = (name: string | RegExp) => dialog().getByRole("option", { name });
const heading = () => page.getByRole("heading", { level: 1 });
const shortcut = isMac() ? "{Meta>}k{/Meta}" : "{Control>}k{/Control}";

test("opens with the keyboard, and goes where Enter says", async () => {
  visit("/");
  await expect.element(heading()).toBeVisible();
  await userEvent.keyboard(shortcut);
  await expect.element(field()).toHaveFocus();
  await expect.element(option("Créer une VM")).toBeVisible();
  await expect.element(option("Sauvegardes")).toBeVisible();
  await accessible();
  await userEvent.keyboard("domo");
  await expect.element(option(/domotique VM, maison/)).toHaveAttribute("data-highlighted");
  await accessible();
  await userEvent.keyboard("{Enter}");
  await expect.element(dialog()).not.toBeInTheDocument();
  await expect.element(heading()).toHaveTextContent("domotique");
  await expect.element(page.getByRole("main")).toHaveFocus();
});

test("finds a network, a volume and a page", async () => {
  visit("/");
  for (const [text, name, address] of [
    ["labo", /^labo/, "/networks?q=labo"],
    ["reseaux", /^Réseaux/, "/networks"],
    ["catal", /^Catalogue/, "/catalog"],
    ["172.17.0.2", /web Conteneur/, "/instances/web"],
  ] as const) {
    await page.getByRole("button", { name: "Rechercher", exact: true }).click();
    await field().fill(text);
    await option(name).first().click();
    await expect.poll(() => router.state.location.href).toBe(address);
    await expect.element(dialog()).not.toBeInTheDocument();
  }
  await userEvent.keyboard(shortcut);
  await field().fill("nulle part");
  await expect.element(dialog().getByText("Rien ne correspond.")).toBeVisible();
  await accessible();
  await userEvent.keyboard("{Escape}");
  await expect.element(dialog()).not.toBeInTheDocument();
});

test("runs an action, with the same question as elsewhere", async () => {
  visit("/");
  await page.getByRole("button", { name: "Rechercher", exact: true }).click();
  await field().fill("creer cont");
  await userEvent.keyboard("{Enter}");
  const create = page.getByRole("dialog", { name: "Créer un conteneur" });
  await expect.element(create).toBeVisible();
  // One window at a time.
  await userEvent.keyboard(shortcut);
  await expect.element(dialog()).not.toBeInTheDocument();
  await expect.poll(() => create.element().contains(document.activeElement)).toBe(true);
  await userEvent.keyboard("{Escape}");
  await expect.element(create).not.toBeInTheDocument();

  await userEvent.keyboard(shortcut);
  await field().fill("demarrer tableur");
  await userEvent.keyboard("{Enter}");
  await expect.poll(() => server.instances.find((i) => i.name === "tableur")?.state).toBe("running");
});

test("only offers what the role allows, and fits a phone", async () => {
  server.role = "viewer";
  await page.viewport(375, 812);
  visit("/");
  await page.getByRole("button", { name: "Rechercher", exact: true }).click();
  await expect.element(option("Instances")).toBeVisible();
  await expect.element(option("Créer une VM")).not.toBeInTheDocument();
  await field().fill("web");
  await expect.element(option(/^Journaux de web/)).toBeVisible();
  await expect.element(option(/^Redémarrer web/)).not.toBeInTheDocument();
  await expect.element(option(/^Console de web/)).not.toBeInTheDocument();
  await accessible();
  await field().fill("jetons");
  await expect.element(dialog().getByText("Rien ne correspond.")).toBeVisible();
});

test("leaves its keys to a terminal", async () => {
  visit("/");
  await expect.element(heading()).toBeVisible();
  const terminal = document.createElement("div");
  terminal.className = "xterm";
  const input = terminal.appendChild(document.createElement("textarea"));
  document.body.append(terminal);
  input.focus();
  // There, Ctrl K erases the end of the line. Cmd K means nothing to a shell.
  await userEvent.keyboard("{Control>}k{/Control}");
  await expect.element(dialog()).not.toBeInTheDocument();
  terminal.remove();
});
