import type { Schemas } from "@/api/client";
import type { Messages } from "@/i18n/i18n";

export type Firewall = Schemas["Firewall"];
export type FirewallConfig = Schemas["FirewallConfig"];
export type FirewallRule = Schemas["FirewallRule"];
export type FirewallRedirect = Schemas["FirewallRedirect"];
export type FirewallTrial = Schemas["FirewallTrial"];
export type FirewallDriver = Schemas["FirewallDriver"];

export const driverNames: Record<string, string> = { ufw: "UFW", nftables: "nftables" };
export const driverName = (name: string) => driverNames[name] ?? name;

export const underWay = (trial?: FirewallTrial) =>
  !!trial && ["applying", "waiting", "undoing"].includes(trial.phase);

/** What a rule is about: « TCP 22 », « ICMP », « Tout ». */
export function ruleSubject(t: Messages, r: FirewallRule) {
  const both = !r.protocol && !!r.ports;
  const protocol = both ? t.firewall.protocols.both : r.protocol?.toUpperCase();
  if (!protocol) return t.firewall.everything;
  if (!r.ports)
    return ["tcp", "udp"].includes(r.protocol ?? "") ? `${protocol}, ${t.firewall.allPorts}` : protocol;
  return `${protocol} ${r.ports.replaceAll(",", ", ")}`;
}

/** A rule in one line, for the search. */
export const ruleText = (t: Messages, r: FirewallRule) =>
  r.foreign ?? `${t.firewall.action[r.action]} : ${ruleSubject(t, r)}`;

const port = (text: string) => /^\d{1,5}$/.test(text) && +text >= 1 && +text <= 65535;

export const tidyPorts = (text: string) => text.replaceAll(/\s/g, "").replaceAll("-", ":");

function badPorts(text: string) {
  return tidyPorts(text)
    .split(",")
    .some((range) => {
      const [first = "", last, ...rest] = range.split(":");
      return rest.length > 0 || !port(first) || (last !== undefined && (!port(last) || +last <= +first));
    });
}

const v4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;

/** 4 or 6, or nothing for what is not an address or a network. The server has the last word. */
export function familyOf(text: string): 4 | 6 | undefined {
  const [address = "", bits, ...rest] = text.trim().split("/");
  if (rest.length || (bits !== undefined && !/^\d{1,3}$/.test(bits))) return;
  const parts = v4.exec(address);
  if (parts) return parts.slice(1).every((n) => +n < 256) && +(bits ?? 0) <= 32 ? 4 : undefined;
  return /^[0-9a-f:]+$/i.test(address) && address.includes(":") && +(bits ?? 0) <= 128 ? 6 : undefined;
}

const badCard = (text: string) => !/^[^\s/"]{1,15}$/.test(text);

export type RuleErrors = Partial<
  Record<"ports" | "source_ports" | "from" | "to" | "enter" | "leave", string>
>;

/** What is wrong in a rule that someone writes. */
export function checkRule(t: Messages, r: FirewallRule): RuleErrors {
  const e = t.firewall.errors;
  const wrong: RuleErrors = {};
  for (const key of ["ports", "source_ports"] as const) {
    const text = r[key];
    if (!text) continue;
    if (badPorts(text)) wrong[key] = e.ports;
    else if (!r.protocol && /[,:-]/.test(text)) wrong[key] = e.severalPorts;
  }
  const families = (["from", "to"] as const).map((key) => {
    const text = r[key];
    const family = text ? familyOf(text) : undefined;
    if (text && !family) wrong[key] = e.address;
    return family;
  });
  if (families[0] && families[1] && families[0] !== families[1]) wrong.to = e.families;
  for (const key of ["enter", "leave"] as const) {
    const text = r[key];
    if (text && badCard(text)) wrong[key] = e.card;
  }
  return wrong;
}

/** Leaves out what is empty, and what has no sense with the rest. */
export function tidyRule(r: FirewallRule): FirewallRule {
  const ports = !r.protocol || r.protocol === "tcp" || r.protocol === "udp";
  const text = (value?: string) => value?.trim() || undefined;
  return {
    ...r,
    protocol: r.protocol || undefined,
    ports: ports ? text(r.ports && tidyPorts(r.ports)) : undefined,
    source_ports: ports ? text(r.source_ports && tidyPorts(r.source_ports)) : undefined,
    from: text(r.from),
    to: text(r.to),
    enter: r.direction === "out" ? undefined : text(r.enter),
    leave: r.direction === "in" ? undefined : text(r.leave),
    // An address already tells the version.
    family: r.from || r.to ? undefined : r.family,
    comment: text(r.comment),
  };
}

export function checkRedirect(t: Messages, r: { port: string; to: string; from: string }) {
  const e = t.firewall.errors;
  const [, v6, v4, end = ""] = /^(?:\[(.+)\]|([^:]+)):(\d+)$/.exec(r.to.trim()) ?? [];
  const address = v6 ?? v4 ?? "";
  const target =
    port(r.to.trim()) || (port(end) && !address.includes("/") && familyOf(address) === (v6 ? 6 : 4));
  return {
    ...(!port(r.port.trim()) && { port: e.port }),
    ...(!target && { to: e.target }),
    ...(r.from.trim() && !familyOf(r.from) && { from: e.address }),
  };
}

export const moved = <T>(list: readonly T[], from: number, to: number) => {
  const next = [...list];
  const [one] = next.splice(from, 1);
  if (one !== undefined) next.splice(to, 0, one);
  return next;
};

/** Two configurations that do the same: the server leaves out the empty lists. */
export const sameConfig = (a: FirewallConfig, b: FirewallConfig) => {
  const words = (c: FirewallConfig) =>
    JSON.stringify([
      c.driver,
      c.enabled,
      c.logging,
      [c.defaults.in, c.defaults.out, c.defaults.forward, c.defaults.published],
      ...[c.rules ?? [], c.redirects ?? []].map((list) =>
        list.map((one) =>
          Object.entries(one)
            .filter(([, value]) => value !== undefined && value !== "" && value !== false)
            .sort(([x], [y]) => x.localeCompare(y)),
        ),
      ),
    ]);
  return words(a) === words(b);
};
