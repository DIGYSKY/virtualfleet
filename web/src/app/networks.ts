import type { Entrypoint, Instance, Network, NetworkCard, NetworkCreate } from "@/api/client";
import type { Messages } from "@/i18n/i18n";

/** Where the server puts a new container when nothing else is chosen. */
export const commonNetwork = "virtualfleet";

/** A range of IPv4 addresses. */
export type Range = { start: number; end: number; bits: number };

const toNumber = (address: string) => {
  const parts = address.split(".");
  if (parts.length !== 4 || parts.some((p) => !/^\d{1,3}$/.test(p) || Number(p) > 255)) return undefined;
  return parts.reduce((sum, p) => sum * 256 + Number(p), 0);
};
const toAddress = (n: number) => [24, 16, 8, 0].map((shift) => Math.floor(n / 2 ** shift) % 256).join(".");

export function parseRange(text: string): (Range & { given: number }) | undefined {
  const [, address = "", mask = ""] = /^([\d.]+)\/(\d{1,2})$/.exec(text.trim()) ?? [];
  const given = toNumber(address);
  const bits = Number(mask);
  if (!mask || given === undefined || bits > 32) return undefined;
  const size = 2 ** (32 - bits);
  const start = Math.floor(given / size) * size;
  return { given, start, end: start + size - 1, bits };
}

export const writeRange = (r: Range) => `${toAddress(r.start)}/${r.bits}`;
const overlap = (a: Range, b: Range) => a.start <= b.end && b.start <= a.end;
const inside = (a: Range, b: Range) => a.start >= b.start && a.end <= b.end;
const ranges = (texts: readonly string[] = []) => texts.flatMap((x) => parseRange(x) ?? []);

const privates = ranges(["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"]);

const digits = (hex: string) => Array.from(hex).reduce((sum, c) => sum * 16n + BigInt(`0x${c}`), 0n);

/** A range of IPv6 addresses, by its two ends. */
export function parseRange6(text: string) {
  const [, address = "", mask = ""] = /^([0-9a-f:]+)\/(\d{1,3})$/i.exec(text.trim()) ?? [];
  const bits = Number(mask);
  const [head = "", tail, more] = address.split("::");
  const groups = (part = "") => (part ? part.split(":") : []);
  const [left, right] = [groups(head), groups(tail)];
  const missing = 8 - left.length - right.length;
  if (!mask || bits > 128 || more !== undefined || (tail === undefined ? missing !== 0 : missing < 1))
    return undefined;
  const all = [...left, ...Array<string>(missing).fill("0"), ...right];
  if (all.some((g) => !/^[0-9a-f]{1,4}$/i.test(g))) return undefined;
  const given = digits(all.map((g) => g.padStart(4, "0")).join(""));
  const size = 1n << BigInt(128 - bits);
  const start = (given / size) * size;
  return { given, start, end: start + size - 1n, bits };
}
type Range6 = NonNullable<ReturnType<typeof parseRange6>>;
const within = (r: Range6, text: string) => {
  const p = parseRange6(text);
  return !!p && r.start >= p.start && r.end <= p.end;
};

/** Private addresses hide behind the node. Public ones are reached directly. */
export type Six = "none" | "private" | "public";

export type NetworkDraft = {
  type: NetworkCreate["type"];
  kind: NetworkCreate["kind"];
  name: string;
  /** Follows the free range until it is typed. */
  range?: string;
  six: Six;
  /** Follows the free range too, when it is private. */
  range6?: string;
  /** The addresses that the containers of a bridge may take. */
  taken: string;
  card?: string;
};

export type Around = {
  networks: readonly Network[];
  cards: readonly NetworkCard[];
  free: string;
  free6: string;
};
export type NetworkWrong = Partial<Record<"name" | "range" | "range6" | "taken" | "card", string>>;

export const newNetwork = (): NetworkDraft => ({
  type: "ctr",
  kind: "nat",
  name: "",
  six: "none",
  taken: "",
});

/** What is chosen, where it has a meaning: nothing leads into an isolated network. */
export const sixOf = (d: NetworkDraft): Six =>
  d.kind === "bridge" || (d.kind === "isolated" && d.six === "public") ? "none" : d.six;

