import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams, useSearch } from "@tanstack/react-router";
import { type ReactNode, useEffect, useRef, useState } from "react";
import {
  type Alert,
  ApiError,
  api,
  ask,
  type InstanceDetail,
  type Schemas,
  type ScriptRun,
} from "@/api/client";
import {
  alertsQuery,
  backupsQuery,
  instanceQuery,
  instancesQuery,
  operationsQuery,
  projectsQuery,
} from "@/api/queries";
import {
  actionIcons,
  useAct,
  useBusy,
  useDenied,
  useErrorText,
  useFollow,
  useForce,
  useMenuActions,
  useStopping,
} from "@/app/actions";
import { useMarkAlert } from "@/app/alerts";
import { canBeSaved } from "@/app/backups";
import { Changes } from "@/app/ChangeDialog";
import { causeText } from "@/app/causes";
import { nextStop } from "@/app/draft";
import { ExportOffer } from "@/app/ExportOffer";
import {
  type Action,
  actionsFor,
  addressesOf,
  byName,
  instanceHref,
  isReachable,
  shortName,
  type View,
  viewHref,
} from "@/app/instances";
import { useInstanceLoads } from "@/app/load";
import { appHref } from "@/app/projects";
import { useRights } from "@/app/rights";
import { driftText } from "@/app/settingText";
import { toTask } from "@/app/tasks";
import { useTitle } from "@/app/title";
import { Button, buttonClass } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { MoreMenu } from "@/components/MoreMenu";
import { Breadcrumbs, NavTabs } from "@/components/Navigation";
import { Notice, Skeleton } from "@/components/Notice";
import { StateBadge, Tag } from "@/components/State";
import { Tile, Tiles } from "@/components/Tiles";
import { useToast } from "@/components/Toast";
import { type Messages, useI18n } from "@/i18n/i18n";
import { formatAt, formatMoment, formatNumber, formatPercent, formatSize } from "@/lib/format";
import { Link } from "@/lib/link";
import { usePhone } from "@/lib/phone";
import { BackupsView } from "./BackupsView";
import { ConnectCard } from "./ConnectCard";
import { InsideCard } from "./InsideCard";
import { InstanceConfiguration } from "./InstanceConfiguration";
import { InstanceConsole } from "./InstanceConsole";
import { InstanceLogs } from "./InstanceLogs";
import { InstanceMeasures, MemoryBeforeStop } from "./InstanceMeasures";
import { InstanceScripts, ScriptFailure } from "./InstanceScripts";
import { KeptAddress } from "./KeptAddress";
import { LoadFailure } from "./LoadFailure";
import { NotFoundPage } from "./NotFoundPage";
import { SnapshotsView } from "./SnapshotsView";
import { TrafficCard } from "./TrafficCard";

type Fact = { label: string; value: ReactNode };

/** How long a stop may take before the page talks about it. */
const patience = 5000;

export function InstancePage() {
  const { t } = useI18n();
  const { name } = useParams({ from: "/instances/$name" });
  const { type, view } = useSearch({ from: "/instances/$name" });
  const found = useQuery(instanceQuery(name, type));
  useTitle(name);

  const i = found.data;
  if (found.error instanceof ApiError && found.error.code === "not_found") {
    return <Missing name={name} />;
  }
  return (
    <>
      <Breadcrumbs
        items={[
          { label: t.nav.instances, href: "/instances" },
          ...(i?.group ? [{ label: i.group, href: `/instances?group=${encodeURIComponent(i.group)}` }] : []),
          ...(i?.parent ? [{ label: i.parent, href: `/instances/${encodeURIComponent(i.parent)}` }] : []),
          { label: i ? shortName(i) : name },
        ]}
      />
      {found.isError && <LoadFailure error={found.error} retry={found.refetch} />}
      {i ? (
        <Details key={`${i.type}/${i.name}`} i={i} view={view} />
      ) : (
        found.isPending && <Skeleton lines={6} />
      )}
    </>
  );
}

/** The server forgets an instance whose creation has failed: its tasks tell why. */
function Missing({ name }: { name: string }) {
  const { t } = useI18n();
  const operations = useQuery(operationsQuery);
  const last = operations.data?.items.find((o) => o.instance === name);
  if (last?.action !== "create" || last.status !== "failed") return <NotFoundPage />;
  return (
    <Notice
      tone="danger"
      title={t.done.failed.create(name)}
      actions={
        <Link href="/instances" className={buttonClass()}>
          {t.notFound.action}
        </Link>
      }
    >
      <p className="m-0 break-words">{causeText(t, last.error ?? "")}</p>
      <p className="m-0 mt-1">{t.create.retry}</p>
    </Notice>
  );
}

