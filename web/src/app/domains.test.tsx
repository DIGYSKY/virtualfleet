import { createMemoryHistory } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { newQueryClient } from "@/api/queries";
import { accessible } from "@/test/accessible";
import { fromMenu } from "@/test/menu";
import { domain, entrypoint, startServer, subdomain } from "@/test/server";
import { App, newRouter } from "./App";
import { dnsProviders } from "./dnsProviders";
import {
  addressesFor,
  checkDestination,
  choicesFor,
  destinationOf,
  domainOf,
  hostIn,
  nameIn,
  toLeadsTo,
} from "./domains";
import "@/styles/index.css";
import { fr } from "@/i18n/fr";

let server: ReturnType<typeof startServer>;
let root: Root | undefined;

beforeEach(() => {
  localStorage.clear();
  localStorage.setItem("virtualfleet.locale", "fr");
  server = startServer();
});
afterEach(async () => {
  await page.viewport(1280, 900);
  root?.unmount();
  root = undefined;
  document.body.innerHTML = "";
  server.stop();
});

function visit(address: string) {
  const container = document.createElement("div");
  container.id = "root";
  document.body.append(container);
  const router = newRouter(createMemoryHistory({ initialEntries: [address] }));
  root = createRoot(container);
  root.render(<App router={router} client={newQueryClient()} />);
  return router;
}

const button = (name: string | RegExp) => page.getByRole("button", { name, exact: true });
const text = (words: string | RegExp) => page.getByText(words, { exact: true });
const dialog = () => page.getByRole("dialog");
const inside = (name: string) => dialog().getByRole("button", { name, exact: true });
const field = (name: string) => dialog().getByRole("textbox", { name, exact: true });

async function choose(name: string, option: string) {
  await dialog().getByRole("combobox", { name, exact: true }).click();
  await page.getByRole("option", { name: option, exact: true }).click();
}

/** An access and a domain that VirtualFleet manages. */
function withDomain() {
  server.dnsAccesses = [
    { name: "ovh", type: "ovh", region: "eu", changed_at: "2026-12-22T12:00:00Z", domains: ["exemple.fr"] },
  ];
  server.domains = [domain({ name: "exemple.fr", subdomains: 1 })];
}

test("cuts and joins names", () => {
  expect(nameIn("blog.exemple.fr", "exemple.fr")).toBe("blog");
  expect(nameIn("exemple.fr", "exemple.fr")).toBe("@");
  expect(nameIn("mauvais-exemple.fr", "exemple.fr")).toBeUndefined();
  expect(hostIn("@", "exemple.fr")).toBe("exemple.fr");
  expect(hostIn("Blog.exemple.fr", "exemple.fr")).toBe("blog.exemple.fr");
  expect(hostIn("", "exemple.fr")).toBe("");
  const domains = [domain({ name: "exemple.fr" }), domain({ name: "labo.exemple.fr" })];
  expect(domainOf("a.labo.exemple.fr", domains)).toBe("labo.exemple.fr");
  expect(domainOf("ailleurs.fr", domains)).toBeUndefined();
});

test("reads and writes destinations", () => {
  for (const list of [["ipv4", "ipv6"], ["ipv6"], ["192.0.2.1", "2001:db8::1"]]) {
    expect(toLeadsTo(destinationOf(list))).toEqual(list);
  }
  expect(toLeadsTo(destinationOf(["ipv4"], true))).toEqual([]);
  expect(checkDestination({ where: "other", addresses: "192.0.2.1, 2001:db8::1" }, fr)).toBeUndefined();
  expect(checkDestination({ where: "other", addresses: "ailleurs.fr" }, fr)).toBe(fr.domains.badAddresses);
  expect(checkDestination({ where: "other", addresses: " " }, fr)).toBe(fr.domains.badAddresses);
});

test("says which addresses a choice stands for", () => {
  const node = domain({ name: "exemple.fr", addresses: ["*AAAA", "192.0.2.10"] });
  const fixed = domain({ name: "labo.fr", leads_to: ["192.168.1.4"], addresses: ["192.168.1.4"] });
  const both = [fixed, node];
  expect(addressesFor("domain", "labo.fr", both, fr)).toBe("192.168.1.4");
  expect(addressesFor("domain", "exemple.fr", both, fr)).toBe("192.0.2.10, IPv6 inconnue");
  expect(addressesFor("both", "labo.fr", both, fr)).toBe("192.0.2.10, IPv6 inconnue");
  expect(addressesFor("ipv4", "labo.fr", both, fr)).toBe("192.0.2.10");
  expect(addressesFor("ipv4", "labo.fr", [fixed], fr)).toBeUndefined();
  // A fixed address is not one of the node.
  const mixed = domain({ name: "a.fr", leads_to: ["198.51.100.4", "ipv6"], addresses: ["198.51.100.4"] });
  expect(addressesFor("ipv6", "a.fr", [mixed], fr)).toBe("aucune adresse");
  expect(addressesFor("ipv4", "a.fr", [mixed], fr)).toBeUndefined();
  expect(addressesFor("other", "a.fr", [mixed], fr)).toBeUndefined();
});

