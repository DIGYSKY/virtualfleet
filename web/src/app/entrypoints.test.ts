import { expect, test } from "vitest";
import { fr } from "@/i18n/fr";
import { entrypoint } from "@/test/server";
import {
  addCommand,
  balancingOf,
  type Capacity,
  capacityOf,
  checkBalancing,
  checkCapacity,
  checkListen,
  checkProtection,
  crowded,
  firstCapacity,
  freeName,
  healthOf,
  type Listen,
  listenCommand,
  listening,
  moveTo,
  newBalancing,
  newCapacity,
  newListen,
  opens,
  sameCapacity,
  scaleCommand,
  setCommand,
  suit,
  toBalancingChange,
  toListenChange,
  toScalingChange,
  webAddress,
} from "./entrypoints";

const scaling = { instance: "web", instances: ["web"], measures: [], local_state: [] };
const listen = (over: Partial<Listen>) => ({ ...newListen("web"), host: "site.exemple.fr", ...over });

test("writes the commands of the terminal", () => {
  expect(addCommand("web-in", listen({ targetPort: "3000" }), newBalancing())).toBe(
    'vfctl add entrypoint web-in proto=http listen=:443 host=site.exemple.fr target=web:3000 tls=auto algo=least-conn rule="maxconn=50 over=queue" health=tcp',
  );
  expect(listenCommand("db", listen({ protocol: "tcp", port: "5432" }))).toBe(
    "vfctl set db proto=tcp listen=:5432 target=web host=",
  );
  expect(listenCommand("web", listen({ protocol: "http", port: "443" }))).toContain("tls=off");
  expect(listenCommand("web", listen({}))).toContain("tls=auto redirect=on");
  expect(addCommand("web-in", listen({ redirect: false }), newBalancing())).toContain("redirect=off");
  expect(addCommand("web-in", listen({ port: "8443", redirect: false }), newBalancing())).not.toContain(
    "redirect",
  );
  const balancing = { ...newBalancing(), algorithm: "weighted" as const, maxActive: "", every: "5" };
  expect(setCommand("web-in", { ...balancing, check: "http", path: "/a b" })).toBe(
    "vfctl set web-in algo=weighted weight=2:1 rule=maxconn=0 'health=/a b' every=5s",
  );
  expect(scaleCommand("web", newCapacity())).toBe(
    'vfctl scale web min=1 max=5 when="conn>50 or cpu>70%" for=60s down=70% downfor=300s',
  );
  expect(scaleCommand("web", { ...newCapacity(), mode: "fixed", count: 3, force: true })).toBe(
    "vfctl scale web replicas=2 --force",
  );
});

test("finds a free name, also for what runs in the VM of a project", () => {
  expect(freeName("web")).toBe("web-in");
  expect(freeName("web", [{ name: "web-in" }, { name: "web-in-2" }])).toBe("web-in-3");
  expect(freeName("boutique-vm/panier")).toBe("panier-in");
  expect(freeName("a".repeat(60), [{ name: `${"a".repeat(47)}-in` }])).toBe(`${"a".repeat(45)}-in-2`);
});

test("moves between everybody and the node only", () => {
  const web = listen({});
  const closed = { ...web, ...moveTo("private", web, [{ port: 8080 }]) };
  expect(closed).toMatchObject({ address: "127.0.0.1", protocol: "http", port: "8081", host: "" });
  expect(listenCommand("web-in", closed)).toContain("proto=http listen=127.0.0.1:8081 target=web");
  expect(opens({ ...closed, ...moveTo("public", closed) }, closed)).toBe(true);
  expect(opens(web, web)).toBe(false);
  // A port in TCP is what the clients know: it stays.
  const db = moveTo("private", listen({ protocol: "tcp", port: "5432", limited: true, allow: "10.0.0.1" }));
  expect(db).toEqual({ address: "127.0.0.1", locked: false, password: "", limited: false, allow: "" });
  expect(webAddress(entrypoint({ name: "a", port: 8443 }))?.href).toBe("https://exemple.fr:8443");
  expect(webAddress(entrypoint({ name: "a", address: "127.0.0.1" }))).toBeUndefined();
});

test("says what is wrong with a protection", () => {
  const wrong = (over: Partial<Listen>, kept?: boolean) =>
    Object.keys(checkProtection(listen(over), fr, kept));
  expect(wrong({})).toEqual([]);
  expect(wrong({ locked: true })).toEqual(["password"]);
  expect(wrong({ locked: true }, true)).toEqual([]); // the one in place
  expect(wrong({ locked: true, password: "court" }, true)).toEqual(["password"]);
  expect(wrong({ locked: true, password: "é".repeat(37) })).toEqual(["password"]); // 74 bytes
  expect(wrong({ locked: true, password: "sésame ouvre-toi" })).toEqual([]);
  // Nobody asks for it elsewhere than in HTTPS.
  expect(wrong({ locked: true, protocol: "http" })).toEqual([]);
  expect(wrong({ limited: true, allow: " \n" })).toEqual(["allow"]);
  expect(wrong({ limited: true, allow: "203.0.113.7, 10.0.0.0/8\n2001:db8::1\n2001:DB8:1::/48" })).toEqual(
    [],
  );
  for (const allow of ["ici", "exemple.fr", "203.0.113", "10.0.0.1:80", "0.0.0.0/0", "::/0"]) {
    expect(wrong({ limited: true, allow })).toEqual(["allow"]);
  }
});

