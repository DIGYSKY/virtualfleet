import type { Domain, Subdomain } from "@/api/client";
import type { InstanceState } from "@/components/State";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { isDomain } from "./entrypoints";

export const domainsHref = "/domains";

/** The name of a host in a domain, « @ » for the domain itself. Undefined when it is not in it. */
export function nameIn(host: string, domain: string) {
  if (host === domain) return "@";
  return host.endsWith(`.${domain}`) ? host.slice(0, -domain.length - 1) : undefined;
}

/** The contrary. A name typed in full is understood too. */
export function hostIn(typed: string, domain: string) {
  const name = typed.trim().toLowerCase();
  if (!name) return "";
  if (name === "@" || name === domain) return domain;
  return `${nameIn(name, domain) ?? name}.${domain}`;
}

/** The managed domain that holds a host, the most precise one. */
export const domainOf = (host: string, domains: readonly Domain[]) =>
  domains.filter((d) => nameIn(host, d.name) !== undefined).sort((a, b) => b.name.length - a.name.length)[0]
    ?.name;

/** Where a domain or a subdomain leads, as a person chooses it. */
export type Where = "domain" | "both" | "ipv4" | "ipv6" | "other";
export type Destination = { where: Where; addresses: string };

export function destinationOf(leadsTo: readonly string[], inherits = false): Destination {
  if (inherits) return { where: "domain", addresses: "" };
  const words = [...leadsTo].sort().join(" ");
  const where = ({ "ipv4 ipv6": "both", ipv4: "ipv4", ipv6: "ipv6" } as const)[words];
  return where ? { where, addresses: "" } : { where: "other", addresses: leadsTo.join(" ") };
}

/**
 * The choices of a subdomain. The one of its domain takes the place of the choice
 * that comes to the same, or gives way to it when the subdomain has made it.
 */
export function choicesFor(domain: Domain | undefined, own?: Where): { choices: Where[]; same?: Where } {
  const { where } = destinationOf(domain?.leads_to ?? []);
  const all: Where[] = ["both", "ipv4", "ipv6", "other"];
  if (where === "other") return { choices: ["domain", ...all] };
  if (own === where) return { choices: all };
  return { choices: all.map((w) => (w === where ? "domain" : w)), same: where };
}

const split = (text: string) => text.split(/[\s,;]+/).filter(Boolean);

export function toLeadsTo({ where, addresses }: Destination) {
  if (where === "domain") return [];
  if (where === "both") return ["ipv4", "ipv6"];
  return where === "other" ? split(addresses) : [where];
}

/** The server has the last word on an address. */
const looksLikeAddress = (text: string) =>
  ["ipv4", "ipv6"].includes(text) ||
  /^\d{1,3}(\.\d{1,3}){3}$/.test(text) ||
  /^[0-9a-f.:]*:[0-9a-f.:]*$/i.test(text);

export const checkDestination = (d: Destination, t: Messages) => {
  const list = toLeadsTo(d);
  return d.where === "other" && !(list.length && list.every(looksLikeAddress))
    ? t.domains.badAddresses
    : undefined;
};

/** « *A » and « *AAAA » stand for an address of the node that is not known yet. They come last. */
function show(addresses: readonly string[], t: Messages) {
  const { ipv4, ipv6 } = t.domains.unknown;
  const rank = (a: string) => (a.startsWith("*") ? 2 : Number(a.includes(":")));
  return (
    [...addresses]
      .sort((a, b) => rank(a) - rank(b))
      .map((a) => (a === "*A" ? ipv4 : a === "*AAAA" ? ipv6 : a))
      .join(", ") || t.domains.noAddress
  );
}

export const addressesOf = (d: Domain, t: Messages) => show(d.addresses, t);

/** The addresses of the node on the Internet, as the domains that use them tell. */
function ofNode(word: "ipv4" | "ipv6", domains: readonly Domain[]) {
  const [star, mark] = word === "ipv4" ? ["*A", "."] : ["*AAAA", ":"];
  const user = domains.find((d) => d.leads_to.includes(word));
  return user?.addresses.filter((a) => a === star || (a.includes(mark) && !user.leads_to.includes(a)));
}

/** What a choice stands for now. Undefined when nothing tells it. */
export function addressesFor(where: Where, domain: string, domains: readonly Domain[], t: Messages) {
  if (where === "other") return undefined;
  if (where === "domain") {
    const d = domains.find((one) => one.name === domain);
    return d && addressesOf(d, t);
  }
  const words = where === "both" ? (["ipv4", "ipv6"] as const) : [where];
  const found = words.map((word) => ofNode(word, domains));
  if (found.some((list) => !list)) return undefined;
  return (
    show(
      found.flatMap((list) => list ?? []),
      t,
    ) || t.domains.noAddress
  );
}

export type SubdomainLook = { look: InstanceState | "attention"; text: string; why: string };

export function lookOf(d: Subdomain, t: Messages): SubdomainLook {
  const { states } = t.subdomains;
  switch (d.state) {
    case "failed":
      return { look: "failed", text: states.failed, why: d.problem ?? "" };
    case "changed":
      return { look: "attention", text: states.changed, why: t.subdomains.changedHint };
    case "foreign":
      return { look: "unknown", text: states.foreign, why: t.subdomains.foreignHint };
    default:
      if (d.removing) return { look: "stopping", text: states.removing, why: "" };
      return d.state === "online"
        ? { look: "running", text: states.online, why: "" }
        : { look: "creating", text: states.pending, why: "" };
  }
}

/** Whether a click may put it right. */
export const needsRepair = (d: Subdomain) => ["failed", "changed", "foreign"].includes(d.state);

export const splitDomains = (text: string) => split(text.toLowerCase());
export const areDomains = (list: readonly string[]) => !!list.length && list.every((d) => isDomain(d, true));

/** The page of OVH that creates keys for these domains only: see TokenURL in internal/dns/ovh.go. */
export function keysPage(region: "eu" | "ca", domains: readonly string[]) {
  const rights = domains.flatMap((d) =>
    ["GET", "POST", "PUT", "DELETE"].map((method) => `${method}=/domain/zone/${encodeURIComponent(d)}/*`),
  );
  const site = region === "ca" ? "https://ca.ovh.com" : "https://www.ovh.com";
  return `${site}/auth/api/createToken?${["GET=/auth/currentCredential", ...rights].join("&")}`;
}

const to = (d: Destination) => toLeadsTo(d).join(",") || "domain";

export const domainCommand = (name: string, access: string, d: Destination, exists: boolean) =>
  `vfctl ${exists ? "set" : "add"} domain ${quote(name || "DOMAIN")} dns=${quote(access || "NAME")} ${quote(`to=${to(d)}`)}`;

export const subdomainCommand = (host: string, d: Destination, exists: boolean) =>
  `vfctl ${exists ? "set" : "add"} subdomain ${quote(host || "SUBDOMAIN")}${exists || d.where !== "domain" ? ` ${quote(`to=${to(d)}`)}` : ""}`;
