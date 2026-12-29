import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { create } from "@/test/menu";
import { entrypoint, group, startServer } from "@/test/server";
import { App, newRouter } from "./App";
import "@/styles/index.css";

const GiB = 1024 ** 3;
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
const alert = () => page.getByRole("alertdialog");
const button = (name: string) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const region = (name: string) => page.getByRole("region", { name, exact: true });
const item = (name: string | RegExp) => page.getByRole("menuitem", { name });
const choose = async (label: string, option: string) => {
  await dialog().getByRole("combobox", { name: label }).click();
  await page.getByRole("option", { name: option }).click();
};

test("shows what each group asks for, next to its quotas", async () => {
  Object.assign(server.groups[1] ?? {}, {
    max_memory: 16 * GiB,
    max_vcpu: 1,
    unlimited: ["tableur"],
    pool: "nvme",
  });
  server.groups.push(group({ name: "labo", isolated: true, internet: false, outside: ["web"] }));
  visit("/groups");
  const maison = region("maison");
  await expect.element(maison.getByText("2 instances, 1 en marche")).toBeVisible();
  await expect.element(maison.getByRole("meter", { name: "Mémoire" })).toBeVisible();
  await expect.element(maison.getByText("4 Go sur 16 Go")).toBeVisible();
  await expect.element(maison.getByText("nvme")).toBeVisible();
  await expect.element(maison.getByText(/tableur : sans limite/)).toBeVisible();
  await expect.element(region("labo").getByText("Sans Internet")).toBeVisible();
  await expect.element(region("labo").getByText(/web n'est pas sur le réseau/)).toBeVisible();
  await accessible();
  await page.getByRole("main").getByRole("searchbox").first().fill("domotique");
  await expect.element(region("labo")).not.toBeInTheDocument();
  await maison.getByRole("link", { name: "Voir les instances" }).click();
  await page.getByRole("link", { name: "Voir le groupe" }).click();
  await expect.element(maison).toBeVisible();
});

test("creates an isolated group, after saying what is wrong", async () => {
  visit("/groups");
  await button("Créer un groupe").click();
  await dialog().getByLabelText("Nom", { exact: true }).fill("maison");
  await expect.element(dialog().getByText("Un groupe s'appelle déjà maison.")).toBeVisible();
  await dialog().getByLabelText("Nom", { exact: true }).fill("labo");
  await dialog().getByLabelText("Mémoire").fill("beaucoup");
  await inside("Créer le groupe").click();
  await expect.element(dialog().getByLabelText("Mémoire")).toHaveFocus();
  await dialog().getByLabelText("Mémoire").fill("8 Go");
  await expect.element(dialog().getByRole("combobox", { name: "Réseau des VM" })).toBeVisible();
  await dialog().getByRole("checkbox", { name: "Isoler ce groupe" }).click();
  await expect.element(dialog().getByRole("combobox", { name: "Réseau des VM" })).not.toBeInTheDocument();
  await dialog().getByRole("checkbox", { name: "Accès à Internet" }).click();
  await choose("Pool des VM", "nvme");
  await accessible();
  await expect
    .element(
      dialog().getByText("vfctl add group labo pool=nvme max-mem=8G isolated=on internet=off", {
        exact: true,
      }),
    )
    .toBeVisible();
  await inside("Créer le groupe").click();
  await expect.element(region("labo")).toBeVisible();
  expect(server.groups.at(-1)).toMatchObject({ name: "labo", isolated: true, max_memory: 8 * GiB });
});

test("names the instances that stop before an isolation", async () => {
  visit("/groups");
  await button("Actions du groupe maison").click();
  await item("Régler").click();
  await expect.element(inside("Enregistrer")).toHaveAttribute("aria-disabled", "true");
  await dialog().getByRole("checkbox", { name: "Isoler ce groupe" }).click();
  await inside("Enregistrer").click();
  await expect.element(dialog().getByText(/Elles changent de réseau.*domotique/)).toBeVisible();
  expect(server.asked).toEqual([]);
  await accessible();
  await inside("Enregistrer et redémarrer").click();
  await expect.element(region("maison").getByText("Isolé", { exact: true })).toBeVisible();
  expect(server.asked).toEqual([{ path: "/groups/maison?restart=true", body: { isolated: true } }]);
});

test("starts and stops a whole group", async () => {
  visit("/instances");
  await button("Actions du groupe maison").click();
  await item("Arrêter").click();
  await expect.element(alert().getByText("domotique")).toBeVisible();
  await accessible();
  await alert().getByRole("button", { name: "Arrêter" }).click();
  await expect.poll(() => server.requests).toContain("POST /groups/maison/stop?dry_run=false");
  await button("Actions du groupe maison").click();
  await item("Démarrer").click();
  await expect.element(page.getByText("Le groupe maison démarre")).toBeVisible();
});

test("copies a group once it is stopped, and deletes only an empty one", async () => {
  visit("/groups");
  await button("Actions du groupe maison").click();
  await expect.element(item(/Supprimer.*2 instances sont encore dedans/)).toBeVisible();
  await item("Copier").click();
  await expect.element(dialog().getByText("Arrêtez d'abord ce groupe")).toBeVisible();
  await expect.element(inside("Copier le groupe")).toHaveAttribute("aria-disabled", "true");
  for (const i of server.instances) i.state = "stopped";
  server.emit("instance");
  await expect.element(inside("Copier le groupe")).not.toHaveAttribute("aria-disabled", "true");
  await dialog().getByLabelText("Nom du nouveau groupe").fill("essai");
  await expect.element(dialog().getByText("domotique devient essai-domotique")).toBeVisible();
  await accessible();
  await inside("Copier le groupe").click();
  await expect.element(region("essai")).toBeVisible();
  expect(server.asked).toEqual([{ path: "/groups/maison/copy", body: { name: "essai" } }]);
  await button("Actions du groupe essai").click();
  await item("Supprimer").click();
  await alert().getByRole("button", { name: "Supprimer" }).click();
  await expect.element(region("essai")).not.toBeInTheDocument();
});

test("makes a group while an instance is created, and chooses what starts first", async () => {
  visit("/instances");
  await create("Conteneur");
  await dialog().getByLabelText("Nom", { exact: true }).fill("blog");
  await inside("Créer un groupe").click();
  const nested = page.getByRole("dialog", { name: "Créer un groupe" });
  await nested.getByLabelText("Nom", { exact: true }).fill("labo");
  await nested.getByRole("button", { name: "Créer le groupe" }).click();
  await expect.element(page.getByRole("combobox", { name: "Groupe" })).toHaveTextContent("labo");
  // The window behind was not sent with it.
  expect(server.created).toEqual([]);
});

test("a setting says what an instance starts after", async () => {
  visit("/instances/domotique");
  await button("Modifier").click();
  await inside("Avancé").click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await choose("Démarre après", "tableur");
  await expect.element(dialog().getByText(/after=tableur/)).toBeVisible();
  await dialog().getByLabelText("Délai avant de démarrer, en secondes").fill("30");
  await expect.element(dialog().getByText(/after=tableur delay=30s/)).toBeVisible();
  await inside("Ne plus attendre tableur").click();
  await expect.element(dialog().getByText(/after=/)).not.toBeInTheDocument();
});

test("keeps an entrypoint for an isolated group", async () => {
  server.groups.push(group({ name: "labo", isolated: true }));
  server.entrypoints = [entrypoint({ name: "web-in" })];
  visit("/traffic/web-in");
  await button("Modifier l'écoute").click();
  await dialog().getByRole("checkbox", { name: "labo" }).click();
  await expect.element(dialog().getByText(/Seules les instances du groupe labo/)).toBeVisible();
  await expect.element(dialog().getByText(/from=labo/)).toBeVisible();
  await accessible();
  await inside("Appliquer").click();
  await expect.element(page.getByText(/réservé au groupe labo/)).toBeVisible();
  await button("Modifier l'écoute").click();
  await dialog().getByRole("checkbox", { name: "labo" }).click();
  await expect.element(dialog().getByText(/from=none/)).toBeVisible();
  await inside("Appliquer").click();
  await expect.poll(() => server.changes.at(-1)).toMatchObject({ from: [] });
});

test("a viewer sees the groups, and asks nothing of them", async () => {
  server.role = "viewer";
  visit("/groups");
  await button("Actions du groupe maison").click();
  await expect.element(item(/^Démarrer/)).toHaveAttribute("aria-disabled", "true");
  await userEvent.keyboard("{Escape}");
});
