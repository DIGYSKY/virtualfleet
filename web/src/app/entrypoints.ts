import type {
  CheckResult,
  Entrypoint,
  EntrypointChange,
  EntrypointInstance,
  Measure,
  Scaling,
  ScalingChange,
  ScalingRule,
} from "@/api/client";
import type { InstanceState } from "@/components/State";
import type { Locale, Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { formatDay, formatNumber } from "@/lib/format";

export const entrypointHref = (name: string) => `/traffic/${encodeURIComponent(name)}`;

/** Where it is reached: « exemple.fr:443 », « 10.0.0.1:5432 », « :5432 ». */
export const listening = (e: { host?: string; address?: string; port: number | string }) => {
  const address = e.address?.includes(":") ? `[${e.address}]` : e.address;
  return `${e.host || address || ""}:${e.port}`;
};

/** What a browser opens from anywhere. Nothing without a domain. */
export function webAddress(e: Pick<Entrypoint, "protocol" | "address" | "host" | "port">) {
  if (!isWeb(e) || !e.host || isPrivate(e)) return;
  const shown = `${e.host}${String(e.port) === usualPorts[e.protocol] ? "" : `:${e.port}`}`;
  return { shown, href: `${e.protocol}://${shown}` };
}

/** Only the programs of the node reach it there. */
export const isPrivate = (e: { address?: string }) => /^127\.|^::1$/.test(e.address ?? "");

type Protocol = Entrypoint["protocol"];

export const isWeb = (e: { protocol: Protocol }) => e.protocol === "https" || e.protocol === "http";

/** What is said of the traffic without requests: connections in TCP, sessions in UDP. */
export const flowOf = (protocol: Protocol, t: Messages) =>
  t.traffic.flows[protocol === "udp" ? "udp" : "tcp"];

/** Percent of the requests that failed. */
export const errorShare = (t: { requests: number; errors: number }) =>
  t.requests > 0 ? Math.min(100, (t.errors / t.requests) * 100) : 0;

export const available = (e: Entrypoint) => e.instances.filter((i) => i.state === "receiving").length;

/** How each instance of an entrypoint is drawn. */
export const roleLooks: Record<EntrypointInstance["state"], InstanceState> = {
  receiving: "running",
  starting: "creating",
  failing: "failed",
  draining: "stopping",
  paused: "paused",
  down: "stopped",
};

export type Health = {
  look: InstanceState | "attention";
  text: string;
  why: string;
  /** What puts it right, when a click is enough. */
  fix?: "renew" | "start";
};

const renewSoon = 7 * 86_400_000;

/** The state of an entrypoint as a whole, the most serious problem first. */
export function healthOf(e: Entrypoint, t: Messages, locale: Locale): Health {
  const c = e.certificate;
  if (e.state === "closed") return { look: "failed", text: t.traffic.closed, why: e.problem ?? "" };
  if (c && c.state !== "valid" && !(c.state === "failed" && c.expires_at)) {
    if (c.state === "pending") return { look: "creating", text: t.traffic.pending, why: "" };
    return {
      look: "failed",
      text: c.state === "expired" ? t.traffic.expired : t.traffic.noCertificate,
      why: c.auto ? t.traffic.reasons[c.reason ?? "other"] : t.traffic.replaceIt,
      ...(c.auto && { fix: "renew" as const }),
    };
  }
  if (e.state === "maintenance") return { look: "paused", text: t.maintenance.state, why: "" };
  if (e.state === "unavailable") {
    const origin = e.instances.find((i) => !i.replica);
    const starting = e.instances.some((i) => i.state === "starting");
    return {
      look: starting ? "creating" : "attention",
      text: starting ? t.traffic.starting : t.traffic.unavailable,
      why: isWeb(e) ? t.traffic.error503 : flowOf(e.protocol, t).refused,
      ...(origin?.state === "down" && { fix: "start" as const }),
    };
  }
  if (c?.expires_at) {
    const day = formatDay(c.expires_at, locale);
    if (c.state === "failed") {
      return {
        look: "attention",
        text: t.traffic.notRenewed,
        why: `${t.traffic.expires(day)} ${t.traffic.reasons[c.reason ?? "other"]}`,
        ...(c.auto && { fix: "renew" as const }),
      };
    }
    if (!c.auto && Date.parse(c.expires_at) - Date.now() < renewSoon) {
      return {
        look: "attention",
        text: t.traffic.expiring,
        why: `${t.traffic.expires(day)} ${t.traffic.replaceIt}`,
      };
    }
    return { look: "running", text: t.traffic.serving, why: t.traffic.validUntil(day) };
  }
  return {
    look: "running",
    text: t.traffic.serving,
    why: e.max_active
      ? (isWeb(e) ? t.traffic : flowOf(e.protocol, t)).atMost(formatNumber(e.max_active, locale))
      : "",
  };
}

export const needsAttention = (h: Health) => h.look === "attention" || h.look === "failed";

// The numbers stay as they were typed, right or wrong.

export type Listen = {
  protocol: Protocol;
  /** The only address of the node to listen on. Empty for all. */
  address: string;
  host: string;
  /** The DNS record of the host. By default, the server knows what suits it. */
  dns?: boolean;
  port: string;
  target: string;
  targetPort: string;
  certificate: "auto" | "own";
  chain: string;
  key: string;
  /** Port 80, in HTTP, sends to it. */
  redirect: boolean;
  /** The isolated groups that may use it. Empty for everybody. */
  from: readonly string[];
  /** Visitors must give a password. */
  locked: boolean;
  /** Empty for the one in place, which nothing gives back. */
  password: string;
  /** Only the addresses of `allow` may use it. */
  limited: boolean;
  /** One for each line, as typed. */
  allow: string;
};

export type Balancing = {
  algorithm: Entrypoint["algorithm"];
  originWeight: string;
  replicaWeight: string;
  /** Empty for no limit. */
  maxActive: string;
  over: Entrypoint["over"];
  queue: string;
  check: "http" | "tcp" | "udp";
  path: string;
  every: string;
};

export type Capacity = {
  mode: "fixed" | "auto";
  /** Instances, the origin included. */
  count: number;
  min: string;
  max: string;
  all: boolean;
  for: string;
  down: string;
  downFor: string;
  loads: Record<Measure, { on: boolean; limit: string }>;
  force: boolean;
};

export type Wrong = Record<string, string>;

export const usualPorts = { https: "443", http: "80", tcp: "", udp: "" };

const unprotected = { locked: false, password: "", limited: false, allow: "" };

export const newListen = (target = ""): Listen => ({
  protocol: "https",
  address: "",
  host: "",
  port: "443",
  target,
  targetPort: "",
  certificate: "auto",
  chain: "",
  key: "",
  redirect: true,
  from: [],
  ...unprotected,
});

export const newBalancing = (): Balancing => ({
  algorithm: "least-conn",
  originWeight: "2",
  replicaWeight: "1",
  maxActive: "50",
  over: "queue",
  queue: "100",
  check: "tcp",
  path: "/",
  every: "10",
});

/** The same rules for another protocol: what only suited the previous one goes. */
export function suit(b: Balancing, from: Protocol, to: Protocol): Balancing {
  if (from === to) return b;
  const usual = newBalancing();
  // The sessions of UDP end with a silence: a limit made for requests would soon be reached.
  if (to === "udp") {
    return {
      ...b,
      check: "udp",
      algorithm: b.algorithm === usual.algorithm ? "sticky" : b.algorithm,
      maxActive: b.maxActive === usual.maxActive ? "" : b.maxActive,
    };
  }
  if (from === "udp") {
    return {
      ...b,
      check: "tcp",
      algorithm: b.algorithm === "sticky" ? usual.algorithm : b.algorithm,
      maxActive: b.maxActive || usual.maxActive,
    };
  }
  return to === "tcp" ? { ...b, check: "tcp" } : b;
}

export const newCapacity = (): Capacity => ({
  mode: "auto",
  count: 1,
  min: "1",
  max: "5",
  all: false,
  for: "60",
  down: "70",
  downFor: "300",
  loads: {
    conn: { on: true, limit: "50" },
    cpu: { on: true, limit: "70" },
    mem: { on: false, limit: "80" },
    out: { on: false, limit: "80" },
    in: { on: false, limit: "80" },
    lat: { on: false, limit: "200" },
  },
  force: false,
});

export const measures = ["conn", "cpu", "mem", "out", "in", "lat"] as const satisfies readonly Measure[];

export const listenOf = (e: Entrypoint): Listen => ({
  protocol: e.protocol,
  address: e.address ?? "",
  host: e.host ?? "",
  port: String(e.port),
  target: e.target,
  targetPort: String(e.target_port),
  certificate: e.certificate?.auto === false ? "own" : "auto",
  chain: "",
  key: "",
  redirect: !!e.redirect,
  from: e.from ?? [],
  locked: !!e.password,
  password: "",
  limited: !!e.allow?.length,
  allow: (e.allow ?? []).join("\n"),
});

export const balancingOf = (e: Entrypoint): Balancing => ({
  algorithm: e.algorithm,
  originWeight: String(e.origin_weight),
  replicaWeight: String(e.replica_weight),
  maxActive: e.max_active ? String(e.max_active) : "",
  over: e.over,
  queue: String(e.queue),
  check: e.check.kind,
  path: e.check.path ?? "/",
  every: String(e.check.every ?? 10),
});

/** A name for an entrypoint of this instance, that no other has. */
export function freeName(target: string, others: readonly Pick<Entrypoint, "name">[] = []) {
  if (!target) return "";
  // « / » follows the name of the VM that a container runs in.
  const base = target.slice(target.lastIndexOf("/") + 1);
  for (let n = 1; ; n++) {
    const end = n > 1 ? `-in-${n}` : "-in";
    const name = base.slice(0, 50 - end.length) + end;
    if (!others.some((e) => e.name === name)) return name;
  }
}

/** What only the node, or one of its networks, reached is about to be for everybody. */
export const opens = (l: Listen, before?: Listen) => !!before?.address && !l.address;

/**
 * What changes in where it listens, to open it to everybody or to keep it for the node.
 * A domain leads to the node from outside only: it has no use in private.
 */
export function moveTo(
  access: "private" | "public",
  l: Listen,
  others: readonly Pick<Entrypoint, "port">[] = [],
): Partial<Listen> {
  if (access === "public") {
    return {
      address: "",
      ...(isWeb(l) && { protocol: "https", port: usualPorts.https, redirect: true }),
    };
  }
  let port = 8080;
  while (others.some((e) => e.port === port)) port++;
  return {
    address: "127.0.0.1",
    ...unprotected, // from the node itself, there is no one to keep out
    ...(isWeb(l) && { protocol: "http", port: String(port), host: "", dns: undefined }),
  };
}

/** What is in place. The rules that are not used yet have their usual values. */
export function capacityOf(s: Scaling): Capacity {
  const usual = newCapacity();
  const count = Math.max(1, s.instances.length);
  const rule = s.auto;
  if (!rule) return { ...usual, mode: "fixed", count };
  const loads = { ...usual.loads };
  for (const m of measures) {
    const threshold = rule.when.find((w) => w.measure === m);
    loads[m] = threshold ? { on: true, limit: String(threshold.value) } : { ...loads[m], on: false };
  }
  return {
    mode: "auto",
    count,
    min: String(rule.min),
    max: String(rule.max),
    all: !!rule.all,
    for: String(rule.for ?? usual.for),
    down: String(rule.down ?? usual.down),
    downFor: String(rule.down_for ?? usual.downFor),
    loads,
    force: false,
  };
}

/** The databases that this number of instances could fill, with the connections that they would have. */
export const crowded = (s: Scaling | undefined, count: number, threshold: number) =>
  (s?.databases ?? []).flatMap((d) => {
    const now = s?.instances.length || 1;
    const would = d.used - d.own + Math.ceil(d.own / now) * count;
    return count > now && would * 100 >= threshold * d.limit ? [{ ...d, would }] : [];
  });

/** For a new entrypoint: what the container has already, else what suits it. */
export function firstCapacity(s: Scaling | undefined): Capacity {
  if (s && (s.auto || s.instances.length > 1)) return capacityOf(s);
  return { ...newCapacity(), mode: s?.local_state.length ? "fixed" : "auto" };
}

const whole = (text: string, min: number, max: number) =>
  /^\d{1,7}$/.test(text) && Number(text) >= min && Number(text) <= max;

const domain = /^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]*[a-z0-9])$/;

