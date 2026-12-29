import type { Instance, InstanceCreate, InstanceDetail, InstanceType, Schemas, Script } from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { parseSize, writeSize } from "@/lib/format";
import { type EnvText, envMistake } from "./envText";
import { inputsOf } from "./library";
import {
  applies,
  fromSettings,
  type InstanceSettings,
  mistakeIn,
  runsDocker,
  settingKeys,
  settingValue,
  sharesNetwork,
  toSettings,
  toWords,
  usesImage,
  type Values,
} from "./settings";

const MiB = 1024 ** 2;
const GiB = 1024 ** 3;

type Row = { id: number };
export type PortRow = Row & { host: string; container: string; ip: string; protocol: "tcp" | "udp" };
/** `from` is the file of the repository that asks for it. */
type Found = { from?: string };
export type VolumeRow = Row & Found & { source: string; target: string; readOnly: boolean };
/**
 * `shared` is the secret of its group that gives the value, empty until it is chosen. With the
 * path of a `file`, the program gets it there: no variable has it, and the name waits.
 */
export type EnvRow = Row &
  Found & { name: string; value: string; secret?: boolean; shared?: string; file?: string };
/** `name` is empty for a disk that does not exist yet. */
export type DiskRow = Row & { name: string; size: string; pool: string };
export type NicRow = Row & { network: string };

/** What the person has typed so far, right or wrong. */
export type Draft = {
  type: InstanceType;
  /** Without its parent, unless the instance exists. */
  name: string;
  /** The instance that it runs in. Empty on the node. */
  parent: string;
  group: string;
  image: string;
  /** The checksum of an image of one's own. */
  sum: string;
  network: string;
  vcpu: number;
  memory: number;
  disk: number;
  pool: string;
  disks: DiskRow[];
  nics: NicRow[];
  user: string;
  keys: string;
  password: string;
  restart: Restart;
  ports: PortRow[];
  volumes: VolumeRow[];
  env: EnvRow[];
  /** The same as text, once someone asked for it. */
  envText?: EnvText;
  /** What a new VM runs once, in order. */
  scripts: Script[];
  /** What they ask for, by name. */
  values: Record<string, string>;
  /** The advanced mode: see settings.ts. */
  settings: Values;
  /** The instance exists. */
  changing?: boolean;
  /** Whether a VM can be told who enters it. Nothing when it does not run. */
  agent?: InstanceDetail["guest_agent"];
};
export type Restart = NonNullable<InstanceCreate["restart"]>;

/** An image of one's own, for a VM, instead of a name of the catalog. */
export const isAddress = (image: string) => /^https?:\/\//i.test(image.trim());

/** The stops of each slider. 0 means no limit, for a container only. */
export const stops = {
  vm: {
    vcpu: [1, 2, 3, 4, 6, 8, 12, 16, 24, 32],
    memory: [512 * MiB, ...[1, 2, 3, 4, 6, 8, 12, 16, 24, 32, 48, 64].map((n) => n * GiB)],
  },
  ctr: {
    vcpu: [0, 0.25, 0.5, 1, 2, 3, 4, 6, 8, 12, 16],
    memory: [
      0,
      ...[64, 128, 256, 512].map((n) => n * MiB),
      ...[1, 2, 3, 4, 6, 8, 12, 16, 32].map((n) => n * GiB),
    ],
  },
  disk: [10, 15, 20, 30, 40, 60, 80, 100, 150, 200, 300, 500, 1000, 2000].map((n) => n * GiB),
};

/** What comes after a value on its slider. */
export const nextStop = (type: InstanceType, memory: number) =>
  stops[type].memory.find((n) => n > memory) ?? memory * 2;

/** Usual sizes of a VM. */
export const sizes = {
  XS: { vcpu: 1, memory: 512 * MiB, disk: 10 * GiB },
  S: { vcpu: 1, memory: GiB, disk: 10 * GiB },
  M: { vcpu: 2, memory: 2 * GiB, disk: 20 * GiB },
  L: { vcpu: 4, memory: 4 * GiB, disk: 40 * GiB },
};

