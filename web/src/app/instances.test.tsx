import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { create, fromMenu } from "@/test/menu";
import { startServer } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

const GiB = 1024 ** 3;
let server: ReturnType<typeof startServer>;
let root: Root;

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
  const router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root.render(<App router={router} client={newQueryClient()} />);
}

const dialog = () => page.getByRole("dialog");
const button = (name: string) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const known = (name: string) => server.instances.find((i) => i.name === name);
const change = (name: string, over: Partial<(typeof server.instances)[number]>) =>
  Object.assign(known(name) ?? {}, over);

test("creates a container with advanced settings", async () => {
  visit("/");
  await create("Conteneur");
  await dialog().getByRole("textbox", { name: "Nom", exact: true }).fill("blog");
  await dialog().getByRole("combobox", { name: "Image" }).fill("ghost:6");
  await userEvent.keyboard("{Tab}");
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await dialog().getByLabelText("Étiquettes").fill("site, public");
  await dialog().getByRole("checkbox", { name: "Mode privilégié" }).click();
  await expect.element(dialog().getByText("Ce conteneur pourra prendre le contrôle du nœud")).toBeVisible();
  await expect.element(dialog().getByText("2 réglages avancés modifiés")).toBeVisible();
  await accessible();
  await inside("Créer le conteneur").click();
  await expect
    .poll(() => server.created)
    .toEqual([expect.objectContaining({ name: "blog", tags: ["site", "public"], privileged: true })]);
});

test("creates a VM with advanced settings", async () => {
  visit("/");
  await create("Machine virtuelle");
  await dialog().getByRole("textbox", { name: "Nom", exact: true }).fill("labo");
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await accessible();
  await inside("Ajouter un disque").click();
  await dialog().getByRole("textbox", { name: "Taille", exact: true }).fill("beaucoup");
  await inside("Créer la VM").click();
  expect(server.created).toEqual([]);
  await dialog().getByRole("textbox", { name: "Taille", exact: true }).fill("5 Go");
  await inside("Créer la VM").click();
  await expect.poll(() => server.created[0]?.disks).toEqual([expect.objectContaining({ size: 5 * GiB })]);
});

test("warns that no firewall protects a VM on a card of the node", async () => {
  server.networks.push({
    engine: "libvirt",
    name: "maison",
    kind: "bridge",
    interface: "enp3s0",
    ownership: "managed",
    members: [],
  });
  visit("/");
  await create("Machine virtuelle");
  await dialog().getByRole("combobox", { name: "Réseau" }).click();
  await page.getByRole("option", { name: /maison/ }).click();
  await expect.element(dialog().getByText("Aucun pare-feu ne protège cette VM")).toBeVisible();
  await expect.element(dialog().getByText(/où VirtualFleet ne peut rien filtrer/)).toBeVisible();
});

test("opens ports in the firewall of a VM", async () => {
  visit("/");
  await create("Machine virtuelle");
  await dialog().getByRole("textbox", { name: "Nom", exact: true }).fill("dns");
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await dialog().getByLabelText("Adresse IPv6 fixe").fill("2001:db8::9/64");
  const ports = dialog().getByLabelText("Ports ouverts dans le pare-feu");
  await ports.fill("ssh");
  await inside("Créer la VM").click();
  await expect.element(ports).toHaveFocus();
  await ports.fill("22, 53/udp");
  await inside("Créer la VM").click();
  await expect.poll(() => server.created[0]).toMatchObject({ open: ["22", "53/udp"], ip6: "2001:db8::9/64" });
});

test("asks which ports to open where others reach the VM", async () => {
  server.networks.push({
    engine: "libvirt",
    name: "public",
    kind: "nat",
    ownership: "managed",
    subnets: ["10.84.2.0/24", "2001:db8:1::/64"],
    members: [],
  });
  visit("/");
  await create("Machine virtuelle");
  await dialog().getByRole("textbox", { name: "Nom", exact: true }).fill("dns");
  await expect.element(dialog().getByText(/son pare-feu ferme tout/)).not.toBeInTheDocument();
  await dialog().getByRole("combobox", { name: "Réseau" }).click();
  await page.getByRole("option", { name: /public/ }).click();
  await expect.element(dialog().getByText(/son pare-feu ferme tout/)).toBeVisible();
  await dialog().getByLabelText("Ports ouverts dans le pare-feu").fill("22");
  await accessible();
  await inside("Créer la VM").click();
  await expect.poll(() => server.created[0]).toMatchObject({ network: "public", open: ["22"] });
});

