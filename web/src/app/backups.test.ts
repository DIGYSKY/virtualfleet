import { expect, test } from "vitest";
import type { BackupSchedule } from "@/api/client";
import { fr } from "@/i18n/fr";
import { checkSchedule, formOf, newSchedule, scheduleCommand, toChange } from "./backups";

test("a new schedule saves everything, every night", () => {
  const f = { ...newSchedule("nas"), name: "nuit" };
  expect(checkSchedule(f, [], fr)).toEqual({});
  expect(toChange(f)).toEqual({
    destination: "nas",
    time: "02:00",
    days: [],
    state: true,
    keep: 14,
    keep_days: 0,
    mode: "pause",
    paused: false,
    trial: false,
    all: true,
    except: [],
  });
  expect(scheduleCommand(f)).toBe("vfctl add schedule nuit for=all state=yes to=nas at=02:00 keep=14");
});

test("a schedule says what is wrong", () => {
  const f = { ...newSchedule("nas"), all: false, state: false, time: "", days: [], keep: "0", keepDays: "x" };
  expect(Object.keys(checkSchedule(f, [], fr)).sort()).toEqual([
    "days",
    "keep",
    "keepDays",
    "name",
    "time",
    "what",
  ]);
  expect(checkSchedule({ ...newSchedule("nas"), name: "nuit" }, ["nuit"], fr).name).toBe(
    fr.schedules.nameTaken,
  );
});

test("what a schedule had comes back in its form", () => {
  const s: BackupSchedule = {
    name: "nuit",
    destination: "nas",
    all: false,
    except: [],
    groups: ["maison"],
    instances: ["web"],
    state: false,
    time: "03:30",
    days: ["sunday", "monday"],
    keep: 7,
    keep_days: 30,
    mode: "stop",
    paused: true,
    trial: true,
  };
  const f = formOf(s);
  expect(toChange(f)).toMatchObject({ groups: ["maison"], days: ["monday", "sunday"], keep_days: 30 });
  expect(scheduleCommand(f)).toBe(
    "vfctl add schedule nuit for=web,group:maison to=nas at=03:30 days=mon,sun keep=7,30d mode=stop trial=yes paused=yes",
  );
});