export const newDraft = (type: InstanceType): Draft => ({
  type,
  name: "",
  parent: "",
  group: "default",
  image: type === "vm" ? "debian-13" : "",
  sum: "",
  network: "",
  ...(type === "vm" ? sizes.M : { vcpu: 0, memory: 0, disk: 0 }),
  pool: "",
  disks: [],
  nics: [],
  user: "",
  keys: "",
  password: "",
  restart: "unless-stopped",
  ports: [],
  volumes: [],
  env: [],
  scripts: [],
  values: {},
  settings: {},
});

/** What a new instance is called in all. */
export const fullName = (d: Pick<Draft, "name" | "parent">) => (d.parent ? `${d.parent}/${d.name}` : d.name);

/** What must be chosen again when the instance goes elsewhere: networks and pools stay where they are. */
export const moveTo = (parent: string, group = "default"): Partial<Draft> => ({
  parent,
  group,
  network: "",
  pool: "",
  nics: [],
});

const numbered = <T>(items: readonly T[] | undefined) =>
  (items ?? []).map((item, n) => ({ ...item, id: n + 1 }));

/** The settings of an instance that exists, ready to be changed. */
export function draftOf(i: InstanceDetail): Draft {
  const s = i.settings ?? {};
  return {
    ...newDraft(i.type),
    name: i.name,
    parent: i.parent ?? "",
    group: i.group,
    image: s.image ?? "",
    network: s.network ?? "",
    vcpu: s.vcpu ?? 0,
    memory: s.memory ?? 0,
    disk: s.disk ?? 0,
    pool: s.pool ?? "",
    disks: numbered(
      s.disks?.map((d) => ({ name: d.name ?? "", size: writeSize(d.size), pool: d.pool ?? "" })),
    ),
    nics: numbered(s.nics?.map((network) => ({ network }))),
    user: i.type === "vm" ? (s.user ?? "") : "",
    keys: s.ssh_keys?.join("\n") ?? "",
    agent: i.guest_agent,
    restart: s.restart ?? "unless-stopped",
    ports: numbered(
      s.ports?.map((p) => ({
        host: p.host ? String(p.host) : "",
        container: String(p.container),
        ip: p.host_ip ?? "",
        protocol: p.protocol ?? "tcp",
      })),
    ),
    volumes: numbered(
      s.volumes?.map((v) => ({ source: v.source ?? "", target: v.target, readOnly: !!v.read_only })),
    ),
    env: numbered([
      ...Object.entries(s.env ?? {}).map(([name, value]) => ({ name, value })),
      ...Object.entries(s.env_secrets ?? {}).map(([name, shared]) => ({ name, value: "", shared })),
      ...Object.entries(s.file_secrets ?? {}).map(([file, shared]) => ({
        name: "",
        value: "",
        shared,
        file,
      })),
    ]),
    settings: fromSettings(s, i.type),
    changing: true,
  };
}

// Where Docker and many images expect them.
const secretFile = (secret = "") => `/run/secrets/${secret}`;

/** Another secret for a row, or a value for `undefined`. A usual path follows the secret. */
export const pickSecret = (e: EnvRow, shared?: string): Partial<EnvRow> => ({
  shared,
  ...(shared === undefined
    ? { file: undefined }
    : e.file === secretFile(e.shared) && { file: secretFile(shared) }),
});

/** Gives the secret of a row in a file, or in a variable again. */
export const putInFile = (e: EnvRow, on: boolean): Partial<EnvRow> =>
  on
    ? { file: secretFile(e.shared) }
    : { file: undefined, name: e.name || (e.shared ?? "").toUpperCase().replace(/[^A-Z0-9]+/g, "_") };

const lines = (text: string) =>
  text
    .split("\n")
    .map((l) => l.trim())
    .filter(Boolean);