test("never offers the same place twice", () => {
  const node = domain({ name: "exemple.fr" });
  const fixed = domain({ name: "labo.fr", leads_to: ["192.168.1.4"] });
  expect(choicesFor(node)).toEqual({ choices: ["domain", "ipv4", "ipv6", "other"], same: "both" });
  expect(choicesFor(fixed)).toEqual({ choices: ["domain", "both", "ipv4", "ipv6", "other"] });
  // What someone chose for this subdomain stays, even if the domain changes later.
  expect(choicesFor(node, "both")).toEqual({ choices: ["both", "ipv4", "ipv6", "other"] });
  expect(choicesFor(node, "ipv4").choices).toContain("ipv4");
});

test("follows a domain that leads elsewhere", async () => {
  withDomain();
  server.domains.push(domain({ name: "labo.fr", leads_to: ["192.168.1.4"], addresses: ["192.168.1.4"] }));
  visit("/domains");
  await button("Ajouter un sous-domaine").click();
  const machine = dialog().getByRole("combobox", { name: "Vers quelle machine ?", exact: true });
  await expect.element(machine).toHaveTextContent("Ce nœud, où tourne VirtualFleet");
  await machine.click();
  await expect.element(page.getByRole("option", { name: /^Ce nœud, où/ })).toBeVisible();
  await expect.element(page.getByRole("option", { name: /réglée pour/ })).not.toBeInTheDocument();
  await accessible();
  await page.getByRole("option", { name: /^Ce nœud, en IPv4 seulement/ }).click();
  await choose("Domaine", "labo.fr");
  await expect.element(machine).toHaveTextContent("Ce nœud, en IPv4 seulement");
  await machine.click();
  await page.getByRole("option", { name: /^La machine réglée pour labo.fr/ }).click();
  await expect.element(dialog().getByText(/^Aujourd'hui : 192\.168\.1\.4\. Si vous changez/)).toBeVisible();
  await field("Sous-domaine").fill("nas");
  await inside("Créer le sous-domaine").click();
  await expect.element(text("nas.labo.fr est en ligne")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({ path: "/subdomains/nas.labo.fr", body: {} });
});

test("asks OVH for keys that open these domains only", () => {
  // The same address as internal/dns/ovh_test.go.
  const { page } = dnsProviders.ovh;
  if (!page.scoped) throw new Error("the page of OVH knows the domains");
  expect(page.of("eu", ["exemple.fr"])).toBe(
    "https://www.ovh.com/auth/api/createToken?GET=/auth/currentCredential" +
      "&GET=/domain/zone/exemple.fr/*&POST=/domain/zone/exemple.fr/*" +
      "&PUT=/domain/zone/exemple.fr/*&DELETE=/domain/zone/exemple.fr/*",
  );
  expect(page.of("ca", [])).toContain("https://ca.ovh.com/");
});

test("goes from the keys to a managed domain", async () => {
  // The address that they had before still leads to them.
  const router = visit("/traffic?view=domains");
  await expect.element(page.getByRole("heading", { name: "Domaines", level: 1 })).toBeVisible();
  expect(router.state.location.href).toBe("/domains");
  const tab = page
    .getByRole("navigation", { name: "Contenu : Réseau" })
    .getByRole("link", { name: /^Domaines/ });
  await expect.element(tab).toHaveAttribute("aria-current", "page");
  await expect.element(text("Ajoutez d'abord un accès à votre fournisseur DNS, plus bas.")).toBeVisible();
  await accessible();

  await button("Ajouter un accès").click();
  await field("Domaines à ouvrir").fill("exemple");
  await expect.element(text("Donnez un domaine complet, par exemple exemple.fr.")).toBeVisible();
  await field("Domaines à ouvrir").fill("exemple.fr");
  await expect
    .element(dialog().getByRole("link", { name: /Créer les clés chez OVH/ }))
    .toHaveAttribute("href", expect.stringContaining("&GET=/domain/zone/exemple.fr/*"));
  await inside("Vérifier et garder").click();
  await expect
    .element(dialog().getByText("Copiez cette clé depuis la page du fournisseur.").first())
    .toBeVisible();
  await dialog().getByLabelText("Application Key", { exact: true }).fill("clé");
  await dialog().getByLabelText("Application Secret", { exact: true }).fill("secret");
  await dialog().getByLabelText("Consumer Key", { exact: true }).fill("refusée");
  await accessible();
  await inside("Vérifier et garder").click();
  await expect.element(dialog().getByText(/OVH refuses these keys/)).toBeVisible();
  await dialog().getByLabelText("Consumer Key", { exact: true }).fill("bonne");
  await inside("Vérifier et garder").click();
  await expect.element(text("L'accès ovh fonctionne")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/dns-accesses/ovh",
    body: {
      type: "ovh",
      region: "eu",
      application_key: "clé",
      application_secret: "secret",
      consumer_key: "bonne",
    },
  });

  // The only domain that the keys open is chosen already.
  await expect.element(dialog().getByText("vfctl add domain exemple.fr dns=ovh to=ipv4,ipv6")).toBeVisible();
  await accessible();
  await inside("Gérer ce domaine").click();
  await expect.element(text("VirtualFleet gère exemple.fr")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/domains/exemple.fr",
    body: { access: "ovh", leads_to: ["ipv4", "ipv6"] },
  });
  await expect.element(text("192.0.2.10, 2001:db8::10")).toBeVisible();
});

test("asks Cloudflare for one token", async () => {
  visit("/domains");
  await button("Ajouter un accès").click();
  await choose("Fournisseur", "Cloudflare");
  // The first access takes the name of its provider.
  await expect.element(field("Nom")).toHaveValue("cloudflare");
  await expect.element(dialog().getByText("Région du compte")).not.toBeInTheDocument();
  await expect.element(dialog().getByText("Domaines à ouvrir")).not.toBeInTheDocument();
  // The same address as internal/dns/cloudflare_test.go.
  await expect
    .element(dialog().getByRole("link", { name: /Créer le jeton chez Cloudflare/ }))
    .toHaveAttribute(
      "href",
      "https://dash.cloudflare.com/profile/api-tokens?permissionGroupKeys=" +
        "%5B%7B%22key%22%3A%22zone%22%2C%22type%22%3A%22read%22%7D%2C%7B%22key%22%3A%22dns%22%2C%22type%22%3A%22edit%22%7D%5D" +
        "&accountId=*&zoneId=all&name=VirtualFleet",
    );
  await inside("Vérifier et garder").click();
  await expect.element(dialog().getByText("Copiez ce jeton depuis la page du fournisseur.")).toBeVisible();
  await dialog().getByLabelText("Jeton d'API", { exact: true }).fill(" jeton ");
  await expect
    .element(dialog().getByText("vfctl add dns cloudflare type=cloudflare keys-file=…"))
    .toBeVisible();
  await accessible();
  await inside("Vérifier et garder").click();
  await expect.element(text("L'accès cloudflare fonctionne")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/dns-accesses/cloudflare",
    body: { type: "cloudflare", token: "jeton" },
  });
  await inside("Annuler").click();
  await expect.element(page.getByRole("cell", { name: "Cloudflare", exact: true })).toBeVisible();
});

