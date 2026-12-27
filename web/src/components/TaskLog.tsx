import clsx from "clsx";
import { useId, useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { Button } from "./Button";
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

/** At the bottom of every page: what was asked, by whom, and how it ended. */
export function TaskLog({
  tasks,
  defaultOpen = true,
  onOpenChange,
}: {
  tasks: readonly Task[];
  defaultOpen?: boolean;
  onOpenChange?: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const id = useId();
  const [open, setOpen] = useState(defaultOpen);
  const count = (s: TaskStatus) => tasks.filter((x) => x.status === s).length;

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
          {x.detail && `, ${x.detail}`}
        </span>
      ),
    },
  ];
  return (
    <section aria-labelledby={id} className="border-line border-t-2 bg-surface text-sm">
      <div className="flex flex-wrap items-center gap-x-3.5 py-1 pr-2 pl-4">
        <h2 id={id} className="heading m-0 text-base">
          {t.tasks.title}
        </h2>
        <span role="status" className="flex-1 basis-40 text-muted">
          {t.tasks.summary(count("running"), count("failed"))}
        </span>
        <Button
          size="sm"
          variant="quiet"
          aria-expanded={open}
          onClick={() => {
            setOpen(!open);
            onOpenChange?.(!open);
          }}
        >
          {open ? t.tasks.hide : t.tasks.show}
        </Button>
      </div>
      {open &&
        (tasks.length ? (
          <div className="max-h-44 overflow-y-auto px-1 pb-2">
            <Table
              dense
              label={t.tasks.title}
              minWidth={820}
              columns={columns}
              rows={tasks}
              rowKey={(x) => x.id}
            />
          </div>
        ) : (
          <p className="m-0 px-4 pb-3 text-muted">{t.tasks.empty}</p>
        ))}
    </section>
  );
}