// A line left empty is not a mistake.
const usedPorts = (d: Draft) =>
  sharesNetwork(d) || (d.type === "vm" && d.parent)
    ? []
    : d.ports.filter((p) => p.host || p.container || p.ip);
const usedVolumes = (d: Draft) => d.volumes.filter((v) => v.source || v.target);
const usedEnv = (d: Draft) => d.env.filter((e) => e.name || e.value || e.shared !== undefined);
const isPath = (text: string) =>
  /^\/./.test(text) &&
  !/\p{Cc}/u.test(text) &&
  text
    .slice(1)
    .split("/")
    .every((part) => !["", ".", ".."].includes(part));
const usedNics = (d: Draft) =>
  d.type === "ctr" && (sharesNetwork(d) || alone(d.network)) ? [] : d.nics.filter((n) => n.network);
/** Docker connects a container on one of these to nothing else. */
export const alone = (network: string) => network === "host" || network === "none";

const isPort = (text: string) => /^\d{1,5}$/.test(text) && Number(text) > 0 && Number(text) < 65536;
const everywhere = (ip = "") => ["", "0.0.0.0", "::"].includes(ip);

/** Who already has a port of the node. */
function holderOf(p: PortRow, d: Draft, others: readonly Instance[]) {
  return others.find(
    (i) =>
      !(i.name === d.name && d.changing) &&
      i.origin !== d.name &&
      (i.parent ?? "") === d.parent &&
      i.ports?.some(
        (o) =>
          String(o.host) === p.host &&
          (o.protocol ?? "tcp") === p.protocol &&
          (everywhere(o.host_ip) || everywhere(p.ip) || o.host_ip === p.ip),
      ),
  )?.name;
}

export function nameMistake(
  name: string,
  others: readonly Pick<Instance, "name">[],
  t: Messages,
  parent = "",
) {
  const full = fullName({ name, parent });
  return !name
    ? t.create.noName
    : badName(name, t) || (others.some((i) => i.name === full) ? t.create.taken(full) : "");
}

const badName = (name: string, t: Messages) =>
  name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(name)
    ? t.create.badName
    : name.includes("-replica-")
      ? t.create.reserved
      : "";

/** What is wrong, by field: « name », « port.3.host »... Same rules as internal/core/rules.go. */
export function check(d: Draft, others: readonly Instance[], t: Messages): Record<string, string> {
  const wrong: Record<string, string> = {};
  const say = (field: string, message: string | false) => {
    if (message) wrong[field] = message;
  };
  if (!d.changing) say("name", nameMistake(d.name, others, t, d.parent));
  say("group", !!d.group && badName(d.group, t));
  if (d.type === "ctr") checkContainer(d, say, t);
  else if (!d.changing) checkNewVM(d, say, t);
  else checkAccess(d, say, t);
  for (const disk of d.disks) {
    const size = parseSize(disk.size);
    say(`disk.${disk.id}.size`, !size && t.config.mistakes.size);
  }

  const published = new Set<string>();
  for (const p of usedPorts(d)) {
    const key = `${p.ip}:${p.host}/${p.protocol}`;
    const holder = isPort(p.host) && holderOf(p, d, others);
    say(`port.${p.id}.container`, !isPort(p.container) && t.create.badPort);
    say(
      `port.${p.id}.host`,
      p.host || d.type === "vm"
        ? !isPort(p.host)
          ? t.create.badPort
          : published.has(key)
            ? t.create.samePort
            : !!holder && t.create.busyPort(p.host, holder)
        : !!p.ip && t.create.needsHost,
    );
    published.add(key);
  }

  for (const key of settingKeys) {
    if (!applies(key, d)) continue;
    const mistake = mistakeIn(key, d);
    say(
      key,
      mistake === "format"
        ? t.config.mistakes.format(t.config.fields[key].example ?? "")
        : !!mistake && t.config.mistakes[mistake],
    );
  }
  if (d.type === "vm") {
    say(
      "cpu_topology",
      settingValue("cpu_topology", d) === "threads" && d.vcpu % 2 > 0 && t.config.mistakes.odd,
    );
    const least = applies("memory_min", d) && parseSize(String(settingValue("memory_min", d)));
    say("memory_min", !!least && least > d.memory && t.config.mistakes.overMemory);
  }
  return wrong;
}

