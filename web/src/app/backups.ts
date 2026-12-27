import type { Backup, BackupSchedule, BackupScheduleChange, Instance, Weekday } from "@/api/client";
import type { Messages } from "@/i18n/i18n";

export const weekdays: readonly Weekday[] = [
  "monday",
  "tuesday",
  "wednesday",
  "thursday",
  "friday",
  "saturday",
  "sunday",
];

export const isGoing = (b: Backup) => b.status === "waiting" || b.status === "running";

/** Its data can come back. */
export const isGood = (b: Backup) => b.status === "succeeded" && !b.error;

export const subjectOf = (b: Backup, t: Messages) => (b.state ? t.backups.state : b.instance);

/** What can be saved alone: what runs inside another instance is saved with it. */
export const canBeSaved = (i: Instance) => i.ownership === "managed" && !i.parent && i.state !== "absent";

/** The end of an ID is enough for the command line. */
export const shortId = (id: string) => id.slice(-8);

const day = (d: Weekday) => d.slice(0, 3);

/** What the form of a schedule holds, as it is typed. */
export type ScheduleForm = {
  name: string;
  all: boolean;
  except: string[];
  groups: string[];
  instances: string[];
  state: boolean;
  destination: string;
  time: string;
  days: Weekday[];
  keep: string;
  keepDays: string;
  mode: "pause" | "stop" | "live";
  paused: boolean;
};

export const newSchedule = (destination: string): ScheduleForm => ({
  name: "",
  all: true,
  except: [],
  groups: [],
  instances: [],
  state: true,
  destination,
  time: "02:00",
  days: [...weekdays],
  keep: "14",
  keepDays: "",
  mode: "pause",
  paused: false,
});

export const formOf = (s: BackupSchedule): ScheduleForm => ({
  name: s.name,
  all: s.all,
  except: s.except,
  groups: s.groups,
  instances: s.instances,
  state: s.state,
  destination: s.destination,
  time: s.time,
  days: s.days.length ? s.days : [...weekdays],
  keep: s.keep ? String(s.keep) : "",
  keepDays: s.keep_days ? String(s.keep_days) : "",
  mode: s.mode ?? "pause",
  paused: s.paused,
});

const badCount = (text: string) => text !== "" && !(/^\d{1,5}$/.test(text) && +text >= 1 && +text <= 10_000);

/** What is wrong, by field. Same rules as internal/core/backups.go. */
export function checkSchedule(f: ScheduleForm, others: readonly string[], t: Messages) {
  const wrong: Partial<Record<"name" | "what" | "time" | "days" | "keep" | "keepDays", string>> = {};
  if (f.name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(f.name)) wrong.name = t.create.badName;
  else if (others.includes(f.name)) wrong.name = t.schedules.nameTaken;
  if (!f.all && !f.state && !f.groups.length && !f.instances.length) wrong.what = t.schedules.nothing;
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(f.time)) wrong.time = t.schedules.badTime;
  if (!f.days.length) wrong.days = t.schedules.noDay;
  if (badCount(f.keep)) wrong.keep = t.schedules.badKeep;
  if (badCount(f.keepDays)) wrong.keepDays = t.schedules.badKeep;
  return wrong;
}

export const toChange = (f: ScheduleForm): BackupScheduleChange => ({
  destination: f.destination,
  time: f.time,
  days: f.days.length === weekdays.length ? [] : weekdays.filter((d) => f.days.includes(d)),
  state: f.state,
  keep: +f.keep,
  keep_days: +f.keepDays,
  mode: f.mode,
  paused: f.paused,
  ...(f.all ? { all: true, except: f.except } : { groups: f.groups, instances: f.instances }),
});

export function scheduleCommand(f: ScheduleForm) {
  const c = toChange(f);
  const what = f.all ? ["all"] : [...f.instances, ...f.groups.map((g) => `group:${g}`)];
  const keep = [f.keep, f.keepDays && `${f.keepDays}d`].filter(Boolean).join(",") || "all";
  return [
    `vfctl add schedule ${f.name || "…"}`,
    what.length && `for=${what.join(",")}`,
    c.except?.length && `except=${c.except.join(",")}`,
    f.state && "state=yes",
    `to=${f.destination}`,
    `at=${f.time}`,
    c.days?.length && `days=${c.days.map(day).join(",")}`,
    `keep=${keep}`,
    f.mode !== "pause" && `mode=${f.mode}`,
    f.paused && "paused=yes",
  ]
    .filter(Boolean)
    .join(" ");
}
