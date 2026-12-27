import clsx from "clsx";
import { CircleAlert, Info, TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";
import { useI18n } from "@/i18n/i18n";

export type NoticeProps = {
  tone?: "info" | "warning" | "danger";
  /** What happened, in one sentence. */
  title: string;
  /** Why, and what to do. */
  children?: ReactNode;
  actions?: ReactNode;
  /** Read at once by screen readers. Only for a message that appears after an action. */
  announce?: boolean;
};

const looks = {
  info: { box: "bg-accent-soft", title: "text-ink", Icon: Info, icon: "text-accent" },
  warning: { box: "bg-warning-soft", title: "text-warning", Icon: TriangleAlert, icon: "text-warning" },
  danger: { box: "bg-danger-soft", title: "text-danger", Icon: CircleAlert, icon: "text-danger" },
};

/** A message that stays in the page as long as it is true. */
export function Notice({ tone = "info", title, children, actions, announce }: NoticeProps) {
  const { box, title: titleColor, Icon, icon } = looks[tone];
  return (
    <div
      role={announce ? (tone === "danger" ? "alert" : "status") : undefined}
      className={clsx("flex flex-wrap items-center gap-x-7 gap-y-3 rounded-lg px-5 py-4", box)}
    >
      <div className="flex min-w-0 flex-1 basis-80 gap-3">
        <Icon aria-hidden size={20} className={clsx("mt-0.5 flex-none", icon)} />
        <div className="min-w-0">
          <div className={clsx("heading text-lg", titleColor)}>{title}</div>
          {children && <div className="mt-1">{children}</div>}
        </div>
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </div>
  );
}

/** Says why there is nothing, and offers the next step. */
export function EmptyState({
  title,
  children,
  action,
}: {
  title: string;
  children?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-2 px-6 py-10 text-center">
      <div className="heading text-lg">{title}</div>
      {children && <div className="max-w-[60ch] text-muted">{children}</div>}
      {action && <div className="mt-2">{action}</div>}
    </div>
  );
}

/** Holds the place of lines being loaded. */
export function Skeleton({ lines = 3 }: { lines?: number }) {
  const { t } = useI18n();
  return (
    <div role="status" className="flex flex-col gap-3 py-2">
      <span className="sr-only">{t.loading}</span>
      {Array.from({ length: lines }, (_, i) => (
        <span
          // biome-ignore lint/suspicious/noArrayIndexKey: identical lines that never move
          key={i}
          aria-hidden
          className="block h-4 animate-pulse rounded-sm bg-track"
          style={{ width: `${92 - ((i * 17) % 40)}%` }}
        />
      ))}
    </div>
  );
}