const range6Of = (d: NetworkDraft, around: Around) =>
  (d.range6 ?? (sixOf(d) === "private" ? around.free6 : "")).trim();

/** Wi-Fi only lets the node itself through. */
export const wired = (cards: readonly NetworkCard[]) => cards.filter((c) => !c.wireless);

export const cardOf = (d: NetworkDraft, { cards }: Around) => {
  const usable = wired(cards);
  return usable.find((c) => c.name === d.card) ?? (d.card || usable.length !== 1 ? undefined : usable[0]);
};

/** The local network that a card leads to. */
export const lanOf = (card?: NetworkCard) => ranges(card?.addresses)[0];

/** Whether others than the node reach the instances of a network. */
const facesOthers = (n: Network) =>
  n.kind === "bridge" ||
  !!n.subnets?.some((s) => {
    const r = parseRange6(s);
    return r && within(r, "2000::/3");
  });

export type Exposure = "closed" | "open" | "blind";

/** How a VM on these networks stands before the others, as the server sees it (internal/core/firewall.go). */
export function exposure(
  names: readonly string[],
  firewall: string,
  networks: readonly Network[],
  cards: readonly NetworkCard[],
): Exposure | undefined {
  const facing = networks.filter(
    (n) =>
      n.engine === "libvirt" &&
      names.some((name) => (name && name !== "default" ? n.name === name : n.default)) &&
      facesOthers(n),
  );
  if (!facing.length) return undefined;
  // VirtualFleet only sees what goes through a bridge of the node.
  if (facing.some((n) => n.kind === "bridge" && !cards.find((c) => c.name === n.interface)?.bridge))
    return "blind";
  return firewall === "off" ? "open" : "closed";
}

const engine = (d: NetworkDraft) => (d.type === "vm" ? "libvirt" : "docker");

/** The same checks as the server, which has the last word (internal/core/networks.go). */
export function checkNetwork(d: NetworkDraft, around: Around, t: Messages): NetworkWrong {
  const x = t.networks;
  const wrong: NetworkWrong = {};
  if (d.name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(d.name)) wrong.name = t.create.badName;
  else if (d.type === "ctr" && d.name === "default") wrong.name = x.reservedName;
  else if (around.networks.some((n) => n.engine === engine(d) && n.name === d.name)) wrong.name = x.nameTaken;

  const format = (text: string) => {
    const r = parseRange(text);
    if (!r) return x.badRange;
    return r.given === r.start ? undefined : x.notStart(writeRange(r));
  };
  if (d.kind !== "bridge") {
    const text = d.range ?? around.free;
    const r = parseRange(text);
    const bad = format(text);
    if (bad || !r) wrong.range = bad;
    else if (r.bits < 16 || r.bits > 28) wrong.range = x.badSize;
    else if (!privates.some((p) => inside(r, p))) wrong.range = x.notPrivate;
    else if (around.cards.some((c) => ranges(c.addresses).some((a) => overlap(a, r))))
      wrong.range = x.lanRange;
    else {
      const other = around.networks.find((n) => ranges(n.subnets).some((s) => overlap(s, r)));
      if (other) wrong.range = x.usedRange(other.name);
    }
    if (sixOf(d) !== "none") wrong.range6 = wrongRange6(d, around, t);
    if (!wrong.range6) delete wrong.range6;
    return wrong;
  }

  const card = cardOf(d, around);
  if (!card) {
    wrong.card = wired(around.cards).length ? x.chooseCard : x.noCard;
    return wrong;
  }
  const lan = lanOf(card);
  if (d.type === "vm" || !lan) return wrong;
  const r = parseRange(d.taken);
  const bad = format(d.taken);
  if (bad || !r) wrong.taken = bad;
  else if (!inside(r, lan) || r.bits === lan.bits || r.bits > 30) wrong.taken = x.outside(writeRange(lan));
  else if (holds(r, card, toNumber(card.gateway ?? ""))) wrong.taken = x.holdsNode;
  return wrong;
}

