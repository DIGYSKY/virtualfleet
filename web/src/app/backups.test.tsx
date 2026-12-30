import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { backup, destination, instance, snapshot, startServer } from "@/test/server";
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
const button = (name: string | RegExp) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });

test("adds a destination, then asks to keep the key", async () => {
  visit("/backups?view=destinations");
  await button("Ajouter une destination").click();
  await dialog().getByLabelText("Nom").fill("nas");
  await dialog().getByLabelText("Dossier du nœud").fill("mnt/nas");
  await inside("Ajouter la destination").click();
  await expect.element(dialog().getByText(/Indiquez un chemin complet/)).toBeVisible();
  await dialog().getByLabelText("Dossier du nœud").fill("/mnt/nas");
  await expect.element(dialog().getByText("vfctl add destination nas path=/mnt/nas")).toBeVisible();
  await accessible();
  await inside("Ajouter la destination").click();
  await expect.element(page.getByText("Gardez une copie de la clé des sauvegardes")).toBeVisible();
  await accessible();
  await button("Relire nas pour retrouver des sauvegardes inconnues").click();
  await expect.element(page.getByText(/2 sauvegardes retrouvées, 1 illisible/)).toBeVisible();
  await button("Enregistrer la clé").first().click();
  await expect.element(page.getByText("Gardez une copie de la clé des sauvegardes")).not.toBeInTheDocument();
  await button("Retirer la destination nas").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Retirer" }).click();
  await expect.element(page.getByText("Aucune destination")).toBeVisible();
});

test("adds an S3 storage without ever showing its keys again", async () => {
  visit("/backups?view=destinations");
  await button("Ajouter une destination").click();
  await inside("Un stockage S3").click();
  await inside("Ajouter la destination").click();
  await expect.element(dialog().getByText("Indiquez le bucket.")).toBeVisible();
  await dialog().getByLabelText("Nom").fill("ailleurs");
  await dialog().getByLabelText("Adresse du stockage").fill("http://192.0.2.8:3900");
  await expect.element(dialog().getByText(/joint sans TLS/)).toBeVisible();
  await dialog().getByLabelText("Adresse du stockage").fill("https://s3.example.org");
  await dialog().getByLabelText("Bucket", { exact: true }).fill("sauvegardes");
  await dialog().getByLabelText("Clé d'accès").fill("GK01");
  await dialog().getByLabelText("Clé secrète").fill("tres-secret");
  await dialog().getByLabelText("Débit d'envoi").fill("20");
  await expect
    .element(
      dialog().getByText(
        "vfctl add destination ailleurs endpoint=https://s3.example.org bucket=sauvegardes keys-file=s3.keys limit=20",
      ),
    )
    .toBeVisible();
  await accessible();
  await inside("Ajouter la destination").click();
  await expect.element(page.getByText("s3://s3.example.org/sauvegardes")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    s3: {
      endpoint: "https://s3.example.org",
      bucket: "sauvegardes",
      access_key: "GK01",
      secret_key: "tres-secret",
      upload_limit: 20,
    },
  });
  await button("Modifier la destination ailleurs").click();
  await expect.element(dialog().getByLabelText("Clé secrète")).toHaveValue("");
  await expect.element(dialog().getByText(/Laissez les deux clés vides/)).toBeVisible();
  await dialog().getByLabelText("Débit d'envoi").fill("");
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("La destination ailleurs est modifiée")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({
    s3: { endpoint: "https://s3.example.org", bucket: "sauvegardes", region: "garage" },
  });
});

test("sends a schedule to two destinations", async () => {
  server.destinations = [destination({ name: "nas" }), destination({ name: "ailleurs" })];
  visit("/backups?view=schedules");
  await button("Créer un plan").click();
  await dialog().getByLabelText("Nom").fill("nuit");
  await dialog().getByRole("combobox", { name: "Et vers" }).click();
  await page.getByRole("option", { name: "ailleurs" }).click();
  await expect.element(dialog().getByText(/to=nas,ailleurs/)).toBeVisible();
  await accessible();
  await inside("Enregistrer le plan").click();
  await expect.element(page.getByText("vers nas, ailleurs")).toBeVisible();
  expect(server.asked.at(-1)?.body).toMatchObject({ destination: "nas", copy_to: "ailleurs" });
});

