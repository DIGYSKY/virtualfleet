import type {
  Domain,
  PreviewDatabase,
  PreviewDatabaseChange,
  PreviewDatabaseMode,
  Previews,
  PreviewsChange,
  PreviewTriggersChange,
  PullRequest,
} from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { domainOf } from "./domains";
import { isDomain } from "./entrypoints";

export type VariableDraft = {
  name: string;
  value: string;
  /** The previews have a value, which never comes out. */
  kept: boolean;
  /** Added in the window: its name can change. */
  own: boolean;
};

export type DatabaseDraft = {
  name: string;
  engine: string;
  mode: PreviewDatabaseMode;
  from: string;
  renew: boolean;
  script: string;
  clean: string;
  /** In GiB, as typed. */
  limit: string;
};

export type TriggersDraft = {
  pulls: boolean;
  drafts: boolean;
  label: string;
  /** With commas between them. */
  branches: string;
  tags: string;
  follow: boolean;
};

export type PreviewsDraft = {
  host: string;
  most: string;
  days: string;
  variables: VariableDraft[];
  removed: string[];
  databases: DatabaseDraft[];
  triggers: TriggersDraft;
};

const gib = 1024 ** 3;

const draftOfDatabase = (d: PreviewDatabase): DatabaseDraft => ({
  name: d.name,
  engine: d.engine,
  mode: d.mode,
  from: d.from ?? "",
  renew: d.renew,
  script: d.script ?? "",
  clean: d.clean ?? "",
  limit: String(Math.round((d.limit / gib) * 100) / 100),
});

/** A mode takes the data of another database. */
export const copies = (mode: PreviewDatabaseMode) => mode === "production" || mode === "staging-copy";
export const usesStaging = (mode: PreviewDatabaseMode) => mode === "staging" || mode === "staging-copy";
/** A service of the file of Compose, which staging data cannot replace. */
export const ofCompose = (name: string) => name.startsWith("compose/");
/** What a mode does with each new version, unless someone chooses. */
export const usualRenew = (mode: PreviewDatabaseMode) => mode === "empty" || mode === "script";

export const draftOf = (p: Previews, domains: readonly Domain[], word: string): PreviewsDraft => ({
  host: p.domain || (domains[0] ? `${word}.${domains[0].name}` : ""),
  most: String(p.max),
  days: String(p.days),
  variables: [
    ...p.missing.map((name) => ({ name, value: "", kept: false, own: false })),
    ...p.variables.map((name) => ({ name, value: "", kept: true, own: false })),
  ],
  removed: [],
  databases: p.databases.map(draftOfDatabase),
  triggers: { ...p.triggers, branches: p.triggers.branches.join(", ") },
});

const listOf = (text: string) =>
  text
    .split(",")
    .map((one) => one.trim())
    .filter((one) => one);

/** "of the pull request 12", or of what else a preview shows. */
export const whose = (r: Pick<PullRequest, "kind" | "number" | "title">, t: Messages) =>
  t.previews.whose[r.kind](r.kind === "pull" ? String(r.number) : (r.title ?? ""));

const between = (text: string, most: number) =>
  /^\d{1,2}$/.test(text) && Number(text) >= 1 && Number(text) <= most;

/** What is wrong, by field. A variable has its place in the list. */
export function checkPreviews(d: PreviewsDraft, domains: readonly Domain[], t: Messages) {
  const wrong: Record<string, string> = {};
  const zone = domainOf(d.host, domains);
  if (!isDomain(d.host, true) || !zone || zone === d.host) wrong.host = t.previews.badHost;
  if (!between(d.most, 20)) wrong.most = t.previews.badMost;
  if (!between(d.days, 90)) wrong.days = t.previews.badDays;
  const pattern = (text: string) => !/\s/.test(text) && text.length <= 100;
  if (!listOf(d.triggers.branches).every(pattern)) wrong.branches = t.previews.badPattern;
  if (!pattern(d.triggers.tags.trim())) wrong.tags = t.previews.badPattern;
  d.variables.forEach((v, i) => {
    if (!v.own) return;
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(v.name)) wrong[`variable ${i}`] = t.previews.badName;
    else if (d.variables.some((o, j) => j < i && o.name === v.name))
      wrong[`variable ${i}`] = t.previews.twice;
  });
  d.databases.forEach((b, i) => {
    if (usesStaging(b.mode) && !b.from) wrong[`from ${i}`] = t.previews.badFrom;
    if (b.mode === "script" && !b.script.trim()) wrong[`script ${i}`] = t.previews.badScript;
    const limit = Number(b.limit.replace(",", "."));
    if (copies(b.mode) && !(limit > 0 && limit <= 1024)) wrong[`limit ${i}`] = t.previews.badLimit;
  });
  return wrong;
}