test("says when the keys open the whole account", async () => {
  visit("/domains");
  await button("Ajouter un accès").click();
  for (const name of ["GoDaddy", "Hostinger", "IONOS", "Infomaniak", "DigitalOcean"]) {
    await choose("Fournisseur", name);
    await expect.element(dialog().getByText(/Attention : .* ouvre tou/)).toBeVisible();
  }
});

test("takes the whole file of a key of Google Cloud", async () => {
  visit("/domains");
  await button("Ajouter un accès").click();
  await choose("Fournisseur", "Google Cloud DNS");
  await dialog()
    .getByLabelText("Contenu du fichier JSON", { exact: true })
    .fill('{ "type": "service_account" }');
  await accessible();
  await inside("Vérifier et garder").click();
  await expect.element(text("L'accès google fonctionne")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/dns-accesses/google",
    body: { type: "google", service_account: '{ "type": "service_account" }' },
  });
});

test("adds a subdomain, but never over a record of someone else", async () => {
  withDomain();
  server.foreign["www.exemple.fr"] = "203.0.113.7";
  visit("/domains");
  await button("Ajouter un sous-domaine").click();
  await inside("Créer le sous-domaine").click();
  await expect.element(field("Sous-domaine")).toHaveFocus();
  await field("Sous-domaine").fill("www");
  await inside("Créer le sous-domaine").click();
  await expect.element(dialog().getByText(/www.exemple.fr mène déjà à 203.0.113.7/)).toBeVisible();
  await accessible();
  await field("Sous-domaine").fill("blog");
  // The first choice says what it stands for.
  await expect
    .element(dialog().getByText(/^Aujourd'hui : 192\.0\.2\.10, 2001:db8::10\. Si l'adresse Internet/))
    .toBeVisible();
  await choose("Vers quelle machine ?", "Une autre machine");
  await inside("Créer le sous-domaine").click();
  await expect.element(dialog().getByText("Donnez une adresse IP, par exemple 192.0.2.10.")).toBeVisible();
  await field("Adresses").fill("198.51.100.4");
  await expect
    .element(dialog().getByText("vfctl add subdomain blog.exemple.fr to=198.51.100.4"))
    .toBeVisible();
  await inside("Créer le sous-domaine").click();
  await expect.element(text("blog.exemple.fr est en ligne")).toBeVisible();
  expect(server.asked.at(-1)).toEqual({
    path: "/subdomains/blog.exemple.fr",
    body: { leads_to: ["198.51.100.4"] },
  });
});

