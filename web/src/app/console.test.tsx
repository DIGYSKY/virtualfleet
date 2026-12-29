import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { FakeConsole, serveScreen, startServer } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

let server: ReturnType<typeof startServer>;
let root: Root;

beforeEach(() => {
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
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
  root = createRoot(container);
  const router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root.render(<App router={router} client={newQueryClient()} />);
}

const button = (name: string) => page.getByRole("button", { name, exact: true });
const change = (name: string, over: Partial<(typeof server.instances)[number]>) =>
  Object.assign(server.instances.find((i) => i.name === name) ?? {}, over);

/** The console that the page has opened last. */
async function opened(count = 1) {
  await expect.poll(() => FakeConsole.all.length, { timeout: 5000 }).toBe(count);
  await expect.element(page.getByText("Connectée", { exact: true })).toBeVisible();
  return FakeConsole.all[count - 1] as FakeConsole;
}

test("opens a terminal in a container", async () => {
  visit("/instances/web?view=console");
  const shell = await opened();
  const url = new URL(shell.url);
  expect(url.pathname).toBe("/api/v1/instances/web/console");
  expect(url.searchParams.get("mode")).toBe("shell");
  expect(Number(url.searchParams.get("columns"))).toBeGreaterThan(80);
  expect(shell.protocol).toBe("virtualfleet.console.v1");

  shell.show("\u001b[38;2;255;120;0mbonjour\u001b[0m $ ");
  await expect.element(page.getByText("bonjour").first()).toBeInTheDocument();
  const coloured = [...document.querySelectorAll<HTMLElement>(".xterm-rows span")];
  expect(coloured.find((s) => s.textContent === "bonjour")?.style.color).toBe("rgb(255, 120, 0)");
  // It has the keyboard as soon as it is there.
  await userEvent.keyboard("ls{Enter}{Tab}");
  expect(shell.typed).toBe("ls\r\t");
  await accessible();

  await userEvent.keyboard("{Control>}{Alt>}{Shift>}{/Shift}{/Alt}{/Control}");
  await expect.element(button("Fermer la session")).toHaveFocus();
  expect(shell.typed).toBe("ls\r\t");

  await page.viewport(1000, 700);
  await expect.poll(() => shell.messages.at(-1)?.type).toBe("resize");
});

test("chooses the program and the account of a terminal", async () => {
  visit("/instances/web?view=console");
  const first = await opened();
  await page.getByRole("combobox", { name: "Compte" }).click();
  await page.getByRole("option", { name: "root" }).click();
  const second = await opened(2);
  expect(first.readyState).toBe(3);
  expect(new URL(second.url).searchParams.get("user")).toBe("root");
});

test("pastes a text in a terminal", async () => {
  visit("/instances/web?view=console");
  const shell = await opened();
  await button("Coller du texte").click();
  await page.getByLabelText("Texte à taper dans la console").fill("echo é\nls");
  await accessible();
  await button("Envoyer").click();
  await expect.poll(() => shell.typed).toBe("echo é\rls");
  await expect.element(page.getByLabelText("Texte à taper dans la console")).not.toBeInTheDocument();
});

test("closes and reopens a session", async () => {
  visit("/instances/web?view=console");
  const shell = await opened();
  await button("Fermer la session").click();
  await expect.element(page.getByText("Session fermée")).toBeVisible();
  await expect.element(page.getByText("web continue de tourner.")).toBeVisible();
  expect(shell.readyState).toBe(3);
  await accessible();
  await button("Rouvrir").click();
  await opened(2);
  await expect.element(page.getByRole("textbox", { name: "Terminal dans web" })).toHaveFocus();
});

test("says why a console has ended", async () => {
  visit("/instances/domotique?view=console");
  await button("Console série").click();
  await expect.poll(() => FakeConsole.all.at(-1)?.url).toContain("mode=serial");
  const ends: [number, string, string][] = [
    [4003, "it was opened elsewhere", "La console série a été ouverte ailleurs"],
    [4002, "nobody used it for too long", "Session fermée faute d'activité"],
    [4000, "invalid_request: this VM has no screen", "La console ne s'ouvre pas"],
    [1006, "", "La connexion est perdue"],
    [1000, "the console ended", "La session est terminée"],
  ];
  for (const [code, reason, says] of ends) {
    const count = FakeConsole.all.length;
    await opened(count);
    FakeConsole.all[count - 1]?.end(code, reason);
    await expect.element(page.getByText(says)).toBeVisible();
    if (code === 4000) await expect.element(page.getByText(/this VM has no screen/)).toBeVisible();
    await button("Rouvrir la console").click();
    await opened(count + 1);
  }
});

test("warns before it closes an unused console", async () => {
  visit("/instances/web?view=console");
  const shell = await opened();
  shell.idle(60);
  const warning = page.getByText("Personne n'utilise cette console : elle se ferme dans une minute");
  await expect.element(warning).toBeVisible();
  await accessible();
  await button("Rester connecté").click();
  await expect.element(warning).not.toBeInTheDocument();
  expect(shell.messages.at(-1)).toEqual({ type: "active" });
});

test("sets how long a console may stay unused", async () => {
  visit("/settings");
  const field = page.getByLabelText("Fermer une console inutilisée après");
  await expect.element(field).toHaveValue("30");
  await field.fill("0");
  await expect.element(button("Enregistrer")).toBeDisabled();
  await field.fill("45");
  await expect.element(page.getByText("vfctl settings console-idle=45m")).toBeVisible();
  await accessible();
  await button("Enregistrer").click();
  await expect.poll(() => server.changes).toEqual([{ alerts: {}, console_idle_minutes: 45 }]);
});

test("shows the screen of a VM, and types on its American keyboard", async () => {
  visit("/instances/domotique?view=console");
  const vm = await opened();
  expect(new URL(vm.url).searchParams.get("mode")).toBe("screen");
  const keys = serveScreen(vm);
  const screen = page.getByRole("application", { name: "Écran de domotique" });
  await expect.element(screen).toHaveFocus();
  await expect.poll(() => vm.sent.length).toBeGreaterThan(4);
  await accessible();

  // The key at the place of the American Q, on a French keyboard.
  const press = (key: string, code: string) =>
    screen.element().dispatchEvent(new KeyboardEvent("keydown", { key, code, bubbles: true }));
  press("a", "KeyQ");
  await expect.poll(() => keys).toEqual(["+30", "-30"]);
  press("é", "Digit2");
  await expect.element(page.getByText(/Un clavier américain n'a pas ce caractère/)).toBeVisible();
  press("&", "Digit1");
  await expect.poll(() => keys.slice(2)).toEqual(["+42", "+8", "-8", "-42"]);
  await expect.element(page.getByText(/Un clavier américain n'a pas ce caractère/)).not.toBeInTheDocument();
  expect(vm.messages).toEqual([{ type: "active" }]);

  keys.length = 0;
  await button("Ctrl + Alt + Suppr").click();
  await expect.poll(() => keys.length).toBe(6);

  await page.getByRole("combobox", { name: "Clavier de la VM" }).click();
  await page.getByRole("option", { name: "Le même que le mien" }).click();
  keys.length = 0;
  press("a", "KeyQ");
  await expect.poll(() => keys).toEqual(["+16"]);
  expect(localStorage.getItem("virtualfleet.keyboard")).toBe("same");
});

test("pastes on a screen what its keyboard can type", async () => {
  visit("/instances/domotique?view=console");
  const keys = serveScreen(await opened());
  await expect.element(page.getByRole("application")).toHaveFocus();
  await button("Coller du texte").click();
  await page.getByLabelText("Texte à taper dans la console").fill("ABé");
  await button("Envoyer").click();
  await expect.element(page.getByText("Un clavier américain ne peut pas taper : é")).toBeVisible();
  expect(keys).toEqual(["+42", "+30", "-30", "+48", "-48", "-42"]);
});

test("gives the keyboard to the serial console, and says how to start", async () => {
  visit("/instances/domotique?view=console");
  await opened();
  await button("Console série").click();
  const serial = await opened(2);
  await expect.element(page.getByRole("textbox", { name: /série de domotique/ })).toHaveFocus();
  const quiet = page.getByText(/Rien à afficher pour l'instant/);
  await expect.element(quiet).toBeVisible();
  await accessible();
  await userEvent.keyboard("{Enter}");
  expect(serial.typed).toBe("\r");
  serial.show("domotique login: ");
  await expect.element(quiet).not.toBeInTheDocument();
});

test("says why the screen of an older VM may stay black", async () => {
  const settings = server.instances.find((i) => i.name === "domotique")?.settings;
  change("domotique", { settings: { ...settings, firmware: "uefi", video: undefined } as typeof settings });
  visit("/instances/domotique?view=console");
  await opened();
  await expect.element(page.getByText(/Écran noir \?/)).toBeVisible();
  await button("Console série").click();
  await opened(2);
  await expect.element(page.getByText(/Écran noir \?/)).not.toBeInTheDocument();
  root.unmount();
  document.body.innerHTML = "";

  change("domotique", { settings: { ...settings, firmware: "uefi", video: "virtio" } as typeof settings });
  visit("/instances/domotique?view=console");
  await opened(3);
  await expect.element(page.getByText(/Écran noir \?/)).not.toBeInTheDocument();
});

test("explains when there is no console", async () => {
  change("domotique", { consoles: ["serial"], password_login: false });
  visit("/instances/domotique?view=console");
  await opened();
  await expect.element(page.getByText(/créée sans écran/)).toBeVisible();
  await expect.element(page.getByText(/que par SSH/)).toBeVisible();
  root.unmount();

  visit("/instances/tableur?view=console");
  await expect.element(page.getByText("tableur n'est pas en marche")).toBeVisible();
  await button("Démarrer").first().click();
  await expect.poll(() => server.requests).toContain("POST /instances/tableur/start?type=ctr");
  root.unmount();

  visit("/instances/media?type=ctr&view=console");
  await expect.element(page.getByText(/une instance qu'il n'a pas créée/)).toBeVisible();
  await expect.element(page.getByText("docker exec -it media sh")).toBeVisible();
  await accessible();
  expect(FakeConsole.all.length).toBe(1);
});

test("gives the commands to connect to an instance", async () => {
  visit("/instances/domotique");
  const card = page.getByRole("region", { name: "Se connecter" });
  await expect.element(card.getByText("ssh debian@192.168.122.65", { exact: true })).toBeVisible();
  // Through a tunnel, nobody knows how this computer reaches the node: its name alone would not do.
  await expect.element(card.getByText(/passe par un tunnel/)).toBeVisible();
  await expect.element(card.getByText(/ssh -J/)).not.toBeInTheDocument();
  const way = card.getByRole("textbox", { name: "Le nœud, vu de votre poste" });
  await expect.element(way).toHaveAttribute("placeholder", "compte@192.168.1.10");
  await way.fill("léa@relais 192.168.1.10");
  await expect.element(card.getByText(/séparés par des virgules, sans espace/)).toBeVisible();
  await way.fill("ssh lea@relais,lea@192.168.1.10");
  await expect
    .element(card.getByText("ssh -J lea@relais,lea@192.168.1.10 debian@192.168.122.65"))
    .toBeVisible();
  await expect.element(card.getByText("vfctl console domotique")).toBeVisible();
  await accessible();
  root.unmount();

  change("domotique", { user: undefined });
  visit("/instances/domotique");
  await expect.element(card.getByText("ssh -J lea@relais,lea@192.168.1.10 192.168.122.65")).toBeVisible();
  await expect.element(card.getByText("ssh 192.168.122.65", { exact: true })).toBeVisible();
  await expect.element(card.getByText(/par exemple admin@192.168.122.65/)).toBeVisible();
  root.unmount();

  change("domotique", { addresses: [], state: "stopped" });
  visit("/instances/domotique");
  await expect.element(card.getByText(/quand la VM a une adresse/)).toBeVisible();
  root.unmount();

  visit("/instances/web");
  await expect.element(card.getByText("docker exec -it web sh")).toBeVisible();
});

test("reaches a VM of the local network without the node", async () => {
  const lan = { ...server.networks[0], engine: "libvirt", name: "maison", kind: "bridge" };
  server.networks.push(lan as (typeof server.networks)[number]);
  change("domotique", {
    addresses: ["192.168.1.65"],
    networks: [{ name: "maison", address: "192.168.1.65" }],
  });
  visit("/instances/domotique");
  const card = page.getByRole("region", { name: "Se connecter" });
  await expect.element(card.getByText("Depuis le réseau local")).toBeVisible();
  await expect.element(card.getByText("ssh debian@192.168.1.65", { exact: true })).toBeVisible();
});

test("shows the address that a VM of the local network gets after its start", async () => {
  const lan = {
    ...server.networks[0],
    engine: "libvirt",
    name: "maison",
    kind: "bridge",
    interface: "enp3s0",
  };
  server.networks.push(lan as (typeof server.networks)[number]);
  const mac = "52:54:00:00:00:01";
  change("domotique", { addresses: [], networks: [{ name: "maison", mac }] });
  visit("/instances/domotique");
  const card = page.getByRole("region", { name: "Se connecter" });
  await expect.element(card.getByText(/quand la VM a une adresse/)).toBeVisible();

  // Its guest agent gives it later, and no event says so.
  change("domotique", { networks: [{ name: "maison", mac, address: "192.168.1.29, 2001:db8::29" }] });
  await expect
    .element(card.getByText("ssh debian@192.168.1.29", { exact: true }), { timeout: 7000 })
    .toBeVisible();
  await expect.element(page.getByText("2001:db8::29")).toBeVisible();
  // The node does not reach it: going through it would fail.
  await expect.element(card.getByText(/le nœud lui-même ne peut pas la joindre/)).toBeVisible();
  await expect.element(card.getByRole("textbox")).not.toBeInTheDocument();
  await accessible();
  root.unmount();

  // A VM may lie.
  change("domotique", { networks: [{ name: "maison", mac, address: "$(reboot)" }] });
  visit("/instances/domotique");
  await expect.element(card.getByText("ssh 'debian@$(reboot)'", { exact: true })).toBeVisible();
});

test("gives a password to a VM that has none", async () => {
  change("domotique", { password_login: false, guest_agent: "ready" });
  visit("/instances/domotique?view=console");
  await opened();
  await button("Définir un mot de passe").click();
  const dialog = page.getByRole("dialog", { name: "Mot de passe de domotique" });
  const field = dialog.getByLabelText("Nouveau mot de passe de debian");
  await field.fill("court");
  await dialog.getByRole("button", { name: "Définir un mot de passe" }).click();
  await expect.element(dialog.getByText(/Entre 8 et 72 caractères/)).toBeVisible();
  await expect.element(dialog.getByText("Ce mot de passe n'ouvre pas SSH")).toBeVisible();
  await expect.element(dialog.getByText(/continue d'y demander une clé/)).toBeVisible();
  await accessible();
  await field.fill("assez long pour lui");
  await dialog.getByRole("button", { name: "Définir un mot de passe" }).click();
  await expect.element(dialog).not.toBeInTheDocument();
  await expect.poll(() => server.requests).toContain("PATCH /instances/domotique");
  root.unmount();

  change("domotique", { password_login: false, guest_agent: "silent" });
  visit("/instances/domotique?view=console");
  await button("Définir un mot de passe").click();
  await expect.element(page.getByText(/L'agent invité ne répond pas/)).toBeVisible();
});

test("leads from the password of a VM to its SSH keys, in English too", async () => {
  localStorage.setItem("virtualfleet.locale", "en");
  change("domotique", { password_login: false, guest_agent: "ready" });
  visit("/instances/domotique?view=console");
  await button("Set a password").click();
  const dialog = page.getByRole("dialog");
  await expect.element(dialog.getByText("This password does not open SSH")).toBeVisible();
  await dialog.getByRole("button", { name: "Add an SSH key (Change)" }).click();
  await expect.element(page.getByRole("textbox", { name: "Public SSH keys" })).toBeInTheDocument();
});