/** Only what changes, and only what the mode uses. */
function toDatabaseChange(before: PreviewDatabase, d: DatabaseDraft): PreviewDatabaseChange | undefined {
  const was = draftOfDatabase(before);
  const moved = d.mode !== was.mode;
  // Another mode goes back to its own habit.
  const renew = moved ? usualRenew(d.mode) : was.renew;
  const change = {
    ...(moved && { mode: d.mode }),
    ...(usesStaging(d.mode) && d.from !== was.from && { from: d.from }),
    ...(d.mode === "script" && d.script.trim() !== was.script && { script: d.script.trim() }),
    ...(d.mode !== "staging" && d.renew !== renew && { renew: d.renew }),
    ...(copies(d.mode) && d.clean !== was.clean && { clean: d.clean }),
    ...(copies(d.mode) &&
      d.limit !== was.limit && { limit: Math.round(Number(d.limit.replace(",", ".")) * gib) }),
  };
  return Object.keys(change).length ? { name: d.name, ...change } : undefined;
}

function toTriggersChange(was: Previews["triggers"], d: TriggersDraft): PreviewTriggersChange {
  const branches = listOf(d.branches);
  return {
    ...(d.pulls !== was.pulls && { pulls: d.pulls }),
    ...(d.drafts !== was.drafts && { drafts: d.drafts }),
    ...(d.label.trim() !== was.label && { label: d.label.trim() }),
    ...(branches.join() !== was.branches.join() && { branches }),
    ...(d.tags.trim() !== was.tags && { tags: d.tags.trim() }),
    ...(d.follow !== was.follow && { follow: d.follow }),
  };
}

/** Only what changes. */
export function toPreviewsChange(p: Previews, d: PreviewsDraft): PreviewsChange {
  const variables: Record<string, string | null> = {};
  for (const name of d.removed) variables[name] = null;
  for (const v of d.variables) if (!v.kept || v.value) variables[v.name] = v.value;
  const databases = d.databases.flatMap((b) => {
    const before = p.databases.find((o) => o.name === b.name);
    return (before && toDatabaseChange(before, b)) ?? [];
  });
  const triggers = toTriggersChange(p.triggers, d.triggers);
  return {
    ...(!p.enabled && { enabled: true }),
    ...(d.host !== p.domain && { domain: d.host }),
    ...(Number(d.most) !== p.max && { max: Number(d.most) }),
    ...(Number(d.days) !== p.days && { days: Number(d.days) }),
    ...(Object.keys(triggers).length && { triggers }),
    ...(Object.keys(variables).length && { variables }),
    ...(databases.length && { databases }),
  };
}

/** The same with the command line. The values stay out of it: they would stay in its history. */
export function previewsCommand(app: string, c: PreviewsChange) {
  const yes = (key: string, on?: boolean) => on !== undefined && `${key}=${on ? "yes" : "no"}`;
  const { triggers = {} } = c;
  const words = [
    c.domain && `domain=${c.domain}`,
    c.max && `max=${c.max}`,
    c.days && `days=${c.days}`,
    yes("pulls", triggers.pulls),
    yes("drafts", triggers.drafts),
    triggers.label !== undefined && `label=${triggers.label || "none"}`,
    triggers.branches && `branches=${triggers.branches.join() || "none"}`,
    triggers.tags !== undefined && `tags=${triggers.tags || "none"}`,
    yes("follow", triggers.follow),
    ...Object.entries(c.variables ?? {}).map(([name, value]) =>
      value === null
        ? `var.${name}-=`
        : value
          ? `secret-file.${name}=${name.split("/").at(-1)}.txt`
          : `var.${name}=`,
    ),
    ...(c.databases ?? []).flatMap((d) => [
      d.mode && `db.${d.name}=${d.mode}`,
      d.from && `db-from.${d.name}=${d.from}`,
      d.script && `db-script.${d.name}=${d.script}`,
      d.renew !== undefined && `db-renew.${d.name}=${d.renew ? "yes" : "no"}`,
      d.clean !== undefined && `db-clean-file.${d.name}=${d.clean && "clean.sql"}`,
      d.limit && `db-limit.${d.name}=${d.limit}`,
    ]),
  ].filter((w) => !!w) as string[];
  return ["vfctl", "previews", app, c.enabled ? "on" : "set", ...words].map(quote).join(" ");
}