test("creates a schedule, changes it and deletes it", async () => {
  server.destinations = [destination({ name: "nas" })];
  visit("/backups?view=schedules");
  await button("Créer un plan").click();
  await inside("Enregistrer le plan").click();
  await expect.element(dialog().getByLabelText("Nom")).toHaveFocus();
  await dialog().getByLabelText("Nom").fill("nuit");
  await dialog().getByRole("checkbox", { name: "tableur" }).click();
  await dialog().getByRole("checkbox", { name: "Dimanche" }).click();
  await accessible();
  await inside("Enregistrer le plan").click();
  await expect.element(page.getByText("Tout, L'état de VirtualFleet, sauf tableur")).toBeVisible();
  expect(server.asked.at(-1)?.body).toMatchObject({
    all: true,
    except: ["tableur"],
    keep: 14,
    time: "02:00",
  });
  await accessible();
  await button("Lancer maintenant le plan nuit").click();
  await expect.element(page.getByText("Ses sauvegardes attendent leur tour")).toBeVisible();
  await button("Modifier le plan nuit").click();
  await inside("Un choix d'instances et de groupes").click();
  await dialog().getByRole("checkbox", { name: "maison" }).click();
  await inside("Enregistrer le plan").click();
  await expect.element(page.getByText("Groupe maison, L'état de VirtualFleet")).toBeVisible();
  expect(server.asked.at(-1)?.body).not.toHaveProperty("all");
  await button("Supprimer le plan nuit").click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("Aucun plan")).toBeVisible();
});

test("saves an instance from its page", async () => {
  server.destinations = [destination({ name: "nas" })];
  visit("/instances/web?view=backups");
  await button("Sauvegarder").click();
  await expect.element(dialog().getByText("vfctl backup web to=nas")).toBeVisible();
  await dialog().getByRole("combobox", { name: "Pendant la copie" }).click();
  await page.getByRole("option", { name: "Arrêtée proprement, puis redémarrée" }).click();
  await accessible();
  await inside("Sauvegarder").click();
  await expect.element(page.getByText("En attente").first()).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/instances/web/backups",
    body: { destination: "nas", mode: "stop" },
  });
});

test("restores beside first", async () => {
  server.backups = [backup({ id: "0000-aaaa1111" })];
  visit("/backups");
  await button(/^Restaurer la sauvegarde de web/).click();
  await expect.element(dialog().getByText("vfctl restore aaaa1111 as=web-restauree")).toBeVisible();
  await expect.element(inside("Restaurer")).toBeEnabled();
  await accessible();
  await inside("Restaurer").click();
  await expect.element(dialog()).not.toBeInTheDocument();
  expect(server.asked.at(-1)?.body).toEqual({ name: "web-restauree" });
});

test("replaces the data only after saying what is lost", async () => {
  server.backups = [backup({ id: "0000-aaaa1111" })];
  visit("/backups");
  await button(/^Restaurer la sauvegarde de web/).click();
  await inside("À la place de web").click();
  await expect.element(dialog().getByText(/Ce qu'elle contient aujourd'hui sera remplacé/)).toBeVisible();
  await expect.element(dialog().getByText("a reminder of the server")).toBeVisible();
  await expect.element(inside("Remplacer ses données")).toBeEnabled();
  await dialog().getByRole("checkbox").click();
  await expect.element(dialog().getByText(/sera perdu, sans retour possible/)).toBeVisible();
  await expect.element(inside("Remplacer ses données")).toBeDisabled();
  await accessible();
  await dialog()
    .getByLabelText(/Pour confirmer/)
    .fill("web");
  await expect.element(inside("Remplacer ses données")).toBeEnabled();
  await inside("Remplacer ses données").click();
  await expect.element(dialog()).not.toBeInTheDocument();
  expect(server.asked.at(-1)?.body).toEqual({ safety: false, restart: true });
});