test("puts a new container where others reach it by name", async () => {
  const first = server.networks[0];
  if (first) server.networks.push({ ...first, name: "virtualfleet", default: false, ownership: "managed" });
  visit("/");
  await create("Conteneur");
  const network = dialog().getByRole("combobox", { name: "Réseau" });
  await expect.element(network).toHaveTextContent("Par défaut : les conteneurs s'y joignent par leur nom");
  await network.click();
  await expect.element(page.getByRole("option", { name: /labo/ })).toBeVisible();
  await expect.element(page.getByRole("option", { name: /^virtualfleet/ })).not.toBeInTheDocument();
});

test("puts a new container on several networks", async () => {
  visit("/");
  await create("Conteneur");
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await dialog().getByRole("textbox", { name: "Nom", exact: true }).fill("blog");
  await dialog().getByRole("combobox", { name: "Image" }).fill("ghost:6");
  await userEvent.keyboard("{Escape}");
  await inside("Relier à un autre réseau").click();
  await inside("Relier à un autre réseau").click();
  await expect.element(inside("Relier à un autre réseau")).not.toBeInTheDocument(); // both are taken
  await accessible();
  await inside("Retirer autre réseau 1").click();
  await inside("Créer le conteneur").click();
  await expect.poll(() => server.created[0]).toMatchObject({ name: "blog", nics: ["labo"] });
});

test("changes a container, once what it costs is on screen", async () => {
  visit("/instances/web");
  await button("Modifier").click();
  await expect.element(dialog().getByText("Rien n'est modifié pour l'instant.")).toBeVisible();
  await expect.element(inside("Enregistrer")).toHaveAttribute("aria-disabled", "true");
  await inside("Ajouter une variable").click();
  await userEvent.keyboard("CLE{Tab}tres-secret");
  await expect.element(inside("Enregistrer et recréer")).toBeVisible();
  await expect.element(dialog().getByText("web va s'arrêter un moment")).toBeVisible();
  // The value may be a secret: only the name is in the list of changes.
  const plan = dialog().getByText("CLE", { exact: true });
  await expect.element(plan).toBeVisible();
  await accessible();
  await inside("Enregistrer et recréer").click();
  await expect
    .poll(() => server.asked)
    .toEqual([{ path: "/instances/web?restart=true", body: { env: { CLE: "tres-secret" } } }]);
  await expect.element(page.getByText("web est modifiée")).toBeVisible();
});

test("starts from what the instance is now", async () => {
  visit("/instances/web");
  await expect.element(button("Modifier")).toBeVisible();
  // Changed from another place, and the page missed it.
  change("web", { settings: { image: "nginx:1.29", description: "Neuf" } });
  await button("Modifier").click();
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await expect.element(dialog().getByLabelText("Description")).toHaveValue("Neuf");
});

test("warns before it replaces a stopped container", async () => {
  change("web", { state: "stopped" });
  visit("/instances/web");
  await button("Modifier").click();
  await inside("Ajouter un volume").click();
  await userEvent.keyboard("cache{Tab}/cache");
  await expect.element(dialog().getByText("Le conteneur va être remplacé")).toBeVisible();
  await expect.element(inside("Enregistrer et recréer")).toBeVisible();
});

test("shows the mistakes that the standard mode hides", async () => {
  visit("/instances/domotique");
  await button("Modifier").click();
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await inside("Ajouter un port").click();
  await userEvent.keyboard("8080");
  await inside("Standard").click();
  await inside("Enregistrer").click();
  await expect.element(inside("Avancé")).toHaveAttribute("aria-pressed", "true");
});

test("changes a VM now or at its next start", async () => {
  visit("/instances/domotique");
  await button("Modifier").click();
  await dialog().getByRole("slider", { name: "Processeur" }).fill("2");
  await expect.element(dialog().getByText("au redémarrage")).toBeVisible();
  await expect.element(inside("Enregistrer")).toBeVisible();
  await inside("Redémarrer maintenant").click();
  await expect.element(inside("Enregistrer et redémarrer")).toBeVisible();
  await inside("Au prochain démarrage").click();
  await expect.element(inside("Enregistrer")).not.toHaveAttribute("aria-disabled", "true");
  await inside("Enregistrer").click();
  await expect
    .poll(() => server.asked)
    .toEqual([{ path: "/instances/domotique?restart=false", body: { vcpu: 3 } }]);
  await expect.element(page.getByText("Des réglages attendent le prochain démarrage")).toBeVisible();
});