function Details({ i, view }: { i: InstanceDetail; view?: View }) {
  const { t } = useI18n();
  const act = useAct();
  const denied = useDenied();
  const operations = useQuery(operationsQuery);
  const busy = useBusy(operations.data?.items)(i);
  // What is done every day has its button. The rest, and what deletes, is in the menu.
  const phone = usePhone();
  const daily: Action[] = ["start", "stop", "restart", "adopt", ...(phone ? [] : (["change"] as const))];
  const main = actionsFor(i).filter((action) => daily.includes(action));
  const others = useMenuActions()(i)
    .filter((a) => !main.some((action) => t.actions[action] === a.label))
    .sort((a, b) => Number(!!a.danger) - Number(!!b.danger));
  const { data: alerts } = useQuery(alertsQuery);
  const { data: instances } = useQuery(instancesQuery);
  const stop = alerts?.items.find((a) => a.kind === "stopped" && a.instance === i.name && a.type === i.type);
  const exists = i.state !== "absent" && i.state !== "creating";
  // The serial console of a VM that runs in another one is out of reach.
  const readable = i.type === "ctr" || !i.parent;
  const logs = view === "logs" && exists && readable;
  const measures = view === "measures" && exists;
  const console = view === "console" && exists;
  const backups = view === "backups" && i.ownership === "managed" && !i.parent;
  // The server only gives the settings to an administrator: some are secrets.
  const configuration = view === "configuration" && !!i.settings;
  return (
    <>
      <header className="flex flex-wrap items-center justify-between gap-3.5">
        <div className="min-w-0">
          <h1 className="heading m-0 break-words text-2xl">{i.name}</h1>
          {i.description && (
            <p className="m-0 mt-1 max-w-[70ch] whitespace-pre-line break-words">{i.description}</p>
          )}
          <div className="mt-1 flex flex-wrap items-baseline gap-x-3 gap-y-1 text-muted">
            <StateBadge state={i.state} health={i.health} />
            <span>
              {[
                t.detail.kind[i.type],
                i.parent && t.inside.within(i.parent),
                i.group && t.detail.inGroup(i.group),
              ]
                .filter(Boolean)
                .join(", ")}
            </span>
            {i.image && <span className="break-all font-mono text-sm">{i.image}</span>}
            {i.protected && <Tag tone="info">{t.isProtected}</Tag>}
            {i.tags?.map((tag) => (
              <Tag key={tag}>{tag}</Tag>
            ))}
          </div>
        </div>
        <div className="flex flex-wrap gap-2 max-sm:w-full max-sm:flex-nowrap">
          {main.map((action) => (
            <Button
              key={action}
              variant={action === "start" ? "primary" : "secondary"}
              className="max-sm:flex-1 max-sm:px-2"
              icon={actionIcons[action]}
              disabled={busy}
              focusableWhenDisabled
              denied={denied(i, action)}
              onClick={() => act(i, action)}
            >
              {t.actions[action]}
            </Button>
          ))}
          <MoreMenu actions={others} disabled={busy} />
        </div>
      </header>
      <Alerts i={i} stop={stop} busy={busy} logs={logs} />
      {exists && (
        <NavTabs
          label={t.detail.views}
          tabs={[
            {
              label: t.detail.summary,
              href: instanceHref(i),
              current: !logs && !measures && !console && !backups && !configuration,
            },
            { label: t.console.title, href: viewHref(i, "console"), current: console },
            ...(readable ? [{ label: t.logs.title, href: viewHref(i, "logs"), current: logs }] : []),
            { label: t.measures.title, href: viewHref(i, "measures"), current: measures },
            ...(i.ownership === "managed" && !i.parent
              ? [{ label: t.backups.title, href: viewHref(i, "backups"), current: backups }]
              : []),
            ...(i.settings
              ? [{ label: t.configuration.title, href: viewHref(i, "configuration"), current: configuration }]
              : []),
          ]}
        />
      )}
      {console ? (
        <InstanceConsole i={i} busy={busy} />
      ) : logs ? (
        <InstanceLogs i={i} />
      ) : measures ? (
        <InstanceMeasures i={i} />
      ) : configuration ? (
        <InstanceConfiguration i={i} settings={i.settings ?? {}} />
      ) : backups ? (
        <>
          <ExportOffer instance={i.name} />
          {i.type === "vm" && <SnapshotsView vm={i.name} possible={canBeSaved(i)} />}
          <BackupsView instance={i.name} savable={canBeSaved(i)} />
        </>
      ) : (
        <>
          {exists && <KeyFigures i={i} />}
          {stop?.reason === "out_of_memory" && <MemoryBeforeStop i={i} alert={stop} />}
          <div className="grid grid-cols-[repeat(auto-fit,minmax(min(24rem,100%),1fr))] items-start gap-5">
            <div className="flex min-w-0 flex-col gap-5">
              <Settings i={i} />
              {exists && <ConnectCard i={i} />}
              <Connections i={i} />
              {i.ownership === "managed" && isReachable(i, instances?.items) && <TrafficCard i={i} />}
            </div>
            <div className="flex min-w-0 flex-col gap-5">
              {!!i.scripts?.length && <InstanceScripts i={i} />}
              {!!i.engines?.length && exists && <InsideCard i={i} />}
              <UsedBy i={i} />
              <History i={i} />
            </div>
          </div>
        </>
      )}
    </>
  );
}

