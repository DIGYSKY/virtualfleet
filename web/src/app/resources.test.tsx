import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { fr } from "@/i18n/fr";
import { accessible } from "@/test/accessible";
import { create } from "@/test/menu";
import { entrypoint, startServer } from "@/test/server";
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
const region = (name: string) => page.getByRole("region", { name, exact: true });

test("shows the networks, their instances and the open ports", async () => {
  Object.assign(server.instances[0] ?? {}, {
    ports: [{ host_ip: "127.0.0.1", host: 8080, container: 80, protocol: "tcp" }],
  });
  server.entrypoints = [entrypoint({ name: "web-in", port: 443, target_port: 80 })];
  visit("/networks");
  await expect.element(region("bridge").getByRole("link", { name: "web" })).toBeVisible();
  await expect.element(region("bridge").getByText("172.17.0.2")).toBeVisible();
  await expect.element(region("site-net").getByText(/créé par Docker Compose, projet site/)).toBeVisible();
  const ports = region("Ports ouverts sur le nœud").first();
  await expect.element(ports.getByText("Point d'entrée web-in")).toBeVisible();
  await expect.element(ports.getByText("Le nœud seulement")).toBeVisible();
  await accessible();
  await page.getByRole("main").getByRole("searchbox").first().fill("domotique");
  await expect.element(region("default")).toBeVisible();
  await expect.element(region("bridge")).not.toBeInTheDocument();
});

test("creates a network, after saying what is wrong", async () => {
  visit("/networks");
  await button("Créer un réseau").click();
  await expect.element(dialog().getByLabelText("Plage d'adresses")).toHaveValue("10.84.1.0/24");
  await inside("Créer le réseau").click();
  await expect.element(dialog().getByLabelText("Nom")).toHaveFocus();
  await dialog().getByLabelText("Nom").fill("essai");
  await dialog().getByLabelText("Plage d'adresses").fill("192.168.1.0/24");
  await expect.element(dialog().getByText(/Cette plage est celle du réseau local/)).toBeVisible();
  await dialog().getByLabelText("Plage d'adresses").fill("10.84.9.0/24");
  await expect
    .element(dialog().getByText("vfctl add network essai for=ctr range=10.84.9.0/24"))
    .toBeVisible();
  await accessible();
  await inside("Créer le réseau").click();
  await expect.element(page.getByText("Le réseau essai est créé")).toBeVisible();
  await expect.element(region("essai")).toBeVisible();
});

test("creates a network with public IPv6 addresses", async () => {
  visit("/networks");
  await button("Créer un réseau").click();
  await dialog().getByLabelText("Nom").fill("essai");
  await dialog().getByRole("combobox", { name: "IPv6" }).click();
  await page.getByRole("option", { name: "Adresses privées, derrière le nœud" }).click();
  await expect.element(dialog().getByLabelText("Plage IPv6")).toHaveValue("fd84:1:2:1::/64");
  await dialog().getByRole("combobox", { name: "IPv6" }).click();
  await page.getByRole("option", { name: "Adresses publiques, jointes directement" }).click();
  await inside("Créer le réseau").click();
  await expect.element(dialog().getByText(fr.networks.badPublic6)).toBeVisible();
  await dialog().getByLabelText("Plage IPv6").fill("2001:db8:1:2::/64");
  await accessible();
  await inside("Créer le réseau").click();
  await expect.element(region("essai").getByText(/2001:db8:1:2::\/64/)).toBeVisible();
});

test("a bridge says that the node stays apart", async () => {
  visit("/networks");
  await button("Créer un réseau").click();
  await dialog().getByRole("combobox", { name: "Type" }).click();
  await page.getByRole("option", { name: "Pont, sur le réseau local" }).click();
  await expect.element(dialog().getByText("Le nœud et ces instances ne se joindront pas")).toBeVisible();
  await dialog().getByLabelText("Nom").fill("maison");
  await inside("Créer le réseau").click();
  await expect.element(dialog().getByLabelText("Adresses réservées aux conteneurs")).toHaveFocus();
  await accessible();
  await inside("Des VM").click();
  await inside("Créer le réseau").click();
  await expect.element(region("maison")).toBeVisible();
  expect(server.networks.at(-1)).toMatchObject({ kind: "bridge", interface: "enp3s0", engine: "libvirt" });
});

