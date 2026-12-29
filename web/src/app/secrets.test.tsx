import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import type { SharedSecret } from "@/api/client";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { app, startServer } from "@/test/server";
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

const secret = (over: Partial<SharedSecret & { value: string }> & Pick<SharedSecret, "name">) => ({
  group: "default",
  value: "ancienne",
  created_at: "2026-12-01T10:00:00Z",
  changed_at: "2026-12-01T10:00:00Z",
  uses: [],
  ...over,
});
const dialog = (name?: string) => page.getByRole("dialog", name ? { name } : undefined);
const alert = () => page.getByRole("alertdialog");
const button = (name: string | RegExp) => page.getByRole("button", { name, exact: true });
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const item = (name: string | RegExp) => page.getByRole("menuitem", { name });

test("adds a secret to a group, with a generated value", async () => {
  visit("/settings");
  await page.getByRole("link", { name: "Secrets" }).click();
  await expect.element(page.getByText("Aucun secret partagé")).toBeVisible();
  await button("Ajouter un secret").click();
  await inside("Ajouter le secret").click();
  await expect.element(dialog().getByText("Donnez une valeur, ou générez-la.")).toBeVisible();
  await dialog().getByRole("combobox", { name: "Groupe ou projet" }).click();
  await page.getByRole("option", { name: "maison" }).click();
  await dialog().getByRole("textbox", { name: "Nom" }).fill("db-password");
  await inside("Générer une valeur").click();
  await dialog()
    .getByRole("textbox", { name: /À quoi il sert/ })
    .fill("Base de la domotique");
  await expect
    .element(
      dialog().getByText("vfctl add secret maison/db-password file=SECRET_FILE 'desc=Base de la domotique'"),
    )
    .toBeVisible();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/secret.png" });
  await inside("Ajouter le secret").click();
  await expect.element(page.getByText("Le secret db-password est ajouté")).toBeVisible();
  expect(server.asked[0]).toEqual({
    path: "/groups/maison/secrets",
    body: {
      name: "db-password",
      value: expect.stringMatching(/^\w{32}$/),
      description: "Base de la domotique",
    },
  });
  await expect.element(page.getByRole("cell", { name: "Personne" })).toBeVisible();
  await accessible();
});

test("a key keeps its lines", async () => {
  visit("/settings/secrets");
  await button("Ajouter un secret").click();
  await dialog().getByRole("textbox", { name: "Nom" }).fill("cle");
  await dialog().getByLabelText("Valeur", { exact: true }).click();
  const data = new DataTransfer();
  data.setData("text", "-----BEGIN-----\nabc\n-----END-----\n");
  // Firefox gives an empty clipboard to an event made by a page, unlike to a real paste.
  const paste = new ClipboardEvent("paste", { bubbles: true, cancelable: true });
  Object.defineProperty(paste, "clipboardData", { value: data });
  document.activeElement?.dispatchEvent(paste);
  await expect
    .element(dialog().getByRole("textbox", { name: "Valeur" }))
    .toHaveValue("-----BEGIN-----\nabc\n-----END-----\n");
  await inside("Ajouter le secret").click();
  await expect
    .poll(() => server.asked[0]?.body)
    .toEqual({ name: "cle", value: "-----BEGIN-----\nabc\n-----END-----\n" });
});

test("offers to relaunch what has an earlier value", async () => {
  server.secrets = [
    secret({
      name: "db-password",
      uses: [
        { instance: "web", variables: ["DB_PASSWORD"], stale: false },
        { app: "boutique", variables: ["PGPASSWORD"], stale: false },
      ],
    }),
  ];
  visit("/settings/secrets");
  const menu = button("Actions du secret default/db-password");
  await menu.click();
  await expect.element(item(/^Supprimer/)).toHaveAttribute("aria-disabled", "true");
  await item("Modifier").click();
  await expect.element(inside("Enregistrer")).toBeDisabled();
  await dialog().getByLabelText("Nouvelle valeur", { exact: true }).fill("neuve");
  await inside("Enregistrer").click();
  await expect.element(dialog("Donner la nouvelle valeur de db-password")).toBeVisible();
  expect(server.asked[0]?.body).toEqual({ value: "neuve" });
  await expect.element(dialog().getByText("vfctl relaunch default/db-password")).toBeVisible();
  await accessible();
  await dialog().getByRole("checkbox", { name: "web" }).click();
  await expect.element(dialog().getByText("vfctl relaunch default/db-password app/boutique")).toBeVisible();
  await inside("Relancer (1)").click();
  await expect.element(page.getByText("La relance a commencé")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/groups/default/secrets/db-password/relaunch",
    body: { instances: [], apps: ["boutique"] },
  });
  await expect.element(page.getByText("À relancer")).toBeVisible();
  await page.screenshot({ path: "../../.vitest/shots/secrets.png" });
  await button("Relancer").click();
  await inside("Plus tard").click();
  await accessible();
});

