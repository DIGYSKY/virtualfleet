import type {
  App,
  AppChange,
  Instance,
  InstanceCreate,
  Project,
  Release,
  Schemas,
  Trigger,
} from "@/api/client";
import type { InstanceState } from "@/components/State";
import type { Locale, Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { formatNumber, formatSize, writeSize } from "@/lib/format";
import {
  type Draft as ContainerDraft,
  check,
  type EnvRow,
  isKey,
  newDraft,
  settingWords,
  toRequest,
  type VolumeRow,
} from "./draft";
import type { Choice } from "./EntrypointFields";
import { type EnvEntry, type EnvText, envMistake, rowsOf, writeEnv } from "./envText";
import { shortName } from "./instances";

/** What is wrong with the name of a new project. The server has the last word. */
export function projectMistake(name: string, known: readonly Pick<Project, "name">[], t: Messages) {
  if (name === "default") return t.projects.reserved;
  if (known.some((p) => p.name === name)) return t.projects.taken(name);
  if (!name) return t.create.noName;
  return name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(name) ? t.create.badName : "";
}

export const projectHref = (name: string) => `/projects/${encodeURIComponent(name)}`;
export const appHref = (name: string, version?: number) =>
  `/apps/${encodeURIComponent(name)}${version ? `?version=${version}` : ""}`;

/** The instances of an app that an entrypoint can lead to, the published one first. */
export function targetsOf(a: App): Choice[] {
  const services = (a.services ?? []).flatMap((s) =>
    s.instance
      ? [
          {
            name: s.instance,
            label: `${s.name} (${s.instance})`,
            ...(s.instance === a.instance && a.port && { port: a.port }),
          },
        ]
      : [],
  );
  const main = services.find((s) => s.name === a.instance);
  if (main) return [main, ...services.filter((s) => s !== main)];
  return a.instance
    ? [{ name: a.instance, label: a.instance, ...(a.port && { port: a.port }) }, ...services]
    : services;
}

/**
 * What is in the group of a project without coming from one of its apps: made by hand,
 * or put there. The VM of the project and the earlier versions of its apps are not.
 */
export function besideApps(p: Project, items: readonly Instance[] = []) {
  const own = new Set([
    p.vm?.name,
    ...p.apps.flatMap((a) => [a.instance, ...(a.services ?? []).map((s) => s.instance)]),
  ]);
  const isVersion = (name: string) =>
    p.apps.some((a) => name.startsWith(`${a.name}-v`) && /^\d+$/.test(name.slice(a.name.length + 2)));
  return items.filter(
    (i) =>
      i.ownership === "managed" &&
      i.group === p.name &&
      !own.has(i.name) &&
      !(i.origin && own.has(i.origin)) &&
      !isVersion(shortName(i)),
  );
}

export type ReleaseStatus = Release["status"];

/** The shape of a state says it as for an instance. */
export const statusLooks: Record<ReleaseStatus, InstanceState> = {
  waiting: "paused",
  building: "creating",
  deploying: "creating",
  live: "running",
  previous: "stopped",
  failed: "failed",
  skipped: "stopped",
  canceled: "stopped",
};

export const isOver = (s: ReleaseStatus) => s !== "waiting" && s !== "building" && s !== "deploying";

export const shortCommit = (r: Release) => (r.commit ?? "").slice(0, 7);

/** `value` is undefined for a secret that exists: it never comes out of the server. */
export type VariableRow = {
  id: number;
  name: string;
  value?: string;
  /** The secret of the project that gives the value, empty until it is chosen. */
  shared?: string;
  /** Its name was typed: the file of Compose may not know it. */
  free?: boolean;
};

export const kinds = ["dockerfile", "compose", "script"] as const;
export type Kind = (typeof kinds)[number];
export type Outline = Schemas["Outline"];
export type Right = Schemas["Right"];

/** What someone chose for the VMs of an app. What is empty is up to its script. */
export type VmDraft = Record<"image" | "vcpu" | "memory" | "disk" | "data" | "network" | "keys", string>;

const noVm: VmDraft = { image: "", vcpu: "", memory: "", disk: "", data: "", network: "", keys: "" };

/** From the most to the least dangerous. */
export const allRights: readonly Right[] = [
  "privileged",
  "docker_socket",
  "host_paths",
  "host_network",
  "devices",
  "capabilities",
  "node_ports",
];

/**
 * How an app is built, as typed so far. What is optional follows the content of the
 * repository until someone chooses.
 */
export type BuildDraft = {
  repository: string;
  /** The name of the access, empty for a public repository. */
  forge: string;
  /** Empty for the main one. */
  branch: string;
  trigger: Trigger;
  /** Of the tags. */
  pattern: string;
  approve: boolean;
  kind?: Kind;
  /** The file of Compose. */
  compose?: string;
  /** The one of the file to publish. Empty for the one that needs the others. */
  service: string;
  /** What sets up a VM for each version. */
  script?: string;
  vm: VmDraft;
  dockerfile?: string;
  context: string;
  stage: string;
  port?: string;
  keep?: string;
  args: VariableRow[];
  secrets: VariableRow[];
  /** The same as text. `all` is for a file of Compose or a script, whose secrets are variables too. */
  texts?: Partial<Record<"args" | "secrets" | "all", EnvText>>;
};

/** The same, once the content of the repository answered for what nobody chose. */
export type Build = Required<Omit<BuildDraft, "texts">> & Pick<BuildDraft, "texts">;

export type AppDraft = {
  build: BuildDraft;
  /** Follows the repository until it is typed. */
  name?: string;
  domain: string;
  https: boolean;
  container: ContainerDraft;
  /** What became of the settings that the Dockerfile asks for: see containerOf. */
  given: Given;
  /** What the project may do from now on, for this file of Compose. */
  grants: Right[];
  links: LinkDraft[];
};

/** What was typed over what the repository gives, by name or by path. Null when it was removed. */
export type Given = { env: Record<string, EnvRow | null>; volumes: Record<string, VolumeRow | null> };

export const nothingGiven: Given = { env: {}, volumes: {} };

/** Another app of the project, which gives its address and its credentials. */
export type LinkDraft = {
  app: string;
  prefix: string;
  /** Of the database. Without one, its main user. */
  user?: string;
  /** Its variables, without the prefix. */
  gives: readonly string[];
};

export const namesOf = (l: LinkDraft) => l.gives.map((name) => l.prefix + name);

/** What the API takes. */
export const toLinks = (links: readonly LinkDraft[]) =>
  links.map((l) => ({ app: l.app, ...(l.prefix && { prefix: l.prefix }), ...(l.user && { user: l.user }) }));

export const linkWord = (links: readonly { app: string; prefix?: string; user?: string }[]) =>
  `link=${links.map((l) => (l.user ? `${l.user}@` : "") + l.app + (l.prefix ? `:${l.prefix}` : "")).join(",")}`;

/** The app of a project that has a VM of its own is inside it. */
export const newApp = (parent = ""): AppDraft => ({
  build: {
    repository: "",
    forge: "",
    branch: "",
    trigger: "commit",
    pattern: "",
    approve: false,
    service: "",
    vm: noVm,
    context: "",
    stage: "",
    args: [],
    secrets: [],
  },
  domain: "",
  https: true,
  container: { ...newDraft("ctr"), parent },
  given: nothingGiven,
  grants: [],
  links: [],
});

/** What a repository looks made for. A file of Compose may only be there for its developers. */
function likelyKind(o: Outline): Kind {
  const [file] = o.compose_files;
  if (!file) return !o.dockerfiles.length && o.scripts.length ? "script" : "dockerfile";
  if (!o.dockerfiles.length) return "compose";
  return !file.includes("/") && o.services.some((s) => s.builds) ? "compose" : "dockerfile";
}

/** The service that the domain leads to. */
export const publishedIn = (o: Outline | undefined, service: string) =>
  o?.services.find((s) => (service ? s.name === service : s === o.services.at(-1)));

/** The kinds of app that a repository has something for. */
export const offeredIn = (o: Outline): Kind[] =>
  kinds.filter(
    (kind) =>
      o[({ dockerfile: "dockerfiles", compose: "compose_files", script: "scripts" } as const)[kind]].length,
  );

export const scriptIn = (o: Outline | undefined, file: string) => o?.scripts.find((s) => s.file === file);

/** What the Dockerfile of an app asks for, in the stage that it is built until. */
export function imageIn(o: Outline | undefined, b: Pick<BuildDraft, "dockerfile" | "context" | "stage">) {
  const folder = b.context.replace(/^(\.?\/)+|\/+$|^\.$/g, "");
  const name = b.dockerfile?.replace(/^(\.\/)+/, "") || (folder ? `${folder}/Dockerfile` : "Dockerfile");
  const file = o?.images.find((i) => i.file === name);
  if (!file) return undefined;
  const wanted = b.stage.toLowerCase();
  const stage = wanted ? file.stages.find((s) => s.name?.toLowerCase() === wanted) : file.stages.at(-1);
  return { ...file, stage, required: file.args.filter((a) => !a.optional).map((a) => a.name) };
}

/** « 2 cœurs, 2 Go de mémoire », as a script asks for it. */
export const asksOf = (s: Outline["scripts"][number], t: Messages, locale: Locale) =>
  [
    s.image,
    s.vcpu && t.create.cores(formatNumber(s.vcpu, locale)),
    s.memory && t.script.memoryOf(formatSize(s.memory, locale)),
    s.disk && t.script.diskOf(formatSize(s.disk, locale)),
    s.data && t.script.dataOf(formatSize(s.data, locale)),
    s.port && t.script.portOf(s.port),
  ]
    .filter(Boolean)
    .join(", ");

const usualKeep = (kind: Kind) => (kind === "script" ? "1" : "5");

export function settle(typed: BuildDraft, o?: Outline): Build {
  const kind = typed.kind ?? (o ? likelyKind(o) : "dockerfile");
  const b = { ...typed, script: "", vm: noVm, keep: typed.keep ?? usualKeep(kind) };
  if (kind === "script") {
    return {
      ...b,
      kind,
      script: typed.script ?? o?.scripts[0]?.file ?? "",
      vm: typed.vm,
      // The one that the script asks for may change with it.
      port: b.port ?? "",
      compose: "",
      service: "",
      dockerfile: "",
      context: "",
      stage: "",
    };
  }
  if (kind === "compose") {
    const port = publishedIn(o, b.service)?.ports[0];
    return {
      ...b,
      kind,
      compose: b.compose ?? o?.compose_files[0] ?? "",
      port: b.port ?? (port ? String(port) : ""),
      dockerfile: "",
      context: "",
      stage: "",
    };
  }
  // The usual one needs no word.
  const other = o && !b.context && !o.dockerfiles.includes("Dockerfile") ? o.dockerfiles[0] : "";
  const dockerfile = b.dockerfile ?? other ?? "";
  const port = imageIn(o, { ...b, dockerfile })?.stage?.ports[0];
  return {
    ...b,
    kind,
    compose: "",
    service: "",
    dockerfile,
    port: b.port ?? (port ? String(port) : ""),
  };
}

export type Mode = "plain" | "secret" | "shared" | "empty";

/**
 * What an app gives to a variable of its file of Compose. A secret that exists has no value
 * here, and the value of a shared one is its name.
 */
export function variableIn(b: BuildDraft, name: string): { mode?: Mode; value?: string } {
  const secret = b.secrets.find((r) => r.name === name);
  if (secret?.shared !== undefined) return { mode: "shared", value: secret.shared };
  if (secret) return { mode: "secret", value: secret.value };
  const plain = b.args.find((r) => r.name === name);
  if (!plain) return {};
  return plain.value ? { mode: "plain", value: plain.value } : { mode: "empty" };
}

/** Without a value, the variable goes back to the one of the repository. */
export function withVariable(b: BuildDraft, name: string, mode: Mode, value: string | undefined) {
  const next = {
    args: b.args.filter((r) => r.name !== name),
    secrets: b.secrets.filter((r) => r.name !== name),
  };
  const add = (rows: VariableRow[], text?: string) =>
    rows.push({ id: Math.max(0, ...rows.map((r) => r.id)) + 1, name, value: text });
  if (mode === "empty") add(next.args, "");
  else if (mode === "shared")
    next.secrets.push({
      id: Math.max(0, ...next.secrets.map((r) => r.id)) + 1,
      name,
      shared: value ?? "",
    });
  else if (mode === "secret" && value !== "") add(next.secrets, value);
  else if (mode === "plain" && value) add(next.args, value);
  return next;
}

/** Names that nobody wants to see on a screen. */
export const soundsSecret = (name: string) => /pass|pwd|secret|token|credential|_key$|^key$/i.test(name);

/** Whether it is an address such as postgres://me:password@db/shop. */
const holdsPassword = (value: string) => /:\/\/[^/\s:@]*:[^/\s@]+@/.test(value);

/**
 * The variables of a file of Compose or of a script, from a text. A new one is a secret when
 * it looks like one: the others show to everyone who sees the app.
 */
export function withEntries(
  b: BuildDraft,
  entries: readonly EnvEntry[],
  known: ReadonlySet<string>,
  kept?: ReadonlySet<string>,
) {
  const isIn = (rows: readonly VariableRow[], name: string) => rows.some((r) => r.name === name);
  const isSecret = ({ name, value }: EnvEntry) =>
    isIn(b.secrets, name) || holdsPassword(value) || (soundsSecret(name) && !isIn(b.args, name));
  const make = ({ name, value }: EnvEntry, id: number): VariableRow => ({
    id,
    name,
    value,
    ...(!known.has(name) && { free: true }),
  });
  return {
    args: rowsOf(
      entries.filter((e) => !isSecret(e)),
      b.args,
      make,
    ),
    secrets: rowsOf(entries.filter(isSecret), b.secrets, make, 0, kept),
  };
}

/** What a file of Compose expects and nobody gave, as remarks to complete. */
export const expectedText = (b: BuildDraft, o?: Outline) =>
  (o?.variables ?? [])
    .filter((v) => !variableIn(b, v.name).mode)
    .map((v) => `# ${writeEnv(v.name, v.default ?? "")}`)
    .join("\n");

/** What a file asks for and the project does not have. Without the ports of the node, it still runs. */
export const missingRights = (o: Outline | undefined, has: readonly Right[] = []): Right[] => [
  ...new Set((o?.needs ?? []).map((n) => n.right).filter((right) => !has.includes(right))),
];

export const buildOf = (a: App): Build => ({
  repository: a.repository,
  forge: a.forge ?? "",
  branch: a.branch,
  trigger: a.trigger,
  pattern: a.pattern ?? "",
  approve: !!a.approve,
  kind: a.script ? "script" : a.compose ? "compose" : "dockerfile",
  compose: a.compose ?? "",
  service: a.service ?? "",
  script: a.script ?? "",
  vm: {
    image: a.vm?.image ?? "",
    vcpu: String(a.vm?.vcpu || ""),
    memory: String(a.vm?.memory || ""),
    disk: String(a.vm?.disk || ""),
    data: String(a.vm?.data || ""),
    network: a.vm?.network ?? "",
    keys: a.vm?.ssh_keys?.join("\n") ?? "",
  },
  dockerfile: a.dockerfile ?? "",
  context: a.context ?? "",
  stage: a.target ?? "",
  port: a.port ? String(a.port) : "",
  keep: String(a.keep),
  args: Object.entries(a.args ?? {}).map(([name, value], n) => ({ id: n + 1, name, value })),
  secrets: [
    ...(a.secret_names ?? []).map((name) => ({ name })),
    ...Object.entries(a.shared_secrets ?? {}).map(([name, shared]) => ({ name, shared })),
  ].map((r, n) => ({ id: n + 1, ...r })),
});

/** « https://git.exemple.fr/moi/Ma_Boutique.git » gives « ma-boutique ». */
export const nameOf = (repository: string) =>
  (/([^/]+?)(\.git)?\/*$/.exec(repository.trim().replace(/^[a-z]+:\/\/[^/]*/i, ""))?.[1] ?? "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^[^a-z]+|-+$/g, "")
    .slice(0, 50)
    .replace(/-+$/, "");