test("creates a bridge of the node, once someone keeps it", async () => {
  visit("/networks");
  await button("Créer un pont").click();
  await expect.element(dialog().getByText("vfctl add bridge enp3s0")).toBeVisible();
  await expect.element(dialog().getByText(/au bout de 2 minutes/)).toBeVisible();
  await accessible();
  await inside("Créer le pont").click();
  const card = region("Pont vers le réseau local");
  await expect.element(card.getByText("Garder ce pont ?")).toBeVisible();
  await expect.element(card.getByText(/retour en arrière dans \d+ secondes/)).toBeVisible();
  await expect.element(button("Créer un pont")).not.toBeInTheDocument();
  await accessible();
  await button("Garder").click();
  await expect.element(page.getByText("Le pont est en place")).toBeVisible();
  await expect.element(card.getByText("vfbr0")).toBeVisible();
  expect(server.requests).toContain("POST /bridges/vfbr0/keep");

  await button("Supprimer le pont vfbr0").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Supprimer" }).click();
  await button("Annuler le changement").click();
  await expect.element(card.getByText("Le pont est toujours là")).toBeVisible();
  await expect.element(button("Supprimer le pont vfbr0")).toBeEnabled();
});

test("says why a bridge was not kept, and what a refusal is about", async () => {
  server.bridges.trial = {
    bridge: "vfbr0",
    card: "enp3s0",
    action: "create",
    phase: "undone",
    cause: "failed",
    reason: "the router 192.168.1.1 no longer answers",
  };
  visit("/networks");
  await expect.element(page.getByText("Le pont n'a pas été gardé")).toBeVisible();
  await expect.element(page.getByText("the router 192.168.1.1 no longer answers")).toBeVisible();
  server.refusal = "in_use";
  await button("Créer un pont").click();
  await inside("Créer le pont").click();
  await expect.element(dialog().getByText("Le pont n'a pas été créé")).toBeVisible();
});

test("asks before a bridge hides the card from the firewall", async () => {
  server.warnings = ['the firewall of the node has rules that name enp3s0: iifname "enp3s0" drop'];
  visit("/networks");
  await button("Créer un pont").click();
  await expect.element(dialog().getByText("Le pare-feu du nœud nomme cette carte")).toBeVisible();
  await expect.element(inside("Créer le pont")).toBeDisabled();
  await accessible();
  await dialog().getByRole("checkbox").click();
  await expect.element(dialog().getByText("vfctl add bridge enp3s0 firewall=ignore")).toBeVisible();
  await inside("Créer le pont").click();
  await expect.element(page.getByText("Garder ce pont ?")).toBeVisible();
});

test("warns before a deletion hides the bridge from the firewall", async () => {
  server.warnings = ['the firewall of the node has rules that name vfbr0: iifname "vfbr0" drop'];
  server.bridges.items = [
    {
      name: "vfbr0",
      card: "enp3s0",
      manager: "ifupdown",
      files: [],
      networks: [],
      created_at: "2026-12-28T12:00:00Z",
    },
  ];
  visit("/networks");
  await button("Supprimer le pont vfbr0").click();
  const asked = page.getByRole("alertdialog").or(dialog());
  await expect.element(asked.getByText("Le pare-feu du nœud nomme ce pont")).toBeVisible();
  await expect.element(asked.getByText(/iifname "vfbr0" drop/)).toBeVisible();
  await accessible();
});

test("keeps the networks on a bridge", async () => {
  server.bridges.items = [
    {
      name: "vfbr0",
      card: "enp3s0",
      manager: "ifupdown",
      files: [],
      networks: ["maison"],
      created_at: "2026-12-28T12:00:00Z",
    },
  ];
  visit("/networks");
  await expect.element(page.getByText(/carte enp3s0, réseau maison/)).toBeVisible();
  await expect.element(button("Supprimer le pont vfbr0")).toHaveAttribute("aria-disabled", "true");
});

test("a refusal of the server stays next to the range", async () => {
  server.refusal = "range_in_use";
  visit("/networks");
  await button("Créer un réseau").click();
  await dialog().getByLabelText("Nom").fill("essai");
  await inside("Créer le réseau").click();
  await expect.element(dialog().getByText(/Le nœud joint déjà un autre réseau/)).toBeVisible();
});