test("shows a value to an administrator, and deletes a secret", async () => {
  server.secrets = [secret({ name: "jeton", value: "s3cr3t" })];
  visit("/settings/secrets");
  const menu = button("Actions du secret default/jeton");
  await menu.click();
  await item("Voir la valeur").click();
  await expect.element(dialog().getByText("s3cr3t")).toBeVisible();
  await accessible();
  await inside("Fermer").last().click();
  await expect.element(page.getByText("s3cr3t")).not.toBeInTheDocument();
  await menu.click();
  await item("Supprimer").click();
  await alert().getByRole("button", { name: "Supprimer" }).click();
  await expect.element(page.getByText("Aucun secret partagé")).toBeVisible();
});

test("an operator does not see them", async () => {
  server.role = "operator";
  server.secrets = [secret({ name: "jeton" })];
  visit("/settings/secrets");
  await expect.element(page.getByText(/Il faut le rôle Administrateur/).last()).toBeVisible();
  await expect.element(page.getByText("jeton")).not.toBeInTheDocument();
  expect(server.requests.filter((r) => r.includes("/secrets"))).toEqual([]);
});

test("a variable of a container takes a secret, made on the spot", async () => {
  server.secrets = [secret({ name: "ailleurs", group: "maison" })];
  visit("/instances/web");
  await button("Modifier").click();
  await inside("Ajouter une variable").click();
  await userEvent.keyboard("DB_PASSWORD");
  await inside("Prendre un secret partagé").last().click();
  await expect.element(dialog().getByText("Le groupe default n'a encore aucun secret.")).toBeVisible();
  await accessible();
  await inside("Ajouter un secret").click();
  const small = dialog("Ajouter un secret");
  await expect.element(small.getByRole("textbox", { name: "Nom" })).toHaveValue("db-password");
  await small.getByRole("button", { name: "Générer une valeur" }).click();
  await small.getByRole("button", { name: "Ajouter le secret" }).click();
  await expect.element(small).not.toBeInTheDocument();
  await expect
    .element(dialog().getByRole("combobox", { name: "Secret partagé" }))
    .toHaveTextContent("db-password");
  await expect.element(dialog().getByText(/env-secret\.DB_PASSWORD=db-password/)).toBeVisible();
  await inside("Enregistrer et recréer").click();
  await expect
    .poll(() => server.asked.at(-1))
    .toEqual({ path: "/instances/web?restart=true", body: { env_secrets: { DB_PASSWORD: "db-password" } } });
});

test("a container takes a secret in a file", async () => {
  server.secrets = [secret({ name: "db-password" })];
  visit("/instances/web");
  await button("Modifier").click();
  await inside("Ajouter une variable").click();
  await inside("Prendre un secret partagé").last().click();
  await dialog().getByRole("combobox", { name: "Secret partagé" }).click();
  await page.getByRole("option", { name: /db-password/ }).click();
  await dialog().getByRole("checkbox", { name: "Remettre dans un fichier" }).click();
  await expect
    .element(dialog().getByRole("textbox", { name: "Chemin du fichier" }))
    .toHaveValue("/run/secrets/db-password");
  await expect
    .element(dialog().getByText(/POSTGRES_PASSWORD_FILE=\/run\/secrets\/db-password/))
    .toBeVisible();
  await accessible();
  await page.screenshot({ path: "../../.vitest/shots/secret-file.png" });
  await inside("Enregistrer et recréer").click();
  await expect
    .poll(() => server.asked.at(-1))
    .toEqual({
      path: "/instances/web?restart=true",
      body: { file_secrets: { "/run/secrets/db-password": "db-password" } },
    });
});

test("an app takes the secrets of its project", async () => {
  server.secrets = [
    secret({ name: "api-key", group: "boutique", description: "Clé de paiement" }),
    secret({ name: "ailleurs" }),
  ];
  const shop = app({
    name: "panier",
    project: "boutique",
    secret_names: ["OLD_KEY"],
    shared_secrets: { TOKEN: "api-key" },
  });
  server.projects = [{ name: "boutique", isolated: true, created_at: shop.created_at, apps: [shop] }];
  visit("/projects/boutique");
  await expect
    .element(page.getByRole("region", { name: "Secrets" }).first().getByText("Clé de paiement"))
    .toBeVisible();
  await expect.element(page.getByText("ailleurs")).not.toBeInTheDocument();
  await accessible();
  await page.getByRole("link", { name: "panier" }).first().click();
  await page.getByRole("link", { name: "Configuration" }).click();
  await expect.element(page.getByText("TOKEN (api-key)")).toBeVisible();
  await button("Modifier la construction").click();
  await inside("Prendre un secret partagé").click();
  await dialog().getByRole("combobox", { name: "Secret partagé" }).first().click();
  await expect.element(page.getByRole("option", { name: /ailleurs/ })).not.toBeInTheDocument();
  await page.getByRole("option", { name: /api-key/ }).click();
  await accessible();
  await inside("Enregistrer").click();
  await expect.element(page.getByText("La construction est enregistrée")).toBeVisible();
  expect(server.asked.at(-1)?.body).toEqual({ shared_secrets: { OLD_KEY: "api-key" } });
});
