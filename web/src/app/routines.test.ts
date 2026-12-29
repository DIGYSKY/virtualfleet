import { expect, test } from "vitest";
import type { Routine } from "@/api/client";
import { en } from "@/i18n/en";
import { fr } from "@/i18n/fr";
import {
  causeOf,
  checkRoutine,
  formOf,
  inputsIn,
  newRoutine,
  repeats,
  routineCommand,
  timesOf,
  toChange,
} from "./routines";

const text = `#!/bin/sh
# Cleans up
# vf-input DAYS=30: how many days to keep
# vf-input URL=http://a:80
# vf-secret TOKEN: opens the account

#  vf-input SITE: the site
# vf-input 2BAD: refused by the server
echo
# vf-input LATE: too late`;

test("reads what a script asks for, as the server does", () => {
  expect(inputsIn(text)).toEqual([
    { name: "DAYS", required: false, secret: false, default: "30", description: "how many days to keep" },
    { name: "URL", required: false, secret: false, default: "http://a:80" },
    { name: "TOKEN", required: true, secret: true, description: "opens the account" },
    { name: "SITE", required: true, secret: false, description: "the site" },
  ]);
  expect(inputsIn("echo\n# vf-input A: b")).toEqual([]);
});

test("a new routine runs alone every night, without any right", () => {
  const f = { ...newRoutine(), name: "menage", text: "echo" };
  expect(checkRoutine(f, [], [], fr)).toEqual({});
  expect(toChange(f)).toEqual({
    text: "echo",
    values: {},
    schedule: { time: "03:00", days: [] },
    events: [],
    about: [],
    alerts: [],
    timeout: 60,
    paused: false,
  });
  expect(routineCommand(f)).toBe("vfctl add routine menage file=… at=03:00");
});

test("a routine says what is wrong", () => {
  const f = { ...newRoutine(), text, place: "instance" as const, time: "", days: [], timeout: "0" };
  expect(Object.keys(checkRoutine(f, [], [], fr)).sort()).toEqual([
    "days",
    "instance",
    "name",
    "time",
    "timeout",
    "value.SITE",
    "value.TOKEN",
  ]);
  const known = { ...newRoutine(), name: "menage", text: "" };
  expect(checkRoutine(known, ["menage"], [], fr)).toEqual({
    name: fr.routines.nameTaken,
    text: fr.routines.noText,
  });
});

test("a secret that the server has may stay empty, and the command never shows one", () => {
  const f = { ...newRoutine(), name: "menage", text, values: { SITE: "a b", OLD: "x" } };
  expect(checkRoutine(f, [], ["TOKEN"], fr)).toEqual({});
  expect(toChange(f).values).toEqual({ DAYS: "", URL: "", SITE: "a b" });
  const typed = { ...f, values: { ...f.values, TOKEN: "hunter2" } };
  expect(toChange(typed).values).toMatchObject({ TOKEN: "hunter2" });
  expect(routineCommand(typed)).toContain("'value.SITE=a b' value-file.TOKEN=TOKEN_FILE");
  expect(routineCommand(typed)).not.toContain("hunter2");
});

test("only what goes together is asked for", () => {
  const f = {
    ...newRoutine(),
    name: "menage",
    text: "echo",
    image: "alpine:3",
    role: "operator" as const,
    only: "web",
    alerts: ["stopped" as const],
  };
  expect(toChange(f)).toMatchObject({ image: "alpine:3", role: "operator", about: [], alerts: [] });
  expect(toChange({ ...f, events: ["backup_failed"] })).toMatchObject({ about: ["web"], alerts: [] });
  const inside = toChange({ ...f, place: "instance", instance: "web", fixed: false });
  expect(inside.instance).toBe("web");
  for (const key of ["image", "role", "schedule"]) expect(inside).not.toHaveProperty(key);
});

test("what a routine had comes back in its form", () => {
  const r: Routine = {
    name: "menage",
    description: "Range tout",
    text: "echo",
    values: {},
    inputs: [],
    image: "alpine:3",
    role: "viewer",
    schedule: { time: "02:00", every: 360, days: ["sunday", "monday"] },
    events: ["alert_opened"],
    about: ["web", "shop"],
    alerts: ["stopped", "health"],
    timeout: 90,
    paused: true,
  };
  expect(toChange(formOf(r))).toEqual({
    text: "echo",
    values: {},
    description: "Range tout",
    image: "alpine:3",
    role: "viewer",
    schedule: { time: "02:00", every: 360, days: ["monday", "sunday"] },
    events: ["alert_opened"],
    about: ["web", "shop"],
    alerts: ["stopped", "health"],
    timeout: 90,
    paused: true,
  });
  expect(routineCommand(formOf(r))).toBe(
    "vfctl add routine menage file=… 'about=Range tout' image=alpine:3 role=viewer at=02:00 every=6h days=mon,sun " +
      "on=alert-opened only=web,shop alerts=stopped,health timeout=90m paused=yes",
  );
});

test("tells when a routine starts, and why it did", () => {
  expect(timesOf({}, fr)).toBe("");
  expect(timesOf({ schedule: { time: "03:00", days: [] } }, fr)).toBe("Tous les jours à 03:00");
  expect(timesOf({ schedule: { time: "03:00", days: ["saturday"] } }, fr)).toBe("À 03:00 (sam)");
  expect(timesOf({ schedule: { time: "00:00", every: 60 } }, fr)).toBe("Toutes les heures");
  expect(timesOf({ schedule: { time: "00:00", every: 60 } }, en)).toBe("Every hour");
  expect(timesOf({ schedule: { time: "08:00", every: 15 } }, en)).toBe("Every 15 minutes, from 08:00");
  expect(repeats(45, fr).map((o) => o.value)).toContain("45");
  const e = { number: 1, status: "succeeded" as const, created_at: "" };
  expect(causeOf({ ...e, cause: "demand", by: "lea" }, fr)).toBe("À la demande de lea");
  expect(causeOf({ ...e, cause: "event", event: "backup_failed", about: "web" }, fr)).toBe(
    "Une sauvegarde échoue : web",
  );
});
