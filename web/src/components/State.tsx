import clsx from "clsx";
import type { ReactNode } from "react";
import { useI18n } from "@/i18n/i18n";

/** The states of the API (`InstanceState` in api/openapi.yaml). */
export type InstanceState =
  "creating" | "running" | "paused" | "restarting" | "stopping" | "stopped" | "failed" | "absent" | "unknown";

const circle = "M6 1a5 5 0 1 0 .01 0z";
const square = "M2 2h8v8H2z";
const triangle = "M6 1.2l5 9.3H1z";
const diamond = "M6 .8L11.2 6 6 11.2.8 6z";
const bars = "M2.5 2h2v8h-2zM7.5 2h2v8h-2z";

/** What its health check says, for an instance that has one. */
export type InstanceHealth = "starting" | "healthy" | "unhealthy";

type Look = { color: string; shape: string; filled?: boolean };

// The shape tells the state on its own, colour only helps.
const looks: Record<InstanceState | "attention" | "unhealthy", Look> = {
  running: { color: "text-success", shape: circle, filled: true },
  creating: { color: "text-warning", shape: circle },
  restarting: { color: "text-warning", shape: circle },
  stopping: { color: "text-warning", shape: circle },
  paused: { color: "text-muted", shape: bars, filled: true },
  stopped: { color: "text-muted", shape: square },
  failed: { color: "text-danger", shape: triangle, filled: true },
  absent: { color: "text-danger", shape: triangle },
  attention: { color: "text-warning", shape: triangle, filled: true },
  unhealthy: { color: "text-warning", shape: diamond, filled: true },
  unknown: { color: "text-muted", shape: diamond },
};

/** An instance that runs but fails its health check does not look like one that is fine. */
export const shownState = (state: InstanceState, health?: InstanceHealth) =>
  state === "running" && health === "unhealthy" ? "unhealthy" : state;

function Shape({ look, label }: { look: Look; label?: string }) {
  return (
    <svg
      width="12"
      height="12"
      viewBox="0 0 12 12"
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      className={clsx("flex-none", look.color)}
    >
      <path
        d={look.shape}
        fill={look.filled ? "currentColor" : "none"}
        stroke="currentColor"
        strokeWidth="1.8"
      />
    </svg>
  );
}

/** Only the shape, where the name of the state has no room. It is still read. */
export function StateIcon({ state, health }: { state: InstanceState; health?: InstanceHealth }) {
  const { t } = useI18n();
  const shown = shownState(state, health);
  return <Shape look={looks[shown]} label={t.state[shown]} />;
}

const taskLooks = {
  pending: looks.unknown,
  running: looks.creating,
  succeeded: looks.running,
  failed: looks.failed,
};

/** How a task goes, by its shape. It is still read. */
export function TaskIcon({ status }: { status: keyof typeof taskLooks }) {
  const { t } = useI18n();
  return <Shape look={taskLooks[status]} label={t.tasks[status]} />;
}

/** Beside a text that says it: something failed, or needs care. */
export const ToneIcon = ({ tone }: { tone: "danger" | "warning" }) => (
  <Shape look={tone === "danger" ? looks.failed : looks.unhealthy} />
);

export type StateBadgeProps =
  | { state: InstanceState; health?: InstanceHealth; children?: ReactNode }
  /** Works, but not as it should: the text says why. */
  | { state: "attention"; health?: undefined; children: ReactNode };

export function StateBadge({ state, health, children }: StateBadgeProps) {
  const { t } = useI18n();
  const shown = state === "attention" ? state : shownState(state, health);
  const look = looks[shown];
  return (
    <span className={clsx("inline-flex items-baseline gap-2 font-medium *:[svg]:translate-y-px", look.color)}>
      <Shape look={look} />
      {children ?? (shown !== "attention" && t.state[shown])}
    </span>
  );
}

export type Tone = "neutral" | "info" | "warning" | "danger";

const tags: Record<Tone, string> = {
  neutral: "bg-track text-ink",
  info: "bg-accent-soft text-accent",
  warning: "bg-warning-soft text-warning",
  danger: "bg-danger-soft text-danger",
};

/** A short fact next to a name: external, drift, version. */
export function Tag({ tone = "neutral", children }: { tone?: Tone; children: ReactNode }) {
  return (
    <span className={clsx("inline-flex whitespace-nowrap rounded-sm px-1.75 py-px text-xs", tags[tone])}>
      {children}
    </span>
  );
}
