import type { Locale, Messages } from "@/i18n/i18n";
import { formatNumber, formatSize } from "@/lib/format";
import { type Draft, newDraft } from "./draft";
import {
  describe,
  type SectionId,
  type SettingKey,
  settingsIn,
  settingValue,
  touched,
  usesImage,
} from "./settings";

/** What each section holds besides its advanced settings. */
const own: Partial<Record<SectionId, readonly (keyof Draft)[]>> = {
  identity: ["name", "parent", "group"],
  system: ["image", "sum"],
  image: ["image"],
  resources: ["vcpu", "memory"],
  disks: ["disk", "pool", "disks"],
  network: ["network", "nics", "ports"],
  access: ["user", "keys", "password"],
  scripts: ["scripts", "values"],
  volumes: ["volumes"],
  variables: ["env"],
  execution: ["restart"],
};

const places: Record<string, SectionId> = {
  name: "identity",
  group: "identity",
  sum: "system",
  user: "access",
  password: "access",
  keys: "access",
  disk: "disks",
  port: "network",
  nic: "network",
  network: "network",
  volume: "volumes",
  env: "variables",
  value: "scripts",
};

/** The section of a field, by the name that its mistake has: `port.2.host`. */
export function sectionOf(field: string, type: Draft["type"]): SectionId | undefined {
  const [first = ""] = field.split(".");
  if (first === "image") return type === "vm" ? "system" : "image";
  return places[first] ?? describe(field as SettingKey)?.[type];
}

/** Whether something there is no longer what it was, or what a new instance has. */
export const isChanged = (id: SectionId, d: Draft, before: Draft = newDraft(d.type)) =>
  settingsIn(id, d).some((key) => settingValue(key, d) !== settingValue(key, before)) ||
  !!own[id]?.some((field) => JSON.stringify(d[field]) !== JSON.stringify(before[field]));

/** What a section holds, on one line. */
export function summaryOf(id: SectionId, d: Draft, t: Messages, locale: Locale): string {
  const words = t.config.summary;
  const known = new Set(touched(d));
  const others = settingsIn(id, d)
    .filter((key) => known.has(key))
    .map((key) => t.config.fields[key].label);
  const size = (n: number) => (n ? formatSize(n, locale) : "");
  const listed = (parts: readonly (string | undefined | false)[]) => parts.filter(Boolean).join(", ");
  switch (id) {
    case "identity":
      return listed([d.name || words.noName, d.group && t.detail.inGroup(d.group)]);
    case "system":
    case "image":
      return d.image || words.noImage;
    case "resources":
      return (
        listed([
          !!d.vcpu && words.cpu(formatNumber(d.vcpu, locale)),
          !!d.memory && words.memory(size(d.memory)),
          ...others,
        ]) || t.detail.noLimit
      );
    case "disks":
      return listed([size(d.disk), !!d.disks.length && words.moreDisks(d.disks.length), ...others]);
    case "network":
      return listed([
        d.network || words.usualNetwork,
        !!d.ports.length && words.ports(d.ports.length),
        ...others,
      ]);
    case "access":
      return !usesImage(d)
        ? words.usual
        : listed([!!d.keys.trim() && words.key, !!d.password && words.password]) ||
            (d.changing ? words.unchanged : words.noAccess);
    case "scripts":
      return listed(d.scripts.map((s) => s.name)) || words.none;
    case "volumes":
      return listed(d.volumes.map((v) => v.target)) || words.none;
    case "variables":
      return listed(d.env.map((e) => e.name)) || words.none;
    case "execution":
      return listed([t.detail.restartPolicy[d.restart], ...others]);
    default:
      return others.join(", ") || words.usual;
  }
}

/** Nobody could enter such a VM. */
export const lacksAccess = (d: Draft) =>
  d.type === "vm" && !d.changing && usesImage(d) && !d.keys.trim() && !d.password;
