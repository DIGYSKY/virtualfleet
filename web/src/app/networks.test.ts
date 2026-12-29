import { expect, test } from "vitest";
import type { Network } from "@/api/client";
import { fr } from "@/i18n/fr";
import { entrypoint, instance } from "@/test/server";
import {
  type Around,
  checkNetwork,
  exposure,
  type NetworkDraft,
  networkCommand,
  newNetwork,
  openPorts,
  parseRange,
  parseRange6,
  staysApart,
  toNetworkCreate,
} from "./networks";

const around: Around = {
  networks: [
    { engine: "docker", name: "labo", ownership: "managed", subnets: ["10.84.0.0/24"], members: [] },
  ] as Network[],
  cards: [
    { name: "enp3s0", addresses: ["192.168.1.20/24"], gateway: "192.168.1.1" },
    { name: "wlp2s0", addresses: ["10.9.0.2/24"], wireless: true },
  ],
  free: "10.84.1.0/24",
  free6: "fd84:1:2:1::/64",
};
const draft = (over: Partial<NetworkDraft>): NetworkDraft => ({ ...newNetwork(), name: "essai", ...over });
const wrong = (over: Partial<NetworkDraft>, there = around) =>
  Object.keys(checkNetwork(draft(over), there, fr));
const said = (over: Partial<NetworkDraft>) => Object.values(checkNetwork(draft(over), around, fr));

test("reads a range", () => {
  expect(parseRange("10.0.0.7/24")).toEqual({ given: 167772167, start: 167772160, end: 167772415, bits: 24 });
  for (const bad of ["", "10.0.0.0", "10.0.0/24", "10.0.0.256/24", "10.0.0.0/33", "fd00::/64"])
    expect(parseRange(bad)).toBeUndefined();
});

test("refuses what the server would refuse", () => {
  expect(wrong({})).toEqual([]);
  expect(wrong({ name: "Labo" })).toEqual(["name"]);
  expect(said({ name: "default" })).toEqual([fr.networks.reservedName]);
  expect(said({ name: "labo" })).toEqual([fr.networks.nameTaken]);
  expect(wrong({ name: "labo", type: "vm" })).toEqual([]);
  expect(said({ range: "10.84.3.1/24" })).toEqual([fr.networks.notStart("10.84.3.0/24")]);
  expect(said({ range: "10.84.3.0/29" })).toEqual([fr.networks.badSize]);
  expect(said({ range: "8.8.8.0/24" })).toEqual([fr.networks.notPrivate]);
  expect(said({ range: "192.168.0.0/16" })).toEqual([fr.networks.lanRange]);
  expect(said({ range: "10.84.0.128/25" })).toEqual([fr.networks.usedRange("labo")]);
});

test("reads an IPv6 range", () => {
  expect(parseRange6("fd00::/64")).toMatchObject({ bits: 64, given: 0xfdn << 120n, start: 0xfdn << 120n });
  expect(parseRange6("2001:DB8:0:1:0:0:0:0/64")?.start).toBe(parseRange6("2001:db8:0:1::/64")?.start);
  for (const bad of [
    "",
    "::",
    "fd00::",
    "fd00::/129",
    "fd00::1::/64",
    "1:2:3/64",
    "1:2:3:4:5:6:7:8::/64",
    "fd0g::/64",
    "10.0.0.0/24",
  ])
    expect(parseRange6(bad)).toBeUndefined();
});

test("gives IPv6 to a network, hidden or not", () => {
  const x = fr.networks;
  expect(toNetworkCreate(draft({ six: "private" }), around).range6).toBe("fd84:1:2:1::/64");
  expect(networkCommand(toNetworkCreate(draft({ six: "public", range6: "2001:db8:1::/64" }), around))).toBe(
    "vfctl add network essai for=ctr range=10.84.1.0/24 range6=2001:db8:1::/64",
  );
  expect(wrong({ six: "private" })).toEqual([]);
  expect(said({ six: "public" })).toEqual([x.badPublic6]);
  expect(said({ six: "public", range6: "fd00::/64" })).toEqual([x.badPublic6]);
  expect(said({ six: "private", range6: "2001:db8:1::/64" })).toEqual([x.badPrivate6]);
  expect(said({ six: "private", range6: "fd00::1/64" })).toEqual([x.notStart6]);
  expect(said({ six: "private", range6: "fd00::/120" })).toEqual([x.badSize6]);
  const six = { ...around, networks: [{ ...around.networks[0], subnets: ["fd84:1:2::/48"] }] as Network[] };
  expect(wrong({ six: "private" }, six)).toEqual(["range6"]);
  // Neither means anything there.
  expect(toNetworkCreate(draft({ six: "public", kind: "isolated" }), around).range6).toBeUndefined();
  expect(toNetworkCreate(draft({ six: "private", kind: "bridge" }), around).range6).toBeUndefined();
});