test("deletes only the networks of VirtualFleet that nobody uses", async () => {
  visit("/networks");
  await button("Supprimer le réseau labo").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Supprimer" }).click();
  await expect.element(region("labo")).not.toBeInTheDocument();
  await expect.element(button("Supprimer le réseau bridge")).not.toBeInTheDocument();
  expect(server.requests).toContain("DELETE /networks/labo?type=ctr");
});

test("deletes a volume that nobody uses, once its name is typed", async () => {
  visit("/storage");
  await expect.element(page.getByText(/45.Go récupérables/)).toBeVisible();
  await page.getByRole("button", { name: /^Sans utilisateur/ }).click();
  await expect.element(page.getByText("domotique.qcow2")).not.toBeInTheDocument();
  await accessible();
  await button("Supprimer donnees-blog").click();
  const alert = page.getByRole("alertdialog");
  await expect.element(alert.getByRole("heading", { name: /donnees-blog et ses 45.Go/ })).toBeVisible();
  await expect.element(alert.getByRole("button", { name: "Supprimer" })).toBeDisabled();
  await alert.getByRole("textbox").fill("donnees-blog");
  await alert.getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("donnees-blog est supprimé")).toBeVisible();
  expect(server.volumes).toHaveLength(1);
});

test("adds a volume in a pool, and removes it without its files", async () => {
  visit("/storage");
  await button("Ajouter un volume").click();
  await dialog().getByLabelText("Nom").fill("photos");
  await dialog().getByLabelText("Pool").click();
  await page.getByRole("option", { name: /^nvme/ }).click();
  await expect.element(dialog().getByText("vfctl add volume photos pool=nvme")).toBeVisible();
  await accessible();
  await inside("Ajouter le volume").click();
  await expect.element(page.getByText("Créé pour lui-même")).toBeVisible();
  await button("Supprimer photos").click();
  await expect
    .element(page.getByText(/restent dans \/srv\/nvme\/virtualfleet-volumes\/photos/))
    .toBeVisible();
  await page.getByRole("alertdialog").getByRole("button", { name: "Retirer" }).click();
  await expect.element(page.getByText("photos est supprimé")).toBeVisible();
});

test("adds and removes a storage pool", async () => {
  visit("/storage?view=pools");
  await expect.element(page.getByText("Pool par défaut, avec les images")).toBeVisible();
  await button("Ajouter un pool").click();
  await dialog().getByLabelText("Nom").fill("donnees");
  await dialog().getByLabelText("Dossier du nœud").fill("srv/vm");
  await inside("Ajouter le pool").click();
  await expect.element(dialog().getByLabelText("Dossier du nœud")).toHaveFocus();
  await dialog().getByLabelText("Dossier du nœud").fill("/srv/vm");
  await accessible();
  await inside("Ajouter le pool").click();
  await button("Retirer le pool donnees").click();
  await expect.element(page.getByText(/Son dossier \/srv\/vm reste/)).toBeVisible();
  await page.getByRole("alertdialog").getByRole("button", { name: "Retirer" }).click();
  await expect.element(page.getByText("Le pool donnees est retiré")).toBeVisible();
});

test("looks for updates, downloads and deletes images", async () => {
  visit("/storage?view=images");
  await button("Chercher des mises à jour").click();
  await expect.element(page.getByText("Certaines images n'ont pas pu être vérifiées")).toBeVisible();
  await expect.element(page.getByText("Nouvelle version publiée")).toBeVisible();
  await accessible();
  await button("Mettre à jour nginx:1.29").click();
  await expect.element(page.getByText("Téléchargement en cours")).toBeVisible();
  await button("Supprimer l'image site:dev").click();
  await expect.element(page.getByText(/elle serait perdue/)).toBeVisible();
  await page.getByRole("alertdialog").getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("L'image site:dev est supprimée")).toBeVisible();
  await button("Télécharger une image").click();
  await inside("Télécharger").click();
  await expect.element(dialog().getByText("Indiquez une image.")).toBeVisible();
  await dialog().getByRole("combobox").fill("alpine-3");
  await userEvent.keyboard("{Tab}");
  await accessible();
  await inside("Télécharger").click();
  await expect.element(page.getByText("Téléchargement de alpine-3 lancé")).toBeVisible();
});

