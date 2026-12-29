import type {
  AlertKind,
  Execution,
  Instance,
  Routine,
  RoutineChange,
  RoutineEvent,
  ScriptInput,
  Weekday,
} from "@/api/client";
import type { InstanceState } from "@/components/State";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { weekdays } from "./backups";

export const routineHref = (name: string) => `/routines/${encodeURIComponent(name)}`;

export const routineEvents: readonly RoutineEvent[] = [
  "alert_opened",
  "alert_ended",
  "deployment_succeeded",
  "deployment_failed",
  "backup_succeeded",
  "backup_failed",
];

/** Minutes between two times, 0 for once a day. */
const usualRepeats = [0, 5, 15, 30, 60, 120, 180, 360, 720];

export const executionLooks: Record<Execution["status"], InstanceState> = {
  waiting: "paused",
  running: "creating",
  succeeded: "running",
  failed: "failed",
  canceled: "stopped",
  missed: "stopped",
  skipped: "stopped",
};

export const isGoing = (e?: Execution) => e?.status === "waiting" || e?.status === "running";

/** Whether the script has started: without that, there is no log. */
export const hasLog = (e: Execution) => !!e.started_at;

export const aboutAlerts = (events: readonly RoutineEvent[]) =>
  events.includes("alert_opened") || events.includes("alert_ended");

/** What may run a script. The server knows which VMs were made for it. */
export const canRun = (i: Instance) => i.ownership === "managed" && !i.parent && i.state !== "absent";

const span = (minutes: number, t: Messages) =>
  minutes % 60 ? t.routines.minutes(minutes) : t.routines.hours(minutes / 60);

export const repeats = (current: number, t: Messages) =>
  [...new Set([...usualRepeats, current])]
    .sort((a, b) => a - b)
    .map((n) => ({ value: String(n), label: n ? t.routines.each(span(n, t)) : t.routines.once }));

/** When the clock starts it, in words. */
export function timesOf(r: Pick<Routine, "schedule">, t: Messages) {
  const at = r.schedule;
  if (!at) return "";
  const days = weekdays.filter((d) => at.days?.includes(d));
  const chosen = days.length > 0 && days.length < weekdays.length;
  const when = at.every
    ? t.routines.everyFrom(span(at.every, t), at.time)
    : chosen
      ? t.routines.at(at.time)
      : t.routines.dailyAt(at.time);
  if (!chosen) return when;
  return t.routines.daysAt(days.map((d) => t.schedules.day[d].slice(0, 3).toLowerCase()).join(", "), when);
}

export function causeOf(e: Execution, t: Messages) {
  if (e.cause === "schedule") return t.routines.onSchedule;
  if (e.cause === "demand") return e.by ? t.routines.byWho(e.by) : t.routines.onDemand;
  return e.event ? t.routines.onEvent(t.routines.events[e.event], e.about ?? "") : "";
}

/** Why it ended so, when there is something to say. */
export function reasonOf(e: Execution, t: Messages) {
  if (e.error) return e.error;
  if (e.status === "missed") return t.routines.missed;
  return e.status === "skipped" ? t.routines.skipped : "";
}

/** What a script asks for in the comments at its top. Same rules as internal/recipe/inputs.go. */
export function inputsIn(text: string): ScriptInput[] {
  const out: ScriptInput[] = [];
  for (const line of text.split("\n").map((l) => l.trim())) {
    if (!line) continue;
    if (!line.startsWith("#")) break;
    const [, marker, rest] =
      line
        .slice(1)
        .trim()
        .match(/^vf-(input|secret) (.*)$/) ?? [];
    if (!marker || rest === undefined) continue;
    const colon = `${rest} `.indexOf(": ");
    const asked = (colon < 0 ? rest : rest.slice(0, colon)).trim();
    const equal = asked.indexOf("=");
    const name = equal < 0 ? asked : asked.slice(0, equal);
    // The server says what is wrong with the others.
    if (!/^[A-Za-z_][A-Za-z0-9_]{0,99}$/.test(name) || out.some((i) => i.name === name)) continue;
    const about = colon < 0 ? "" : rest.slice(colon + 1).trim();
    const usual = equal < 0 ? "" : asked.slice(equal + 1);
    out.push({
      name,
      required: equal < 0,
      secret: marker === "secret",
      ...(about && { description: about }),
      ...(usual && { default: usual }),
    });
  }
  return out;
}

/** What the form of a routine holds, as it is typed. */
export type RoutineForm = {
  name: string;
  about: string;
  text: string;
  values: Record<string, string>;
  place: "own" | "instance";
  instance: string;
  image: string;
  role: "none" | "viewer" | "operator";
  fixed: boolean;
  time: string;
  every: string;
  days: Weekday[];
  events: RoutineEvent[];
  only: string;
  alerts: AlertKind[];
  timeout: string;
  paused: boolean;
};