type Say = (field: string, message: string | false) => void;

function checkNewVM(d: Draft, say: Say, t: Messages) {
  const image = d.image.trim();
  const source = settingValue("source", d);
  if (source === "network") return;
  if (source === "disk") {
    say("image", !/^[^/\s]+\/\S+$/.test(image) && t.create.badDisk);
    return;
  }
  if (isAddress(image)) {
    const complete = URL.canParse(image) && new URL(image).pathname.length > 1;
    say("image", !complete && t.create.badAddress);
    const needed = /^http:/i.test(image) && !image.includes("#");
    const sum = d.sum.trim();
    say("sum", (!!sum || needed) && !/^[0-9a-f]{64}$/i.test(sum) && (sum ? t.create.badSum : t.create.noSum));
  } else if (source === "iso") say("image", !image && t.create.badISO);
  else say("image", !/^[a-z0-9][a-z0-9.-]*(@[0-9a-f]+)?$/.test(image) && t.create.badVmImage);
  if (!usesImage(d)) return;
  say(
    "user",
    !!d.user && (d.user === "root" || !/^[a-z_][a-z0-9_-]{0,31}$/.test(d.user)) && t.create.badUser,
  );
  checkAccess(d, say, t);
  for (const i of inputsOf(d.scripts))
    say(`value.${i.name}`, i.required && !d.values[i.name] && t.library.noValue);
}

export const isKey = (key: string) => /^(ssh-|ecdsa-|sk-)[a-z0-9@.-]+ [A-Za-z0-9+/]+=*( .*)?$/.test(key);

/** The same limits as the server. */
export const badPassword = (password: string) => {
  const bytes = new TextEncoder().encode(password).length;
  return bytes < 8 || bytes > 72;
};

function checkAccess(d: Draft, say: Say, t: Messages) {
  say("password", !!d.password && badPassword(d.password) && t.create.badPassword);
  say("keys", !lines(d.keys).every(isKey) && t.create.badKey);
}

function checkContainer(d: Draft, say: Say, t: Messages) {
  const image = d.image.trim();
  say(
    "image",
    // Docker inside a container has an image of its own.
    !image && runsDocker(d)
      ? false
      : image.endsWith(":")
        ? t.create.noTag
        : !/^[a-z0-9][a-z0-9._/:@-]*$/i.test(image) && t.create.badImage,
  );
  const targets = new Set<string>();
  for (const v of usedVolumes(d)) {
    const target = v.target.replace(/\/+$/, "");
    say(`volume.${v.id}.source`, !/^(\/.*|[a-zA-Z0-9][a-zA-Z0-9_.-]+)$/.test(v.source) && t.create.badSource);
    say(
      `volume.${v.id}.target`,
      !/^\/./.test(target) ? t.create.badTarget : targets.has(target) && t.create.sameTarget,
    );
    targets.add(target);
  }
  say("env.text", envMistake(d.envText, t) ?? false);
  const names = new Set<string>();
  for (const e of usedEnv(d)) {
    say(`env.${e.id}.value`, e.shared === "" && t.secrets.choose);
    if (e.file !== undefined) {
      const twice = targets.has(e.file) && t.secrets.samePath;
      say(`env.${e.id}.name`, isPath(e.file) ? twice : t.secrets.badPath);
      targets.add(e.file);
      continue;
    }
    say(
      `env.${e.id}.name`,
      !e.name || e.name.includes("=") ? t.create.badEnv : names.has(e.name) && t.create.sameEnv,
    );
    names.add(e.name);
  }
}

