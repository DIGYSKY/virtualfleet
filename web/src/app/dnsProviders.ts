import type { DnsAccess, DnsAccessChange } from "@/api/client";

export type DnsProvider = DnsAccess["type"];
type Region = NonNullable<DnsAccess["region"]>;
/** The secrets of an access, as the API names them. */
export type DnsKey = Exclude<keyof DnsAccessChange, "type" | "region">;

type Description = {
  /** In the order of the page that shows them. All of them are required. */
  keys: readonly DnsKey[];
  /** The first one is the default. */
  regions?: readonly Region[];
  /** The page that creates the keys. It is given the domains when it can open them only. */
  page:
    | { scoped: true; of: (region: Region, domains: readonly string[]) => string }
    | { scoped: false; of: () => string };
};

/** What the window of the keys asks for each provider: see internal/dns, which has the last word. */
export const dnsProviders: Record<DnsProvider, Description> = {
  ovh: {
    keys: ["application_key", "application_secret", "consumer_key"],
    regions: ["eu", "ca"],
    page: { scoped: true, of: ovhPage },
  },
  cloudflare: { keys: ["token"], page: { scoped: false, of: cloudflarePage } },
};

export const dnsProviderNames = Object.keys(dnsProviders) as DnsProvider[];

/** See ovhPage in internal/dns/ovh.go. */
function ovhPage(region: Region, domains: readonly string[]) {
  const rights = domains.flatMap((d) =>
    ["GET", "POST", "PUT", "DELETE"].map((method) => `${method}=/domain/zone/${encodeURIComponent(d)}/*`),
  );
  const site = region === "ca" ? "https://ca.ovh.com" : "https://www.ovh.com";
  return `${site}/auth/api/createToken?${["GET=/auth/currentCredential", ...rights].join("&")}`;
}

/** See cloudflarePage in internal/dns/cloudflare.go. */
function cloudflarePage() {
  const rights = [
    { key: "zone", type: "read" },
    { key: "dns", type: "edit" },
  ];
  const asked = encodeURIComponent(JSON.stringify(rights));
  return `https://dash.cloudflare.com/profile/api-tokens?permissionGroupKeys=${asked}&accountId=*&zoneId=all&name=VirtualFleet`;
}
