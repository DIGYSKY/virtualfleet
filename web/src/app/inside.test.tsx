import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { create, fromMenu } from "@/test/menu";
import { instance, startServer } from "@/test/server";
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
  Object.assign(known("domotique") ?? {}, {
    inside: ["ctr", "vm"],
    engines: [
      { type: "ctr", engine: "docker", state: "ready" },
      { type: "vm", engine: "libvirt", state: "ready" },
    ],
  });
  server.instances.push(
    instance({ name: "domotique/mqtt", parent: "domotique", group: "maison", image: "eclipse-mosquitto:2" }),
    instance({ name: "domotique/ancien", parent: "domotique", ownership: "external" }),
  );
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

const known = (name: string) => server.instances.find((i) => i.name === name);
const main = () => page.getByRole("main");
const tree = () => page.getByRole("navigation", { name: "Contenu : Instances" });
const dialog = () => page.getByRole("dialog");
const alert = () => page.getByRole("alertdialog");

test("creates a container in a VM", async () => {
  visit("/instances/domotique");
  await expect.element(main().getByRole("link", { name: "mqtt", exact: true })).toBeVisible();
  await accessible();
  await main().getByRole("button", { name: "Créer un conteneur dedans" }).click();
  await expect.element(dialog().getByText("Dans domotique")).toBeVisible();
  const name = dialog().getByRole("textbox", { name: "Nom", exact: true });
  await name.fill("mqtt");
  await expect.element(dialog().getByText("Le nom « domotique/mqtt » est déjà pris.")).toBeVisible();
  // The one of the node is elsewhere.
  await name.fill("web");
  await dialog().getByRole("combobox", { name: "Image" }).fill("nginx:1.29");
  await userEvent.keyboard("{Tab}");
  await dialog().getByRole("button", { name: "Avancé", exact: true }).click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await expect
    .element(dialog().getByRole("checkbox", { name: "Docker dans ce conteneur" }))
    .not.toBeInTheDocument();
  await accessible();
  await dialog().getByRole("button", { name: "Créer le conteneur" }).click();
  await expect
    .poll(() => server.created)
    .toEqual([{ name: "domotique/web", type: "ctr", group: "maison", image: "nginx:1.29" }]);
  await expect.element(main().getByRole("heading", { name: "domotique/web" })).toBeVisible();
});

test("creates what runs others", async () => {
  visit("/");
  await create("Machine virtuelle");
  await dialog().getByRole("textbox", { name: "Nom", exact: true }).fill("labo");
  await dialog().getByRole("button", { name: "Avancé", exact: true }).click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await dialog().getByRole("checkbox", { name: "Gérer des conteneurs dans cette VM" }).click();
  await dialog().getByRole("checkbox", { name: "Gérer des VM dans cette VM" }).click();
  await expect.element(dialog().getByText(/inside=ctr,vm/)).toBeVisible();
  await dialog().getByRole("button", { name: "Créer la VM" }).click();
  await expect.poll(() => server.created[0]?.inside).toEqual(["ctr", "vm"]);

  await create("Conteneur");
  await dialog().getByRole("textbox", { name: "Nom", exact: true }).fill("ci");
  await dialog().getByRole("button", { name: "Avancé", exact: true }).click();
  await page.getByRole("button", { name: "Tout déplier" }).click();
  await dialog().getByRole("checkbox", { name: "Docker dans ce conteneur" }).click();
  await expect.element(dialog().getByText(/ce conteneur a tous les droits/)).toBeVisible();
  await expect.element(dialog().getByRole("checkbox", { name: "Mode privilégié" })).not.toBeInTheDocument();
  await dialog().getByRole("button", { name: "Créer le conteneur" }).click();
  await expect.poll(() => server.created[1]).toEqual({ name: "ci", type: "ctr", inside: ["ctr"] });
});

test("says what stops with an instance", async () => {
  visit("/instances/domotique");
  await main().getByRole("button", { name: "Arrêter", exact: true }).click();
  await expect
    .element(alert().getByText("S'arrêtent aussi : domotique/mqtt, domotique/ancien."))
    .toBeVisible();
  await accessible();
  expect(server.requests).toEqual(["POST /instances/domotique/stop?type=vm&dry_run=true"]);
  await alert().getByRole("button", { name: "Arrêter" }).click();
  await expect.poll(() => server.requests).toContain("POST /instances/domotique/stop?type=vm");

  Object.assign(known("domotique/mqtt") ?? {}, { state: "stopped" });
  await (await fromMenu("Supprimer")).click();
  await expect.element(alert().getByText(/Seront supprimées aussi.*domotique\/mqtt/)).toBeVisible();
});