/** Every choice that is not the usual one. */
function settingsOf(d: Draft): InstanceSettings {
  const image = d.image.trim();
  const nics = usedNics(d).map((n) => n.network);
  const ports = usedPorts(d).map((p) => ({
    container: Number(p.container),
    ...(p.host && { host: Number(p.host) }),
    ...(p.ip && { host_ip: p.ip }),
    protocol: p.protocol,
  }));
  const common = {
    ...(d.vcpu && { vcpu: d.vcpu }),
    ...(d.memory && { memory: d.memory }),
    ...(d.network && !sharesNetwork(d) && { network: d.network }),
    ...(nics.length && { nics }),
    ...(ports.length && { ports }),
    ...toSettings(d),
  };
  if (d.type === "vm") {
    const source = settingValue("source", d);
    const ready = usesImage(d);
    const keys = lines(d.keys);
    const sum = isAddress(image) && !image.includes("#") && d.sum.trim();
    const disks = d.disks.map((disk) => ({
      ...(disk.name && { name: disk.name }),
      size: parseSize(disk.size) ?? 0,
      ...(disk.pool && (d.changing || !d.parent) && { pool: disk.pool }),
    }));
    return {
      ...common,
      ...(source !== "network" && !d.changing && { image: sum ? `${image}#sha256=${sum}` : image }),
      ...(source !== "disk" && { disk: d.disk }),
      ...(d.pool && !d.changing && { pool: d.pool }),
      ...(disks.length && { disks }),
      ...(ready && !d.changing && d.user && { user: d.user }),
      ...(ready && keys.length && { ssh_keys: keys }),
    };
  }
  const volumes = usedVolumes(d).map((v) => ({
    source: v.source,
    target: v.target,
    ...(v.readOnly && { read_only: true }),
  }));
  const env = usedEnv(d).filter((e) => e.shared === undefined);
  const secrets = usedEnv(d).filter((e) => e.shared !== undefined);
  const shared = secrets.flatMap((e) => (e.file === undefined ? [[e.name, e.shared ?? ""] as const] : []));
  const files = secrets.flatMap((e) => (e.file === undefined ? [] : [[e.file, e.shared ?? ""] as const]));
  return {
    ...common,
    ...((image || !runsDocker(d)) && { image }),
    ...(d.restart !== "unless-stopped" && { restart: d.restart }),
    ...(volumes.length && { volumes }),
    ...(env.length && { env: Object.fromEntries(env.map((e) => [e.name, e.value])) }),
    ...(shared.length && { env_secrets: Object.fromEntries(shared) }),
    ...(files.length && { file_secrets: Object.fromEntries(files) }),
  };
}

/** Only what the person has chosen: the server fills in the rest. */
export function toRequest(d: Draft): InstanceCreate {
  return {
    name: fullName(d),
    type: d.type,
    // Without a group, it gets the one of its parent.
    ...(d.group && (d.parent || d.group !== "default") && { group: d.group }),
    ...settingsOf(d),
    ...(d.type === "vm" && usesImage(d) && d.password && { password: d.password }),
    ...(d.type === "vm" && usesImage(d) && scriptsOf(d)),
  };
}

/** Without the values of a script that was chosen, then put back. */
function scriptsOf(d: Draft): Pick<InstanceCreate, "scripts" | "values"> {
  if (!d.scripts.length) return {};
  const given = inputsOf(d.scripts).flatMap(({ name }) => {
    const value = d.values[name];
    return value ? [[name, value] as const] : [];
  });
  return {
    scripts: d.scripts.map((s) => s.name),
    ...(given.length && { values: Object.fromEntries(given) }),
  };
}

export type InstanceChange = Record<string, unknown>;

// The parts of these change one by one.
const nested = new Set(["env", "env_secrets", "file_secrets", "health_check"]);

function difference(before: Record<string, unknown>, after: Record<string, unknown>): InstanceChange {
  const out: InstanceChange = {};
  for (const key of new Set([...Object.keys(before), ...Object.keys(after)])) {
    const [from, to] = [before[key], after[key]];
    if (JSON.stringify(from) === JSON.stringify(to)) continue;
    out[key] =
      nested.has(key) && from && to
        ? difference(from as Record<string, unknown>, to as Record<string, unknown>)
        : (to ?? null);
  }
  return out;
}

