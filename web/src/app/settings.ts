import type { InstanceType, Schemas } from "@/api/client";
import { quote, splitWords } from "@/lib/commandLine";
import { parseSize, writeSize } from "@/lib/format";

export type InstanceSettings = Schemas["InstanceSettings"];

/** The parts of the window, in the order of the screen. */
export const sections = {
  vm: [
    "identity",
    "system",
    "resources",
    "disks",
    "network",
    "access",
    "scripts",
    "boot",
    "hardware",
    "protection",
  ],
  ctr: ["identity", "image", "network", "volumes", "variables", "resources", "execution", "health", "rights"],
} as const satisfies Record<InstanceType, readonly string[]>;
export type SectionId = (typeof sections)[InstanceType][number];

type Kind =
  | "text"
  /** Several values, with commas. */
  | "list"
  /** A command, with quotes around what holds spaces. */
  | "words"
  | "area"
  | "number"
  | "size"
  | "switch"
  | "choice"
  /** The name of a container. */
  | "container"
  /** The names of the instances that come first. */
  | "instances";

type Description = {
  /** Its name in `vfctl add` and `vfctl set`. */
  cli: string;
  kind: Kind;
  /** Where it stands for a VM, for a container, or both. */
  vm?: SectionId;
  ctr?: SectionId;
  /** Its name in the API, when this one is taken. */
  api?: keyof InstanceSettings;
  /** Only read when a VM is created. */
  initial?: boolean;
  options?: readonly string[];
  /** The value of a choice or a switch that nobody touched. */
  usual?: string | boolean;
  /** A number that means the same as an empty field. */
  fallback?: number;
  pattern?: RegExp;
  min?: number;
  max?: number;
};

const MiB = 1024 ** 2;
const address6 = /^[0-9a-f:]*:[0-9a-f:]*$/i;
const openPort = /^\d{1,5}(-\d{1,5})?(\/(tcp|udp))?$/i;
const address = /^(\d{1,3}(\.\d{1,3}){3}|[0-9a-f:]*:[0-9a-f:]*)$/i;
const hostname = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$/i;