export const isRepository = (text: string) => /^https?:\/\/[^\s/@]+\/\S+$/i.test(text.trim());

const isPort = (text: string) => /^\d{1,5}$/.test(text) && Number(text) >= 1 && Number(text) <= 65535;
const isInside = (path: string) => !path.startsWith("/") && !path.split("/").includes("..");
const used = (rows: readonly VariableRow[]) => rows.filter((r) => r.name || r.value || r.shared);

/** Only the tags have a pattern. */
export const hasPattern = (trigger: Trigger) => trigger === "tag" || trigger === "release";

export const keysOf = (vm: Pick<VmDraft, "keys">) =>
  vm.keys
    .split("\n")
    .map((key) => key.trim())
    .filter(Boolean);

/** What is wrong, by field. The server has the last word (internal/core/projects.go). */
export function checkBuild(typed: BuildDraft, t: Messages, o?: Outline): Record<string, string> {
  const b = settle(typed, o);
  const wrong: Record<string, string> = {};
  if (b.kind === "compose") {
    if (!b.compose || !isInside(b.compose)) wrong.compose = t.compose.noFile;
    for (const { name, required } of o?.variables ?? [])
      if (required && !variableIn(b, name).mode) wrong[`var.${name}`] = t.compose.noValue;
  }
  if (b.kind === "script") {
    if (!b.script || !isInside(b.script)) wrong.script = t.script.noFile;
    if (!keysOf(b.vm).every(isKey)) wrong["vm.keys"] = t.create.badKey;
  }
  if (!isRepository(b.repository)) wrong.repository = t.apps.badRepository;
  if (b.trigger === "release" && !b.forge) wrong.trigger = t.apps.releaseNeedsAccess;
  if (b.port && !isPort(b.port)) wrong.port = t.apps.badPort;
  if (!/^\d{1,2}$/.test(b.keep) || Number(b.keep) > 50) wrong.keep = t.apps.badKeep;
  if (!isInside(b.dockerfile)) wrong.dockerfile = t.apps.badPath;
  if (!isInside(b.context)) wrong.context = t.apps.badPath;
  const texts = b.kind === "dockerfile" ? (["args", "secrets"] as const) : (["all"] as const);
  for (const kind of texts) {
    const mistake = envMistake(b.texts?.[kind], t);
    if (mistake) wrong[kind === "all" ? "var.text" : `${kind}.text`] = mistake;
  }
  for (const kind of ["args", "secrets"] as const) {
    const names = new Set<string>();
    for (const row of used(b[kind])) {
      if (!/^[a-z_][\w.-]{0,99}$/i.test(row.name)) wrong[`${kind}.${row.id}.name`] = t.apps.badVariable;
      else if (names.has(row.name)) wrong[`${kind}.${row.id}.name`] = t.apps.sameVariable;
      if (kind === "secrets" && row.shared === undefined && row.value === "")
        wrong[`${kind}.${row.id}.value`] = t.apps.noValue;
      if (row.shared === "") {
        wrong[`${kind}.${row.id}.value`] = t.secrets.choose;
        if (o?.variables.some((v) => v.name === row.name)) wrong[`var.${row.name}`] = t.secrets.choose;
      }
      names.add(row.name);
    }
  }
  return wrong;
}