const dependent = ["no_new_privileges", "disk_bus", "nic_model"] as const;

/** What to ask for, to go from a draft to another. What goes back to the usual value is null. */
export function toChange(before: Draft, after: Draft): InstanceChange {
  const change = difference(settingsOf(before), settingsOf(after));
  // Nothing says that a setting is as usual when its usual value moves with another one.
  for (const key of dependent) {
    if (!applies(key, before) || !applies(key, after)) continue;
    const value = settingValue(key, after);
    if (value === settingValue(key, before)) delete change[key];
    else change[key] = value;
  }
  return {
    ...(before.group !== (after.group || "default") && { group: after.group || "default" }),
    ...change,
    ...(after.password && { password: after.password }),
  };
}

/** The end of a public key says whose it is, when it is there. */
const keyName = (key: string) => key.split(/ +/).slice(2).join(" ") || key;

const portWord = (p: Schemas["Port"]) => {
  const ip = p.host_ip?.includes(":") ? `[${p.host_ip}]` : p.host_ip;
  const left = [ip, p.host].filter(Boolean).map((part) => `${part}:`);
  return `${left.join("")}${p.container || "PORT"}${p.protocol === "udp" ? "/udp" : ""}`;
};
const volumeWord = (v: Schemas["Mount"]) => `${v.source}:${v.target}${v.read_only ? ":ro" : ""}`;
const diskWord = (d: Schemas["ExtraDisk"]) =>
  [d.name, writeSize(d.size), d.pool ?? (d.name && "")].filter((part) => part !== undefined).join(":");

/** The same creation in a terminal: see internal/cli/params.go. */
export function toCommand(r: InstanceCreate, scripts: readonly Script[] = []) {
  const words = ["vfctl", "add", r.type, !r.name || r.name.endsWith("/") ? `${r.name}NAME` : r.name];
  const image = r.image || (r.type === "ctr" && r.inside ? "" : "IMAGE");
  if (r.source !== "network" && image) words.push(`image=${image}`);
  if (r.group) words.push(`group=${r.group}`);
  words.push(...settingWords(r));
  for (const name of r.scripts ?? []) words.push(`script=${name}`);
  // Never a secret itself: a command stays in the history of the terminal.
  const secrets = new Set(inputsOf(scripts).flatMap((i) => (i.secret ? [i.name] : [])));
  for (const [name, value] of Object.entries(r.values ?? {}))
    words.push(secrets.has(name) ? `value-file.${name}=${name}_FILE` : `value.${name}=${value}`);
  if (r.command) words.push("--", ...r.command);
  return words.map(quote).join(" ");
}

/** The settings as they are typed, without the image, the group and the command. */
export function settingWords({ command, ...r }: InstanceCreate) {
  const words: string[] = [];
  const add = (key: string, value: string | number | undefined) => value && words.push(`${key}=${value}`);
  add("vcpu", r.vcpu);
  add("mem", r.memory && writeSize(r.memory));
  add("disk", r.disk && writeSize(r.disk));
  for (const d of r.disks ?? []) add("disk", diskWord(d));
  add("pool", r.pool);
  add("network", r.network);
  // The first network is the one of the first card.
  if (r.nics?.length && !r.network) add("network", "default");
  for (const network of r.nics ?? []) add("network", network);
  if (r.type === "vm") add("user", r.user);
  for (const key of r.ssh_keys ?? []) add("ssh-key", key);
  // Never the password itself: a command stays in the history of the terminal.
  add("password-file", r.password && "PASSWORD_FILE");
  for (const p of r.ports ?? []) add("port", portWord(p));
  for (const v of r.volumes ?? []) add("volume", volumeWord(v));
  // Never the values themselves, which may be secrets.
  add("env-file", Object.keys(r.env ?? {}).length && "ENV_FILE");
  for (const [name, secret] of Object.entries(r.env_secrets ?? {}))
    words.push(`env-secret.${name}=${secret}`);
  for (const [path, secret] of Object.entries(r.file_secrets ?? {}))
    words.push(`file-secret.${path}=${secret}`);
  add("restart", r.restart);
  for (const [key, value] of toWords(r, r.type)) words.push(`${key}=${value}`);
  return words;
}

