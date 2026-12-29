import { expect, test } from "vitest";
import type { InstanceDetail } from "@/api/client";
import { en } from "@/i18n/en";
import { fr } from "@/i18n/fr";
import { quote, splitWords } from "@/lib/commandLine";
import { parseSize, writeSize } from "@/lib/format";
import {
  draftOf,
  newDraft,
  nextStop,
  pickSecret,
  putInFile,
  toChange,
  toRequest,
  toSetCommand,
} from "./draft";
import { mistakeIn, optionsOf, settingKeys, settingValue } from "./settings";
import { driftText, settingText } from "./settingText";

const MiB = 1024 ** 2;
const GiB = 1024 ** 3;
const vm = {
  name: "labo",
  type: "vm",
  group: "default",
  image: "debian-13",
  settings: { image: "debian-13", vcpu: 2, memory: 2 * GiB, disk: 20 * GiB, autostart: true, tags: ["a"] },
} as InstanceDetail;

test("reads sizes as people write them", () => {
  for (const [text, size] of [
    ["512 Mo", 512 * MiB],
    ["1,5 Go", 1.5 * GiB],
    ["1.5G", 1.5 * GiB],
    ["2 GB", 2 * GiB],
    ["0", 0],
  ] as const)
    expect(parseSize(text)).toBe(size);
  for (const text of ["beaucoup", "-1 Go", ""]) expect(parseSize(text)).toBeUndefined();
  expect(writeSize(1.5 * GiB)).toBe("1536M");
});

test("sends only what changes", () => {
  const before = draftOf(vm);
  expect(toChange(before, before)).toEqual({});
  const change = toChange(before, {
    ...before,
    vcpu: 4,
    settings: { ...before.settings, tags: "", description: "Essais" },
  });
  expect(change).toEqual({ vcpu: 4, tags: null, description: "Essais" });
  expect(toSetCommand(before, change)).toBe("vfctl set labo vcpu=4 desc=Essais tags=");
});

test("says what moves with another setting", () => {
  const ctr = { name: "web", type: "ctr", group: "default" } as InstanceDetail;
  const before = draftOf({ ...ctr, settings: { image: "nginx", privileged: true } });
  const settings = { ...before.settings, privileged: false, no_new_privileges: true };
  expect(toChange(before, { ...before, settings })).toEqual({ privileged: null, no_new_privileges: true });
  const old = draftOf(vm);
  const windows = { ...old.settings, os: "windows", disk_bus: "sata" };
  // Its standard card becomes the usual one.
  const change = { os: "windows", disk_bus: "sata", video: null };
  expect(toChange(old, { ...old, settings: windows })).toEqual(change);
});

test("lets the server choose the firewall of a new VM only", () => {
  const fresh = { ...newDraft("vm"), name: "labo", image: "debian-13" };
  const asked = (settings: object) => toRequest({ ...fresh, settings }) as Record<string, unknown>;
  expect(asked({})).not.toHaveProperty("firewall");
  expect(asked({ firewall: "off", open: "22" })).toMatchObject({ firewall: false });
  expect(asked({ firewall: "off", open: "22" })).not.toHaveProperty("open");
  expect(asked({ open: "22, 53/udp", ip6: "2001:db8::9/64", gateway6: "fe80::1" })).toMatchObject({
    open: ["22", "53/udp"],
    ip6: "2001:db8::9/64",
    gateway6: "fe80::1",
  });
  expect(optionsOf("firewall", fresh)).toEqual(["auto", "on", "off"]);

  const before = draftOf(vm);
  expect(settingValue("firewall", before)).toBe("off");
  expect(optionsOf("firewall", before)).toEqual(["on", "off"]);
  const on = toChange(before, { ...before, settings: { ...before.settings, firewall: "on", open: "22" } });
  expect(on).toEqual({ firewall: true, open: ["22"] });
  expect(toSetCommand(before, on)).toBe("vfctl set labo firewall=on open=22");
  const guarded = draftOf({
    ...vm,
    settings: { ...vm.settings, firewall: true, open: ["22"] },
  } as InstanceDetail);
  const off = { ...guarded, settings: { ...guarded.settings, firewall: "off" } };
  expect(toChange(guarded, off)).toEqual({ firewall: null, open: null });
});

test("knows an IPv6 address", () => {
  const mistake = (type: "vm" | "ctr", settings: object) =>
    mistakeIn("ip6", { ...newDraft(type), settings } as Parameters<typeof mistakeIn>[1]);
  expect(mistake("vm", { ip6: "2001:db8::9/64" })).toBeUndefined();
  expect(mistake("vm", { ip6: "2001:db8::9" })).toBe("format");
  expect(mistake("vm", { ip6: "10.0.0.9/24" })).toBe("format");
  expect(mistake("ctr", { ip6: "fd00::9" })).toBeUndefined();
});

test("writes a command that reads back the same", () => {
  const words = ["sh", "-c", "echo 'hi' \"you\"; ls", ""];
  expect(splitWords(words.map(quote).join(" "))).toEqual(words);
});

test("writes both halves of the limits of the logs", () => {
  const web = { name: "web", type: "ctr", group: "default" } as InstanceDetail;
  const before = draftOf({ ...web, settings: { image: "nginx", log_size: 20 * MiB, log_files: 5 } });
  const with_ = (settings: object) => {
    const after = { ...before, settings: { ...before.settings, ...settings } };
    return toSetCommand(before, toChange(before, after));
  };
  expect(with_({ log_size: "30 Mo" })).toBe("vfctl set web logs=30Mx5");
  expect(with_({ log_files: "4" })).toBe("vfctl set web logs=20Mx4");
});