/** « web-var-lib-shop » for /var/lib/shop in web, as the server does (internal/core/suggestions.go). */
function volumeName(app: string, target: string, taken: readonly string[]) {
  const path = target.toLowerCase().replace(/[^a-z0-9]+/g, "-");
  const name = `${app}-${path.replace(/^-|-$/g, "") || "data"}`;
  let free = name;
  // Never the data of something else.
  for (let n = 2; taken.includes(free); n++) free = `${name}-${n}`;
  return free;
}

/** The lines that the repository gives. Their negative numbers tell them from the typed ones. */
function foundRows(d: AppDraft, o: Outline | undefined, taken: readonly string[]) {
  const build = settle(d.build, o);
  const image = build.kind === "dockerfile" ? imageIn(o, build) : undefined;
  const stage = image?.stage;
  // The example of a file never replaces what a link gives.
  const linked = d.links.flatMap(namesOf);
  return {
    env: (image?.variables ?? [])
      .filter((v) => !stage?.env.includes(v.name) && !linked.includes(v.name))
      .map(
        (v, n): EnvRow => ({
          id: -n - 1,
          name: v.name,
          value: v.default ?? "",
          from: image?.example,
          ...(v.secret && { secret: true }),
        }),
      ),
    volumes: (stage?.volumes ?? []).map(
      (target, n): VolumeRow => ({
        id: -n - 1,
        source: volumeName(appName(d) || "app", target, taken),
        target,
        readOnly: false,
        from: image?.file,
      }),
    ),
  };
}

