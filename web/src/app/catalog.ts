import type { App, CatalogApp, Instance, Schemas } from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { hasUsers } from "./databaseUsers";
import { check, newDraft } from "./draft";
import { isDomain, type LinkDraft, linkWord, namesOf } from "./projects";

export const categories = [
  "database",
  "storage",
  "tools",
  "security",
  "web",
  "media",
  "analytics",
  "monitoring",
  "automation",
  "ai",
  "communication",
  "business",
  "development",
] as const;

export type Category = (typeof categories)[number];

const plain = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

/** The apps of one part of the catalog that have all the words. */
export function findApps(
  apps: readonly CatalogApp[],
  { community, category, text }: { community: boolean; category: Category | "all"; text: string },
) {
  const words = plain(text).split(/\s+/).filter(Boolean);
  return apps.filter((a) => {
    if (!!a.community !== community || (category !== "all" && a.category !== category)) return false;
    const about = plain(`${a.title} ${a.name} ${a.summary.fr} ${a.summary.en}`);
    return words.every((word) => about.includes(word));
  });
}

/** The name that an app gets from its template: community/ghost gives ghost. */
export const shortName = (template: string) => template.replace(/^.*\//, "").replace(/[^a-z0-9-]/g, "-");

export type InstallDraft = {
  template: string;
  /** Follows the template until it is typed. */
  name?: string;
  line: string;
  domain: string;
  https: boolean;
  answers: Record<string, string>;
};

/** The first free name after the one of the template. */
export function freeName(template: string, taken: readonly string[]) {
  if (!taken.includes(template)) return template;
  let n = 2;
  while (taken.includes(`${template}-${n}`)) n++;
  return `${template}-${n}`;
}

export const newInstall = (a: CatalogApp): InstallDraft => ({
  template: a.name,
  line: a.lines[0]?.line ?? "",
  domain: "",
  https: true,
  answers: Object.fromEntries(a.questions.map((q) => [q.name, q.option ? "false" : (q.default ?? "")])),
});

export function checkInstall(
  d: InstallDraft,
  name: string,
  a: CatalogApp,
  apps: readonly App[],
  instances: readonly Instance[],
  t: Messages,
): Record<string, string> {
  const wrong: Record<string, string> = {};
  // Its containers have its name, then the one of their service.
  const bad = check({ ...newDraft("ctr"), name, image: "x" }, [], t).name;
  if (bad) wrong.name = bad;
  else if (apps.some((o) => o.name === name)) wrong.name = t.apps.taken(name);
  else if (instances.some((i) => i.name === name)) wrong.name = t.create.taken(name);
  const domain = d.domain.trim();
  if (a.domain === "required" && !domain) wrong.domain = t.catalog.needsDomain(a.title);
  else if (domain && !isDomain(domain)) wrong.domain = t.apps.badDomain;
  for (const q of a.questions)
    if (!q.optional && !d.answers[q.name]?.trim()) wrong[`answer.${q.name}`] = t.catalog.missing;
  return wrong;
}

export function toInstallation(d: InstallDraft, name: string, a: CatalogApp): Schemas["Installation"] {
  const domain = a.domain === "none" ? "" : d.domain.trim();
  return {
    name,
    template: d.template,
    line: d.line,
    answers: Object.fromEntries(a.questions.map((q) => [q.name, d.answers[q.name]?.trim() ?? ""])),
    ...(domain && { domain, https: a.https || d.https }),
  };
}

const words = (list: readonly string[]) => list.map(quote).join(" ");

export function installCommand(r: Schemas["Installation"], project: string, a: CatalogApp) {
  const usual = new Map(a.questions.map((q) => [q.name, q.option ? "false" : (q.default ?? "")]));
  return words([
    "vfctl",
    "add",
    "app",
    r.name || "NAME",
    `project=${project}`,
    `template=${r.template}`,
    ...(r.line === a.lines[0]?.line ? [] : [`version=${r.line}`]),
    ...(r.domain ? [`domain=${r.domain}`] : []),
    ...(r.domain && !r.https ? ["tls=off"] : []),
    ...Object.entries(r.answers ?? {})
      .filter(([name, value]) => value !== usual.get(name))
      .map(([name, value]) => `var.${name}=${value}`),
  ]);
}

export const linksOf = (a: App): LinkDraft[] =>
  (a.links ?? []).map(({ app, prefix = "", user, variables }) => ({
    app,
    prefix,
    ...(user && { user }),
    gives: variables.map((name) => name.slice(prefix.length)),
  }));

/** An app that others can be linked to, and its variables without a prefix. */
export type Offered = { name: string; gives: readonly string[]; users?: boolean };

export const offeredTo = (apps: readonly App[], catalog: readonly CatalogApp[]): Offered[] =>
  apps
    .map((a) => ({
      name: a.name,
      gives: catalog.find((c) => c.name === a.template)?.gives ?? [],
      // A database that is stopped cannot say who its users are.
      users: hasUsers(a) && a.state === "running",
    }))
    .filter((o) => o.gives.length > 0);

/** What is wrong with each link, by app. */
export function checkLinks(links: readonly LinkDraft[], t: Messages): Record<string, string> {
  const wrong: Record<string, string> = {};
  const from = new Map<string, string>();
  for (const l of links) {
    if (l.prefix && !/^[A-Z][A-Z0-9_]{0,39}$/.test(l.prefix)) wrong[l.app] = t.catalog.badPrefix;
    for (const name of namesOf(l)) {
      const other = from.get(name);
      if (other) wrong[l.app] ??= t.catalog.sameNames(other);
      else from.set(name, l.app);
    }
  }
  return wrong;
}

export const linkCommand = (name: string, links: readonly LinkDraft[]) =>
  words(["vfctl", "set", "app", name, linkWord(links)]);

export const updateCommand = (name: string, line: string | undefined, r: Schemas["AppUpdateStart"]) =>
  words([
    "vfctl",
    "update",
    name,
    ...(r.line && r.line !== line ? [`version=${r.line}`] : []),
    ...(r.destination ? [`to=${r.destination}`] : []),
    ...(r.without_backup ? ["backup=no"] : []),
  ]);
