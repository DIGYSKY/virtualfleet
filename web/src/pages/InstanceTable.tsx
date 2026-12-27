import { useQuery } from "@tanstack/react-query";
import type { Instance } from "@/api/client";
import { operationsQuery } from "@/api/queries";
import { useAct, useBusy, useDenied } from "@/app/actions";
import { actionsFor, instanceHref, instanceKey, shortName } from "@/app/instances";
import { useInstanceLoads } from "@/app/load";
import { Button } from "@/components/Button";
import { MiniMeter } from "@/components/Meter";
import { StateBadge, Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { formatPercent, formatSize } from "@/lib/format";
import { Link } from "@/lib/link";

/** Instances, with what can be done to each. They can be chosen when `onChoose` is there. */
export function InstanceTable({
  label,
  rows,
  chosen,
  onChoose,
}: {
  label: string;
  rows: readonly Instance[];
  chosen?: ReadonlySet<string>;
  onChoose?: (keys: Set<string>) => void;
}) {
  const { t, locale } = useI18n();
  const operations = useQuery(operationsQuery);
  const busy = useBusy(operations.data?.items);
  const act = useAct();
  const denied = useDenied();
  const loads = useInstanceLoads();
  /** Part of the processor of the node, like on the summary. */
  const cpu = (i: Instance) => {
    const used = loads.of(i)?.cpu;
    return used === undefined || !loads.cores ? undefined : (used / loads.cores) * 100;
  };

  const button = (i: Instance) => {
    if (i.ownership !== "managed")
      return actionsFor(i).length === 0 ? null : (
        <Button
          size="sm"
          className="min-w-24"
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
        <Button size="sm" busy>
          {t.instances.busy}
        </Button>
      );
    }
    return (
      <Button
        size="sm"
        className="min-w-24"
        denied={denied(i, main)}
        aria-label={`${t.actions[main]} ${i.name}`}
        onClick={() => act(i, main)}
      >
        {t.actions[main]}
      </Button>
    );
  };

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
      width: "10.5rem",
      sortBy: (i) => t.state[i.state],
      cell: (i) => (
        <span className="flex flex-wrap items-center gap-x-2">
          <StateBadge state={i.state} />
          {i.origin && <Tag>{t.traffic.replicaTag}</Tag>}
          {i.ownership === "external" && <Tag>{t.instances.externalTag}</Tag>}
          {i.ownership === "orphan" && <Tag>{t.instances.orphanTag}</Tag>}
          {i.drift && <Tag tone="warning">{t.instances.driftTag}</Tag>}
        </span>
      ),
    },
    {
      id: "type",
      header: t.instances.type,
      width: "6.5rem",
      sortBy: (i) => t.type[i.type],
      cell: (i) => t.type[i.type],
    },
    {
      id: "address",
      header: t.instances.address,
      width: "9.5rem",
      cell: (i) => <span className="break-all font-mono text-xs">{i.addresses?.[0] ?? "–"}</span>,
    },
    {
      id: "cpu",
      header: t.measures.cpu,
      width: "9rem",
      sortBy: (i) => cpu(i) ?? -1,
      cell: (i) => {
        const share = cpu(i);
        return share === undefined ? (
          "–"
        ) : (
          <MiniMeter label={t.instances.cpuOf(i.name)} value={share} text={formatPercent(share, locale)} />
        );
      },
    },
    {
      id: "memory",
      header: t.instances.memory,
      width: "7rem",
      align: "end",
      sortBy: (i) => loads.of(i)?.memory ?? -1,
      cell: (i) => {
        const used = loads.of(i)?.memory;
        if (used === undefined) return "–";
        const text = formatSize(used, locale);
        return i.memory ? <span title={t.detail.of(text, formatSize(i.memory, locale))}>{text}</span> : text;
      },
    },
    { id: "action", header: t.instances.action, width: "7.5rem", align: "end", cell: button },
  ];
  return (
    <Table
      label={label}
      fixed
      minWidth={940}
      columns={columns}
      rows={rows}
      rowKey={(i) => (i.ownership === "managed" ? i.name : instanceKey(i))}
      selection={chosen && onChoose && { keys: chosen, onChange: onChoose }}
      selectable={(i) => i.ownership === "managed"}
    />
  );
}