/** The container as typed, with what the repository asks for before it. */
export function filled(d: AppDraft, o?: Outline, taken: readonly string[] = []): ContainerDraft {
  const found = foundRows(d, o, taken);
  const over = <R extends EnvRow | VolumeRow>(
    rows: R[],
    key: (row: R) => string,
    given: Record<string, R | null>,
  ) =>
    rows.flatMap((row) => {
      const typed = given[key(row)];
      return typed === null ? [] : [{ ...row, ...typed, id: row.id }];
    });
  return {
    ...d.container,
    env: [...over(found.env, (e) => e.name, d.given.env), ...d.container.env],
    volumes: [...over(found.volumes, (v) => v.target, d.given.volumes), ...d.container.volumes],
  };
}

/** Takes what was typed in the lines of `filled`. The ones left as they are go on following the repository. */
export function withContainer(
  d: AppDraft,
  change: Partial<ContainerDraft>,
  o?: Outline,
  taken: readonly string[] = [],
): Pick<AppDraft, "container" | "given"> {
  const found = foundRows(d, o, taken);
  const typed = <R extends EnvRow | VolumeRow>(rows: R[], key: (row: R) => string, next: R[]) =>
    Object.fromEntries(
      rows.flatMap((row) => {
        const now = next.find((r) => r.id === row.id);
        const same =
          now &&
          !("shared" in now && now.shared !== undefined) &&
          Object.entries(row).every(([field, value]) => now[field as keyof R] === value);
        return same ? [] : [[key(row), now ?? null]];
      }),
    );
  const { env, volumes, ...rest } = change;
  const container = { ...d.container, ...rest };
  const given = { ...d.given };
  if (env) {
    container.env = env.filter((e) => e.id > 0);
    given.env = typed(found.env, (e) => e.name, env);
  }
  if (volumes) {
    container.volumes = volumes.filter((v) => v.id > 0);
    given.volumes = typed(found.volumes, (v) => v.target, volumes);
  }
  return { container, given };
}

