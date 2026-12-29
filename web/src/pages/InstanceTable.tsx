import { useQuery } from "@tanstack/react-query";
import { Ellipsis } from "lucide-react";
import { Fragment, type ReactNode } from "react";
import type { Instance } from "@/api/client";
import { operationsQuery } from "@/api/queries";
import { useAct, useBusy, useDenied, useMenuActions } from "@/app/actions";
import { useCause } from "@/app/alerts";
import { actionsFor, instanceHref, instanceKey, shortName } from "@/app/instances";
import { useInstanceLoads } from "@/app/load";
import { Button, IconButton } from "@/components/Button";
import { Menu } from "@/components/Menu";
import { StateBadge, StateIcon, shownState, Tag } from "@/components/State";
import { type Column, type Section, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { formatPercent, formatSize } from "@/lib/format";
import { Link } from "@/lib/link";
import { usePhone } from "@/lib/phone";

/** Instances, with what can be done to each. They can be chosen when `onChoose` is there. */
export function InstanceTable({
  label,
  rows,
  sections,
  chosen,
  onChoose,
}: {
  label: string;
  rows?: readonly Instance[];
  sections?: readonly Section<Instance>[];
  chosen?: ReadonlySet<string>;
  onChoose?: (keys: Set<string>) => void;
}) {
  const { t, locale } = useI18n();
  const operations = useQuery(operationsQuery);
  const busy = useBusy(operations.data?.items);
  const act = useAct();
  const denied = useDenied();
  const causeOf = useCause();
  const loads = useInstanceLoads();
  const phone = usePhone();
  /** Part of the processor of the node, like on the summary. */
  const cpu = (i: Instance) => {
    const used = loads.of(i)?.cpu;
    return used === undefined || !loads.cores ? undefined : (used / loads.cores) * 100;
  };

  const button = (i: Instance) => {
    if (i.ownership !== "managed")
      return actionsFor(i).length === 0 ? null : (
        <Button
          size="xs"
          variant={phone ? "secondary" : "quiet"}
          className={phone ? undefined : "-mr-3"}
          denied={denied(i, "adopt")}
          aria-label={`${t.actions.adopt} ${i.name}`}
          onClick={() => act(i, "adopt")}
        >
          {t.actions.adopt}
        </Button>
      );
    const main = actionsFor(i).find((a) => a === "start" || a === "stop");
    if (busy(i) || !main) {
      return i.state === "absent" || i.state === "unknown" ? null : (
        <Button
          size="xs"
          variant={phone ? "secondary" : "quiet"}
          className={phone ? undefined : "-mr-3"}
          busy
        >
          {t.instances.busy}
        </Button>
      );
    }
    return (
      <Button
        size="xs"
        variant={phone ? "secondary" : "quiet"}
        className={phone ? undefined : "-mr-3"}
        denied={denied(i, main)}
        aria-label={`${t.actions[main]} ${i.name}`}
        onClick={() => act(i, main)}
      >
        {t.actions[main]}
      </Button>
    );
  };

  if (phone) {
    return (
      <InstanceLines
        label={label}
        sections={sections ?? [{ key: "", rows: rows ?? [] }]}
        button={button}
        memory={(i) => {
          const used = loads.of(i)?.memory;
          return used === undefined ? undefined : formatSize(used, locale);
        }}
      />
    );
  }
  const columns: Column<Instance>[] = [
    {
      id: "name",
      header: t.instances.name,
      sortBy: (i) => i.name,
      cell: (i) => (
        <Link
          href={instanceHref(i)}
          title={i.name}
          className="line-clamp-2 break-all font-medium font-mono text-ink text-sm underline-offset-3 hover:underline"
        >
          {i.parent && <span className="text-muted">{i.parent}/</span>}
          {shortName(i)}
        </Link>
      ),
    },
    {
      id: "state",
      header: t.instances.state,
      width: "11.75rem",
      sortBy: (i) => t.state[shownState(i.state, i.health)],
      cell: (i) => {
        const cause = causeOf(i);
        return (
          <span className="flex flex-wrap items-center gap-x-2">
            {cause?.stopped ? (
              <StateBadge state="failed">{cause.text}</StateBadge>
            ) : (
              <StateBadge state={i.state} health={i.health} />
            )}
            {cause && !cause.stopped && <Tag tone="danger">{cause.text}</Tag>}
            {i.origin && <Tag>{t.traffic.replicaTag}</Tag>}
            {i.ownership === "external" && <Tag>{t.instances.externalTag}</Tag>}
            {i.ownership === "orphan" && <Tag>{t.instances.orphanTag}</Tag>}
            {i.drift && <Tag tone="warning">{t.instances.driftTag}</Tag>}
          </span>
        );
      },
    },
    {
      id: "type",
      header: t.instances.type,
      width: "5.75rem",
      sortBy: (i) => t.type[i.type],
      cell: (i) => t.type[i.type],
    },
    {
      id: "address",
      header: t.instances.address,
      width: "8.5rem",
      cell: (i) => <span className="break-all font-mono text-xs">{i.addresses?.[0] ?? "–"}</span>,
    },
    {
      id: "cpu",
      header: t.measures.cpu,
      width: "6rem",
      sortBy: (i) => cpu(i) ?? -1,
      cell: (i) => {
        const share = cpu(i);
        return share === undefined ? (
          "–"
        ) : (
          <span title={t.instances.cpuOf(i.name)}>{formatPercent(share, locale)}</span>
        );
      },
    },
    {
      id: "memory",
      header: t.instances.memory,
      width: "5.25rem",
      sortBy: (i) => loads.of(i)?.memory ?? -1,
      cell: (i) => {
        const used = loads.of(i)?.memory;
        if (used === undefined) return "–";
        const text = formatSize(used, locale);
        return i.memory ? <span title={t.detail.of(text, formatSize(i.memory, locale))}>{text}</span> : text;
      },
    },
    { id: "action", header: t.instances.action, width: "6.5rem", align: "end", cell: button },
  ];
  return (
    <Table
      label={label}
      fixed
      minWidth={880}
      columns={columns}
      rows={rows}
      sections={sections}
      rowKey={(i) => (i.ownership === "managed" ? i.name : instanceKey(i))}
      selection={chosen && onChoose && { keys: chosen, onChange: onChoose }}
      selectable={(i) => i.ownership === "managed"}
    />
  );
}

/** The same on a phone: a line for each instance, its main action and its menu. */
function InstanceLines({
  label,
  sections,
  button,
  memory,
}: {
  label: string;
  sections: readonly Section<Instance>[];
  button: (i: Instance) => ReactNode;
  memory: (i: Instance) => string | undefined;
}) {
  const { t } = useI18n();
  const menu = useMenuActions();
  const causeOf = useCause();
  return (
    <section aria-label={label}>
      {sections.map((s) => (
        <Fragment key={s.key}>
          {s.title && (
            <div className="flex min-h-11 items-center gap-x-3 border-line border-t bg-canvas pl-4">
              <h2 className="heading m-0 break-all text-base">{s.title}</h2>
              <span className="min-w-0 flex-1 truncate text-muted text-sm">{s.note}</span>
              <div className="flex-none pr-3">{s.actions}</div>
            </div>
          )}
          <ul className="m-0 list-none p-0">
            {s.rows.map((i) => {
              const actions = menu(i);
              const cause = causeOf(i);
              const shown = shownState(i.state, i.health);
              const facts = [
                cause?.text ?? t.state[shown],
                i.origin && t.traffic.replicaTag,
                i.ownership === "external" && t.instances.externalTag,
                i.ownership === "orphan" && t.instances.orphanTag,
                i.drift && t.instances.driftTag,
                memory(i),
              ];
              return (
                <li
                  key={instanceKey(i)}
                  className="flex items-center gap-1 border-line border-t py-1 pr-1 pl-3"
                >
                  <Link
                    href={instanceHref(i)}
                    className="flex min-h-12 min-w-0 flex-1 items-center gap-2.5 text-ink no-underline"
                  >
                    <span className="flex-none">
                      <StateIcon state={cause?.stopped ? "failed" : i.state} health={i.health} />
                    </span>
                    <span className="min-w-0">
                      <span className="line-clamp-2 break-all font-medium font-mono text-sm">
                        {i.parent && <span className="text-muted">{i.parent}/</span>}
                        {shortName(i)}
                      </span>
                      <span className="block break-words text-muted text-sm">
                        {facts.filter(Boolean).join(", ")}
                      </span>
                    </span>
                  </Link>
                  {button(i)}
                  {actions.length > 0 && (
                    <Menu
                      actions={actions}
                      trigger={
                        <IconButton label={t.tree.actions(i.name)}>
                          <Ellipsis aria-hidden size={18} />
                        </IconButton>
                      }
                    />
                  )}
                </li>
              );
            })}
          </ul>
        </Fragment>
      ))}
    </section>
  );
}