test("shows what is wrong with a subdomain, and puts it back", async () => {
  withDomain();
  server.subdomains = [
    subdomain({ host: "blog.exemple.fr", state: "changed", records: [{ type: "A", value: "203.0.113.7" }] }),
    subdomain({ host: "panneau.exemple.fr", asked: false, entrypoints: ["VirtualFleet"] }),
    subdomain({
      host: "site.exemple.fr",
      state: "failed",
      problem: "OVH does not answer",
      entrypoints: ["web-in"],
    }),
  ];
  visit("/domains");
  await expect.element(text("Modifié chez le fournisseur")).toBeVisible();
  await expect.element(text("OVH does not answer")).toBeVisible();
  await expect.element(page.getByRole("link", { name: "L'interface de VirtualFleet" })).toBeVisible();
  // It goes away with what needs it.
  await expect.element(button("Supprimer panneau.exemple.fr")).not.toBeInTheDocument();
  await accessible();
  await button("Rétablir blog.exemple.fr").click();
  await expect.element(text("blog.exemple.fr est en ligne")).toBeVisible();
  expect(server.asked.at(-1)?.path).toBe("/subdomains/blog.exemple.fr/repair");
  await button("Supprimer site.exemple.fr").click();
  await expect.element(page.getByText(/Il sert encore à web-in/)).toBeVisible();
  await page.getByRole("alertdialog").getByRole("button", { name: "Supprimer" }).click();
  await expect.element(text("site.exemple.fr est supprimé")).toBeVisible();
});

test("stops managing a domain, and leaves its records", async () => {
  withDomain();
  visit("/domains");
  await button("Ne plus gérer exemple.fr").click();
  await expect.element(page.getByText(/Son sous-domaine reste chez votre fournisseur/)).toBeVisible();
  await page.getByRole("alertdialog").getByRole("button", { name: "Ne plus gérer" }).click();
  await expect.element(text("VirtualFleet ne gère plus exemple.fr")).toBeVisible();
  expect(server.asked.at(-1)?.path).toBe("/domains/exemple.fr?forget=true");
});

test("only shows the domains to a viewer", async () => {
  withDomain();
  server.role = "viewer";
  server.subdomains = [subdomain({ host: "blog.exemple.fr" })];
  visit("/domains");
  await expect.element(text("blog.exemple.fr")).toBeVisible();
  await expect.element(button("Ajouter un sous-domaine")).not.toBeInTheDocument();
  await expect.element(text("Accès aux fournisseurs DNS")).not.toBeInTheDocument();
  await accessible();
});