/** The container as the server will make it. Its image comes from the build. */
function containerOf(
  d: AppDraft,
  name: string,
  project: string,
  o?: Outline,
  taken?: readonly string[],
): ContainerDraft {
  const container = filled(d, o, taken);
  // What the repository asks for, and that nobody gave.
  const env = container.env.filter((e) => e.id > 0 || e.value || e.shared !== undefined);
  return { ...container, env, name, group: project, image: "built" };
}

export const appName = (d: AppDraft) => d.name ?? nameOf(d.build.repository);

export const isDomain = (text: string) => /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z0-9-]{2,}$/i.test(text);

export function checkApp(
  d: AppDraft,
  project: string,
  apps: readonly App[],
  instances: readonly Instance[],
  t: Messages,
  outline?: Outline,
  rights?: readonly Right[],
  taken?: readonly string[],
): Record<string, string> {
  const name = appName(d);
  const domain = d.domain.trim();
  const build = settle(d.build, outline);
  const composed = build.kind === "compose";
  // The file says how its containers are, and names them after its services. So does a script.
  const { group, image, ...container } =
    build.kind !== "dockerfile"
      ? check({ ...newDraft("ctr"), name, image: "built" }, [], t)
      : check(containerOf(d, name, project, outline, taken), instances, t);
  const refused = composed ? missingRights(outline, [...(rights ?? []), ...d.grants, "node_ports"]) : [];
  return {
    ...container,
    ...checkBuild(build, t, outline),
    ...Object.fromEntries(refused.map((right) => [`right.${right}`, t.compose.notGranted])),
    ...(apps.some((a) => a.name === name) && { name: t.apps.taken(name) }),
    ...(domain && !isDomain(domain) && { domain: t.apps.badDomain }),
    ...(domain && !build.port && !scriptIn(outline, build.script)?.port && { port: t.apps.domainNeedsPort }),
  };
}