test("says how a VM stands before the others", () => {
  const net = (name: string, over: object) =>
    ({ engine: "libvirt", name, ownership: "managed", members: [], ...over }) as Network;
  const networks = [
    net("usual", { kind: "nat", default: true, subnets: ["192.168.122.0/24"] }),
    net("lan", { kind: "bridge", interface: "br0" }),
    net("card", { kind: "bridge", interface: "enp3s0" }),
    net("six", { kind: "nat", subnets: ["10.84.2.0/24", "2001:db8:1::/64"] }),
    net("private", { kind: "nat", subnets: ["10.84.3.0/24", "fd00::/64"] }),
  ];
  const cards = [{ name: "enp3s0" }, { name: "br0", bridge: true }];
  const how = (names: string[], firewall = "auto") => exposure(names, firewall, networks, cards);
  expect([how([""]), how(["private", "default"])]).toEqual([undefined, undefined]);
  expect([how(["lan"]), how(["", "six"]), how(["six"], "off")]).toEqual(["closed", "closed", "open"]);
  expect(how(["lan", "card"])).toBe("blind");
});

test("a bridge takes a wired card, and a part of its network for containers", () => {
  const bridge = { kind: "bridge" } as const;
  expect(wrong({ ...bridge, type: "vm" })).toEqual([]);
  expect(wrong({ ...bridge, type: "vm" }, { ...around, cards: [] })).toEqual(["card"]);
  expect(wrong(bridge)).toEqual(["taken"]);
  expect(said({ ...bridge, taken: "192.168.1.0/24" })).toEqual([fr.networks.outside("192.168.1.0/24")]);
  expect(said({ ...bridge, taken: "192.168.1.0/27" })).toEqual([fr.networks.holdsNode]);
  expect(wrong({ ...bridge, taken: "192.168.1.224/27" })).toEqual([]);
  expect(staysApart(draft({ ...bridge, type: "vm" }), around)).toBe(true);
  const br0 = { ...around, cards: [{ name: "br0", bridge: true, addresses: ["192.168.1.20/24"] }] };
  expect(staysApart(draft({ ...bridge, type: "vm" }), br0)).toBe(false);
});

test("writes the command", () => {
  expect(networkCommand(toNetworkCreate(draft({}), around))).toBe(
    "vfctl add network essai for=ctr range=10.84.1.0/24",
  );
  expect(networkCommand(toNetworkCreate(draft({ kind: "bridge", type: "vm" }), around))).toBe(
    "vfctl add network essai for=vm type=bridge iface=enp3s0",
  );
});

test("gathers the open ports", () => {
  const ports = [
    { host_ip: "0.0.0.0", host: 8080, container: 80, protocol: "tcp" as const },
    { host_ip: "::", host: 8080, container: 80, protocol: "tcp" as const },
    { host_ip: "", host: 0, container: 443, protocol: "tcp" as const },
  ];
  const found = openPorts(
    [instance({ name: "web", ports }), instance({ name: "off", state: "stopped", ports })],
    [
      entrypoint({ name: "web-in", port: 443, target: "web", target_port: 80 }),
      entrypoint({ name: "photos-in", port: 443, target: "photos", target_port: 80 }),
      entrypoint({ name: "shut", port: 81, state: "closed" }),
      entrypoint({ name: "quic-in", port: 443, protocol: "udp", target: "web", target_port: 443 }),
    ],
  );
  expect(found.map((p) => [p.port, p.targets, p.entrypoints])).toEqual([
    [443, ["web:80", "photos:80"], ["web-in", "photos-in"]],
    [443, ["web:443"], ["quic-in"]],
    [8080, ["web:80"], []],
  ]);
});