/** `full` for a name that an authority can certify, not one of the local network. */
export const isDomain = (host: string, full: boolean) =>
  host.length <= 253 && (full ? domain : /^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$/).test(host);

/** What is wrong with the files of a certificate. */
export const checkFiles = ({ chain, key }: { chain: string; key: string }, t: Messages): Wrong => ({
  ...(!chain.includes("-----BEGIN CERTIFICATE-----") && { chain: t.traffic.badChain }),
  ...(!/-----BEGIN ([A-Z]+ )?PRIVATE KEY-----/.test(key) && { key: t.traffic.badKey }),
});

/** `portless`: nothing says which port a VM without a published one listens on. */
export function checkListen(l: Listen, t: Messages, own?: boolean, portless?: boolean): Wrong {
  const wrong: Wrong = {};
  if (!l.target) wrong.target = t.traffic.noTarget;
  if (l.targetPort && !whole(l.targetPort, 1, 65535)) wrong.targetPort = t.create.badPort;
  if (!l.targetPort && portless) wrong.targetPort = t.traffic.noTargetPort;
  if (!whole(l.port, 1, 65535)) wrong.port = t.create.badPort;
  const needed = l.protocol === "https" && l.certificate === "auto";
  if (isWeb(l) && (l.host ? !isDomain(l.host, true) : needed)) {
    wrong.host = t.traffic.badHost;
  }
  if (l.protocol === "https" && l.certificate === "own" && !(own && !l.chain && !l.key)) {
    Object.assign(wrong, checkFiles(l, t));
  }
  return wrong;
}