const valuesOf = (rows: readonly VariableRow[]) =>
  Object.fromEntries(used(rows).flatMap((r) => (r.shared === undefined ? [[r.name, r.value ?? ""]] : [])));

/** Each variable with its secret of the project. */
const sharedOf = (b: Pick<Build, "secrets">): Record<string, string> =>
  Object.fromEntries(b.secrets.flatMap((r) => (r.shared === undefined ? [] : [[r.name, r.shared]])));

export function toAppCreate(
  d: AppDraft,
  project: string,
  outline?: Outline,
  /** The volumes that exist. */
  taken?: readonly string[],
): Schemas["AppCreate"] {
  const b = settle(d.build, outline);
  const container = containerOf(d, appName(d), project, outline, taken);
  const { name: _, type, group, image, ...settings } = toRequest(container);
  const [args, secrets] = [valuesOf(b.args), valuesOf(b.secrets)];
  const shared = sharedOf(b);
  const vm = vmChange(noVm, b.vm);
  return {
    name: appName(d),
    repository: b.repository.trim(),
    ...(b.forge && { forge: b.forge }),
    ...(b.branch && { branch: b.branch }),
    ...(b.trigger !== "commit" && { trigger: b.trigger }),
    ...(hasPattern(b.trigger) && b.pattern && { pattern: b.pattern }),
    ...(b.trigger !== "manual" && b.approve && { approve: true }),
    ...(b.compose && { compose: b.compose }),
    ...(b.service && { service: b.service }),
    ...(b.script && { script: b.script }),
    ...(Object.keys(vm).length && { vm }),
    ...(b.dockerfile && { dockerfile: b.dockerfile }),
    ...(b.context && { context: b.context }),
    ...(b.stage && { target: b.stage }),
    ...(b.port && { port: Number(b.port) }),
    ...(b.keep !== usualKeep(b.kind) && { keep: Number(b.keep) }),
    ...(Object.keys(args).length && { args }),
    ...(Object.keys(secrets).length && { secrets }),
    ...(Object.keys(shared).length && { shared_secrets: shared }),
    ...(b.kind !== "script" && d.links.length && { links: toLinks(d.links) }),
    ...(d.domain.trim() && { domain: d.domain.trim(), https: d.https }),
    ...(b.kind === "dockerfile" && Object.keys(settings).length && { settings }),
  };
}