test("changes who enters a VM", async () => {
  const settings = {
    image: "debian-13",
    vcpu: 2,
    memory: 4 * GiB,
    ssh_keys: ["ssh-ed25519 AAAA camille", "ssh-ed25519 BBBB"],
  };
  Object.assign(server.instances.find((i) => i.name === "domotique") ?? {}, { settings });
  visit("/instances/domotique");
  await button("Modifier").click();
  await dialog().getByLabelText("Nouveau mot de passe de debian").fill("court");
  await dialog().getByLabelText("Clés SSH publiques").fill("ssh-ed25519 BBBB\nssh-ed25519 CCCC noa");
  await inside("Enregistrer").click();
  await expect.element(dialog().getByText("Entre 8 et 72 caractères.", { exact: false })).toBeVisible();
  await dialog().getByLabelText("Nouveau mot de passe de debian").fill("un long secret");
  await expect
    .element(
      dialog().getByText(
        "vfctl set domotique ssh-key-=camille 'ssh-key+=ssh-ed25519 CCCC noa' password-file=PASSWORD_FILE",
      ),
    )
    .toBeVisible();
  await expect.element(inside("Enregistrer")).not.toHaveAttribute("aria-disabled", "true");
  await accessible();
  await inside("Enregistrer").click();
  await expect
    .poll(() => server.asked)
    .toEqual([
      {
        path: "/instances/domotique?restart=false",
        body: { ssh_keys: ["ssh-ed25519 BBBB", "ssh-ed25519 CCCC noa"], password: "un long secret" },
      },
    ]);
});

test("says what to do when the guest agent does not answer", async () => {
  const vm = server.instances.find((i) => i.name === "domotique") ?? {};
  Object.assign(vm, { guest_agent: "silent" });
  visit("/instances/domotique");
  await button("Modifier").click();
  await expect
    .element(dialog().getByText("sudo apt install qemu-guest-agent", { exact: false }))
    .toBeVisible();
  await expect.element(dialog().getByLabelText("Clés SSH publiques")).not.toBeInTheDocument();
});

test("says why a change is refused", async () => {
  server.refusal = "port 80 is taken";
  visit("/instances/web");
  await button("Modifier").click();
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await dialog().getByLabelText("Description").fill("Le site");
  await expect.element(dialog().getByText(/port 80 is taken/)).toBeVisible();
  await expect.element(inside("Enregistrer")).toHaveAttribute("aria-disabled", "true");
});

test("stops an instance, then copies it", async () => {
  visit("/instances/web");
  await (await fromMenu("Cloner")).click();
  await expect.element(inside("Cloner")).toHaveAttribute("aria-disabled", "true");
  await accessible();
  await inside("Arrêter puis continuer").click();
  await expect.element(inside("Cloner")).not.toHaveAttribute("aria-disabled", "true");
  await dialog().getByLabelText("Nom de la copie").fill("tableur");
  await inside("Cloner").click();
  await expect.element(dialog().getByText("Le nom « tableur » est déjà pris.")).toBeVisible();
  await dialog().getByLabelText("Nom de la copie").fill("web-2");
  await inside("Cloner").click();
  await expect
    .poll(() => server.asked)
    .toEqual([{ path: "/instances/web/clone", body: { name: "web-2", group: "default" } }]);
  await expect.element(page.getByRole("heading", { name: "web-2", level: 1 })).toBeVisible();
});