const minPassword = 8;
const maxPassword = 72; // bytes: what is after does not count

/** The addresses that were typed, one for each line, or between commas. */
export const addressesOf = (l: Pick<Listen, "allow">) => l.allow.split(/[\s,;]+/).filter(Boolean);

/** Only HTTPS keeps a password secret on its way. */
export const asksPassword = (l: Listen) => l.locked && l.protocol === "https";

/** Whether something keeps strangers out before the program. */
export const isProtected = (l: Listen) => asksPassword(l) || l.limited;

/** An address or a network, in short: the server reads them for good. */
export const looksLikeAddress = (text: string) =>
  /^(\d{1,3}(\.\d{1,3}){3}|[0-9a-f:]*:[0-9a-f:.]*)(\/\d{1,3})?$/i.test(text) && !/\/0+$/.test(text);

/** `kept`: a password is in place already. */
export function checkProtection(l: Listen, t: Messages, kept?: boolean): Wrong {
  const wrong: Wrong = {};
  const bytes = new TextEncoder().encode(l.password).length;
  if (asksPassword(l) && !(kept && !l.password) && (bytes < minPassword || bytes > maxPassword)) {
    wrong.password = t.traffic.protection.badPassword;
  }
  if (l.limited) {
    const bad = addressesOf(l).filter((a) => !looksLikeAddress(a));
    if (bad.length) wrong.allow = t.traffic.protection.badAddresses(bad);
    else if (!addressesOf(l).length) wrong.allow = t.traffic.protection.noAddress;
  }
  return wrong;
}

