import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, Ellipsis, Pencil, Power, Trash2 } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { ApiError, api, ask } from "@/api/client";
import { firewallQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import {
  driverName,
  type Firewall,
  type FirewallConfig,
  type FirewallRedirect,
  type FirewallRule,
  type FirewallTrial,
  moved,
  ruleSubject,
  sameConfig,
  underWay,
} from "@/app/firewall";
import { isRefusal } from "@/app/passwords";
import { useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button, IconButton } from "@/components/Button";
import { Card } from "@/components/Card";
import { CheckboxField, SelectField } from "@/components/Field";
import { Fold, Folds } from "@/components/Fold";
import { Menu } from "@/components/Menu";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { Tag, type Tone } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt } from "@/lib/format";
import { RedirectDialog, RuleDialog, TrialDialog } from "./FirewallDialogs";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

const tones: Record<FirewallRule["action"], Tone> = {
  allow: "info",
  deny: "danger",
  reject: "danger",
  limit: "warning",
};

export function FirewallPage() {
  const { t } = useI18n();
  useTitle(t.firewall.title);
  return (
    <>
      <SectionTabs />
      <Allowed need="admin" title={t.firewall.title}>
        <Everything />
      </Allowed>
    </>
  );
}

/** What waits for an answer stays on screen, wherever the page is. */
const bar = "sticky bottom-3 z-10 rounded-lg shadow-popup max-sm:bottom-20";

type Draft = { config: FirewallConfig; revision: string; lost: readonly string[] };
type Edit = (change: Partial<FirewallConfig>) => void;

function Everything() {
  const { t } = useI18n();
  const query = useQuery(firewallQuery);
  const { session } = useRights();
  const [draft, setDraft] = useState<Draft>();
  const [trying, setTrying] = useState(false);
  const f = query.data;
  const changed = !!f && !!draft && !sameConfig(draft.config, f.config);
  const config = changed ? draft.config : f?.config;
  const outdated = changed && draft.revision !== f.revision;
  const busy = underWay(f?.trial);
  const denied = session && session.actor.kind !== "account" ? t.firewall.needsAccount : undefined;
  const fixed = busy || outdated || !!denied;
  useTellUndone(f?.trial);

  return (
    <>
      <PageHeader title={t.firewall.title}>
        {f && !f.blocker && f.drivers.some((d) => d.installed) && (
          <Tag tone={f.config.enabled ? "info" : "warning"}>
            {f.config.enabled ? t.firewall.on : t.firewall.off}
          </Tag>
        )}
      </PageHeader>
      <p className="m-0 max-w-[80ch] text-muted">{t.firewall.intro}</p>
      {query.isError && !busy && <LoadFailure error={query.error} retry={query.refetch} />}
      {query.isPending && (
        <Card title={t.firewall.rules}>
          <Skeleton lines={5} />
        </Card>
      )}
      {f?.trial && !busy && <Progress trial={f.trial} denied={denied} />}
      {f?.blocker && (
        <Notice tone="warning" title={t.firewall.blocked(f.blocker)}>
          {t.firewall.blockedHint}
        </Notice>
      )}
      {denied && <Notice title={denied} />}
      {f && config && (
        <>
          {!f.blocker && !f.drivers.some((d) => d.installed) ? (
            <Card>
              <EmptyState title={t.firewall.none}>{t.firewall.noneHint}</EmptyState>
            </Card>
          ) : (
            !f.blocker && (
              <Editor
                f={f}
                config={config}
                fixed={fixed}
                lost={changed ? draft.lost : []}
                onDraft={(next, lost) =>
                  setDraft({
                    config: next,
                    revision: changed ? draft.revision : f.revision,
                    lost: lost ?? (changed ? draft.lost : []),
                  })
                }
              />
            )
          )}
          <Others items={f.others} />
          <Journal />
        </>
      )}
      {f?.trial && busy && (
        <div className={bar}>
          <Progress
            key={f.trial.id + f.trial.phase}
            trial={f.trial}
            denied={denied}
            away={query.isError || query.failureCount > 0}
          />
        </div>
      )}
      {changed && !busy && (
        <div className={bar}>
          <Notice
            tone={outdated ? "warning" : "info"}
            announce
            title={outdated ? t.firewall.outdated : t.firewall.draft}
            actions={
              <>
                {!outdated && (
                  <Button variant="primary" denied={denied} onClick={() => setTrying(true)}>
                    {t.firewall.try}
                  </Button>
                )}
                <Button onClick={() => setDraft(undefined)}>{t.firewall.forget}</Button>
              </>
            }
          >
            {outdated ? t.firewall.outdatedHint : t.firewall.draftHint}
          </Notice>
        </div>
      )}
      {trying && changed && (
        <TrialDialog
          config={draft.config}
          revision={draft.revision}
          onClose={() => setTrying(false)}
          onStarted={() => {
            setTrying(false);
            setDraft(undefined);
          }}
        />
      )}
    </>
  );
}