const base = instance({ name: "base", image: "postgres:17", ownership: "managed" });
const exported = backup({
  id: "0000-aaaa1111",
  instance: "base",
  export: { database: "postgresql", size: 2 * 1024 ** 2 },
});

test("offers once to export the databases", async () => {
  server.instances = [
    { ...base, exportable: "postgresql" },
    { ...base, name: "vieille", image: "mariadb:12", exportable: "mariadb" },
    instance({ name: "web" }),
  ];
  visit("/backups");
  await expect.element(page.getByText(/2 bases de données sont sauvegardées sans export/)).toBeVisible();
  await accessible();
  await button("Exporter avant chaque sauvegarde").click();
  await expect.element(page.getByText(/la prochaine sauvegarde aura un export/)).toBeVisible();
  expect(server.asked.map((a) => a.body)).toEqual([
    { backup_export: "postgresql" },
    { backup_export: "mariadb" },
  ]);
});

test("takes no for an answer", async () => {
  server.instances = [{ ...base, exportable: "postgresql" }];
  visit("/instances/base?view=backups");
  await expect
    .element(page.getByText("base est sauvegardée sans export de sa base de données"))
    .toBeVisible();
  await button("Non merci").click();
  await expect.element(page.getByText(/C'est noté/)).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ backup_export: "none" });
});

test("shows the export of a backup, and one that failed", async () => {
  server.backups = [
    exported,
    backup({
      id: "0000-bbbb2222",
      export: { size: 0, error: "no luck" },
      warnings: ["the export failed: no luck"],
    }),
  ];
  visit("/backups");
  await expect.element(page.getByText(/Avec un export de 2\sMo/)).toBeVisible();
  await expect.element(page.getByText("L'export a échoué")).toBeVisible();
  await accessible();
  await button(/^Actions pour la sauvegarde de web/).click();
  await expect.element(page.getByRole("menuitem", { name: "Relire en entier" })).toBeVisible();
  await expect.element(page.getByRole("menuitem", { name: "Télécharger l'export" })).not.toBeInTheDocument();
});

test("asks to try the backups, and shows what became of it", async () => {
  server.destinations = [destination({ name: "nas" })];
  const started_at = "2026-12-29T02:10:00Z";
  server.backups = [
    backup({ id: "0000-aaaa1111", trial: { status: "succeeded", started_at } }),
    backup({
      id: "0000-bbbb2222",
      instance: "base",
      trial: {
        status: "failed",
        started_at,
        error: "the copy started, then stopped with the code 7\nno such table",
        notes: ["it was tried without the directory /srv of the node"],
      },
    }),
  ];
  visit("/backups");
  await expect.element(page.getByText("Restauration essayée, la copie marche")).toBeVisible();
  await page.getByText("Restauration essayée, la copie ne marche pas").click();
  await expect.element(page.getByText("no such table")).toBeVisible();
  await expect.element(page.getByText(/without the directory \/srv/)).toBeVisible();
  await accessible();

  visit("/backups?view=schedules");
  await button("Créer un plan").click();
  await dialog().getByLabelText("Nom").fill("nuit");
  await dialog().getByRole("checkbox", { name: "Essayer une restauration une fois par mois" }).click();
  await expect.element(dialog().getByText(/trial=yes/)).toBeVisible();
  await accessible();
  await inside("Enregistrer le plan").click();
  await expect.element(page.getByText("Restauration essayée chaque mois")).toBeVisible();
  expect(server.asked.at(-1)?.body).toMatchObject({ trial: true });
});

test("loads only the database, in a newer version", async () => {
  server.instances = [base, { ...base, name: "base18", image: "postgres:18" }, instance({ name: "web" })];
  server.backups = [exported];
  visit("/backups");
  await button(/^Restaurer la sauvegarde de base/).click();
  await inside("Seulement la base de données").click();
  await expect.element(dialog().getByText("vfctl restore aaaa1111 export=yes into=base")).toBeVisible();
  await dialog().getByRole("combobox", { name: "Dans" }).click();
  await expect.element(page.getByRole("option", { name: /web/ })).not.toBeInTheDocument();
  await page.getByRole("option", { name: "base18 (postgres:18)" }).click();
  await expect.element(dialog().getByText(/La base de base18 redevient/)).toBeVisible();
  await accessible();
  await expect.element(inside("Remplacer la base")).toBeEnabled();
  await inside("Remplacer la base").click();
  await expect.element(dialog()).not.toBeInTheDocument();
  expect(server.asked.at(-1)?.body).toEqual({ safety: true, export: true, into: "base18", restart: true });
});

test("a deleted database can go into another one", async () => {
  server.backups = [{ ...exported, exists: false }];
  visit("/backups");
  await button(/^Restaurer la sauvegarde de base/).click();
  await inside("Seulement la base de données").click();
  await expect.element(dialog().getByText(/Aucune base du même type/)).toBeVisible();
  await expect.element(inside("Remplacer la base")).toBeDisabled();
  await accessible();
});

test("a refused restore cannot be asked for", async () => {
  server.refusal = "another container uses the volume";
  server.backups = [backup({ id: "0000-aaaa1111" })];
  visit("/backups");
  await button(/^Restaurer la sauvegarde de web/).click();
  await expect.element(dialog().getByText(/another container uses the volume/)).toBeVisible();
  await expect.element(inside("Restaurer")).toBeDisabled();
});

test("the last backup of a deleted instance asks for its name", async () => {
  server.backups = [
    backup({
      id: "0000-aaaa1111",
      instance: "vieux",
      exists: false,
      warnings: ["the directory /srv is not saved"],
    }),
    backup({ id: "0000-bbbb2222", status: "failed", error: "no room", size: 0 }),
    backup({ id: "0000-cccc3333", error: "the file data.tar is damaged" }),
    backup({ id: "0000-dddd4444", state: true, instance: "virtualfleet-state" }),
  ];
  visit("/backups");
  await expect.element(page.getByText("Abîmée")).toBeVisible();
  await expect.element(page.getByText("no room")).toBeVisible();
  await accessible();
  await button(/^Actions pour la sauvegarde de vieux/).click();
  await page.getByRole("menuitem", { name: "Supprimer" }).click();
  const alert = page.getByRole("alertdialog");
  await expect.element(alert.getByText(/peut-être tout ce qu'il en reste/)).toBeVisible();
  await expect.element(alert.getByRole("button", { name: "Supprimer" })).toBeDisabled();
  await alert.getByRole("textbox").fill("vieux");
  await alert.getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("La sauvegarde de vieux est supprimée")).toBeVisible();
});

test("takes a snapshot of a VM, goes back to it and deletes it", async () => {
  server.instances = [instance({ name: "dev", type: "vm" })];
  server.snapshots = [
    snapshot({ name: "avant", instance: "dev", needed_by: ["before-1"] }),
    snapshot({ name: "perdu", instance: "dev", status: "lost" }),
  ];
  visit("/instances/dev?view=backups");
  await expect.element(page.getByText("Perdu par libvirt")).toBeVisible();
  await expect.element(button("Revenir à l'instantané perdu")).toBeDisabled();
  await accessible();
  await button("Prendre un instantané").click();
  await dialog().getByLabelText("Nom").fill("avant");
  await expect.element(dialog().getByText("Un instantané porte déjà ce nom.")).toBeVisible();
  await dialog().getByLabelText("Nom").fill("propre");
  await expect.element(dialog().getByText("vfctl snapshot dev name=propre")).toBeVisible();
  await accessible();
  await inside("Prendre un instantané").click();
  await expect.element(page.getByText("Point de départ actuel")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ name: "propre" });

  const sure = page.getByRole("alertdialog");
  await button("Revenir à l'instantané propre").click();
  await accessible();
  await sure.getByRole("checkbox").click();
  await expect.element(sure.getByText(/sera perdu, sans retour possible/)).toBeVisible();
  await expect.element(sure.getByRole("button", { name: "Revenir" })).toBeDisabled();
  await sure.getByRole("checkbox").click();
  await sure.getByRole("button", { name: "Revenir" }).click();
  await expect.element(sure).not.toBeInTheDocument();
  expect(server.asked.at(-1)?.body).toEqual({ safety: true, restart: true });

  await button("Supprimer l'instantané propre").click();
  await sure.getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("propre", { exact: true })).not.toBeInTheDocument();
});

test("a container has no snapshots", async () => {
  server.instances = [instance({ name: "web" })];
  visit("/instances/web?view=backups");
  await expect.element(page.getByText("Cette instance n'a aucune sauvegarde")).toBeVisible();
  await expect.element(page.getByText("Instantanés")).not.toBeInTheDocument();
});

const holding = {
  "/": [{ path: "/data", kind: "directory" as const }],
  "/data": [
    { path: "/data/photos", kind: "directory" as const, modified_at: "2026-12-20T10:00:00Z" },
    { path: "/data/l'été.txt", kind: "file" as const, size: 2048, modified_at: "2026-12-21T10:00:00Z" },
    { path: "/data/last", kind: "link" as const, target: "photos" },
  ],
  "/data/photos": [],
};

test("browses the files of a backup, and puts one back", async () => {
  server.backups = [backup({ id: "0000-files", instance: "tableur" })];
  server.files = { state: "ready", items: holding };
  visit("/backups");
  await button(/Actions pour la sauvegarde de tableur/).click();
  await page.getByRole("menuitem", { name: "Parcourir les fichiers" }).click();
  await inside("/data/").click();
  await expect.element(dialog().getByText("Lien vers photos")).toBeVisible();
  await expect.element(dialog().getByText("vfctl files 00-files /data")).toBeVisible();
  await expect.element(inside("Télécharger /data/l'été.txt")).toBeVisible();
  await expect.element(inside("Télécharger /data/last")).not.toBeInTheDocument();
  await accessible();
  await inside("photos/").click();
  await expect.element(dialog().getByText("Ce dossier est vide")).toBeVisible();
  await inside("data").click();

  await inside("Remettre en place /data/l'été.txt").click();
  const sure = page.getByRole("alertdialog");
  await expect.element(sure.getByText(/file='\/data\/l'\\''été.txt'/)).toBeVisible();
  await expect.element(sure.getByText(/ce fichier redevient ce qu'il était/)).toBeVisible();
  await accessible();
  await sure.getByRole("button", { name: "Remettre en place" }).click();
  await expect.element(sure).not.toBeInTheDocument();
  expect(server.asked.at(-1)?.body).toEqual({ file: "/data/l'été.txt", safety: true });
});

test("reads an old backup before it shows its files", async () => {
  server.destinations = [
    destination({ name: "nas", s3: { endpoint: "https://s3.example.org", region: "garage", bucket: "b" } }),
  ];
  server.backups = [backup({ id: "0000-files", instance: "tableur", destination: "nas", exists: false })];
  server.files = { state: "unread", size: 3 * 1024 ** 3, read: 1024 ** 3, items: holding };
  visit("/backups");
  await button(/Actions pour la sauvegarde de tableur/).click();
  await page.getByRole("menuitem", { name: "Parcourir les fichiers" }).click();
  await expect.element(dialog().getByText(/lire en entier : 3\sGo/)).toBeVisible();
  await expect.element(dialog().getByText(/peut facturer cette lecture/)).toBeVisible();
  await accessible();
  await inside("Lire la sauvegarde").click();
  await expect.element(dialog().getByText(/1\sGo lus sur 3\sGo/)).toBeVisible();
  server.files.state = "ready";
  await inside("/data/").click();
  // It no longer exists: nothing can go back.
  await expect.element(inside("Télécharger /data/photos")).toBeVisible();
  await expect.element(inside("Remettre en place /data/photos")).not.toBeInTheDocument();
});

test("only offers the files of the containers", async () => {
  server.backups = [backup({ id: "0000-files", instance: "sauvegarde", type: "vm" })];
  visit("/backups");
  await button(/Actions pour la sauvegarde de sauvegarde/).click();
  await expect.element(page.getByRole("menuitem", { name: "Relire en entier" })).toBeVisible();
  await expect
    .element(page.getByRole("menuitem", { name: "Parcourir les fichiers" }))
    .not.toBeInTheDocument();
});
