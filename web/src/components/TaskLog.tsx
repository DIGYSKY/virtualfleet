import clsx from "clsx";
import { useId, useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { Button } from "./Button";
import { Skeleton } from "./Notice";
import { SegmentedControl } from "./SegmentedControl";
import { TaskIcon } from "./State";
import { type Column, Table } from "./Table";

export type TaskStatus = "pending" | "running" | "succeeded" | "failed";

export type Task = {
  id: string;
  start: string;
  duration: string;
  target: string;
  action: string;
  by?: string;
  status: TaskStatus;
  /** The reason, for a failure. */
  detail?: string;
};

const colors: Record<TaskStatus, string> = {
  pending: "text-muted",
  running: "text-warning",
  succeeded: "text-success",
  failed: "text-danger",
};

type Show = "all" | "running" | "failed";

/** On one line at the bottom of every page: the last thing asked, and what failed. The rest is one click away. */
export function TaskLog({
  tasks: known,
  failed,
  defaultOpen = false,
  onOpenChange,
}: {
  /** Absent until they are known. The most recent comes first. */
  tasks: readonly Task[] | undefined;
  /** They could not be read. */
  failed?: boolean;
  defaultOpen?: boolean;
  onOpenChange?: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const id = useId();
  const [open, setOpen] = useState(defaultOpen);
  const [show, setShow] = useState<Show>("all");
  const tasks = known ?? [];
  const toggle = (next: boolean) => {
    setOpen(next);
    onOpenChange?.(next);
  };
  const running = tasks.filter((x) => x.status === "running" || x.status === "pending");
  const failures = tasks.filter((x) => x.status === "failed");
  const rows = show === "all" ? tasks : show === "running" ? running : failures;
  const last = tasks[0];

  const columns: Column<Task>[] = [
    { id: "start", header: t.tasks.start, width: "9%", cell: (x) => x.start },
    { id: "duration", header: t.tasks.duration, width: "10%", cell: (x) => x.duration },
    {
      id: "target",
      header: t.tasks.target,
      width: "19%",
      cell: (x) => <span className="font-mono text-xs">{x.target}</span>,
    },
    { id: "action", header: t.tasks.action, width: "21%", cell: (x) => x.action },
    ...(tasks.some((x) => x.by)
      ? [{ id: "by", header: t.tasks.by, width: "15%", cell: (x: Task) => x.by ?? "–" }]
      : []),
    {
      id: "result",
      header: t.tasks.result,
      cell: (x) => (
        <span className={clsx("font-semibold", colors[x.status])}>
          {t.tasks[x.status]}
          {x.detail && ` : ${x.detail}`}
        </span>
      ),
    },
  ];
  return (
    <section aria-labelledby={id} className="border-line border-t bg-surface text-sm">
      <div className="flex min-h-10 items-center gap-x-3 pr-2 pl-4">
        <h2 id={id} className="heading m-0 flex-none text-base">
          {t.tasks.title}
        </h2>
        {open && known ? (
          <SegmentedControl
            look="separate"
            size="sm"
            label={t.tasks.filters}
            value={show}
            onValueChange={setShow}
            segments={[
              { value: "all", label: t.tasks.all },
              { value: "running", label: t.tasks.running, count: running.length },
              { value: "failed", label: t.tasks.failures, count: failures.length },
            ]}
          />
        ) : (
          last && (
            <span className="flex min-w-0 items-center gap-2">
              <TaskIcon status={last.status} />
              <span className="flex-none max-sm:sr-only">{last.action}</span>
              <span className="truncate font-mono text-xs">{last.target}</span>
              <span className="flex-none text-muted">{last.start}</span>
            </span>
          )
        )}
        <span role="status" className="ml-auto flex flex-none items-center gap-x-3">
          {!known && failed && <span className="text-muted">{t.tasks.unavailable}</span>}
          {!open && running.length > 0 && (
            <span className="font-semibold text-warning max-sm:sr-only">
              {t.tasks.runningCount(running.length)}
            </span>
          )}
          {!open && failures.length > 0 && (
            <button
              type="button"
              className="min-h-8 rounded-sm px-1.5 font-semibold text-danger underline-offset-3 hover:underline"
              onClick={() => {
                setShow("failed");
                toggle(true);
              }}
            >
              {t.tasks.failedCount(failures.length)}
            </button>
          )}
        </span>
        <Button
          size="sm"
          variant="quiet"
          aria-expanded={open}
          onClick={() => {
            setShow("all");
            toggle(!open);
          }}
        >
          {open ? t.tasks.hide : t.tasks.show}
        </Button>
      </div>
      {open &&
        (rows.length ? (
          <div className="max-h-54 overflow-y-auto px-1 pb-2">
            <Table
              dense
              label={t.tasks.title}
              minWidth={820}
              columns={columns}
              rows={rows}
              rowKey={(x) => x.id}
            />
          </div>
        ) : known ? (
          <p className="m-0 px-4 pb-3 text-muted">{tasks.length ? t.tasks.noMatch : t.tasks.empty}</p>
        ) : (
          !failed && (
            <div className="px-4 pb-3">
              <Skeleton lines={3} />
            </div>
          )
        ))}
    </section>
  );
}
