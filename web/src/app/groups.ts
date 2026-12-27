import type { Group, Schemas } from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { parseSize, writeSize } from "@/lib/format";

export const groupHref = (name: string) => `/groups?q=${encodeURIComponent(name)}`;
export const instancesHref = (name: string) => `/instances?group=${encodeURIComponent(name)}`;

type Change = Schemas["GroupChange"];

/** What is typed: a quota stays as it was written, right or wrong. */
export type GroupDraft = {
  name: string;
  /** It is for the previews of a project: it stays isolated. */
  previews: boolean;
  description: string;
  isolated: boolean;
  internet: boolean;
  containerNetwork: string;
  vmNetwork: string;
  pool: string;
  vcpu: string;
  memory: string;
  disk: string;
  instances: string;
};

export const newGroup = (name = ""): GroupDraft => ({
  name,
  previews: false,
  description: "",
  isolated: false,
  internet: true,
  containerNetwork: "",
  vmNetwork: "",
  pool: "",
  vcpu: "",
  memory: "",
  disk: "",
  instances: "",
});

const sizeOf = (n?: number) => (n ? writeSize(n) : "");
const countOf = (n?: number) => (n ? String(n) : "");

export const groupDraft = (g: Group): GroupDraft => ({
  name: g.name,
  previews: !!g.previews,
  description: g.description ?? "",
  isolated: g.isolated,
  // It only means something for an isolated group.
  internet: !g.isolated || g.internet,
  containerNetwork: g.container_network ?? "",
  vmNetwork: g.vm_network ?? "",
  pool: g.pool ?? "",
  vcpu: countOf(g.max_vcpu),
  memory: sizeOf(g.max_memory),
  disk: sizeOf(g.max_disk),
  instances: countOf(g.max_instances),
});

const cpus = (text: string) => Number(text.replace(",", ".") || 0);
const nameRule = /^[a-z]([a-z0-9-]*[a-z0-9])?$/;

export type GroupWrong = Partial<Record<"name" | "vcpu" | "memory" | "disk" | "instances", string>>;

/** `known`: the names that a new group cannot take. */
export function checkGroup(d: GroupDraft, known: readonly string[], t: Messages): GroupWrong {
  const size = (text: string) => !!text && !parseSize(text) && t.groups.badSize;
  const all = {
    name: checkGroupName(d.name, known, t),
    vcpu: !!d.vcpu && !(/^\d+([.,]\d+)?$/.test(d.vcpu) && cpus(d.vcpu) > 0) && t.groups.badCpu,
    memory: size(d.memory),
    disk: size(d.disk),
    instances: !!d.instances && !/^[1-9]\d{0,3}$/.test(d.instances) && t.groups.badCount,
  };
  return Object.fromEntries(Object.entries(all).filter(([, message]) => message));
}

export const checkGroupName = (name: string, known: readonly string[], t: Messages) => {
  if (!name) return t.create.noName;
  if (known.includes(name)) return t.groups.taken(name);
  return name.length > 50 || !nameRule.test(name) ? t.create.badName : "";
};

const valuesOf = (d: GroupDraft): Required<Change> => ({
  description: d.description.trim(),
  isolated: d.isolated,
  internet: !d.isolated || d.internet,
  container_network: d.isolated ? "" : d.containerNetwork,
  vm_network: d.isolated ? "" : d.vmNetwork,
  pool: d.pool,
  max_vcpu: cpus(d.vcpu),
  max_memory: parseSize(d.memory) ?? 0,
  max_disk: parseSize(d.disk) ?? 0,
  max_instances: Number(d.instances || 0),
});

/** Only what differs: someone else may change the rest meanwhile. */
export function toGroupChange(before: GroupDraft, after: GroupDraft): Change {
  const [had, wanted] = [valuesOf(before), valuesOf(after)];
  const moved = Object.entries(wanted).filter(([key, value]) => had[key as keyof Change] !== value);
  const change = Object.fromEntries(moved) as Change;
  // The isolation decides on these by itself.
  if (change.isolated) {
    delete change.container_network;
    delete change.vm_network;
  }
  if (change.isolated === false) delete change.internet;
  return change;
}

/** What makes the instances change of network. */
export const movesInstances = (c: Change) => c.isolated !== undefined || c.internet !== undefined;

// See internal/cli/groups.go.
const words: [keyof Change, string][] = [
  ["description", "desc"],
  ["container_network", "ctr-network"],
  ["vm_network", "vm-network"],
  ["pool", "pool"],
  ["max_vcpu", "max-vcpu"],
  ["max_memory", "max-mem"],
  ["max_disk", "max-disk"],
  ["max_instances", "max-instances"],
  ["isolated", "isolated"],
  ["internet", "internet"],
];

export function groupCommand(verb: "add" | "set", name: string, c: Change) {
  const out = ["vfctl", verb, "group", name || "NAME"];
  for (const [key, word] of words) {
    const value = c[key];
    if (value === undefined) continue;
    let text = String(value);
    if (typeof value === "boolean") text = value ? "on" : "off";
    else if (!value) text = key === "description" ? "" : "none";
    else if (key === "max_memory" || key === "max_disk") text = writeSize(Number(value));
    out.push(`${word}=${text}`);
  }
  return out.map(quote).join(" ");
}

/** The name of a copy: lab-web and web both become essai-web in the group essai. */
export function copyName(name: string, from: string, to: string) {
  const at = name.indexOf("/") + 1;
  const own = name.slice(at);
  return `${name.slice(0, at)}${to}-${own.startsWith(`${from}-`) ? own.slice(from.length + 1) : own}`;
}