test("replaces the containers behind the latest version of an image, once confirmed", async () => {
  server.images = server.images.map((i) =>
    i.name === "nginx:1.29" ? { ...i, update: "available", outdated: ["web"] } : i,
  );
  server.alerts = [
    {
      id: "i1",
      kind: "image",
      since: "2026-12-29T12:00:00Z",
      images: ["nginx:1.29"],
      containers: ["web"],
    },
  ];
  visit("/alerts");
  await expect.element(page.getByText("Une version plus récente existe pour nginx:1.29")).toBeVisible();
  await page.getByText("Voir les images").click();
  await expect.element(page.getByText("Conteneurs à mettre à jour")).toBeVisible();
  await button("Mettre à jour nginx:1.29").click();
  const confirmation = page.getByRole("alertdialog");
  await expect.element(confirmation.getByText(/puis remplace web/)).toBeVisible();
  await expect.element(confirmation.getByText("À l'arrêt un moment : web.")).toBeVisible();
  await accessible();
  await confirmation.getByRole("button", { name: "Mettre à jour" }).click();
  await expect.element(page.getByText("Mise à jour de nginx:1.29 lancée")).toBeVisible();
  await expect.element(page.getByText("Conteneurs à mettre à jour")).not.toBeInTheDocument();
});

test("deletes the old versions of images at once", async () => {
  const kept = { size: 1024 ** 3, state: "ready", update: "old", used_by: [] as string[] } as const;
  server.images.push(
    { ...kept, type: "vm", id: "debian-13-def.qcow2", name: "debian-13", title: "Debian 13", version: "def" },
    { ...kept, type: "ctr", id: "sha256:77", version: "77" },
    {
      ...kept,
      type: "vm",
      id: "debian-13-ghi.qcow2",
      name: "debian-13",
      version: "ghi",
      used_by: ["domotique"],
    },
  );
  visit("/storage?view=images");
  await button("Supprimer 2 anciennes versions").click();
  const question = page.getByRole("alertdialog");
  await expect.element(question.getByText(/jusqu'à 2.Go/)).toBeVisible();
  await expect.element(question.getByText(/construites sur ce nœud/)).toBeVisible();
  await accessible();
  await question.getByRole("button", { name: "Supprimer 2 anciennes versions" }).click();
  await expect.element(page.getByText("Les anciennes versions sont supprimées")).toBeVisible();
  await expect.element(button("Supprimer 2 anciennes versions")).not.toBeInTheDocument();
  expect(server.images.filter((i) => i.update === "old").map((i) => i.id)).toEqual(["debian-13-ghi.qcow2"]);
});

test("clears the build cache", async () => {
  // The disk of the node is told of each deletion.
  server.buildCache = server.buildCache.map((c) => (c.project ? c : { ...c, discard: true }));
  visit("/storage?view=images");
  const card = region("Cache de construction").first();
  await expect.element(card.getByRole("row", { name: /Le nœud 3.Go 1.Go/ })).toBeVisible();
  await button("Vider le cache de construction : VM du projet boutique").click();
  const question = page.getByRole("alertdialog");
  // All of it comes from VirtualFleet: there is nothing to choose.
  await expect.element(question.getByText(/jusqu'à 1.Go/)).toBeVisible();
  await expect.element(question.getByRole("checkbox")).not.toBeInTheDocument();
  await expect.element(question.getByText(/des heures/)).not.toBeInTheDocument();
  await question.getByRole("button", { name: "Vider" }).click();
  await expect.element(page.getByText("Le cache de construction est vidé")).toBeVisible();
  expect(server.buildCache.map((c) => c.size / 1024 ** 3)).toEqual([3, 0]);

  await button("Vider le cache de construction : Le nœud").click();
  await expect.element(question.getByText(/jusqu'à 1.Go/)).toBeVisible();
  await expect.element(question.getByText("L'effacement peut ralentir le serveur des heures")).toBeVisible();
  await question.getByRole("checkbox").click();
  await expect.element(question.getByText(/jusqu'à 3.Go/)).toBeVisible();
  await accessible();
  await question.getByRole("button", { name: "Vider" }).click();
  await expect.poll(() => server.buildCache.map((c) => c.size)).toEqual([0, 0]);
});

test("sets the limit of the build cache, and says when docker goes on", async () => {
  visit("/storage?view=images");
  const card = region("Cache de construction").first();
  await card.getByRole("combobox", { name: "Limite automatique" }).click();
  await page.getByRole("option", { name: "Aucune limite" }).click();
  await button("Enregistrer la limite").click();
  await expect.element(page.getByText("La limite est enregistrée")).toBeVisible();
  expect(server.settings.build_cache_limit).toBe(0);
  await expect.element(button("Enregistrer la limite")).not.toBeInTheDocument();
  await accessible();

  server.cacheGoing = true;
  await button("Vider le cache de construction : Le nœud").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Vider" }).click();
  await expect.element(page.getByText(/Docker continue d'effacer/)).toBeVisible();
});

test("a viewer changes nothing", async () => {
  server.role = "viewer";
  visit("/storage");
  await expect.element(button("Supprimer donnees-blog")).toHaveAttribute("aria-disabled", "true");
  await expect.element(button("Supprimer donnees-blog")).toHaveAccessibleDescription(/administrateur/i);
});

test("keeps the account of a registry, once it works", async () => {
  visit("/storage?view=images");
  await expect.element(page.getByText("Aucun compte enregistré")).toBeVisible();
  await button("Ajouter un compte").click();
  await inside("Vérifier et enregistrer").click();
  await expect.element(dialog().getByLabelText("Registre")).toHaveFocus();
  await dialog().getByLabelText("Registre").fill("https://Git.lan:5000/equipe");
  await dialog().getByLabelText("Utilisateur").fill("camille");
  await dialog().getByLabelText("Mot de passe ou jeton").fill("mauvais");
  await expect.element(dialog().getByText(/vfctl add registry git.lan:5000 user=camille/)).toBeVisible();
  await inside("Vérifier et enregistrer").click();
  await expect.element(dialog().getByText("Le compte n'a pas été enregistré")).toBeVisible();
  await accessible();
  await dialog().getByLabelText("Mot de passe ou jeton").fill("bon");
  await inside("Vérifier et enregistrer").click();
  await expect.element(page.getByText("Le compte de git.lan:5000 est enregistré")).toBeVisible();
  expect(server.registries).toMatchObject([{ host: "git.lan:5000", username: "camille" }]);

  await button("Télécharger une image").click();
  await dialog().getByText("Images de conteneurs").click();
  await dialog().getByRole("combobox").fill("git.lan:5000/equipe/api:1");
  await expect.element(dialog().getByText(/Compte utilisé pour git.lan:5000 : camille/)).toBeVisible();
  await dialog().getByRole("combobox").fill("ghcr.io/equipe/api:1");
  await expect.element(dialog().getByText(/Aucun compte pour ghcr.io/)).toBeVisible();
  await userEvent.keyboard("{Escape}");
  await inside("Annuler").click();

  await button("Modifier le compte de git.lan:5000").click();
  await expect.element(dialog().getByLabelText("Utilisateur")).toHaveValue("camille");
  await expect.element(dialog().getByLabelText("Mot de passe ou jeton")).toHaveValue("");
  await inside("Annuler").click();
  await button("Retirer le compte de git.lan:5000").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Retirer" }).click();
  await expect.element(page.getByText("Aucun compte enregistré")).toBeVisible();
});

test("a viewer does not see the accounts of the registries", async () => {
  server.role = "viewer";
  visit("/storage?view=images");
  await expect.element(page.getByText("Images de conteneurs")).toBeVisible();
  await expect.element(page.getByText("Comptes de registre")).not.toBeInTheDocument();
  expect(server.requests).not.toContain("GET /registries");
});

test("names the usual pool after the machine", async () => {
  server.load.storage.push({
    name: "/",
    used: 61 * 1024 ** 3,
    capacity: 100 * 1024 ** 3,
    uses: [{ engine: "libvirt", name: "noeud-1" }],
  });
  visit("/");
  await create("Machine virtuelle");
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  const pool = dialog().getByRole("combobox", { name: "Pool" });
  await expect.element(pool.getByText(/^noeud-1, 39.Go libres$/)).toBeVisible();
});