/** A stop that lasts is worth a choice: to wait, or to force it. */
function SlowStop({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const force = useForce();
  const op = useStopping()(i);
  const since = op && op.status !== "failed" ? op.created_at : undefined;
  const [slow, setSlow] = useState<string>();
  useEffect(() => {
    if (!since) return;
    // The clock of the node may differ: never more than the whole delay.
    const left = Math.min(Date.parse(since) + patience - Date.now(), patience);
    const timer = setTimeout(() => setSlow(since), Math.max(left, 0));
    return () => clearTimeout(timer);
  }, [since]);
  if (!since || slow !== since) return null;
  return (
    <Notice
      tone="warning"
      title={t.force.slow}
      actions={
        <Button variant="danger" denied={denied("operator")} onClick={() => force(i)}>
          {t.force.action}
        </Button>
      }
    >
      {t.force.slowHint}
    </Notice>
  );
}

/** What is wrong, and what can be done about it. */
function Alerts({ i, stop, busy, logs }: { i: InstanceDetail; stop?: Alert; busy: boolean; logs: boolean }) {
  const { t, locale } = useI18n();
  const act = useAct();
  const { denied } = useRights();
  const looping = useLooping(i) && !busy;
  const { data: instances } = useQuery(instancesQuery);
  const parent = byName(instances?.items, i.parent);
  const parentLink = parent && (
    <Link href={instanceHref(parent)} className={buttonClass()}>
      {t.inside.open(parent.name)}
    </Link>
  );
  const last = i.operations?.[0];
  const stopping = useStopping();
  const force = useForce();
  return (
    <>
      {parent && parent.state !== "running" && !busy && (
        <Notice title={t.inside.parentOffTitle(parent.name)} actions={parentLink} />
      )}
      {parent?.state === "running" && i.state === "unknown" && (
        <Notice tone="warning" title={t.inside.parentSilent(parent.name)} actions={parentLink}>
          {t.inside.parentSilentHint}
        </Notice>
      )}
      {stop && !looping && <Stop i={i} alert={stop} busy={busy} />}
      {i.state === "failed" && !stop && (
        <Notice tone="danger" title={t.detail.failed}>
          {t.detail.failedHint}
        </Notice>
      )}
      {looping && <Loop i={i} logs={logs} />}
      {i.state === "absent" && (
        <Notice
          tone="danger"
          title={t.detail.absent}
          actions={i.ownership === "managed" && <SettleDrift i={i} busy={busy} />}
        >
          {t.detail.absentHint}
        </Notice>
      )}
      <SlowStop i={i} />
      <ScriptFailure i={i} busy={busy} />
      {last?.status === "failed" && (
        <Notice
          tone="danger"
          title={t.detail.lastFailure(t.operation[last.action])}
          actions={
            !busy &&
            stopping(i)?.status === "failed" && (
              <Button variant="danger" denied={denied("operator")} onClick={() => force(i)}>
                {t.force.action}
              </Button>
            )
          }
        >
          <span className="break-words">{causeText(t, last.error ?? "")}</span>
        </Notice>
      )}
      {i.health === "unhealthy" && (
        <Notice tone="danger" title={t.alerts.health(i.name)}>
          {t.alerts.healthHint}
        </Notice>
      )}
      {i.drift && !stop && i.state !== "absent" && i.state !== "failed" && (
        <Notice
          tone="warning"
          title={t.detail.drift}
          actions={i.ownership === "managed" && <SettleDrift i={i} busy={busy} />}
        >
          {driftText(i.drift, t, locale)}
          {i.ownership === "managed" && <p className="m-0 mt-1">{t.drift.restoreHint}</p>}
        </Notice>
      )}
      {i.pending && i.state === "running" && (
        <Notice
          title={t.pending.title}
          actions={
            <Button
              disabled={busy}
              focusableWhenDisabled
              denied={denied("operator")}
              onClick={() => act(i, "restart")}
            >
              {t.actions.restart}
            </Button>
          }
        >
          {t.pending.hint}
        </Notice>
      )}
      {i.ownership !== "managed" && (
        <Notice
          title={
            i.ownership !== "external"
              ? t.detail.orphan
              : i.parent
                ? t.inside.readOnly(i.parent)
                : t.detail.external
          }
        />
      )}
    </>
  );
}

/** Keeps what changed outside VirtualFleet, or gives back what VirtualFleet knows. */
function SettleDrift({ i, busy }: { i: InstanceDetail; busy: boolean }) {
  const { t } = useI18n();
  const toast = useToast();
  const client = useQueryClient();
  const errorText = useErrorText();
  const follow = useFollow();
  const { denied } = useRights();
  const [asking, setAsking] = useState<"accept" | "restore">();
  const [plan, setPlan] = useState<{ choice: "accept" | "restore"; plan: Schemas["Plan"] }>();
  const [open, setOpen] = useState(false);
  const send = (choice: "accept" | "restore", dry_run = false) =>
    ask(
      api.POST("/instances/{name}/drift", {
        params: { path: { name: i.name }, query: { dry_run } },
        body: { choice },
      }),
    );
  const settle = async (choice: "accept" | "restore", sure = false) => {
    setAsking(choice);
    try {
      if (!sure) {
        const first = await send(choice, true);
        const cost = first && "actions" in first ? first : undefined;
        if (cost?.interrupts?.length || cost?.changes?.length) {
          setPlan({ choice, plan: cost });
          setOpen(true);
          return;
        }
      }
      const asked = await send(choice);
      setOpen(false);
      await client.invalidateQueries({ queryKey: ["instances"] });
      if (asked && "id" in asked) await follow(asked);
      else toast.success(t.drift.accepted(i.name));
    } catch (error) {
      toast.failure(t.done.failed.restore(i.name), errorText(error));
    } finally {
      setAsking(undefined);
    }
  };
  const common = { disabled: busy || !!asking, focusableWhenDisabled: true, denied: denied("admin") };
  return (
    <>
      {i.state !== "absent" && (
        <Button {...common} busy={asking === "accept"} onClick={() => settle("accept")}>
          {t.drift.accept}
        </Button>
      )}
      <Button {...common} busy={asking === "restore"} onClick={() => settle("restore")}>
        {t.drift.restore}
      </Button>
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title={plan?.choice === "accept" ? t.drift.acceptTitle(i.name) : t.drift.restoreTitle(i.name)}
        action={plan?.choice === "accept" ? t.drift.accept : t.drift.restore}
        busy={!!asking}
        onConfirm={() => plan && settle(plan.choice, true)}
      >
        {plan && (
          <div className="flex flex-col gap-3">
            {plan.choice === "accept" && <p className="m-0">{t.drift.acceptHint}</p>}
            {!!plan.plan.changes?.length && <Changes plan={plan.plan} known={plan.choice === "accept"} />}
            {!!plan.plan.interrupts?.length && (
              <p className="m-0">{t.change.interrupts(plan.plan.interrupts)}</p>
            )}
            {plan.plan.changes?.some((c) => c.effect === "recreate") && (
              <p className="m-0">{t.change.recreate}</p>
            )}
          </div>
        )}
      </ConfirmDialog>
    </>
  );
}

/** Gives a container more memory after it ran out of it. */
function RaiseMemory({ i, alert, busy }: { i: InstanceDetail; alert: Alert; busy: boolean }) {
  const mark = useMarkAlert();
  const { t, locale } = useI18n();
  const toast = useToast();
  const act = useAct();
  const errorText = useErrorText();
  const follow = useFollow();
  const { denied } = useRights();
  const [asking, setAsking] = useState(false);
  const memory = nextStop(i.type, i.memory ?? 0);
  const stopped = i.state !== "running" && i.state !== "restarting";
  const raise = async () => {
    setAsking(true);
    try {
      const asked = await ask(
        api.PATCH("/instances/{name}", { params: { path: { name: i.name } }, body: { memory } }),
      );
      if (!("id" in asked) || (await follow(asked))?.status !== "succeeded") return;
      await mark(alert, true);
      if (stopped) act(i, "start");
    } catch (error) {
      toast.failure(t.done.failed.change(i.name), errorText(error));
    } finally {
      setAsking(false);
    }
  };
  return (
    <Button
      variant="primary"
      busy={asking}
      disabled={busy && !asking}
      focusableWhenDisabled
      denied={denied("admin")}
      onClick={raise}
    >
      {t.raiseMemory(formatSize(memory, locale), stopped)}
    </Button>
  );
}

/** An instance that stopped although nobody asked, and why as far as the engine knows. */
function Stop({ i, alert, busy }: { i: InstanceDetail; alert: Alert; busy: boolean }) {
  const { t, locale } = useI18n();
  const mark = useMarkAlert();
  const { denied } = useRights();
  const [marking, setMarking] = useState(false);
  const at = formatAt(alert.last_at ?? alert.since, locale);
  const memory = alert.reason === "out_of_memory";
  // Once it was seen, the limit may have changed since.
  const limit = i.memory && !alert.seen_at ? formatSize(i.memory, locale) : undefined;
  return (
    <Notice
      tone="danger"
      title={(alert.restarted ? t.detail.cameBack : t.detail.stopped)(at, memory)}
      actions={
        <>
          {memory && limit && i.type === "ctr" && i.ownership === "managed" && !i.origin && (
            <RaiseMemory i={i} alert={alert} busy={busy} />
          )}
          {!alert.seen_at && (
            <Button
              busy={marking}
              denied={denied("operator")}
              onClick={async () => {
                setMarking(true);
                await mark(alert, true);
                setMarking(false);
              }}
            >
              {t.alerts.hide}
            </Button>
          )}
        </>
      }
    >
      {memory
        ? limit
          ? t.detail.stopMemory(limit)
          : t.detail.stopNodeMemory
        : alert.reason === "error"
          ? t.detail.stopError(alert.exit_code ?? 0)
          : alert.reason === "crash"
            ? t.detail.stopCrash
            : t.alerts.noReason}
    </Notice>
  );
}

const settled = 30_000;

/** Whether a container keeps starting again. Between two attempts, it runs for a moment. */
function useLooping(i: InstanceDetail) {
  const young =
    i.state === "running" && (i.restarts ?? 0) >= 3 && i.started_at
      ? settled - (Date.now() - Date.parse(i.started_at))
      : 0;
  const [, look] = useState(0);
  useEffect(() => {
    if (young <= 0) return;
    const timer = setTimeout(() => look((n) => n + 1), Math.min(young, settled) + 50);
    return () => clearTimeout(timer);
  }, [young]);
  return i.type === "ctr" && (i.state === "restarting" || young > 0);
}

/** Why a container restarts in a loop, as far as its last exit tells. */
function Loop({ i, logs }: { i: InstanceDetail; logs: boolean }) {
  const { t } = useI18n();
  // Docker forgets the last exit while the program runs again.
  const known = useRef(i.last_exit);
  known.current = i.last_exit ?? known.current;
  const exit = known.current;
  return (
    <Notice
      tone="danger"
      title={t.detail.loop(i.restarts ?? 0)}
      actions={
        !logs && (
          <Link href={viewHref(i, "logs")} className={buttonClass()}>
            {t.detail.openLogs}
          </Link>
        )
      }
    >
      {!exit
        ? t.detail.loopUnknown
        : exit.out_of_memory
          ? t.detail.loopMemory
          : exit.code === 0
            ? t.detail.loopDone
            : exit.code === 126 || exit.code === 127
              ? t.detail.loopCommand(exit.code)
              : t.detail.loopError(exit.code)}
    </Notice>
  );
}

const Mono = ({ lines }: { lines: string[] }) => (
  <span className="flex flex-col break-all font-mono text-sm">
    {lines.map((line) => (
      <span key={line}>{line}</span>
    ))}
  </span>
);

/** What it uses, how it is, and when it was saved. */
function KeyFigures({ i }: { i: InstanceDetail }) {
  const { t, locale } = useI18n();
  const size = (n: number) => formatSize(n, locale);
  const loads = useInstanceLoads();
  const load = loads.of(i);
  const used = load?.memory ?? i.usage?.memory;
  const cores = i.vcpu || loads.cores;
  const savable = i.ownership === "managed" && !i.parent;
  const { data: backups } = useQuery({ ...backupsQuery(i.name), enabled: savable });
  const over = backups?.items.filter((b) => b.status === "succeeded" || b.status === "failed") ?? [];
  const saved = over.find((b) => b.status === "succeeded" && !b.error);
  const cpu = load?.cpu !== undefined && cores ? load.cpu / cores : undefined;
  const memory = used && i.memory ? used / i.memory : undefined;
  if (cpu === undefined && !used && !i.health && !backups) return null;
  return (
    <Tiles label={t.detail.key}>
      {cpu !== undefined && (
        <Tile
          label={t.detail.usedCpu}
          part={cpu}
          note={i.vcpu ? t.detail.ofOneCpu(formatNumber(i.vcpu, locale)) : t.detail.ofNode}
        >
          {formatPercent(cpu * 100, locale)}
        </Tile>
      )}
      {!!used && (
        <Tile
          label={t.detail.usedMemory}
          part={memory}
          tone={memory && memory > 0.9 ? "warning" : undefined}
          note={i.memory ? t.detail.of(size(used), size(i.memory)) : t.detail.noLimit}
        >
          {memory === undefined ? size(used) : formatPercent(memory * 100, locale)}
        </Tile>
      )}
      {i.health && (
        <Tile label={t.detail.health}>
          <span
            className={
              i.health === "unhealthy" ? "text-danger" : i.health === "healthy" ? "text-success" : ""
            }
          >
            {t.detail.healthState[i.health]}
          </span>
        </Tile>
      )}
      {backups && (
        <Tile
          label={t.detail.lastBackup}
          note={over[0]?.status === "failed" && <span className="text-danger">{t.detail.backupFailed}</span>}
        >
          {saved ? formatMoment(saved.created_at, locale) : t.detail.noBackup}
        </Tile>
      )}
    </Tiles>
  );
}

/** The app that runs in it, and those that connect to that app. */
function UsedBy({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const { data: projects } = useQuery(projectsQuery);
  const apps = projects?.items.flatMap((p) => p.apps) ?? [];
  const own =
    i.ownership === "managed"
      ? apps.find((a) => a.instance === i.name || a.services?.some((s) => s.instance === i.name))
      : undefined;
  if (!own) return null;
  const lines = [
    { name: own.name, how: t.detail.runsApp },
    ...(own.used_by ?? []).map((name) => ({ name, how: t.detail.linkedApp })),
  ];
  return (
    <Card title={t.detail.usedBy}>
      <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
        {lines.map(({ name, how }) => (
          <li key={name} className="flex flex-wrap items-baseline gap-x-2.5">
            <Link
              href={appHref(name)}
              className="break-all font-semibold text-accent underline-offset-3 hover:underline"
            >
              {name}
            </Link>
            <span className="text-muted text-sm">{how}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Settings({ i }: { i: InstanceDetail }) {
  const { t, locale } = useI18n();
  const size = (n: number) => formatSize(n, locale);
  const facts: (Fact | false | undefined | "" | 0)[] = [
    { label: t.detail.memory, value: i.memory ? t.detail.atMost(size(i.memory)) : t.detail.noLimit },
    { label: t.detail.cpu, value: i.vcpu ? t.detail.vcpu(formatNumber(i.vcpu, locale)) : t.detail.noLimit },
    !!i.usage?.disk && { label: t.detail.disk, value: size(i.usage.disk) },
    !!i.restart && { label: t.detail.restart, value: t.detail.restartPolicy[i.restart] ?? i.restart },
    !!i.last_exit && {
      label: t.detail.lastExit,
      value: t.detail.exit(
        i.last_exit.code,
        formatMoment(i.last_exit.at, locale),
        !!i.last_exit.out_of_memory,
      ),
    },
    !!i.project && { label: t.detail.project, value: i.project },
    !!i.created_at && { label: t.detail.created, value: formatMoment(i.created_at, locale) },
    i.state === "running" &&
      !!i.started_at && { label: t.detail.started, value: formatMoment(i.started_at, locale) },
  ];
  return (
    <Card title={t.detail.settings}>
      <Facts items={facts.filter((f): f is Fact => !!f)} />
      {i.parent && <p className="m-0 pt-2 text-muted text-sm">{t.inside.counted(i.parent)}</p>}
    </Card>
  );
}

function Connections({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const list = (lines: string[] | undefined) =>
    lines?.length ? <Mono lines={lines} /> : <span className="text-muted">–</span>;
  return (
    <Card title={t.detail.connections}>
      <Facts
        items={[
          {
            label: t.detail.addresses,
            value: (
              <>
                {list(addressesOf(i))}
                <KeptAddress i={i} />
              </>
            ),
          },
          {
            label: t.detail.networks,
            value: list(i.networks?.map((n) => [n.name, n.mac].filter(Boolean).join(", "))),
          },
          {
            label: t.detail.ports,
            value: list(
              i.ports?.map((p) => {
                const inside = `${p.container}/${p.protocol ?? "tcp"}`;
                return p.host ? `${p.host_ip ? `${p.host_ip}:` : ""}${p.host} → ${inside}` : inside;
              }),
            ),
          },
          ...(i.type === "vm" && i.settings && !i.parent
            ? [
                {
                  label: t.config.fields.firewall.label,
                  value: i.settings.firewall ? t.detail.guarded(i.settings.open ?? []) : t.detail.unguarded,
                },
              ]
            : []),
          {
            label: t.detail.volumes,
            value: i.volumes?.length ? (
              <span className="flex flex-col gap-1">
                {i.volumes.map((v) => (
                  <span key={v.target} className="break-all font-mono text-sm">
                    {v.source ? `${v.source} → ${v.target}` : v.target}{" "}
                    {v.read_only && <Tag>{t.detail.readOnly}</Tag>}
                  </span>
                ))}
              </span>
            ) : (
              list(undefined)
            ),
          },
        ]}
      />
    </Card>
  );
}

const line = "flex flex-wrap gap-x-3.5 border-line border-t py-2.25 first:border-t-0";

/** Such as "script docker failed". */
const scriptEvent = (action: string, t: Messages) => {
  const [, name, status] = /^script (\S+) (\S+)$/.exec(action) ?? [];
  const word = t.library.status[status as ScriptRun["status"]];
  return name && word ? `${t.library.event(name)} : ${word.toLowerCase()}` : action;
};

/** What was asked of it, and what happened to it, newest first. */
function History({ i }: { i: InstanceDetail }) {
  const { t, locale } = useI18n();
  const lines: { key: string; at: string; content: ReactNode }[] = [
    ...(i.operations ?? []).map((operation) => {
      const o = toTask(operation, t, locale);
      return {
        key: o.id,
        at: operation.created_at,
        content: (
          <>
            <span className="min-w-0 flex-1 basis-40 break-words">
              {o.action} : {t.tasks[o.status]}
              {o.detail && <span className="block text-muted text-sm">{o.detail}</span>}
              {o.by && <span className="block text-muted text-sm">{o.by}</span>}
            </span>
            <span className="text-muted">{o.duration}</span>
          </>
        ),
      };
    }),
    ...(i.events ?? []).map((e, n) => ({
      key: `${e.time} ${n}`,
      at: e.time,
      content: (
        <span className="min-w-0 flex-1 basis-40 break-words">
          {t.event[e.action] ??
            (e.action.startsWith("drift: ")
              ? t.detail.driftEvent + driftText(e.action.slice(7), t, locale)
              : scriptEvent(e.action, t))}
        </span>
      ),
    })),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  return (
    <Card title={t.detail.history}>
      {lines.length ? (
        <ol className="m-0 list-none p-0">
          {lines.map((l) => (
            <li key={l.key} className={line}>
              <span className="w-32 flex-none text-muted">{formatMoment(l.at, locale)}</span>
              {l.content}
            </li>
          ))}
        </ol>
      ) : (
        <p className="m-0 text-muted">{t.detail.noEvents}</p>
      )}
    </Card>
  );
}