function wrongRange6(d: NetworkDraft, around: Around, t: Messages) {
  const x = t.networks;
  const open = sixOf(d) === "public";
  const r = parseRange6(range6Of(d, around));
  if (!r) return open ? x.badPublic6 : x.badPrivate6;
  if (r.given !== r.start) return x.notStart6;
  if (r.bits < 48 || r.bits > 112) return x.badSize6;
  if (!within(r, open ? "2000::/3" : "fc00::/7")) return open ? x.badPublic6 : x.badPrivate6;
  const other = around.networks.find((n) =>
    n.subnets?.some((s) => {
      const taken = parseRange6(s);
      return taken && taken.start <= r.end && r.start <= taken.end;
    }),
  );
  return other && x.usedRange(other.name);
}

const holds = (r: Range, card: NetworkCard, gateway?: number) =>
  [gateway, ...(card.addresses ?? []).map((a) => parseRange(a)?.given)].some(
    (a) => a !== undefined && a >= r.start && a <= r.end,
  );

export function toNetworkCreate(d: NetworkDraft, around: Around): NetworkCreate {
  const bridge = d.kind === "bridge";
  const range = bridge ? (d.type === "ctr" ? d.taken.trim() : "") : (d.range ?? around.free).trim();
  const range6 = sixOf(d) !== "none" && range6Of(d, around);
  return {
    name: d.name,
    type: d.type,
    kind: d.kind,
    ...(range && { range }),
    ...(range6 && { range6 }),
    ...(bridge && { interface: cardOf(d, around)?.name }),
  };
}

export const networkCommand = (n: NetworkCreate) =>
  [
    "vfctl add network",
    n.name || "…",
    `for=${n.type}`,
    n.kind !== "nat" && `type=${n.kind}`,
    n.range && `range=${n.range}`,
    n.range6 && `range6=${n.range6}`,
    n.interface && `iface=${n.interface}`,
  ]
    .filter(Boolean)
    .join(" ");

/** Whether the node and the instances of a bridge stay apart. */
export const staysApart = (d: NetworkDraft, around: Around) =>
  d.kind === "bridge" && !(d.type === "vm" && cardOf(d, around)?.bridge);

export type OpenPort = {
  key: string;
  port: number;
  protocol: "tcp" | "udp";
  /** The instances that receive what comes in. */
  targets: string[];
  entrypoints: string[];
  /** Of the instance that publishes the port itself. */
  from?: Pick<Instance, "type" | "ownership" | "project">;
  /** The address it listens on: every one when empty. */
  address: string;
};

const anywhere = (address = "") => (["", "0.0.0.0", "::", "[::]"].includes(address) ? "" : address);
export const isLoopback = (address: string) => address.startsWith("127.") || address === "::1";

/** Everything that listens on the node for an instance. */
export function openPorts(instances: readonly Instance[], entrypoints: readonly Entrypoint[]): OpenPort[] {
  const found = new Map<string, OpenPort>();
  const at = (port: number, protocol: OpenPort["protocol"], address: string, owner: string) => {
    const key = [port, protocol, address, owner].join("/");
    const known = found.get(key) ?? { key, port, protocol, address, targets: [], entrypoints: [] };
    found.set(key, known);
    return known;
  };
  for (const e of entrypoints) {
    if (e.state === "closed") continue;
    const open = at(e.port, e.protocol === "udp" ? "udp" : "tcp", anywhere(e.address), "");
    open.entrypoints.push(e.name);
    const target = `${e.target}:${e.target_port}`;
    if (!open.targets.includes(target)) open.targets.push(target);
  }
  for (const i of instances) {
    if (["stopped", "failed", "absent", "unknown"].includes(i.state)) continue;
    for (const p of i.ports ?? []) {
      if (!p.host) continue;
      // Docker says it twice: for IPv4 and for IPv6.
      const open = at(p.host, p.protocol ?? "tcp", anywhere(p.host_ip), `${i.type}/${i.name}`);
      open.from = i;
      open.targets = [`${i.name}:${p.container}`];
    }
  }
  return [...found.values()].sort((a, b) => a.port - b.port || a.protocol.localeCompare(b.protocol));
}