test("creates an entrypoint on a subdomain", async () => {
  withDomain();
  visit("/traffic");
  await button("Créer un point d'entrée").click();
  await choose("Instance", "web");
  await expect.element(dialog().getByRole("combobox", { name: "Domaine" })).toHaveTextContent("exemple.fr");
  await field("Sous-domaine").fill("blog");
  await expect.element(dialog().getByText(/aucun port n'a besoin d'être ouvert/)).toBeVisible();
  const record = dialog().getByRole("checkbox", { name: "Créer l'enregistrement DNS" });
  await expect.element(record).toBeChecked();
  await accessible();
  await inside("Créer le point d'entrée").click();
  await expect.element(page.getByRole("heading", { name: "web-in", exact: true })).toBeVisible();
  const { entrypoint: made } = server.changes[0] as unknown as { entrypoint: Record<string, unknown> };
  expect(made.host).toBe("blog.exemple.fr");
  // The server decides: it does not touch a record that is there already.
  expect(made).not.toHaveProperty("dns");
});

test("keeps the choice of the record, and another domain possible", async () => {
  withDomain();
  server.entrypoints = [entrypoint({ name: "web-in", host: "blog.exemple.fr", dns: false })];
  visit("/traffic/web-in");
  await button("Modifier l'écoute").click();
  const record = dialog().getByRole("checkbox", { name: "Créer l'enregistrement DNS" });
  await expect.element(record).not.toBeChecked();
  await record.click();
  await expect.element(dialog().getByText(/dns=on/)).toBeVisible();
  await choose("Domaine", "Un autre domaine");
  await field("Domaine").fill("ailleurs.org");
  await expect.element(record).not.toBeInTheDocument();
  await inside("Appliquer").click();
  await expect.element(text("ailleurs.org:443")).toBeVisible();
  expect(server.changes[0]).toMatchObject({ host: "ailleurs.org" });
  expect(server.changes[0]).not.toHaveProperty("dns");
});

test("says on an entrypoint that its subdomain has a problem", async () => {
  withDomain();
  server.entrypoints = [
    entrypoint({
      name: "web-in",
      host: "blog.exemple.fr",
      dns: true,
      subdomain: subdomain({
        host: "blog.exemple.fr",
        state: "changed",
        asked: false,
        entrypoints: ["web-in"],
      }),
    }),
  ];
  server.subdomains = [subdomain({ host: "blog.exemple.fr", state: "changed" })];
  visit("/traffic/web-in");
  await expect.element(text("blog.exemple.fr : Modifié chez le fournisseur")).toBeVisible();
  await accessible();
  await button("Rétablir").click();
  await expect.element(text("blog.exemple.fr est en ligne")).toBeVisible();
  await (await fromMenu("Supprimer")).click();
  await expect
    .element(page.getByText(/enregistrement DNS de blog.exemple.fr est supprimé aussi/))
    .toBeVisible();
});

test("tells the alerts of the databases", async () => {
  server.alerts = [
    {
      id: "c1",
      kind: "connections",
      since: "2026-12-22T12:00:00Z",
      app: "base",
      used: 84,
      limit: 100,
      percent: 84,
      threshold: 80,
    },
  ];
  visit("/");
  await expect.element(text("La base base a 84 connexions sur 100")).toBeVisible();
  await expect.element(text(/activez « Partager les connexions/)).toBeVisible();
});

test("tells the alerts of the subdomains", async () => {
  server.alerts = [
    { id: "s1", kind: "subdomain", since: "2026-12-22T12:00:00Z", host: "blog.exemple.fr" },
    {
      id: "s2",
      kind: "subdomain",
      since: "2026-12-22T12:00:00Z",
      host: "www.exemple.fr",
      error: "no answer",
    },
  ];
  visit("/");
  await expect.element(text("blog.exemple.fr a été modifié chez le fournisseur DNS")).toBeVisible();
  await expect.element(text("Le sous-domaine www.exemple.fr ne peut pas être mis à jour")).toBeVisible();
});

test("says why there is no list of domains, once an access waits for one", async () => {
  // Without an access, the field stays as it was.
  visit("/traffic");
  await button("Créer un point d'entrée").click();
  await expect.element(field("Domaine")).toBeVisible();
  await expect.element(dialog().getByText(/Aucun domaine n'est encore géré/)).not.toBeInTheDocument();
  root?.unmount();
  document.body.innerHTML = "";

  server.dnsAccesses = [
    { name: "ovh", type: "ovh", region: "eu", changed_at: "2026-12-22T12:00:00Z", domains: [] },
  ];
  const router = visit("/traffic");
  await button("Créer un point d'entrée").click();
  await expect.element(dialog().getByText(/Aucun domaine n'est encore géré/)).toBeVisible();
  await accessible();
  await dialog().getByRole("link", { name: "Gérer un domaine" }).click();
  await expect.poll(() => router.state.location.pathname).toBe("/domains");
  await expect.element(button("Gérer un domaine")).toBeVisible();
});