test("leaves out what is usual", () => {
  expect(toRequest({ ...newDraft("vm"), name: "x" })).not.toHaveProperty("autostart");
});

test("names every setting in both languages", () => {
  for (const key of settingKeys)
    for (const t of [fr, en]) expect(t.config.fields[key]?.label, key).toBeTruthy();
});

test("offers more memory", () => {
  expect(nextStop("ctr", 256 * MiB)).toBe(512 * MiB);
  expect(nextStop("ctr", 300 * MiB)).toBeGreaterThan(300 * MiB);
});

test("translates what drifted", () => {
  expect(driftText("missing from docker", fr, "fr")).toBe("Le moteur ne la connaît plus");
  expect(driftText("renamed to other, stopped instead of running", fr, "fr")).toBe(
    "Renommée en other, arrêtée au lieu de en marche",
  );
  expect(driftText("vcpu is 1.5 instead of 2", en, "en")).toMatch(/: 1.5 instead of 2$/);
  expect(driftText("2 variables differ, image is nginx:2 instead of nginx:1", fr, "fr")).toBe(
    "2 variables différentes, Image : nginx:2 au lieu de nginx:1",
  );
  expect(
    driftText("volumes is /etc:/host:ro,a:/b instead of none, network is lan instead of default", fr, "fr"),
  ).toBe("Volumes : /etc:/host:ro,a:/b au lieu de aucun, Réseau : lan au lieu de par défaut");
  expect(driftText("restart is no instead of always", en, "en")).toContain(
    en.detail.restartPolicy.always as string,
  );
  expect(settingText("ports", [{ host: 80, container: 8080 }], fr, "fr")).toBe("80 → 8080");
  expect(settingText("ports", [{ host_ip: "::1", host: 53, container: 53, protocol: "udp" }], fr, "fr")).toBe(
    "[::1]:53 → 53/udp",
  );
  expect(settingText("volumes", [{ source: "/etc", target: "/host", read_only: true }], fr, "fr")).toBe(
    "/etc → /host (lecture seule)",
  );
});

test("a variable goes from a value to a secret of the group, and back", () => {
  const ctr = { name: "web", type: "ctr", group: "default" } as InstanceDetail;
  const settings = { image: "nginx", env: { TZ: "UTC", KEY: "a" }, env_secrets: { DB: "db-password" } };
  const before = draftOf({ ...ctr, settings });
  expect(toChange(before, before)).toEqual({});
  const set = (...env: { name: string; value: string; shared?: string }[]) => {
    const change = toChange(before, { ...before, env: env.map((e, id) => ({ id, ...e })) });
    return [change, toSetCommand(before, change)];
  };
  const [tz, key] = [
    { name: "TZ", value: "UTC" },
    { name: "KEY", value: "a" },
  ];
  const db = { name: "DB", value: "", shared: "db-password" };
  expect(set(tz, db, { name: "KEY", value: "", shared: "api-key" })).toEqual([
    { env: { KEY: null }, env_secrets: { KEY: "api-key" } },
    "vfctl set web env-secret.KEY=api-key",
  ]);
  expect(set(tz, key, { name: "DB", value: "typed" })).toEqual([
    { env: { DB: "typed" }, env_secrets: null },
    "vfctl set web env-file=ENV_FILE",
  ]);
  expect(set(tz, key)).toEqual([{ env_secrets: null }, "vfctl set web env-secret.DB-="]);
});

test("a secret goes from a variable to a file, and back", () => {
  const web = { name: "web", type: "ctr", group: "default" } as InstanceDetail;
  const inVariable = draftOf({ ...web, settings: { image: "nginx", env_secrets: { DB: "db" } } });
  const [row] = inVariable.env;
  if (!row) throw new Error("no row");
  const moved = { ...row, ...putInFile(row, true) };
  expect(moved.file).toBe("/run/secrets/db");
  expect({ ...moved, ...putInFile(moved, false) }).toEqual({ ...row, file: undefined });
  expect(pickSecret(moved, "other")).toEqual({ shared: "other", file: "/run/secrets/other" });
  expect(pickSecret({ ...moved, file: "/etc/key" }, "other")).toEqual({ shared: "other" });
  expect(pickSecret(moved)).toEqual({ shared: undefined, file: undefined });

  const inFile = draftOf({ ...web, settings: { image: "nginx", file_secrets: { "/run/secrets/db": "db" } } });
  const change = toChange(inVariable, { ...inVariable, env: [moved] });
  expect(change).toEqual({ env_secrets: null, file_secrets: { "/run/secrets/db": "db" } });
  expect(toSetCommand(inVariable, change)).toBe(
    "vfctl set web env-secret.DB-= file-secret./run/secrets/db=db",
  );
  expect(toChange(inVariable, inFile)).toEqual(change);
  const back = inFile.env.map((e) => ({ ...e, ...putInFile(e, false) }));
  expect(back[0]?.name).toBe("DB");
  expect(toSetCommand(inFile, toChange(inFile, { ...inFile, env: back }))).toBe(
    "vfctl set web env-secret.DB=db file-secret./run/secrets/db-=",
  );
});
