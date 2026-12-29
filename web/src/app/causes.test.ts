import { expect, test } from "vitest";
import { en } from "@/i18n/en";
import { fr } from "@/i18n/fr";
import { causeText } from "./causes";

test.each([
  ["docker: write /var/lib/docker/tmp: no space left on device", "Il n'y a plus de place sur le disque."],
  ["not enough memory on the node", "Il n'y a pas assez de mémoire sur le nœud."],
  [
    "docker: driver failed programming external connectivity: Bind for 0.0.0.0:8080 failed: port is already allocated",
    "Le port 8080 est déjà pris.",
  ],
  ["listen tcp 0.0.0.0:80: bind: address already in use", "Le port 80 est déjà pris."],
  [
    'pull image "acme/site": docker: pull access denied for acme/site, repository does not exist',
    "Le registre refuse cette image : elle est privée, ou son nom est faux.",
  ],
  [
    'pull image "postgres:99": docker: manifest for postgres:99 not found',
    "Cette image ou cette version n'existe pas.",
  ],
  [
    "Get https://registry.example.org/v2/: dial tcp: lookup registry.example.org on 10.0.0.1:53: no such host",
    "Le nom registry.example.org est introuvable.",
  ],
  ["it ended with code 3", "Le programme s'est terminé sur une erreur (code 3)."],
])("says %s in French", (error, text) => expect(causeText(fr, error)).toBe(text));

test("keeps a cause that it does not know", () => {
  expect(causeText(fr, "domain is already defined with uuid 42")).toBe(
    "domain is already defined with uuid 42",
  );
  expect(causeText(en, "it ended with code 3")).toBe("The program ended with an error (code 3).");
});