/** 0 or an empty value leaves it to the script again. */
function vmChange(before: VmDraft, after: VmDraft) {
  const out: NonNullable<AppChange["vm"]> = {};
  for (const key of ["image", "network"] as const) if (after[key] !== before[key]) out[key] = after[key];
  for (const key of ["vcpu", "memory", "disk", "data"] as const)
    if (after[key] !== before[key]) out[key] = Number(after[key]);
  if (keysOf(after).join() !== keysOf(before).join()) out.ssh_keys = keysOf(after);
  return out;
}

/** Only what changes. A secret whose value was not typed stays. */
export function toAppChange(before: Build, after: Build): AppChange {
  const out: AppChange = {};
  if (after.repository.trim() !== before.repository) out.repository = after.repository.trim();
  if (after.forge !== before.forge) out.forge = after.forge;
  if (after.branch !== before.branch) out.branch = after.branch;
  if (after.trigger !== before.trigger) out.trigger = after.trigger;
  if (after.pattern !== before.pattern) out.pattern = after.pattern;
  if (after.approve !== before.approve) out.approve = after.approve;
  if (after.compose !== before.compose) out.compose = after.compose;
  if (after.service !== before.service) out.service = after.service;
  if (after.script !== before.script) out.script = after.script;
  const vm = vmChange(before.vm, after.vm);
  if (Object.keys(vm).length) out.vm = vm;
  if (after.dockerfile !== before.dockerfile) out.dockerfile = after.dockerfile;
  if (after.context !== before.context) out.context = after.context;
  if (after.stage !== before.stage) out.target = after.stage;
  if (after.port !== before.port) out.port = Number(after.port);
  if (after.keep !== before.keep) out.keep = Number(after.keep);
  for (const kind of ["args", "secrets"] as const) {
    const [had, has] = [used(before[kind]), used(after[kind])];
    const change: Record<string, string | null> = {};
    for (const { name, shared } of had)
      if (shared === undefined && !has.some((r) => r.name === name)) change[name] = null;
    for (const { name, value, shared } of has) {
      if (shared !== undefined) continue;
      const old = had.find((r) => r.name === name);
      if (value !== undefined && (!old || old.value !== value)) change[name] = value;
    }
    if (Object.keys(change).length) out[kind] = change;
  }
  const [had, has] = [sharedOf(before), sharedOf(after)];
  const shared: Record<string, string | null> = {};
  // With a value of its own, it no longer is one.
  const given = [...after.args, ...after.secrets].filter((r) => r.shared === undefined);
  for (const name of Object.keys(had))
    if (!(name in has) && !given.some((r) => r.name === name)) shared[name] = null;
  for (const [name, secret] of Object.entries(has)) if (had[name] !== secret) shared[name] = secret;
  if (Object.keys(shared).length) out.shared_secrets = shared;
  return out;
}

/** The same creation in a terminal: see internal/cli/projects.go. */
export function addAppCommand(r: Schemas["AppCreate"], project: string) {
  const words = ["vfctl", "add", "app", r.name || "NAME", `project=${project}`];
  const add = (key: string, value: string | number | undefined) => value && words.push(`${key}=${value}`);
  add("repo", r.repository || "REPOSITORY");
  words.push(...buildWords(r, !!r.compose || !!r.script));
  add("domain", r.domain);
  if (r.domain && r.https === false) add("tls", "off");
  if (r.links) words.push(linkWord(r.links));
  const { command, ...settings } = r.settings ?? {};
  words.push(...settingWords({ ...settings, name: "", type: "ctr" } as InstanceCreate));
  if (command) add("cmd", command.map(quote).join(" "));
  return words.map(quote).join(" ");
}

/** What an administrator would type to let the files of a project do more. */
export const grantCommand = (project: string, rights: readonly Right[]) =>
  ["vfctl", "set", "project", project, `rights+=${rights.join(",")}`].map(quote).join(" ");

export const setAppCommand = (name: string, change: AppChange, composed = false) =>
  [
    "vfctl",
    "set",
    "app",
    name,
    ...(change.repository ? [`repo=${change.repository}`] : []),
    ...buildWords(change, composed),
  ]
    .map(quote)
    .join(" ");

