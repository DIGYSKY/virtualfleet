import type { Schemas } from "@/api/client";
import type { Locale, Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { formatSize, parseSize } from "@/lib/format";
import type { SettingKey } from "./settings";

const sizes = new Set(["memory", "memory_min", "disk", "swap", "shared_memory", "log_size"]);

/** A setting as the API names it, in the words of the forms. */
export const settingLabel = (name: string, t: Messages) =>
  t.config.others[name] ?? t.config.fields[name as SettingKey]?.label ?? name;

export const isSetting = (name: string, t: Messages) => name in t.config.others || name in t.config.fields;

/** The value of a setting, in one line. */
export function settingText(name: string, value: unknown, t: Messages, locale: Locale): string {
  if (value === undefined || value === null || value === "") return t.config.usual;
  if (typeof value === "boolean") return value ? t.config.yes : t.config.no;
  if (sizes.has(name)) return formatSize(Number(value), locale);
  if (name === "restart") return t.detail.restartPolicy[String(value)] ?? String(value);
  if (!Array.isArray(value)) {
    if (name === "health_check") {
      const { command, exec } = value as Schemas["ContainerCheck"];
      return command || (exec ?? []).map(quote).join(" ");
    }
    if (name === "sysctls")
      return Object.entries(value)
        .map(([key, one]) => `${key}=${one}`)
        .join(", ");
    return t.config.fields[name as SettingKey]?.options?.[String(value)] ?? String(value);
  }
  if (!value.length) return t.config.none;
  return value
    .map((item) => {
      if (name === "ports") {
        const p = item as Schemas["Port"];
        const address = p.host_ip?.includes(":") ? `[${p.host_ip}]` : p.host_ip;
        const from = [address, p.host].filter(Boolean).join(":");
        const to = `${p.container}${p.protocol === "udp" ? "/udp" : ""}`;
        return from ? `${from} → ${to}` : to;
      }
      if (name === "volumes") {
        const v = item as Schemas["Mount"];
        return `${v.source} → ${v.target}${v.read_only ? ` (${t.config.readOnly})` : ""}`;
      }
      if (name === "disks") {
        const d = item as Schemas["ExtraDisk"];
        return [d.name, formatSize(d.size, locale)].filter(Boolean).join(" ");
      }
      if (name === "inside") return t.type[item as Schemas["InstanceType"]];
      return String(item);
    })
    .join(name === "command" || name === "entrypoint" ? " " : ", ");
}

/** The variables that differ. Their values may be secret. */
export function changedNames(before: unknown, after: unknown) {
  const [a, b] = [before ?? {}, after ?? {}] as Record<string, unknown>[];
  return [...new Set([...Object.keys(a ?? {}), ...Object.keys(b ?? {})])]
    .filter((name) => a?.[name] !== b?.[name])
    .sort();
}

/** How an instance differs from what was asked. The server says it in English. */
export function driftText(drift: string, t: Messages, locale: Locale) {
  const state = (name: string) =>
    (t.state as Record<string, string>)[name]?.toLocaleLowerCase(locale) ?? name;
  const text = drift
    .split(", ")
    .map((part) => {
      if (part.startsWith("missing from ")) return t.drift.missing;
      const renamed = /^renamed to (.+)$/.exec(part);
      if (renamed?.[1]) return t.drift.renamed(renamed[1]);
      const variables = /^(\d+) variables? differs?$/.exec(part);
      if (variables?.[1]) return t.drift.variables(Number(variables[1]));
      const [, name, now = "", wanted = ""] = /^(?:(\w+) is )?(.+) instead of (.+)$/.exec(part) ?? [];
      if (!now) return part;
      if (!name) return t.drift.instead(state(now), state(wanted));
      const value = (v: string) => {
        if (name === "memory") return settingText(name, parseSize(v), t, locale);
        if (v === "none") return t.config.none;
        return settingText(name, v === "default" ? "" : v, t, locale);
      };
      return t.drift.setting(settingLabel(name, t), value(now), value(wanted));
    })
    .join(", ");
  return text.charAt(0).toLocaleUpperCase(locale) + text.slice(1);
}