const described = {
  description: { cli: "desc", kind: "text", vm: "identity", ctr: "identity" },
  tags: {
    cli: "tags",
    kind: "list",
    vm: "identity",
    ctr: "identity",
    pattern: /^[\p{L}\p{N}][\p{L}\p{N} _.:-]{0,49}$/u,
  },

  source: {
    cli: "source",
    kind: "choice",
    vm: "system",
    options: ["image", "iso", "disk", "network"],
    usual: "image",
    initial: true,
  },
  os: { cli: "os", kind: "choice", vm: "system", options: ["linux", "windows", "other"], usual: "linux" },
  containers_inside: { cli: "", kind: "switch", vm: "system" },
  pull: {
    cli: "pull",
    kind: "choice",
    ctr: "image",
    options: ["missing", "always", "never"],
    usual: "missing",
  },

  cpu_model: {
    cli: "cpumodel",
    kind: "choice",
    vm: "resources",
    options: ["host", "x86-64-v3", "x86-64-v2"],
    usual: "host",
  },
  cpu_topology: {
    cli: "topo",
    kind: "choice",
    vm: "resources",
    options: ["cores", "sockets", "threads"],
    usual: "cores",
  },
  cpu_limit: { cli: "cpulimit", kind: "number", vm: "resources", min: 1, max: 100 },
  cpuset: {
    cli: "cpupin",
    kind: "text",
    vm: "resources",
    ctr: "resources",
    pattern: /^\d+(-\d+)?(,\d+(-\d+)?)*$/,
  },
  cpu_priority: {
    cli: "cpuprio",
    kind: "choice",
    vm: "resources",
    options: ["low", "normal", "high"],
    usual: "normal",
  },
  memory_min: { cli: "memmin", kind: "size", vm: "resources", min: 128 * MiB },
  swap: { cli: "swap", kind: "size", ctr: "resources" },
  pids: { cli: "pids", kind: "number", ctr: "resources", min: 1 },
  shared_memory: { cli: "shm", kind: "size", ctr: "resources", fallback: 64 * MiB },
  log_size: { cli: "logs", kind: "size", ctr: "resources", fallback: 10 * MiB },
  log_files: { cli: "", kind: "number", ctr: "resources", fallback: 3, min: 1, max: 100 },
  balloon: { cli: "balloon", kind: "switch", vm: "resources", usual: true },
  huge_pages: { cli: "huge", kind: "switch", vm: "resources" },
  nested: { cli: "nested", kind: "switch", vm: "resources" },
  vms_inside: { cli: "", kind: "switch", vm: "resources" },

  disk_format: {
    cli: "format",
    kind: "choice",
    vm: "disks",
    options: ["qcow2", "raw"],
    usual: "qcow2",
    initial: true,
  },
  disk_bus: { cli: "bus", kind: "choice", vm: "disks", options: ["virtio", "scsi", "sata"], usual: "virtio" },
  disk_cache: {
    cli: "cache",
    kind: "choice",
    vm: "disks",
    options: ["none", "writeback", "writethrough"],
    usual: "none",
  },
  disk_iops: { cli: "iops", kind: "number", vm: "disks", min: 1 },
  discard: { cli: "discard", kind: "switch", vm: "disks", usual: true },

  share_network: { cli: "share", kind: "container", ctr: "network" },
  ip: { cli: "ip", kind: "text", vm: "network", ctr: "network", initial: true },
  gateway: { cli: "gw", kind: "text", vm: "network", pattern: address, initial: true },
  ip6: { cli: "ip6", kind: "text", vm: "network", ctr: "network", initial: true },
  gateway6: { cli: "gw6", kind: "text", vm: "network", pattern: address6, initial: true },
  reserved_ip: { cli: "reserve", kind: "text", vm: "network", pattern: address },
  dns: { cli: "dns", kind: "list", vm: "network", ctr: "network", pattern: address, initial: true },
  mac: {
    cli: "mac",
    kind: "text",
    vm: "network",
    pattern: /^[0-9a-f][02468ace](:[0-9a-f]{2}){5}$/i,
    initial: true,
  },
  nic_model: {
    cli: "nic",
    kind: "choice",
    vm: "network",
    options: ["virtio", "e1000e"],
    usual: "virtio",
  },
  firewall: { cli: "firewall", kind: "choice", vm: "network", options: ["auto", "on", "off"], usual: "auto" },
  open: { cli: "open", kind: "list", vm: "network", pattern: openPort },
  mtu: { cli: "mtu", kind: "number", vm: "network", min: 576, max: 9216 },
  rate: { cli: "rate", kind: "number", vm: "network", min: 1 },

  hostname: {
    cli: "host",
    kind: "text",
    vm: "access",
    ctr: "network",
    pattern: hostname,
    initial: true,
  },
  timezone: {
    cli: "tz",
    kind: "text",
    vm: "access",
    pattern: /^[a-z0-9_+-]+(\/[a-z0-9_+-]+)*$/i,
    initial: true,
  },
  packages: {
    cli: "pkgs",
    kind: "list",
    vm: "access",
    pattern: /^[a-z0-9][a-z0-9.+_:-]*$/i,
    initial: true,
  },
  ssh_password: { cli: "sshpw", kind: "switch", vm: "access", initial: true },
  upgrade: { cli: "upgrade", kind: "switch", vm: "access", usual: true, initial: true },
  cloud_config: { cli: "ci", kind: "area", vm: "access", initial: true },

  firmware: {
    cli: "fw",
    kind: "choice",
    vm: "boot",
    options: ["uefi", "bios"],
    usual: "uefi",
    initial: true,
  },
  boot: { cli: "boot", kind: "choice", vm: "boot", options: ["disk", "cdrom", "network"], usual: "disk" },
  machine: {
    cli: "machine",
    kind: "choice",
    vm: "boot",
    options: ["q35", "i440fx"],
    usual: "q35",
    initial: true,
  },
  after: { cli: "after", kind: "instances", vm: "boot", ctr: "execution" },
  delay: { cli: "delay", kind: "number", vm: "boot", ctr: "execution", min: 1, max: 3600 },
  autostart: { cli: "autostart", kind: "switch", vm: "boot", usual: true },
  secure_boot: { cli: "secure", kind: "switch", vm: "boot", initial: true },
  tpm: { cli: "tpm", kind: "switch", vm: "boot" },

  video: {
    cli: "video",
    kind: "choice",
    vm: "hardware",
    options: ["virtio", "std", "none"],
    usual: "virtio",
  },
  pci: { cli: "pci", kind: "list", vm: "hardware", pattern: /^[0-9a-f]{4}:[0-9a-f]{2}:[0-9a-f]{2}\.[0-7]$/i },
  usb: { cli: "usb", kind: "list", vm: "hardware", pattern: /^[0-9a-f]{4}:[0-9a-f]{4}$/i },
  vnc: { cli: "vnc", kind: "switch", vm: "hardware", usual: true },
  serial: { cli: "serial", kind: "switch", vm: "hardware", usual: true },
  agent: { cli: "agent", kind: "switch", vm: "hardware", usual: true },

  command: { cli: "cmd", kind: "words", ctr: "execution" },
  entrypoint: { cli: "entry", kind: "words", ctr: "execution" },
  run_as: {
    cli: "user",
    kind: "text",
    ctr: "execution",
    api: "user",
    pattern: /^[a-z0-9_][a-z0-9_.-]*(:[a-z0-9_][a-z0-9_.-]*)?$/i,
  },
  directory: { cli: "dir", kind: "text", ctr: "execution", pattern: /^\// },
  on_crash: {
    cli: "crash",
    kind: "choice",
    vm: "protection",
    options: ["restart", "stop", "dump"],
    usual: "restart",
  },
  stop_timeout: {
    cli: "stop",
    kind: "number",
    vm: "protection",
    ctr: "execution",
    fallback: 30,
    min: 1,
    max: 3600,
  },
  backup_export: { cli: "export", kind: "text", ctr: "execution" },
  backup_export_timeout: {
    cli: "exporttime",
    kind: "number",
    ctr: "execution",
    fallback: 3600,
    min: 1,
    max: 86400,
  },
  init: { cli: "init", kind: "switch", ctr: "execution" },
  read_only: { cli: "ro", kind: "switch", ctr: "execution" },
  protected: { cli: "lock", kind: "switch", vm: "protection", ctr: "execution" },
  watchdog: { cli: "watchdog", kind: "switch", vm: "protection" },
  runner: { cli: "runner", kind: "switch", vm: "access", initial: true },

  health_command: { cli: "hc", kind: "text", ctr: "health" },
  health_interval: { cli: "hci", kind: "number", ctr: "health", fallback: 30, min: 1 },
  health_retries: { cli: "hcr", kind: "number", ctr: "health", fallback: 3, min: 1 },

  capabilities: { cli: "caps", kind: "list", ctr: "rights", pattern: /^[a-z][a-z_]+$/i },
  devices: { cli: "dev", kind: "list", ctr: "rights", pattern: /^\/dev\/[^:\s]+(:\/dev\/[^:\s]+)?$/ },
  gpu: { cli: "gpu", kind: "choice", ctr: "rights", options: ["", "dri", "nvidia"], usual: "" },
  no_new_privileges: { cli: "noesc", kind: "switch", ctr: "rights", usual: true },
  privileged: { cli: "priv", kind: "switch", ctr: "rights" },
  docker_inside: { cli: "", kind: "switch", ctr: "rights" },
} as const satisfies Record<string, Description>;

export type SettingKey = keyof typeof described;
export type Value = string | boolean;
/** What was typed or ticked, right or wrong. What is missing was not touched. */
export type Values = Partial<Record<SettingKey, Value>>;

const table: Record<SettingKey, Description> = described;
export const settingKeys = Object.keys(described) as SettingKey[];

export const describe = (key: SettingKey) => table[key];

/** The values of a choice. The server only decides on the firewall of a new VM. */
export const optionsOf = (key: SettingKey, c: Context) =>
  (table[key].options ?? []).filter((o) => !(key === "firewall" && c.changing && o === "auto"));

/** What the other choices make of a setting. */
export type Context = {
  type: InstanceType;
  settings: Values;
  memory: number;
  password: string;
  /** For an instance that exists. */
  changing?: boolean;
  /** The instance that it runs in, if any. */
  parent?: string;
};

/** The API has one list for these, in this order. */
const insideKeys = {
  vm: { containers_inside: "ctr", vms_inside: "vm" },
  ctr: { docker_inside: "ctr" },
} as const satisfies Record<InstanceType, Partial<Record<SettingKey, InstanceType>>>;

const insideOf = (type: InstanceType) => Object.entries(insideKeys[type]) as [SettingKey, InstanceType][];

const chosen = (c: Context, key: SettingKey) => c.settings[key] ?? table[key].usual ?? "";

/** The value of a setting that nobody touched. */
export function usual(key: SettingKey, c: Context): Value {
  // Windows knows neither VirtIO disks nor VirtIO cards by itself.
  const windows = chosen(c, "os") === "windows";
  if (key === "disk_bus" && windows) return "sata";
  if (key === "nic_model" && windows) return "e1000e";
  // Nobody sees the screen of a VM inside another one.
  if (key === "video" && (windows || c.parent)) return "std";
  if (key === "ssh_password") return !!c.password;
  if (key === "no_new_privileges") return !chosen(c, "privileged");
  if (key === "firewall" && c.changing) return "off";
  return table[key].usual ?? (table[key].kind === "switch" ? false : "");
}

export const settingValue = (key: SettingKey, c: Context): Value => c.settings[key] ?? usual(key, c);

/** cloud-init only runs in the images made for it. */
export const usesImage = (c: Context) => settingValue("source", c) === "image";
export const sharesNetwork = (c: Context) => c.type === "ctr" && !!settingValue("share_network", c);

/** Docker inside a container asks for every right, and for root. */
export const runsDocker = (c: Context) =>
  c.type === "ctr" && !c.parent && settingValue("docker_inside", c) === true;

/** Whether a setting has a meaning, given the others. */
export function applies(key: SettingKey, c: Context): boolean {
  const { vm, ctr, initial } = table[key];
  if (!(c.type === "vm" ? vm : ctr)) return false;
  if (c.type === "vm" && initial && c.changing) return false;
  switch (key) {
    // One level only, far from the devices of the node.
    case "vms_inside":
    case "containers_inside":
      return !c.parent && settingValue("os", c) === "linux";
    case "docker_inside":
    case "pci":
    case "usb":
      return !c.parent;
    case "nested":
      return !c.parent && !(applies("vms_inside", c) && settingValue("vms_inside", c));
    case "privileged":
    case "no_new_privileges":
    case "run_as":
      return !runsDocker(c);
    case "hostname":
    case "dns":
    case "ip":
    case "ip6":
      return c.type === "vm" ? usesImage(c) : !sharesNetwork(c);
    case "timezone":
    case "packages":
    case "upgrade":
    case "cloud_config":
      return usesImage(c);
    case "ssh_password":
      return usesImage(c) && !!c.password;
    case "gateway":
      return usesImage(c) && !!settingValue("ip", c);
    case "gateway6":
      return usesImage(c) && !!settingValue("ip6", c);
    case "reserved_ip":
      return !(usesImage(c) && applies("ip", c) && settingValue("ip", c));
    // VirtualFleet only watches over the bridges of the node.
    case "firewall":
      return !c.parent;
    case "open":
      return !c.parent && settingValue("firewall", c) !== "off";
    case "disk_format":
      return settingValue("source", c) !== "disk";
    case "secure_boot":
      return settingValue("firmware", c) === "uefi" && settingValue("machine", c) === "q35";
    case "tpm":
      return settingValue("firmware", c) === "uefi";
    case "memory_min":
      return !!settingValue("balloon", c);
    case "vnc":
      return settingValue("video", c) !== "none";
    case "swap":
      return !!c.memory;
    case "health_interval":
    case "health_retries": {
      const command = settingValue("health_command", c);
      return !!command && command !== "none";
    }
    default:
      return true;
  }
}

/** The settings of a section, in order. */
export const settingsIn = (section: SectionId, c: Context) =>
  settingKeys.filter((key) => table[key][c.type] === section && applies(key, c));

/** The same for someone who reads them: with those that a VM only read when it was created. */
export const readableIn = (section: SectionId, c: Context) =>
  settingKeys.filter(
    (key) =>
      table[key][c.type] === section && applies(key, table[key].initial ? { ...c, changing: false } : c),
  );

/** The value of a setting as the API has it, if it has one. */
export function givenValue(key: SettingKey, s: InstanceSettings): unknown {
  const health = s.health_check as Record<string, unknown> | null | undefined;
  return key.startsWith("health_")
    ? health?.[key.slice("health_".length)]
    : (s as Record<string, unknown>)[table[key].api ?? key];
}

/** What was changed from the usual, and still counts. */
export const touched = (c: Context) =>
  settingKeys.filter((key) => applies(key, c) && settingValue(key, c) !== usual(key, c));

export const splitList = (text: string) =>
  text
    .split(",")
    .map((word) => word.trim())
    .filter(Boolean);

export type Mistake = "format" | "size" | "tooSmall" | "tooBig" | "whole";

/** What is wrong with a value, as far as this page can tell. */
export function mistakeIn(key: SettingKey, c: Context): Mistake | undefined {
  const { kind, pattern, min = 0, max = Number.MAX_SAFE_INTEGER } = table[key];
  const value = settingValue(key, c);
  if (typeof value === "boolean" || !value.trim()) return;
  const text = value.trim();
  if (kind === "number" || kind === "size") {
    if (kind === "number" && !/^\d+$/.test(text)) return "whole";
    const n = kind === "size" ? parseSize(text) : Number(text);
    if (n === undefined) return "size";
    // No limit for the logs, and no swap.
    if (kind === "size" && n === 0 && (key === "swap" || key === "log_size")) return;
    return n < Math.max(min, 1) ? "tooSmall" : n > max ? "tooBig" : undefined;
  }
  if (key === "ip" || key === "ip6") {
    const [ip = "", mask, more] = text.split("/");
    const right =
      (key === "ip" ? address : address6).test(ip) &&
      more === undefined &&
      (c.type === "vm") === (mask !== undefined);
    return right && (mask === undefined || /^\d{1,3}$/.test(mask)) ? undefined : "format";
  }
  const parts = kind === "list" || kind === "instances" ? splitList(text) : [text];
  return !pattern || parts.every((part) => pattern.test(part)) ? undefined : "format";
}

function read(key: SettingKey, value: Value) {
  if (typeof value === "boolean") return value;
  const text = value.trim();
  if (key === "firewall") return text === "on";
  switch (table[key].kind) {
    case "list":
    case "instances":
      return splitList(text);
    case "words":
      return splitWords(text);
    case "number":
      return Number(text);
    case "size":
      return parseSize(text);
    case "area":
      return value;
    default:
      return text;
  }
}

/** The settings to ask for: the server has the usual values by itself. */
export function toSettings(c: Context): InstanceSettings {
  const out: Record<string, unknown> = {};
  const inside = insideOf(c.type)
    .filter(([key]) => applies(key, c) && settingValue(key, c))
    .map(([, type]) => type);
  if (inside.length) out.inside = inside;
  for (const key of touched(c)) {
    if (key in insideKeys[c.type]) continue;
    const value = read(key, settingValue(key, c));
    if (Array.isArray(value) && !value.length) continue;
    if (key.startsWith("health_")) {
      out.health_check = { ...(out.health_check as object), [key.slice("health_".length)]: value };
    } else out[table[key].api ?? key] = value;
  }
  // There is nothing to show without a video card.
  if (out.video === "none") out.vnc = false;
  // The server reads one with the other, and no size as no limit.
  if (out.log_size === 0) out.log_files = 1;
  else if (out.log_size || out.log_files) {
    out.log_size ??= table.log_size.fallback;
    out.log_files ??= table.log_files.fallback;
  }
  return out as InstanceSettings;
}

/** The other way, for an instance that exists. */
export function fromSettings(s: InstanceSettings, type: InstanceType): Values {
  const from = s as Record<string, unknown>;
  const health = (s.health_check ?? {}) as Record<string, unknown>;
  const out: Values = {};
  for (const key of settingKeys) {
    const { kind, fallback, api, [type]: here } = table[key];
    if (!here) continue;
    const value = key.startsWith("health_") ? health[key.slice("health_".length)] : from[api ?? key];
    if (value === undefined || value === null || value === fallback) continue;
    if (key === "firewall") out[key] = value ? "on" : "off";
    else if (typeof value === "boolean") out[key] = value;
    else if (Array.isArray(value))
      out[key] = kind === "words" ? value.map(quote).join(" ") : value.join(", ");
    else out[key] = kind === "size" ? writeSize(Number(value)) : String(value);
  }
  for (const [key, inner] of insideOf(type)) if (s.inside?.includes(inner)) out[key] = true;
  // An instance that has nothing here does not have what a new one gets.
  if (type === "vm") {
    out.firmware ??= "bios";
    out.video ??= "std";
    out.cpu_topology ??= "sockets";
    out.disk_bus ??= "virtio";
    out.nic_model ??= "virtio";
  } else {
    out.no_new_privileges ??= false;
    if (!s.log_size) {
      out.log_size = "0";
      delete out.log_files;
    }
  }
  return out;
}

/** What `vfctl add` and `vfctl set` call each setting, once written by toSettings. */
export function toWords(s: InstanceSettings, type: InstanceType): [key: string, value: string][] {
  const from = s as Record<string, unknown>;
  const health = s.health_check as Record<string, unknown> | null | undefined;
  const out: [string, string][] = [];
  for (const key of settingKeys) {
    const { cli, kind, api, [type]: here } = table[key];
    if (!here || !cli) continue;
    const value = key.startsWith("health_") ? health?.[key.slice("health_".length)] : from[api ?? key];
    if (value === undefined) continue;
    let text = String(value);
    if (value === null) text = "";
    else if (key === "log_size")
      text =
        value === 0 ? "unlimited" : `${writeSize(Number(value))}x${s.log_files ?? table.log_files.fallback}`;
    else if (typeof value === "boolean") text = value ? "on" : "off";
    else if (Array.isArray(value)) text = kind === "words" ? value.map(quote).join(" ") : value.join(",");
    else if (kind === "size") text = writeSize(Number(value));
    else if (key === "delay") text = `${value}s`;
    // A file is easier to give than its text.
    else if (key === "cloud_config") text = "@cloud-init.yaml";
    out.push([cli, text]);
  }
  if (from.inside !== undefined) out.push(["inside", s.inside?.join(",") ?? ""]);
  return out;
}
