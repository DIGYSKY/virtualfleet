import { expect, test } from "vitest";
import { type Kind, type Searchable, search } from "./search";

const entries: Searchable[] = [
  { kind: "instances", label: "web-essai", words: ["nginx:1.29"] },
  { kind: "instances", label: "web", words: ["nginx:1.29", "172.17.0.2"] },
  { kind: "instances", label: "intraweb" },
  { kind: "networks", label: "labo" },
  { kind: "actions", label: "Arrêter web" },
  { kind: "actions", label: "Redémarrer web" },
  { kind: "pages", label: "Réseaux" },
];
const found = (text: string) => search(entries, text).map((g) => [g.kind, ...g.items.map((i) => i.label)]);

test("the exact name comes first, then what starts with it", () => {
  expect(found("web")).toEqual([
    ["instances", "web", "web-essai", "intraweb"],
    ["actions", "Arrêter web", "Redémarrer web"],
  ]);
});

test("forgets the accents, the capitals and the order of the words", () => {
  expect(found("ARRETER WEB")).toEqual([["actions", "Arrêter web"]]);
  expect(found("web arret")).toEqual([["actions", "Arrêter web"]]);
  expect(found("reseaux")).toEqual([["pages", "Réseaux"]]);
});

test("finds by image or address too, and nothing without a text", () => {
  expect(found("172.17")).toEqual([["instances", "web"]]);
  expect(found("nginx")).toEqual([["instances", "web-essai", "web"]]);
  expect(found("  ")).toEqual([]);
  expect(found("nulle part")).toEqual([]);
});

test("shows a few of each kind, unless asked for a whole one", () => {
  const many = (count: number): Searchable[] =>
    Array.from({ length: count }, (_, n) => ({ kind: "volumes", label: `donnees-${n}` }));
  const sizes = (count: number, whole?: Kind) =>
    search(many(count), "donnees", whole).map((g) => [g.items.length, g.more]);
  expect(sizes(7)).toEqual([[7, 0]]);
  expect(sizes(8)).toEqual([[6, 2]]);
  expect(sizes(8, "volumes")).toEqual([[8, 0]]);
  expect(sizes(8, "networks")).toEqual([[6, 2]]);
});