export function checkBalancing(b: Balancing, t: Messages): Wrong {
  const wrong: Wrong = {};
  const say = (field: string, bad: boolean, message: string) => {
    if (bad) wrong[field] = message;
  };
  say("maxActive", !!b.maxActive && !whole(b.maxActive, 1, 100_000), t.traffic.badLimit);
  say("queue", !!b.maxActive && b.over === "queue" && !whole(b.queue, 1, 100_000), t.traffic.badLimit);
  if (b.algorithm === "weighted") {
    say("originWeight", !whole(b.originWeight, 1, 100), t.traffic.badWeight);
    say("replicaWeight", !whole(b.replicaWeight, 1, 100), t.traffic.badWeight);
  }
  say("path", b.check === "http" && !/^\/[^\s#]*$/.test(b.path), t.traffic.badPath);
  say("every", !whole(b.every, 1, 3600), t.traffic.badEvery);
  return wrong;
}

const isPercent = (m: Measure) => m === "cpu" || m === "mem";
const maxInstances = 50;

/** `shared` tells that the replicas would write to the same volumes. */
export function checkCapacity(c: Capacity, shared: boolean, t: Messages): Wrong {
  const wrong: Wrong = {};
  const say = (field: string, bad: boolean, message: string) => {
    if (bad) wrong[field] = message;
  };
  const most = c.mode === "auto" ? Number(c.max) : c.count;
  say("force", shared && most > 1 && !c.force, t.traffic.mustAccept);
  if (c.mode === "fixed") return wrong;
  say("min", !whole(c.min, 1, maxInstances), t.traffic.badMin);
  say("max", !whole(c.max, 1, maxInstances) || Number(c.max) < Number(c.min), t.traffic.badMax);
  say("for", !whole(c.for, 10, 86_400), t.traffic.badDelay);
  say("downFor", !whole(c.downFor, 10, 86_400), t.traffic.badDelay);
  say("down", !whole(c.down, 1, 99), t.traffic.badDown);
  say("loads", !measures.some((m) => c.loads[m].on), t.traffic.noMeasure);
  for (const m of measures) {
    const { on, limit } = c.loads[m];
    const value = Number(limit.replace(",", "."));
    if (!on) continue;
    if (!(value >= 1) || value > 1e6) wrong[`load.${m}`] = t.traffic.badThreshold;
    else if (isPercent(m) && value > 100) wrong[`load.${m}`] = t.traffic.badShare;
  }
  return wrong;
}

/** Port 80 cannot serve HTTPS and redirect to it. */
export const redirects = (l: Listen) => l.protocol === "https" && l.redirect && l.port !== usualPorts.http;

export function toListenChange(l: Listen): EntrypointChange {
  return {
    protocol: l.protocol,
    port: Number(l.port),
    address: l.address,
    host: isWeb(l) ? l.host : "",
    target: l.target,
    ...(l.dns !== undefined && l.host && isWeb(l) && { dns: l.dns }),
    ...(l.targetPort && { target_port: Number(l.targetPort) }),
    ...(l.protocol === "https" &&
      (l.certificate === "auto"
        ? { certificate: { auto: true } }
        : l.chain && { certificate: { chain: l.chain, key: l.key } })),
    ...(l.protocol === "https" && { redirect: redirects(l) }),
    ...(l.from.length && { from: [...l.from] }),
    ...(asksPassword(l) && l.password && { password: l.password }),
    ...(l.limited && { allow: addressesOf(l) }),
  };
}

export function toBalancingChange(b: Balancing): EntrypointChange {
  return {
    algorithm: b.algorithm,
    ...(b.algorithm === "weighted" && {
      origin_weight: Number(b.originWeight),
      replica_weight: Number(b.replicaWeight),
    }),
    max_active: Number(b.maxActive),
    over: b.over,
    ...(b.maxActive && b.over === "queue" && { queue: Number(b.queue) }),
    check: { kind: b.check, ...(b.check === "http" && { path: b.path }), every: Number(b.every) },
  };
}

export function toScalingChange(c: Capacity): ScalingChange {
  const force = c.force && { force: true };
  if (c.mode === "fixed") return { replicas: c.count - 1, ...force };
  const auto: ScalingRule = {
    min: Number(c.min),
    max: Number(c.max),
    when: measures
      .filter((m) => c.loads[m].on)
      .map((measure) => ({ measure, value: Number(c.loads[measure].limit.replace(",", ".")) })),
    all: c.all,
    for: Number(c.for),
    down: Number(c.down),
    down_for: Number(c.downFor),
  };
  return { auto, ...force };
}

/** Whether two sets of choices ask for the same thing. */
export const sameCapacity = (a: Capacity, b: Capacity) =>
  JSON.stringify({ ...toScalingChange(a), force: 0 }) === JSON.stringify({ ...toScalingChange(b), force: 0 });
export const sameBalancing = (a: Balancing, b: Balancing) =>
  JSON.stringify(toBalancingChange(a)) === JSON.stringify(toBalancingChange(b));

// The same things in a terminal: see internal/cli/traffic.go and internal/cli/scale.go.

const listenWords = (l: Listen, fresh = false) => [
  `proto=${isWeb(l) ? "http" : l.protocol}`,
  `listen=${listening({ address: l.address, port: l.port || "PORT" })}`,
  ...(isWeb(l) && l.host ? [quote(`host=${l.host}`)] : []),
  ...(l.dns !== undefined && l.host && isWeb(l) ? [`dns=${l.dns ? "on" : "off"}`] : []),
  quote(`target=${l.target || "NAME"}${l.targetPort ? `:${l.targetPort}` : ""}`),
  ...(l.protocol === "https" ? [l.certificate === "auto" ? "tls=auto" : "cert=CERT.pem key=KEY.pem"] : []),
  ...(l.protocol === "http" && l.port === "443" ? ["tls=off"] : []),
  // By default, a new one on the usual port of HTTPS has a redirect.
  ...(l.protocol === "https" && !(fresh && redirects(l) === (l.port === usualPorts.https))
    ? [`redirect=${redirects(l) ? "on" : "off"}`]
    : []),
  ...(l.from.length ? [`from=${l.from.join(",")}`] : []),
  ...(l.limited ? [quote(`allow=${addressesOf(l).join(",") || "ADDRESSES"}`)] : []),
  // Never the password itself: a command stays in the history of the terminal.
  ...(asksPassword(l) && l.password ? ["password-file=PASSWORD.txt"] : []),
];

const balancingWords = (b: Balancing) => [
  `algo=${b.algorithm}`,
  ...(b.algorithm === "weighted" ? [`weight=${b.originWeight}:${b.replicaWeight}`] : []),
  b.maxActive
    ? `rule="maxconn=${b.maxActive} over=${b.over}${b.over === "queue" && b.queue !== "100" ? ` queue=${b.queue}` : ""}"`
    : "rule=maxconn=0",
  quote(`health=${b.check === "http" ? b.path : b.check}`),
  ...(b.every !== "10" ? [`every=${b.every}s`] : []),
];

const units: Record<Measure, string> = { conn: "", cpu: "%", mem: "%", out: "M", in: "M", lat: "ms" };

export function scaleCommand(target: string, c: Capacity) {
  const words = ["vfctl scale", quote(target || "NAME")];
  if (c.mode === "fixed") words.push(`replicas=${c.count - 1}`);
  else {
    const when = measures
      .filter((m) => c.loads[m].on)
      .map((m) => `${m}>${c.loads[m].limit.replace(",", ".")}${units[m]}`)
      .join(c.all ? " and " : " or ");
    words.push(
      `min=${c.min} max=${c.max} when="${when}" for=${c.for}s down=${c.down}% downfor=${c.downFor}s`,
    );
  }
  if (c.force) words.push("--force");
  return words.join(" ");
}

export const addCommand = (name: string, l: Listen, b: Balancing) =>
  ["vfctl add entrypoint", quote(name || "NAME"), ...listenWords(l, true), ...balancingWords(b)].join(" ");

export const setCommand = (name: string, b: Balancing) =>
  ["vfctl set", quote(name), ...balancingWords(b)].join(" ");

/** `before`: what is in place, whose groups and protections may have to go. */
export const listenCommand = (name: string, l: Listen, before = l) =>
  [
    "vfctl set",
    quote(name),
    ...listenWords(l),
    ...(!isWeb(l) || !l.host ? ["host="] : []),
    ...(before.from.length && !l.from.length ? ["from=none"] : []),
    ...(before.limited && !l.limited ? ["allow=none"] : []),
    ...(before.locked && !asksPassword(l) ? ["password-file=none"] : []),
  ].join(" ");

export const sameGroups = (a: Listen, b: Listen) => [...a.from].sort().join() === [...b.from].sort().join();

/** What was found before the creation, in one sentence. */
export const checkText = (r: CheckResult, t: Messages) =>
  t.traffic.checks[r.reason]?.((key) => r.details[key] ?? "") ?? r.reason;