test("never writes a password in a command", () => {
  const saved = listen({ locked: true, limited: true, allow: "203.0.113.7" });
  const next = { ...saved, password: "sésame ouvre-toi", allow: "203.0.113.7\n2001:db8::/48" };
  const command = listenCommand("web-in", next, saved);
  expect(command).toContain("allow=203.0.113.7,2001:db8::/48 password-file=PASSWORD.txt");
  expect(command).not.toContain("sésame");
  expect(listenCommand("web-in", saved, saved)).not.toContain("password");
  expect(listenCommand("web-in", listen({}), saved)).toContain("allow=none password-file=none");
});

test("asks for what was chosen, and nothing else", () => {
  expect(toListenChange(listen({}))).toEqual({
    protocol: "https",
    port: 443,
    address: "",
    host: "site.exemple.fr",
    target: "web",
    certificate: { auto: true },
    redirect: true,
  });
  expect(toListenChange(listen({ port: "80" })).redirect).toBe(false);
  expect(toListenChange(listen({ protocol: "http" }))).not.toHaveProperty("redirect");
  // Without a new file, the certificate in place is kept.
  expect(toListenChange(listen({ certificate: "own" }))).not.toHaveProperty("certificate");
  expect(toListenChange(listen({ protocol: "tcp" })).host).toBe("");
  expect(toBalancingChange({ ...newBalancing(), maxActive: "" })).toEqual({
    algorithm: "least-conn",
    max_active: 0,
    over: "queue",
    check: { kind: "tcp", every: 10 },
  });
  expect(toScalingChange(newCapacity()).auto?.when).toEqual([
    { measure: "conn", value: 50 },
    { measure: "cpu", value: 70 },
  ]);
});

test("suits the protocol", () => {
  const dns = listen({ protocol: "udp", port: "53", address: "192.0.2.4" });
  expect(checkListen(dns, fr)).toEqual({});
  expect(toListenChange(dns)).toEqual({
    protocol: "udp",
    port: 53,
    address: "192.0.2.4",
    host: "",
    target: "web",
  });
  const rules = suit(newBalancing(), "https", "udp");
  expect(rules).toMatchObject({ check: "udp", algorithm: "sticky", maxActive: "" });
  expect(addCommand("dns-in", dns, rules)).toBe(
    "vfctl add entrypoint dns-in proto=udp listen=192.0.2.4:53 target=web algo=sticky rule=maxconn=0 health=udp",
  );
  // Private and public only change where it listens: a port has no usual one.
  expect(moveTo("private", dns)).toMatchObject({ address: "127.0.0.1", limited: false });
  expect(moveTo("private", dns)).not.toHaveProperty("protocol");
  expect(moveTo("public", dns)).toEqual({ address: "" });
  // Back to what suits requests, but what was chosen stays.
  expect(suit(rules, "udp", "tcp")).toEqual(newBalancing());
  expect(suit(rules, "udp", "udp")).toBe(rules);
  const chosen = { ...newBalancing(), algorithm: "weighted" as const, maxActive: "8" };
  expect(suit(suit(chosen, "tcp", "udp"), "udp", "http")).toEqual(chosen);
  expect(suit({ ...newBalancing(), check: "http" }, "https", "http").check).toBe("http");
  expect(suit({ ...newBalancing(), check: "http" }, "https", "tcp").check).toBe("tcp");
});

test("reads back what is in place", () => {
  expect(toBalancingChange(balancingOf(entrypoint({ name: "a" })))).toEqual(
    toBalancingChange(newBalancing()),
  );
  const { auto } = toScalingChange(newCapacity());
  const read = capacityOf({ ...scaling, auto });
  expect(sameCapacity(read, newCapacity())).toBe(true);
  expect(sameCapacity(read, { ...newCapacity(), max: "6" })).toBe(false);
  expect(capacityOf({ ...scaling, instances: ["web", "web-replica-0"] })).toMatchObject({
    mode: "fixed",
    count: 2,
  });
});

test("proposes a capacity that suits the container", () => {
  expect(firstCapacity(undefined).mode).toBe("auto");
  expect(firstCapacity(scaling).mode).toBe("auto");
  expect(firstCapacity({ ...scaling, local_state: ["data"] })).toMatchObject({ mode: "fixed", count: 1 });
});