function buildWords(c: AppChange, composed: boolean) {
  const words: string[] = [];
  const names = {
    forge: "forge",
    branch: "branch",
    trigger: "on",
    pattern: "tags",
    compose: "compose",
    service: "service",
    script: "script",
    dockerfile: "dockerfile",
    context: "context",
    target: "stage",
    port: "listen",
    keep: "keep",
  } as const;
  for (const [field, key] of Object.entries(names)) {
    const value = c[field as keyof typeof names];
    if (value !== undefined) words.push(`${key}=${value}`);
  }
  for (const [key, field] of [
    ["image", "image"],
    ["vcpu", "vcpu"],
    ["mem", "memory"],
    ["disk", "disk"],
    ["data", "data"],
    ["net", "network"],
  ] as const) {
    const value = c.vm?.[field];
    if (value === undefined) continue;
    words.push(`vm.${key}=${typeof value === "number" && field !== "vcpu" ? writeSize(value) : value}`);
  }
  const keys = c.vm?.ssh_keys;
  if (keys) words.push(`vm.ssh-key=${keys.length > 1 ? "KEYS_FILE" : (keys[0] ?? "")}`);
  if (c.approve !== undefined) words.push(`approve=${c.approve ? "yes" : "no"}`);
  for (const [name, value] of Object.entries(c.args ?? {}))
    words.push(`${composed ? "var" : "arg"}.${name}${value === null ? "-=" : `=${value}`}`);
  // Never the secret itself: a command stays in the history of the terminal.
  for (const [name, value] of Object.entries(c.secrets ?? {}))
    words.push(value === null ? `secret-file.${name}-=` : `secret-file.${name}=SECRET_FILE`);
  for (const [name, secret] of Object.entries(c.shared_secrets ?? {}))
    words.push(`shared-secret.${name}${secret === null ? "-=" : `=${secret}`}`);
  return words;
}

/** « v1.2 (ab12cd3) », or the commit alone. */
export const offerName = (o: Schemas["Offer"]) =>
  o.tag ? `${o.tag} (${o.commit.slice(0, 7)})` : o.commit.slice(0, 7);

/** Everything is allowed in a VM of its own: it does not get out. */
export const rightsOf = (p: Pick<Project, "rights" | "vm">): readonly Right[] =>
  p.vm ? allRights : (p.rights ?? []);

/** What the VM of a project has. */
export type HomeDraft = { vcpu: string; memory: string; disk: string; keys: string };

/** As the server gives it (internal/core/home.go). */
export const newHome: HomeDraft = {
  vcpu: "2",
  memory: String(4 * 1024 ** 3),
  disk: String(40 * 1024 ** 3),
  keys: "",
};

export const toHome = (d: HomeDraft): Schemas["ProjectVmCreate"] => ({
  vcpu: Number(d.vcpu),
  memory: Number(d.memory),
  disk: Number(d.disk),
  ...(keysOf(d).length && { ssh_keys: keysOf(d) }),
});

/** The words of "vfctl add project" for this VM. */
export function homeWords(d: HomeDraft): string[] {
  const keys = keysOf(d);
  return [
    ...(d.vcpu === newHome.vcpu && d.memory === newHome.memory && d.disk === newHome.disk && !keys.length
      ? ["vm=yes"]
      : []),
    ...(d.vcpu === newHome.vcpu ? [] : [`vm.vcpu=${d.vcpu}`]),
    ...(d.memory === newHome.memory ? [] : [`vm.mem=${writeSize(Number(d.memory))}`]),
    ...(d.disk === newHome.disk ? [] : [`vm.disk=${writeSize(Number(d.disk))}`]),
    ...(keys.length ? [`vm.ssh-key=${keys.length > 1 ? "KEYS_FILE" : keys[0]}`] : []),
  ];
}

/** The same answers in a terminal: see internal/cli/suggestions.go. To ignore first deploys only once. */
export function suggestionCommands(
  name: string,
  { accept = [], ignore = [] }: Schemas["SuggestionAnswers"],
  list: readonly Schemas["Suggestion"][],
) {
  const prefixes = { port: "port", argument: "arg.", variable: "env.", volume: "volume." } as const;
  const word = (a: Schemas["SuggestionAnswer"]) => {
    const asked = list.find((s) => s.kind === a.kind && s.name === a.name);
    if (a.secret) return `env-secret.${a.name}=${a.secret}`;
    // Only what the repository shows already: a command stays in the history of the terminal.
    if (a.kind === "variable" && typeof a.value === "string" && (asked?.secret || a.value !== asked?.value))
      return `env-file.${a.name}=VALUE_FILE`;
    return `${prefixes[a.kind]}${a.name ?? ""}${a.value === undefined || a.value === null ? "" : `=${a.value}`}`;
  };
  return [
    ...(ignore.length ? [["vfctl", "suggestions", name, "ignore", ...ignore.map(word)]] : []),
    ...(accept.length ? [["vfctl", "suggestions", name, "accept", ...accept.map(word)]] : []),
  ].map((words) => words.map(quote).join(" "));
}
