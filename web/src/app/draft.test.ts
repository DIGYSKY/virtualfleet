import { expect, test } from "vitest";
import type { Instance } from "@/api/client";
import { fr } from "@/i18n/fr";
import { splitWords } from "@/lib/commandLine";
import { check, type Draft, newDraft, toCommand, toRequest } from "./draft";

const GiB = 1024 ** 3;
const ctr = (change: Partial<Draft>): Draft => ({
  ...newDraft("ctr"),
  name: "blog",
  image: "ghost:6",
  ...change,
});
const wrong = (d: Draft) => check(d, [{ name: "web" } as Instance], fr);

test("writes the shortest command", () => {
  expect(toCommand(toRequest(newDraft("ctr")))).toBe("vfctl add ctr NAME image=IMAGE");
  expect(toCommand(toRequest(ctr({})))).toBe("vfctl add ctr blog image=ghost:6");
  const vm = { ...newDraft("vm"), name: "essai", keys: " ssh-ed25519 AAAA camille@mac \n\n", group: "lab" };
  expect(toCommand(toRequest(vm))).toBe(
    "vfctl add vm essai image=debian-13 group=lab vcpu=2 mem=2G disk=20G 'ssh-key=ssh-ed25519 AAAA camille@mac'",
  );
  // The password must not end up in the history of a terminal.
  const command = toCommand(toRequest({ ...vm, keys: "", password: "correct horse" }));
  expect(command).toMatch(/disk=20G password-file=PASSWORD_FILE$/);
});

test("writes every setting of a container", () => {
  const d = ctr({
    memory: GiB / 2,
    vcpu: 0.5,
    network: "site-net",
    restart: "no",
    ports: [
      { id: 1, host: "8080", container: "80", ip: "", protocol: "tcp" },
      { id: 2, host: "53", container: "53", ip: "::1", protocol: "udp" },
      { id: 3, host: "", container: "443", ip: "", protocol: "tcp" },
      { id: 4, host: "", container: "", ip: "", protocol: "tcp" },
    ],
    volumes: [{ id: 1, source: "data", target: "/data", readOnly: true }],
    env: [
      { id: 1, name: "TITLE", value: "it's me" },
      { id: 2, name: "DB_PASSWORD", value: "", shared: "db-password" },
      { id: 3, name: "KEY", value: "", shared: "api-key", file: "/run/secrets/api-key" },
    ],
    settings: { command: `sh -c "sleep 60; ls" 'a b'` },
  });
  expect(wrong(d)).toEqual({});
  const request = toRequest(d);
  expect(request.ports).toHaveLength(3);
  expect(request.command).toEqual(["sh", "-c", "sleep 60; ls", "a b"]);
  expect(request).toMatchObject({
    env: { TITLE: "it's me" },
    env_secrets: { DB_PASSWORD: "db-password" },
    file_secrets: { "/run/secrets/api-key": "api-key" },
  });
  const twice = { id: 4, name: "", value: "", shared: "api-key" };
  for (const [file, why] of [
    ["/run/secrets/api-key", fr.secrets.samePath],
    ["/data", fr.secrets.samePath],
    ["run/key", fr.secrets.badPath],
    ["/run//key", fr.secrets.badPath],
    ["/run/../key", fr.secrets.badPath],
  ] as const)
    expect(wrong({ ...d, env: [...d.env, { ...twice, file }] })).toEqual({ "env.4.name": why });
  expect(toCommand(request)).toBe(
    "vfctl add ctr blog image=ghost:6 vcpu=0.5 mem=512M network=site-net port=8080:80 " +
      `'port=[::1]:53:53/udp' port=443 volume=data:/data:ro env-file=ENV_FILE env-secret.DB_PASSWORD=db-password file-secret./run/secrets/api-key=api-key restart=no ` +
      "-- sh -c 'sleep 60; ls' 'a b'",
  );
});

test("splits words like a shell", () => {
  expect(splitWords("")).toEqual([]);
  expect(splitWords(`  a  --b="c d"e '' `)).toEqual(["a", "--b=c de", ""]);
});

test("says what is wrong", () => {
  expect(wrong(newDraft("ctr"))).toEqual({ name: fr.create.noName, image: fr.create.badImage });
  expect(wrong(ctr({ name: "web" })).name).toBe("Le nom « web » est déjà pris.");
  for (const name of ["Web", "1a", "a-", "a".repeat(51)]) {
    expect(wrong(ctr({ name })).name).toBe(fr.create.badName);
  }
  expect(wrong(ctr({ name: "a-replica-1" })).name).toBe(fr.create.reserved);
  const port = { ip: "", protocol: "tcp" as const };
  const ports = [
    { ...port, id: 1, host: "80", container: "80" },
    { ...port, id: 2, host: "80", container: "" },
    { ...port, id: 3, host: "", container: "70000", ip: "127.0.0.1" },
  ];
  expect(wrong(ctr({ ports }))).toEqual({
    "port.2.host": fr.create.samePort,
    "port.2.container": fr.create.badPort,
    "port.3.host": fr.create.needsHost,
    "port.3.container": fr.create.badPort,
  });
  const volumes = [
    { id: 1, source: "a b", target: "/", readOnly: false },
    { id: 2, source: "data", target: "/data", readOnly: false },
    { id: 3, source: "/srv", target: "/data/", readOnly: false },
  ];
  expect(wrong(ctr({ volumes }))).toEqual({
    "volume.1.source": fr.create.badSource,
    "volume.1.target": fr.create.badTarget,
    "volume.3.target": fr.create.sameTarget,
  });
  const env = [
    { id: 1, name: "A", value: "" },
    { id: 2, name: "A", value: "2" },
    { id: 3, name: "", value: "3" },
  ];
  expect(Object.keys(wrong(ctr({ env })))).toEqual(["env.2.name", "env.3.name"]);
  const vm = { ...newDraft("vm"), name: "essai" };
  expect(wrong({ ...vm, user: "root", keys: "/Users/me/key.pub" })).toEqual({
    user: fr.create.badUser,
    keys: fr.create.badKey,
  });
  for (const password of ["1234567", "a".repeat(73), "é".repeat(37)]) {
    expect(wrong({ ...vm, password })).toEqual({ password: fr.create.badPassword });
  }
  const own = { ...vm, image: "https://a.lan/x.qcow2" };
  expect(wrong(own)).toEqual({});
  expect(wrong({ ...own, sum: "12" })).toEqual({ sum: fr.create.badSum });
  expect(wrong({ ...own, image: "https://a.lan" })).toEqual({ image: fr.create.badAddress });
  expect(wrong({ ...own, image: "http://a.lan/x" })).toEqual({ sum: fr.create.noSum });
  expect(wrong({ ...vm, image: "Mon image" })).toEqual({ image: fr.create.badVmImage });
  expect(wrong(ctr({ image: "nginx:" }))).toEqual({ image: fr.create.noTag });
  for (const password of ["", "éééé", "a".repeat(72)]) expect(wrong({ ...vm, password })).toEqual({});
});

test("a variable that takes a secret needs one", () => {
  const env = [{ id: 1, name: "KEY", value: "", shared: "" }];
  expect(wrong(ctr({ env }))).toEqual({ "env.1.value": "Choisissez un secret." });
});
