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

type Look = { color: string; shape: string; filled?: boolean };

// The shape tells the state on its own, colour only helps.
const looks: Record<InstanceState | "attention", Look> = {
  running: { color: "text-success", shape: circle, filled: true },
  creating: { color: "text-warning", shape: circle },
  restarting: { color: "text-warning", shape: circle },
  stopping: { color: "text-warning", shape: circle },
  paused: { color: "text-muted", shape: bars, filled: true },
  stopped: { color: "text-muted", shape: square },
  failed: { color: "text-danger", shape: triangle, filled: true },
  absent: { color: "text-danger", shape: triangle },
  attention: { color: "text-warning", shape: triangle, filled: true },
  unknown: { color: "text-muted", shape: diamond },
};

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
export function StateIcon({ state }: { state: InstanceState }) {
  const { t } = useI18n();
  return <Shape look={looks[state]} label={t.state[state]} />;
}

export type StateBadgeProps =
  | { state: InstanceState; children?: ReactNode }
  /** Works, but not as it should: the text says why. */
  | { state: "attention"; children: ReactNode };

export function StateBadge({ state, children }: StateBadgeProps) {
  const { t } = useI18n();
  const look = looks[state];
  return (
    <span className={clsx("inline-flex items-baseline gap-2 font-medium *:[svg]:translate-y-px", look.color)}>
      <Shape look={look} />
      {children ?? (state !== "attention" && t.state[state])}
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