function Editor({
  f,
  config,
  fixed,
  lost,
  onDraft,
}: {
  f: Firewall;
  config: FirewallConfig;
  fixed: boolean;
  lost: readonly string[];
  onDraft: (config: FirewallConfig, lost?: readonly string[]) => void;
}) {
  const edit: Edit = (change) => onDraft({ ...config, ...change });
  const driver = f.drivers.find((d) => d.name === config.driver);
  return (
    <>
      <Settings f={f} config={config} fixed={fixed} lost={lost} edit={edit} onDraft={onDraft} />
      <Rules config={config} driver={driver} fixed={fixed} edit={edit} />
      {driver?.redirects && <Redirects items={config.redirects ?? []} fixed={fixed} edit={edit} />}
    </>
  );
}

function Settings({
  f,
  config,
  fixed,
  lost,
  edit,
  onDraft,
}: {
  f: Firewall;
  config: FirewallConfig;
  fixed: boolean;
  lost: readonly string[];
  edit: Edit;
  onDraft: (config: FirewallConfig, lost?: readonly string[]) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const errorText = useErrorText();
  const [translating, setTranslating] = useState(false);
  const say = t.firewall;
  const driver = f.drivers.find((d) => d.name === config.driver);

  const choose = async (name: string) => {
    if (name === config.driver) return;
    // Back to the program of the node: nothing was lost.
    if (name === f.config.driver) return onDraft(f.config, []);
    setTranslating(true);
    try {
      const next = await ask(api.GET("/firewall/translation", { params: { query: { driver: name } } }));
      onDraft(next.config, next.lost);
    } catch (error) {
      toast.failure(say.change.failed, errorText(error));
    } finally {
      setTranslating(false);
    }
  };
  const fate = (key: keyof FirewallConfig["defaults"], hint?: string) => (
    <SelectField
      label={say.defaults[key]}
      hint={hint}
      disabled={fixed}
      value={config.defaults[key]}
      options={(key === "published"
        ? (["allow", "deny"] as const)
        : (["allow", "deny", "reject"] as const)
      ).map((value) => ({ value, label: say.action[value], note: say.actionHint[value] }))}
      onValueChange={(value) => edit({ defaults: { ...config.defaults, [key]: value } })}
    />
  );
  return (
    <Card title={say.settings}>
      <div className="flex flex-col gap-5">
        <CheckboxField
          label={say.active}
          checked={config.enabled}
          disabled={fixed}
          onCheckedChange={(enabled) => edit({ enabled })}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <SelectField
            label={say.driver}
            hint={say.driverHint}
            disabled={fixed || translating}
            value={config.driver}
            options={f.drivers.map((d) => ({
              value: d.name,
              label: driverName(d.name),
              disabled: !d.installed,
              note: d.installed ? undefined : say.missing(d.package),
            }))}
            onValueChange={choose}
          />
          <SelectField
            label={say.logging}
            disabled={fixed}
            value={config.logging}
            options={(driver?.logging ?? [config.logging]).map((value) => ({
              value,
              label: say.levels[value] ?? value,
            }))}
            onValueChange={(logging) => edit({ logging })}
          />
        </div>
        {lost.length > 0 && (
          <Notice tone="warning" announce title={say.change.lost(driverName(config.driver))}>
            {say.change.lostHint}
            <ul className="m-0 mt-1 list-none p-0 font-mono text-sm">
              {lost.map((rule) => (
                <li key={rule} className="break-words">
                  {rule}
                </li>
              ))}
            </ul>
          </Notice>
        )}
        <fieldset className="m-0 min-w-0 border-0 p-0">
          <legend className="mb-3 p-0 font-semibold">{say.defaultsTitle}</legend>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {fate("in")}
            {fate("published", say.publishedHint)}
            {fate("out")}
            {fate("forward", say.forwardHint)}
          </div>
        </fieldset>
      </div>
    </Card>
  );
}

type Numbered<T> = { n: number; one: T };
const numbered = <T,>(list: readonly T[]): Numbered<T>[] => list.map((one, i) => ({ n: i + 1, one }));

function Rules({
  config,
  driver,
  fixed,
  edit,
}: {
  config: FirewallConfig;
  driver?: Firewall["drivers"][number];
  fixed: boolean;
  edit: Edit;
}) {
  const { t } = useI18n();
  const say = t.firewall;
  const rules = config.rules ?? [];
  const [open, setOpen] = useState<{ n?: number; rule: FirewallRule }>();
  const put = (n: number, rule: FirewallRule) =>
    edit({ rules: rules.map((r, i) => (i === n - 1 ? rule : r)) });
  const end = (none: string, address?: string, ports?: string, card?: string) => (
    <span className="break-words">
      {address || none}
      {ports && <span className="text-muted">, {say.fromPorts(ports)}</span>}
      {card && <span className="text-muted">, {say.byCard(card)}</span>}
    </span>
  );
  const columns: Column<Numbered<FirewallRule>>[] = [
    { id: "place", header: say.columns.place, width: "3.5rem", cell: ({ n }) => n },
    {
      id: "what-action",
      header: say.columns.action,
      width: "9.5rem",
      cell: ({ one: r }) => (
        <span className="flex flex-wrap items-center gap-1.5">
          {!r.foreign && <Tag tone={r.disabled ? "neutral" : tones[r.action]}>{say.action[r.action]}</Tag>}
          {r.disabled && <span className="text-muted text-sm">{say.disabled}</span>}
          {r.foreign && <span className="text-muted text-sm">{say.foreign(driverName(config.driver))}</span>}
        </span>
      ),
    },
    {
      id: "what",
      header: say.columns.what,
      cell: ({ one: r }) =>
        r.foreign ? (
          <span className="break-all font-mono text-sm">{r.foreign}</span>
        ) : (
          <span>
            <span className="font-medium">{r.app ?? ruleSubject(t, r)}</span>
            <span className="text-muted">
              , {say.direction[r.direction].toLowerCase()}
              {r.family && !r.from && !r.to && `, ${say.families[r.family]}`}
            </span>
          </span>
        ),
    },
    {
      id: "who",
      header: say.columns.who,
      width: "11rem",
      cell: ({ one: r }) => !r.foreign && end(say.anyone, r.from, r.source_ports, r.enter),
    },
    {
      id: "where",
      header: say.columns.where,
      width: "10.5rem",
      cell: ({ one: r }) => !r.foreign && end(say.anywhere, r.to, undefined, r.leave),
    },
    {
      id: "note",
      header: say.columns.note,
      width: "10rem",
      cell: ({ one: r }) => <span className="break-words text-muted">{r.comment}</span>,
    },
    {
      id: "actions",
      header: "",
      width: "3.5rem",
      align: "end",
      cell: ({ n, one: r }) => (
        <Menu
          trigger={
            <IconButton label={say.actionsOf(n)} size="sm" disabled={fixed}>
              <Ellipsis aria-hidden size={18} />
            </IconButton>
          }
          actions={[
            {
              label: say.edit,
              icon: <Pencil aria-hidden size={16} />,
              denied: r.foreign ? say.foreignHint : undefined,
              onSelect: () => setOpen({ n, rule: r }),
            },
            {
              label: say.up,
              icon: <ArrowUp aria-hidden size={16} />,
              disabled: n === 1,
              onSelect: () => edit({ rules: moved(rules, n - 1, n - 2) }),
            },
            {
              label: say.down,
              icon: <ArrowDown aria-hidden size={16} />,
              disabled: n === rules.length,
              onSelect: () => edit({ rules: moved(rules, n - 1, n) }),
            },
            ...(r.foreign
              ? []
              : [
                  {
                    label: r.disabled ? say.enable : say.disable,
                    icon: <Power aria-hidden size={16} />,
                    onSelect: () => put(n, { ...r, disabled: !r.disabled || undefined }),
                  },
                ]),
            {
              label: say.remove,
              icon: <Trash2 aria-hidden size={16} />,
              danger: true,
              onSelect: () => edit({ rules: rules.filter((_, i) => i !== n - 1) }),
            },
          ]}
        />
      ),
    },
  ];
  return (
    <Card
      title={say.rules}
      note={say.rulesNote}
      flush
      actions={
        <Button
          size="sm"
          disabled={fixed}
          onClick={() => setOpen({ rule: { action: "allow", direction: "in", protocol: "tcp" } })}
        >
          {say.add}
        </Button>
      }
    >
      {rules.length ? (
        <Table
          label={say.rules}
          columns={columns}
          rows={numbered(rules)}
          rowKey={({ n }) => String(n)}
          minWidth={860}
        />
      ) : (
        <EmptyState title={say.noRules}>{say.noRulesHint}</EmptyState>
      )}
      {open && (
        <RuleDialog
          title={open.n ? say.editTitle(open.n) : say.addTitle}
          rule={open.rule}
          driver={driver}
          onClose={() => setOpen(undefined)}
          onSave={(rule) => {
            setOpen(undefined);
            open.n ? put(open.n, rule) : edit({ rules: [...rules, rule] });
          }}
        />
      )}
    </Card>
  );
}

function Redirects({
  items,
  fixed,
  edit,
}: {
  items: readonly FirewallRedirect[];
  fixed: boolean;
  edit: Edit;
}) {
  const { t } = useI18n();
  const say = t.firewall;
  const [open, setOpen] = useState(false);
  const columns: Column<Numbered<FirewallRedirect>>[] = [
    {
      id: "port",
      header: say.redirectPort,
      width: "10rem",
      cell: ({ one: r }) => <span className="font-mono text-sm">{`${r.port}/${r.protocol}`}</span>,
    },
    {
      id: "to",
      header: say.redirectTo,
      cell: ({ one: r }) => <span className="break-all font-mono text-sm">{r.to}</span>,
    },
    { id: "from", header: say.from, cell: ({ one: r }) => r.from || say.anyone },
    {
      id: "note",
      header: say.columns.note,
      cell: ({ one: r }) => <span className="text-muted">{r.comment}</span>,
    },
    {
      id: "actions",
      header: "",
      width: "3.5rem",
      align: "end",
      cell: ({ n, one: r }) => (
        <IconButton
          label={say.removeRedirect(`${r.port}/${r.protocol}`)}
          size="sm"
          disabled={fixed}
          onClick={() => edit({ redirects: items.filter((_, i) => i !== n - 1) })}
        >
          <Trash2 aria-hidden size={16} />
        </IconButton>
      ),
    },
  ];
  return (
    <Card
      title={say.redirects}
      note={say.redirectsNote}
      flush
      actions={
        <Button size="sm" disabled={fixed} onClick={() => setOpen(true)}>
          {say.addRedirect}
        </Button>
      }
    >
      {items.length ? (
        <Table label={say.redirects} columns={columns} rows={numbered(items)} rowKey={({ n }) => String(n)} />
      ) : (
        <EmptyState title={say.noRedirects}>{say.noRedirectsHint}</EmptyState>
      )}
      {open && (
        <RedirectDialog
          onClose={() => setOpen(false)}
          onSave={(one) => {
            setOpen(false);
            edit({ redirects: [...items, one] });
          }}
        />
      )}
    </Card>
  );
}

function Others({ items }: { items: Firewall["others"] }) {
  const { t } = useI18n();
  const [open, setOpen] = useState("");
  if (!items.length) return null;
  return (
    <section aria-label={t.firewall.others} className="flex flex-col gap-2">
      <h2 className="heading m-0 text-lg">{t.firewall.others}</h2>
      <p className="m-0 text-muted text-sm">{t.firewall.othersNote}</p>
      <Folds>
        {items.map((o) => {
          const key = `${o.owner ?? ""} ${o.table}`;
          return (
            <Fold
              key={key}
              title={t.firewall.owner(o.owner ?? "")}
              summary={`${o.table}, ${t.firewall.count(o.lines.length)}`}
              open={open === key}
              onOpenChange={(on) => setOpen(on ? key : "")}
            >
              <ul className="m-0 flex list-none flex-col gap-1 p-0 font-mono text-sm">
                {o.lines.map((line, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: the same rule may be there twice
                  <li key={i} className="break-words">
                    {line}
                  </li>
                ))}
              </ul>
            </Fold>
          );
        })}
      </Folds>
    </section>
  );
}

function Journal() {
  const { t, locale } = useI18n();
  const say = t.firewall;
  const errorText = useErrorText();
  const [asked, setAsked] = useState(false);
  const log = useQuery({
    queryKey: ["firewall-log"],
    queryFn: () => ask(api.GET("/firewall/log")),
    enabled: asked,
    gcTime: 0,
    retry: false,
  });
  type Line = Numbered<NonNullable<typeof log.data>["items"][number]>;
  const columns: Column<Line>[] = [
    { id: "at", header: say.journalColumns.at, width: "11rem", cell: ({ one: e }) => formatAt(e.at, locale) },
    {
      id: "result",
      header: say.journalColumns.result,
      width: "7rem",
      cell: ({ one: e }) => (
        <Tag tone={e.passed ? "info" : "danger"}>{e.passed ? say.passed : say.stopped}</Tag>
      ),
    },
    {
      id: "port",
      header: say.journalColumns.port,
      width: "8rem",
      cell: ({ one: e }) => (
        <span className="font-mono text-sm">{[e.port, e.protocol].filter(Boolean).join("/")}</span>
      ),
    },
    {
      id: "from",
      header: say.journalColumns.from,
      cell: ({ one: e }) => <span className="break-all">{e.from}</span>,
    },
    {
      id: "to",
      header: say.journalColumns.to,
      cell: ({ one: e }) => <span className="break-all">{e.to}</span>,
    },
    { id: "card", header: say.journalColumns.card, width: "7rem", cell: ({ one: e }) => e.enter || e.leave },
  ];
  let body: ReactNode = null;
  if (log.isError)
    body = (
      <div className="px-5 pb-5">
        <Notice tone="warning" announce title={say.journalFailed}>
          {errorText(log.error)}
        </Notice>
      </div>
    );
  else if (log.data)
    body = log.data.items.length ? (
      <Table
        label={say.journal}
        columns={columns}
        rows={numbered(log.data.items)}
        rowKey={({ n }) => String(n)}
      />
    ) : (
      <EmptyState title={say.noJournal}>{say.noJournalHint}</EmptyState>
    );
  return (
    <Card
      title={say.journal}
      note={say.journalNote}
      flush
      actions={
        <Button size="sm" busy={log.isFetching} onClick={() => (asked ? log.refetch() : setAsked(true))}>
          {say.readJournal}
        </Button>
      }
    >
      {body ?? <div className="pb-2" />}
    </Card>
  );
}

/** What becomes of the last change. */
/** Says that a change goes back to those who are far from the top of the page. */
function useTellUndone(trial?: FirewallTrial) {
  const { t } = useI18n();
  const toast = useToast();
  const followed = useRef<string>(undefined);
  useEffect(() => {
    if (underWay(trial)) followed.current = trial?.id;
    else if (trial && followed.current === trial.id) {
      followed.current = undefined;
      const say = t.firewall;
      if (trial.phase === "broken") toast.failure(say.phase.broken, say.phase.brokenHint);
      else if (trial.cause !== "canceled")
        toast.failure(say.phase.undone, say.causes[trial.cause ?? "failed"]);
    }
  }, [trial, t, toast]);
}

function Progress({
  trial,
  denied,
  away,
}: {
  trial: FirewallTrial;
  denied?: string;
  /** The server does not answer. */
  away?: boolean;
}) {
  const { t } = useI18n();
  const say = t.firewall;
  if (away)
    return (
      <Notice tone="warning" announce title={say.phase.away}>
        {say.phase.awayHint}
      </Notice>
    );
  if (trial.phase === "waiting") return <Question trial={trial} denied={denied} />;
  const reason = trial.reason && trial.cause !== "expired" && trial.cause !== "canceled" && (
    <div lang="en" className="mt-1 break-words font-mono text-sm">
      {trial.reason}
    </div>
  );
  if (trial.phase === "undone")
    return (
      <Notice tone="warning" announce title={say.phase.undone}>
        {say.causes[trial.cause ?? "failed"]}
        {reason}
      </Notice>
    );
  if (trial.phase === "broken")
    return (
      <Notice tone="danger" announce title={say.phase.broken}>
        {say.phase.brokenHint}
        {reason}
      </Notice>
    );
  return (
    <Notice announce title={say.phase[trial.phase]}>
      {say.phase.applyingHint}
    </Notice>
  );
}

const pause = (ms: number) => new Promise((done) => setTimeout(done, ms));

/**
 * Keeps the change through a connection that opened after it. The server closes each older
 * one that asks: the browser, which may have several, ends up opening another.
 */
async function keepThroughANewConnection(trial: string, signal: AbortSignal) {
  for (let tries = 0; ; tries++) {
    try {
      return await ask(api.POST("/firewall/keep", { body: { trial }, signal }));
    } catch (error) {
      if (!isRefusal(error, "old_connection") || tries >= 9) throw error;
      await pause(200);
    }
  }
}

function Question({ trial, denied }: { trial: FirewallTrial; denied?: string }) {
  const { t } = useI18n();
  const say = t.firewall;
  const toast = useToast();
  const errorText = useErrorText();
  const client = useQueryClient();
  const [busy, setBusy] = useState<"keep" | "undo">();
  const [left, setLeft] = useState(trial.remaining ?? 0);
  useEffect(() => {
    const end = Date.now() + (trial.remaining ?? 0) * 1000;
    setLeft(trial.remaining ?? 0);
    const timer = setInterval(() => setLeft(Math.max(0, Math.round((end - Date.now()) / 1000))), 1000);
    return () => clearInterval(timer);
  }, [trial.remaining]);

  const settle = async (choice: "keep" | "undo") => {
    setBusy(choice);
    try {
      const next = await (choice === "keep"
        ? keepThroughANewConnection(trial.id, AbortSignal.timeout(15_000))
        : ask(api.POST("/firewall/undo", { body: { trial: trial.id } })));
      client.setQueryData(firewallQuery.queryKey, next);
      if (choice === "keep") toast.success(say.kept);
    } catch (error) {
      const lost = choice === "keep" && error instanceof ApiError && error.code === "unreachable";
      toast.failure(say.settleFailed, lost ? say.unreachable : errorText(error));
      client.invalidateQueries({ queryKey: firewallQuery.queryKey });
    } finally {
      setBusy(undefined);
    }
  };
  return (
    <Notice
      tone="warning"
      title={say.phase.waiting}
      actions={
        <>
          <Button
            variant="primary"
            denied={denied}
            busy={busy === "keep"}
            disabled={!!busy}
            onClick={() => settle("keep")}
          >
            {say.keep}
          </Button>
          <Button denied={denied} busy={busy === "undo"} disabled={!!busy} onClick={() => settle("undo")}>
            {say.undo}
          </Button>
        </>
      }
    >
      <span role="status">{say.phase.waitingHint}</span> {say.phase.left(left)}
    </Notice>
  );
}