test("accepts or undoes what changed outside VirtualFleet", async () => {
  change("web", { drift: "memory is 256M instead of 512M" });
  visit("/instances/web");
  await expect.element(page.getByText(/Mémoire : 256.Mo au lieu de 512.Mo/)).toBeVisible();
  // The files outside its volumes would go: that needs an agreement.
  await button("Rétablir").click();
  await expect.element(page.getByRole("alertdialog").getByText(/Les fichiers écrits ailleurs/)).toBeVisible();
  await page.getByRole("alertdialog").getByRole("button", { name: "Annuler" }).click();
  expect(server.asked).toEqual([]);
  await button("Accepter").click();
  await expect.element(page.getByRole("alertdialog").getByText(/L'instance ne change pas/)).toBeVisible();
  await expect.element(page.getByRole("alertdialog").getByText(/256.Mo/)).toBeVisible();
  expect(server.asked).toEqual([]);
  await page.getByRole("alertdialog").getByRole("button", { name: "Accepter" }).click();
  await expect.element(button("Accepter")).not.toBeInTheDocument();
  change("web", { drift: "missing from docker", state: "absent" });
  server.emit("instance");
  // There is nothing to accept any more.
  await expect.element(button("Rétablir")).toBeVisible();
  await expect.element(button("Accepter")).not.toBeInTheDocument();
  await button("Rétablir").click();
  await expect
    .poll(() => server.asked.map((a) => a.body))
    .toEqual([{ choice: "accept" }, { choice: "restore" }]);
});

test("gives more memory to a container that lacked it", async () => {
  change("sauvegarde", { memory: GiB / 4 });
  visit("/instances/sauvegarde");
  await button("Passer à 512 Mo et démarrer").click();
  await expect
    .poll(() => server.asked)
    .toEqual([{ path: "/instances/sauvegarde", body: { memory: GiB / 2 } }]);
  await expect.poll(() => server.requests).toContain("POST /instances/sauvegarde/start?type=ctr");
});

test("keeps what is protected, and what a reader may not do", async () => {
  change("web", { protected: true, tags: ["site"] });
  visit("/instances/web");
  await expect.element(page.getByText("Protégée")).toBeVisible();
  await expect.element(await fromMenu("Supprimer")).toHaveAttribute("aria-disabled", "true");
  server.role = "operator";
  root.unmount();
  visit("/instances/web");
  await expect.element(button("Redémarrer")).not.toHaveAttribute("aria-disabled", "true");
  await expect.element(button("Modifier")).toHaveAttribute("aria-disabled", "true");
  await expect.element(await fromMenu("Cloner")).toHaveAttribute("aria-disabled", "true");
});

test("keeps the address of a VM", async () => {
  const card = { name: "default", address: "192.168.122.65", mac: "52:54:00:00:00:01" };
  change("domotique", { networks: [card] });
  visit("/instances/domotique");
  await expect.element(page.getByText("Donnée par le réseau : elle peut changer.")).toBeVisible();
  await accessible();
  await button("Garder cette adresse").click();
  await expect
    .poll(() => server.asked)
    .toEqual([{ path: "/instances/domotique", body: { reserved_ip: "current" } }]);
  change("domotique", { networks: [{ ...card, reserved: "192.168.122.65" }] });
  server.emit("instance");
  await expect.element(page.getByText("Réservée à cette VM par le réseau default.")).toBeVisible();
  await button("Ne plus la réserver").click();
  await expect.poll(() => server.asked[1]?.body).toEqual({ reserved_ip: "" });

  change("domotique", { networks: [{ ...card, reserved: "192.168.122.70" }] });
  server.emit("instance");
  await expect.element(page.getByText(/192.168.122.70 est réservée/)).toBeVisible();
  change("domotique", { networks: [{ ...card, fixed: "192.168.122.65" }] });
  server.emit("instance");
  await expect.element(page.getByText("Fixe, choisie à la création de la VM.")).toBeVisible();
  await expect.element(button("Garder cette adresse")).not.toBeInTheDocument();
});

test("sends to the router for the address of a VM on a bridge", async () => {
  server.networks.push({ engine: "libvirt", name: "lan", kind: "bridge", ownership: "managed", members: [] });
  change("domotique", {
    networks: [{ name: "lan", address: "192.168.1.65", mac: "52:54:00:00:00:01" }],
  });
  visit("/instances/domotique");
  await expect
    .element(page.getByText(/elle se réserve dans le routeur, pour la carte 52:54:00:00:00:01/))
    .toBeVisible();
  await expect.element(button("Garder cette adresse")).not.toBeInTheDocument();
});

test("shows wherever it is named that an instance fails its health check", async () => {
  change("web", { health: "unhealthy" });
  visit("/instances");
  const tree = page.getByRole("navigation", { name: "Contenu : Instances" });
  await expect.element(tree.getByRole("link", { name: "Santé en échec web" })).toBeVisible();
  await expect.element(page.getByRole("row", { name: /web Santé en échec/ })).toBeVisible();
  await accessible();
  root.unmount();
  visit("/instances/web");
  await expect.element(page.getByRole("main").getByText("Santé en échec")).toBeVisible();
});

test("counts nothing until the server has answered", async () => {
  const answering = window.fetch;
  window.fetch = async (input, init) =>
    /\/(instances|operations)$/.test(new URL(new Request(input, init).url).pathname)
      ? Response.json({ code: "internal", message: "", details: {} }, { status: 500 })
      : answering(input, init);
  visit("/instances");
  await expect.element(page.getByText("Chargement impossible")).toBeVisible();
  await expect.element(button("Toutes")).toBeVisible();
  await expect.element(page.getByText("Liste indisponible pour le moment.")).toBeVisible();
  await expect.element(page.getByText(/0 en cours/)).not.toBeInTheDocument();
  await expect.element(page.getByText("Aucune tâche pour l'instant.")).not.toBeInTheDocument();
  window.fetch = answering;
  await button("Réessayer").click();
  await expect.element(button(`Toutes ${server.instances.length}`)).toBeVisible();
});

test("writes the key figures larger than their unit on a phone", async () => {
  await page.viewport(390, 844);
  visit("/");
  const unit = page.getByRole("region", { name: "Ressources du nœud" }).getByText("%").first();
  await expect.element(unit).toBeVisible();
  const size = (e: Element | null) => Number.parseFloat(getComputedStyle(e as Element).fontSize);
  expect(size(unit.element().parentElement)).toBeGreaterThan(size(unit.element()));
  await page.viewport(1280, 900);
});
