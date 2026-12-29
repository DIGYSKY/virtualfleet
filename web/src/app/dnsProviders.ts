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

/** A page that knows nothing of the domains: see the drivers in internal/dns. */
function at(address: string) {
  return { scoped: false, of: () => address } as const;
}

/** What the window of the keys asks for each provider: see internal/dns, which has the last word. */
export const dnsProviders: Record<DnsProvider, Description> = {
  ovh: {
    keys: ["application_key", "application_secret", "consumer_key"],
    regions: ["eu", "ca"],
    page: { scoped: true, of: ovhPage },
  },
  cloudflare: { keys: ["token"], page: { scoped: false, of: cloudflarePage } },
  godaddy: { keys: ["token"], page: at("https://developer.godaddy.com/en/personal-access-token") },
  hostinger: { keys: ["token"], page: at("https://hpanel.hostinger.com/profile/api") },
  ionos: { keys: ["key_prefix", "key_secret"], page: at("https://developer.hosting.ionos.com/keys") },
  hetzner: { keys: ["token"], page: at("https://console.hetzner.com/projects") },
  gandi: { keys: ["token"], page: at("https://admin.gandi.net/organizations/account/pat") },
  infomaniak: { keys: ["token"], page: at("https://manager.infomaniak.com/v3/ng/profile/user/token/list") },
  scaleway: { keys: ["token"], page: at("https://console.scaleway.com/iam/api-keys") },
  route53: {
    keys: ["access_key_id", "secret_access_key"],
    page: at("https://console.aws.amazon.com/iam/home#/users"),
  },
  google: {
    keys: ["service_account"],
    page: at("https://console.cloud.google.com/iam-admin/serviceaccounts"),
  },
  azure: {
    keys: ["tenant_id", "client_id", "client_secret"],
    page: at("https://portal.azure.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade"),
  },
  digitalocean: { keys: ["token"], page: at("https://cloud.digitalocean.com/account/api/tokens/new") },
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