test("tells which databases more instances could fill", () => {
  const base = { app: "base", used: 26, limit: 100, own: 20, pooled: false };
  const two = { ...scaling, instances: ["web", "web-replica-0"], databases: [base] };
  expect(crowded(two, 7, 80)).toEqual([]); // 76
  expect(crowded(two, 8, 80)).toEqual([{ ...base, would: 86 }]);
  expect(crowded(two, 2, 10)).toEqual([]); // nothing more
  expect(crowded(scaling, 9, 80)).toEqual([]);
  expect(crowded(undefined, 9, 80)).toEqual([]);
});

test("finds the mistakes", () => {
  const wrong = (l: Partial<Listen>, own?: boolean) => Object.keys(checkListen(listen(l), fr, own));
  expect(wrong({})).toEqual([]);
  expect(wrong({ target: "", port: "0", targetPort: "x" })).toEqual(["target", "targetPort", "port"]);
  expect(wrong({ host: "" })).toEqual(["host"]);
  expect(wrong({ host: "", protocol: "http" })).toEqual([]);
  expect(wrong({ host: "pas un domaine", protocol: "http" })).toEqual(["host"]);
  expect(wrong({ certificate: "own" })).toEqual(["chain", "key"]);
  expect(wrong({ certificate: "own" }, true)).toEqual([]);
  expect(wrong({ certificate: "own", chain: "-----BEGIN CERTIFICATE-----" }, true)).toEqual(["key"]);

  const balancing = { ...newBalancing(), algorithm: "weighted" as const, originWeight: "0", every: "0" };
  expect(Object.keys(checkBalancing(balancing, fr))).toEqual(["originWeight", "every"]);
  expect(Object.keys(checkBalancing({ ...newBalancing(), check: "http", path: "health" }, fr))).toEqual([
    "path",
  ]);

  const capacity = (over: Partial<Capacity>, shared = false) =>
    Object.keys(checkCapacity({ ...newCapacity(), ...over }, shared, fr));
  expect(capacity({})).toEqual([]);
  expect(capacity({ min: "3", max: "2", for: "5", down: "100", downFor: "" })).toEqual([
    "max",
    "for",
    "downFor",
    "down",
  ]);
  const { loads } = newCapacity();
  expect(
    capacity({ loads: { ...loads, cpu: { on: true, limit: "170" }, conn: { on: true, limit: "0" } } }),
  ).toEqual(["load.conn", "load.cpu"]);
  const off = { on: false, limit: "" };
  expect(capacity({ loads: { ...loads, conn: off, cpu: off } })).toEqual(["loads"]);
  expect(capacity({}, true)).toEqual(["force"]);
  expect(capacity({ force: true }, true)).toEqual([]);
  expect(capacity({ mode: "fixed", count: 1 }, true)).toEqual([]);
});

test("tells the most serious problem first", () => {
  const health = (over: Parameters<typeof entrypoint>[0]) => healthOf(entrypoint(over), fr, "fr");
  const at = new Date(Date.now() + 3 * 86_400_000).toISOString();
  expect(health({ name: "a" })).toMatchObject({
    look: "running",
    why: "Certificat valable jusqu'au 14 mars 2027",
  });
  expect(health({ name: "a", state: "closed", problem: "port 443 is taken" })).toMatchObject({
    look: "failed",
    why: "port 443 is taken",
  });
  expect(health({ name: "a", certificate: { auto: true, state: "pending" } }).look).toBe("creating");
  expect(health({ name: "a", certificate: { auto: true, state: "failed", reason: "domain" } })).toMatchObject(
    {
      text: "Certificat non obtenu",
      fix: "renew",
    },
  );
  expect(
    health({ name: "a", certificate: { auto: true, state: "failed", reason: "domain", expires_at: at } }),
  ).toMatchObject({ look: "attention", text: "Certificat non renouvelé", fix: "renew" });
  expect(health({ name: "a", certificate: { auto: false, state: "valid", expires_at: at } }).text).toBe(
    "Certificat bientôt expiré",
  );
  const [origin] = entrypoint({ name: "a" }).instances;
  if (!origin) throw new Error("no origin");
  expect(
    health({ name: "a", state: "unavailable", instances: [{ ...origin, state: "down" }] }),
  ).toMatchObject({ look: "attention", fix: "start" });
  expect(
    health({ name: "a", state: "unavailable", instances: [{ ...origin, state: "starting" }] }).look,
  ).toBe("creating");
  expect(health({ name: "a", protocol: "tcp", certificate: undefined }).why).toBe(
    "Au plus 50 connexions par instance",
  );
});

test("writes where an entrypoint listens", () => {
  expect(listening({ host: "a.fr", address: "10.0.0.1", port: 443 })).toBe("a.fr:443");
  expect(listening({ address: "::1", port: 80 })).toBe("[::1]:80");
  expect(listening({ port: 5432 })).toBe(":5432");
});
