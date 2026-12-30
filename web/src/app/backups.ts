import type {
  Backup,
  BackupDestination,
  BackupDestinationCreate,
  BackupSchedule,
  BackupScheduleChange,
  Instance,
  Weekday,
} from "@/api/client";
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

/** The kinds of database that VirtualFleet knows how to load again. */
export const loadable = (b: Backup) => (b.export && !b.export.error ? b.export.database : undefined);

/** Whether an instance may hold this kind of database. The server has the last word. */
export const holds = (i: Instance, database: string) =>
  i.type === "ctr" &&
  i.ownership === "managed" &&
  (database === "postgresql" ? /postg/i : /maria|mysql/i).test(i.image ?? "");

/** Whether its files can be reached one by one. */
export const browsable = (b: Backup) => b.type === "ctr" && !b.state && b.status === "succeeded";

/** Its data can come back. */
export const isGood = (b: Backup) => b.status === "succeeded" && !b.error;

export const subjectOf = (b: Backup, t: Messages) => (b.state ? t.backups.state : b.instance);

/** What can be saved alone: what runs inside another instance is saved with it. */
export const canBeSaved = (i: Instance) => i.ownership === "managed" && !i.parent && i.state !== "absent";

/** The browser follows it itself: the file may be larger than the memory. The server names it. */
export function download(address: string) {
  const link = document.createElement("a");
  link.href = address;
  link.download = "";
  link.click();
}

/** The end of an ID is enough for the command line. */
export const shortId = (id: string) => id.slice(-8);

/** What the form of a destination holds, as it is typed. */
export type DestinationForm = {
  kind: "directory" | "s3";
  /** Its keys are known, and may stay. */
  kept: boolean;
  name: string;
  path: string;
  endpoint: string;
  bucket: string;
  prefix: string;
  region: string;
  accessKey: string;
  secretKey: string;
  limit: string;
};

export const destinationForm = (d?: BackupDestination): DestinationForm => ({
  kind: d?.s3 ? "s3" : "directory",
  kept: !!d?.s3,
  name: d?.name ?? "",
  path: "",
  endpoint: d?.s3?.endpoint ?? "",
  bucket: d?.s3?.bucket ?? "",
  prefix: d?.s3?.prefix ?? "",
  region: d?.s3?.region ?? "",
  accessKey: "",
  secretKey: "",
  limit: d?.s3?.upload_limit ? String(d.s3.upload_limit) : "",
});

/** What is wrong, by field. The server checks the rest, then tries the storage. */
export function checkDestination(f: DestinationForm, others: readonly string[] | undefined, t: Messages) {
  const wrong: Partial<Record<keyof DestinationForm, string>> = {};
  if (others) {
    if (f.name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(f.name)) wrong.name = t.create.badName;
    else if (others.includes(f.name)) wrong.name = t.destinations.nameTaken;
  }
  if (f.kind === "directory") {
    if (!/^(\/[^/]+)+$/.test(f.path)) wrong.path = t.destinations.badPath;
    return wrong;
  }
  if (!/^(https?:\/\/)?[^/\s]+\/?$/i.test(f.endpoint)) wrong.endpoint = t.destinations.badEndpoint;
  if (!f.bucket) wrong.bucket = t.destinations.noBucket;
  const kept = f.kept && !f.accessKey && !f.secretKey;
  if (!kept && !f.accessKey) wrong.accessKey = t.destinations.noKey;
  if (!kept && !f.secretKey) wrong.secretKey = t.destinations.noKey;
  if (f.limit && !(/^\d{1,6}$/.test(f.limit) && +f.limit <= 100_000)) wrong.limit = t.destinations.badLimit;
  return wrong;
}

export const toPlace = (f: DestinationForm): BackupDestinationCreate =>
  f.kind === "directory"
    ? { path: f.path }
    : {
        s3: {
          endpoint: f.endpoint,
          bucket: f.bucket,
          ...(f.prefix && { prefix: f.prefix }),
          ...(f.region && { region: f.region }),
          ...(f.accessKey && { access_key: f.accessKey, secret_key: f.secretKey }),
          ...(+f.limit && { upload_limit: +f.limit }),
        },
      };

/** The keys go in a file, not in the history of a shell. */
export function destinationCommand(f: DestinationForm) {
  const start = `vfctl add destination ${f.name || "…"}`;
  if (f.kind === "directory") return `${start} path=${f.path || "…"}`;
  return [
    start,
    `endpoint=${f.endpoint || "…"}`,
    `bucket=${f.bucket || "…"}`,
    f.prefix && `prefix=${f.prefix}`,
    f.region && `region=${f.region}`,
    !(f.kept && !f.accessKey) && "keys-file=s3.keys",
    f.limit && `limit=${f.limit}`,
  ]
    .filter(Boolean)
    .join(" ");
}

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
  /** Empty without a second destination. */
  copyTo: string;
  time: string;
  days: Weekday[];
  keep: string;
  keepDays: string;
  mode: "pause" | "stop" | "live";
  paused: boolean;
  trial: boolean;
};

export const newSchedule = (destination: string): ScheduleForm => ({
  name: "",
  all: true,
  except: [],
  groups: [],
  instances: [],
  state: true,
  destination,
  copyTo: "",
  time: "02:00",
  days: [...weekdays],
  keep: "14",
  keepDays: "",
  mode: "pause",
  paused: false,
  trial: false,
});

export const formOf = (s: BackupSchedule): ScheduleForm => ({
  name: s.name,
  all: s.all,
  except: s.except,
  groups: s.groups,
  instances: s.instances,
  state: s.state,
  destination: s.destination,
  copyTo: s.copy_to ?? "",
  time: s.time,
  days: s.days.length ? s.days : [...weekdays],
  keep: s.keep ? String(s.keep) : "",
  keepDays: s.keep_days ? String(s.keep_days) : "",
  mode: s.mode ?? "pause",
  paused: s.paused,
  trial: s.trial,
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
  ...(f.copyTo && f.copyTo !== f.destination && { copy_to: f.copyTo }),
  time: f.time,
  days: f.days.length === weekdays.length ? [] : weekdays.filter((d) => f.days.includes(d)),
  state: f.state,
  keep: +f.keep,
  keep_days: +f.keepDays,
  mode: f.mode,
  paused: f.paused,
  trial: f.trial,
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
    `to=${[c.destination, c.copy_to].filter(Boolean).join(",")}`,
    `at=${f.time}`,
    c.days?.length && `days=${c.days.map(day).join(",")}`,
    `keep=${keep}`,
    f.mode !== "pause" && `mode=${f.mode}`,
    f.trial && "trial=yes",
    f.paused && "paused=yes",
  ]
    .filter(Boolean)
    .join(" ");
}
