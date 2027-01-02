import type { Entrypoint, EntrypointChange, VisitCount, VisitPlace, VisitSpan } from "@/api/client";
import type { Locale, Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { addressesOf, isWeb, looksLikeAddress } from "./entrypoints";

export const spans: readonly VisitSpan[] = ["7d", "30d", "90d", "12mo", "all"];

export const visitsHref = (name: string) => `/traffic/${encodeURIComponent(name)}?view=visits`;

/** What a site that changes pages without reloading may have in its pages. */
export const visitScript = '<script src="/.virtualfleet/visits.js" defer></script>';

/** Where the visitors of a site learn what is counted. */
export const visitorsPage = "/.virtualfleet/visits";

/** The address itself never comes out: half of its fingerprint is enough to tell who is who. */
export const shortVisitor = (id: string) => id.slice(0, 8);

export function countryName(code: string | undefined, t: Messages, locale: Locale) {
  if (!code) return t.visits.unknown;
  if (code === "local") return t.visits.local;
  try {
    return new Intl.DisplayNames(locale, { type: "region" }).of(code) ?? code;
  } catch {
    return code; // no code of a country
  }
}

export function placeName(place: VisitPlace, t: Messages, locale: Locale) {
  const country = countryName(place.country, t, locale);
  return place.city ? `${place.city}, ${country}` : country;
}

/** What the shares are of: the pages of a site, the volume of anything else. */
export const weightOf = (c: VisitCount, web: boolean) => (web ? c.views : c.in + c.out);

/** How the visitors of an entrypoint are told apart, as a form shows it. */
export type Audience = {
  visits: boolean;
  uncounted: string;
  relay: boolean;
  cloudflare: boolean;
  /** The other ones. */
  relays: string;
  limited: boolean;
  /** Requests in a minute, as typed. */
  limit: string;
};

const cloudflare = "cloudflare";
const words = (text: string) => addressesOf({ allow: text });

export const audienceOf = (e: Entrypoint): Audience => ({
  visits: !!e.visits,
  uncounted: (e.uncounted ?? []).join("\n"),
  relay: !!e.relays?.length,
  cloudflare: !!e.relays?.includes(cloudflare),
  relays: (e.relays ?? []).filter((r) => r !== cloudflare).join("\n"),
  limited: !!e.visitor_limit,
  limit: String(e.visitor_limit ?? 600),
});

const limitOf = (a: Audience) => (a.limited ? +a.limit : 0);

const relaysOf = (a: Audience) =>
  a.relay ? [...words(a.relays), ...(a.cloudflare ? [cloudflare] : [])] : [];

export const toAudienceChange = (a: Audience, e: Entrypoint): EntrypointChange => ({
  visits: a.visits,
  uncounted: words(a.uncounted),
  ...(isWeb(e) && { relays: relaysOf(a), visitor_limit: limitOf(a) }),
});

export const sameAudience = (a: Audience, b: Audience) =>
  a.visits === b.visits &&
  words(a.uncounted).join() === words(b.uncounted).join() &&
  a.relay === b.relay &&
  limitOf(a) === limitOf(b) &&
  relaysOf(a).join() === relaysOf(b).join();

export function checkAudience(a: Audience, t: Messages) {
  const wrong: { uncounted?: string; relays?: string; limit?: string } = {};
  const bad = (text: string) => words(text).filter((w) => !looksLikeAddress(w));
  if (bad(a.uncounted).length) wrong.uncounted = t.traffic.protection.badAddresses(bad(a.uncounted));
  if (a.relay) {
    if (bad(a.relays).length) wrong.relays = t.traffic.protection.badAddresses(bad(a.relays));
    else if (!relaysOf(a).length) wrong.relays = t.visits.audience.noRelay;
  }
  if (a.limited && !(/^\d+$/.test(a.limit.trim()) && +a.limit >= 10 && +a.limit <= 100_000)) {
    wrong.limit = t.visits.audience.badLimit;
  }
  return wrong;
}

/** The same thing in a terminal: what is set, and what goes away. */
export function audienceCommand(e: Entrypoint, a: Audience) {
  const before = audienceOf(e);
  const list = (names: string[]) => names.join(",") || "none";
  const parts = [
    (a.visits || before.visits) && `visits=${a.visits ? "on" : "off"}`,
    !!(words(a.uncounted).length || words(before.uncounted).length) &&
      `uncounted=${list(words(a.uncounted))}`,
    !!(relaysOf(a).length || relaysOf(before).length) && `relays=${list(relaysOf(a))}`,
    !!(limitOf(a) || limitOf(before)) && `visitor-limit=${limitOf(a) || "none"}`,
  ].filter((w) => w !== false);
  return parts.length ? ["vfctl set entrypoint", quote(e.name), ...parts.map(quote)].join(" ") : "";
}