/** The same change in a terminal. */
export function toSetCommand(before: Draft, change: InstanceChange) {
  const words = ["vfctl", "set", before.name];
  const c = change as InstanceSettings & { group?: string; password?: string };
  const had = settingsOf(before);
  const put = <T>(key: string, value: T | null | undefined, write: (value: T) => string) => {
    if (value !== undefined) words.push(`${key}=${value === null ? "" : write(value)}`);
  };
  const putAll = <T>(key: string, values: T[] | null | undefined, write: (value: T) => string) => {
    if (values === null) words.push(`${key}=`);
    for (const value of values ?? []) words.push(`${key}=${write(value)}`);
  };
  put("image", c.image, String);
  put("group", c.group, String);
  put("vcpu", c.vcpu, String);
  put("mem", c.memory, writeSize);
  put("disk", c.disk, writeSize);
  if (c.disks !== undefined) {
    const kept = c.disks ?? [];
    for (const d of had.disks ?? []) if (!kept.some((k) => k.name === d.name)) words.push(`disk-=${d.name}`);
    for (const d of kept) {
      const old = had.disks?.find((o) => o.name && o.name === d.name);
      if (old?.size !== d.size) words.push(`disk+=${diskWord(d)}`);
    }
  }
  put("network", c.network, String);
  if (c.nics !== undefined) {
    const left = [...(c.nics ?? [])];
    for (const network of had.nics ?? []) {
      const at = left.indexOf(network);
      if (at < 0) words.push(`network-=${network}`);
      else left.splice(at, 1);
    }
    for (const network of left) words.push(`network+=${network}`);
  }
  if (c.ssh_keys !== undefined) {
    const kept = c.ssh_keys ?? [];
    for (const key of had.ssh_keys ?? []) if (!kept.includes(key)) words.push(`ssh-key-=${keyName(key)}`);
    for (const key of kept) if (!had.ssh_keys?.includes(key)) words.push(`ssh-key+=${key}`);
  }
  put("password-file", c.password && "PASSWORD_FILE", String);
  putAll("port", c.ports, portWord);
  putAll("volume", c.volumes, volumeWord);
  // What goes from one to the other needs one word, not two.
  const gone = (now: object | null | undefined, had = {}): Record<string, string | null> =>
    now === null ? Object.fromEntries(Object.keys(had).map((name) => [name, null])) : { ...now };
  const env = Object.entries(gone(c.env, had.env));
  const shared = Object.entries(gone(c.env_secrets, had.env_secrets));
  const given = new Set([...env, ...shared].flatMap(([name, value]) => (value === null ? [] : [name])));
  for (const [name, value] of env) if (value === null && !given.has(name)) words.push(`env.${name}-=`);
  put("env-file", env.some(([, value]) => value !== null) ? "ENV_FILE" : undefined, String);
  for (const [name, secret] of shared) {
    if (secret !== null) words.push(`env-secret.${name}=${secret}`);
    else if (!given.has(name)) words.push(`env-secret.${name}-=`);
  }
  for (const [path, secret] of Object.entries(gone(c.file_secrets, had.file_secrets)))
    words.push(secret === null ? `file-secret.${path}-=` : `file-secret.${path}=${secret}`);
  put("restart", c.restart, String);
  if ((c.health_check as unknown) === null) words.push("hc=");
  // One word says both.
  const logs = (c.log_size !== undefined || c.log_files !== undefined) &&
    c.log_size !== null && {
      log_size: c.log_size ?? had.log_size,
      log_files: c.log_files ?? had.log_files,
    };
  for (const [key, value] of toWords({ ...c, ...logs }, before.type)) words.push(`${key}=${value}`);
  return words.map(quote).join(" ");
}