export const newRoutine = (): RoutineForm => ({
  name: "",
  about: "",
  text: "",
  values: {},
  place: "own",
  instance: "",
  image: "",
  role: "none",
  fixed: true,
  time: "03:00",
  every: "0",
  days: [...weekdays],
  events: [],
  only: "",
  alerts: [],
  timeout: "60",
  paused: false,
});

export const formOf = (r: Routine): RoutineForm => ({
  name: r.name,
  about: r.description ?? "",
  text: r.text ?? "",
  values: r.values ?? {},
  place: r.instance || r.gone ? "instance" : "own",
  instance: r.instance ?? "",
  image: r.image ?? "",
  role: r.role ?? "none",
  fixed: !!r.schedule,
  time: r.schedule?.time ?? "03:00",
  every: String(r.schedule?.every ?? 0),
  days: r.schedule?.days?.length ? r.schedule.days : [...weekdays],
  events: r.events,
  only: r.about.join(", "),
  alerts: r.alerts,
  timeout: String(r.timeout),
  paused: r.paused,
});

const namesIn = (text: string) => text.split(/[\s,]+/).filter(Boolean);

/** The secrets that the server already has: they may stay empty. */
export const secretsOf = (r?: Routine) => (r?.inputs ?? []).filter((i) => i.secret).map((i) => i.name);

/** What is wrong, by field. Same rules as internal/core/routines.go. */
export function checkRoutine(
  f: RoutineForm,
  others: readonly string[],
  known: readonly string[],
  t: Messages,
): Record<string, string> {
  const wrong: Record<string, string> = {};
  if (f.name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(f.name)) wrong.name = t.create.badName;
  else if (others.includes(f.name)) wrong.name = t.routines.nameTaken;
  if (!f.text.trim()) wrong.text = t.routines.noText;
  for (const i of inputsIn(f.text))
    if (i.required && !f.values[i.name] && !(i.secret && known.includes(i.name)))
      wrong[`value.${i.name}`] = t.library.noValue;
  if (f.place === "instance" && !f.instance) wrong.instance = t.routines.noInstance;
  if (f.fixed && !/^([01]\d|2[0-3]):[0-5]\d$/.test(f.time)) wrong.time = t.schedules.badTime;
  if (f.fixed && !f.days.length) wrong.days = t.schedules.noDay;
  if (!/^\d+$/.test(f.timeout) || +f.timeout < 1 || +f.timeout > 1440) wrong.timeout = t.routines.badTimeout;
  return wrong;
}

export function toChange(f: RoutineForm): RoutineChange {
  const values = Object.fromEntries(
    inputsIn(f.text).flatMap((i) => {
      const value = f.values[i.name] ?? "";
      return value || !i.secret ? [[i.name, value]] : []; // the server keeps a secret that is absent
    }),
  );
  const own = f.place === "own";
  return {
    text: f.text,
    values,
    ...(f.about.trim() && { description: f.about.trim() }),
    ...(!own && { instance: f.instance }),
    ...(own && f.image.trim() && { image: f.image.trim() }),
    ...(own && f.role !== "none" && { role: f.role }),
    ...(f.fixed && {
      schedule: {
        time: f.time,
        ...(+f.every && { every: +f.every }),
        days: f.days.length === weekdays.length ? [] : weekdays.filter((d) => f.days.includes(d)),
      },
    }),
    events: f.events,
    about: f.events.length ? namesIn(f.only) : [],
    alerts: aboutAlerts(f.events) ? f.alerts : [],
    timeout: +f.timeout,
    paused: f.paused,
  };
}

const short = (minutes: number) => (minutes % 60 ? `${minutes}m` : `${minutes / 60}h`);

export function routineCommand(f: RoutineForm) {
  const c = toChange(f);
  const secrets = inputsIn(f.text).filter((i) => i.secret && f.values[i.name]);
  return [
    `vfctl add routine ${f.name || "…"} file=…`,
    c.description && quote(`about=${c.description}`),
    c.instance && `in=${c.instance}`,
    c.image && quote(`image=${c.image}`),
    c.role && `role=${c.role}`,
    c.schedule && `at=${c.schedule.time}`,
    c.schedule?.every && `every=${short(c.schedule.every)}`,
    c.schedule?.days?.length && `days=${c.schedule.days.map((d) => d.slice(0, 3)).join(",")}`,
    c.events?.length && `on=${c.events.map((e) => e.replaceAll("_", "-")).join(",")}`,
    c.about?.length && quote(`only=${c.about.join(",")}`),
    c.alerts?.length && `alerts=${c.alerts.join(",")}`,
    c.timeout && c.timeout !== 60 && `timeout=${short(c.timeout)}`,
    c.paused && "paused=yes",
    ...Object.entries(c.values ?? {})
      .filter(([name, value]) => value && !secrets.some((s) => s.name === name))
      .map(([name, value]) => quote(`value.${name}=${value}`)),
    ...secrets.map((s) => `value-file.${s.name}=${s.name}_FILE`),
  ]
    .filter(Boolean)
    .join(" ");
}