test("stops a selection after showing the list", async () => {
  visit("/instances");
  for (const name of ["web", "domotique", "domotique/mqtt"])
    await main()
      .getByRole("row", { name: new RegExp(` ?${name} (En marche|.*Arrêter)`) })
      .first()
      .getByRole("checkbox")
      .click();
  await main().getByRole("button", { name: "Arrêter", exact: true }).click();
  await expect.element(alert().getByText("Arrêter 2 instances ?")).toBeVisible();
  await expect.element(alert().getByRole("listitem").nth(1)).toBeVisible();
  expect(
    alert()
      .getByRole("listitem")
      .elements()
      .map((x) => x.textContent)
      .sort(),
  ).toEqual(["domotique", "web"]);
  await expect.element(alert().getByText(/S'arrêtent aussi : domotique\/mqtt/)).toBeVisible();
  await accessible();
  await alert().getByRole("button", { name: "Arrêter" }).click();
  await expect
    .poll(() => server.requests.filter((r) => !r.includes("dry_run")).sort())
    .toEqual(["POST /instances/domotique/stop?type=vm", "POST /instances/web/stop?type=ctr"]);
});

test("keeps the children with their parent", async () => {
  visit("/instances");
  await expect.element(tree().getByRole("link", { name: /^En marche mqtt/ })).toBeVisible();
  await tree().getByRole("button", { name: "Replier domotique" }).click();
  await expect.element(tree().getByRole("link", { name: /mqtt/ })).not.toBeInTheDocument();
  await tree().getByRole("button", { name: "Déplier domotique" }).click();
  // Nobody adopts what runs in a VM.
  await expect.element(main().getByText("domotique/ancien")).toBeVisible();
  await expect
    .element(main().getByRole("button", { name: "Adopter domotique/ancien" }))
    .not.toBeInTheDocument();
  await expect.element(main().getByRole("button", { name: "Adopter media" })).toBeVisible();
});

test("does not count twice what runs inside", async () => {
  server.load.instances.push({
    name: "domotique/mqtt",
    type: "ctr",
    cpu: 0.7,
    memory: 2 * GiB,
    resident: 2 * GiB,
  });
  visit("/");
  await expect.element(main().getByRole("heading", { name: "Qui occupe la machine" })).toBeVisible();
  await expect
    .element(
      main()
        .getByRole("link", { name: /domotique/ })
        .first(),
    )
    .toBeVisible();
  await expect.element(main().getByRole("link", { name: /mqtt/ })).not.toBeInTheDocument();
});

test("explains a parent that is stopped or silent", async () => {
  Object.assign(known("domotique") ?? {}, { state: "stopped" });
  Object.assign(known("domotique/mqtt") ?? {}, { state: "stopped" });
  visit("/instances/domotique%2Fmqtt");
  await expect.element(main().getByText("domotique, où tourne cette instance, est arrêtée")).toBeVisible();
  await expect
    .element(main().getByRole("button", { name: "Démarrer", exact: true }))
    .toHaveAttribute("aria-disabled", "true");
  await accessible();

  Object.assign(known("domotique") ?? {}, {
    state: "running",
    engines: [{ type: "ctr", engine: "docker", state: "failed", error: "no answer in time" }],
  });
  Object.assign(known("domotique/mqtt") ?? {}, { state: "unknown" });
  server.emit("instance");
  await expect.element(main().getByText("Le moteur de domotique ne répond pas")).toBeVisible();
  await main().getByRole("link", { name: "Ouvrir domotique" }).click();
  await expect
    .element(main().getByText("vfctl setup-script domotique | ssh debian@192.168.122.65 sudo sh"))
    .toBeVisible();
  await accessible();
  await main().getByRole("button", { name: "Arrêter", exact: true }).click();
  await expect.element(alert().getByText(/Un moteur à l'intérieur ne répond pas/)).toBeVisible();
});

test("copies an instance next to the original", async () => {
  Object.assign(known("domotique/mqtt") ?? {}, { state: "stopped" });
  visit("/instances/domotique%2Fmqtt");
  await (await fromMenu("Cloner")).click();
  await expect.element(dialog().getByRole("textbox", { name: "Nom de la copie" })).toHaveValue("mqtt-copie");
  await dialog().getByRole("button", { name: "Cloner", exact: true }).click();
  await expect
    .poll(() => server.asked)
    .toEqual([
      {
        path: "/instances/domotique/mqtt/clone",
        body: { name: "domotique/mqtt-copie", group: "maison" },
      },
    ]);
});

test("forgets an instance whose engine is gone", async () => {
  Object.assign(known("domotique") ?? {}, {
    engines: [{ type: "ctr", engine: "docker", state: "failed", error: "gone" }],
  });
  Object.assign(known("domotique/mqtt") ?? {}, { state: "unknown" });
  visit("/instances/domotique%2Fmqtt");
  await (await fromMenu("Supprimer")).click();
  await expect.element(alert().getByText(/VirtualFleet va seulement oublier cette instance/)).toBeVisible();
  await expect.element(alert().getByRole("checkbox")).not.toBeInTheDocument();
  await accessible();
  await alert().getByRole("textbox").fill("domotique/mqtt");
  await alert().getByRole("button", { name: "Supprimer" }).click();
  await expect.poll(() => server.requests).toContain("DELETE /instances/domotique/mqtt?type=ctr&forget=true");
});

test("warns when nobody knows what goes away with an instance", async () => {
  Object.assign(known("domotique") ?? {}, {
    engines: [{ type: "ctr", engine: "docker", state: "failed", error: "gone" }],
  });
  visit("/instances/domotique");
  await (await fromMenu("Supprimer")).click();
  await expect.element(alert().getByText(/Un moteur à l'intérieur ne répond pas/)).toBeVisible();
});
