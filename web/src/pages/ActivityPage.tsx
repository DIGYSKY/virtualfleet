import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import clsx from "clsx";
import { ChevronDown, ChevronRight } from "lucide-react";
import { Fragment, type ReactNode, useEffect, useId, useState } from "react";
import type { Actor, AuditEntry, Operation } from "@/api/client";
import { auditQuery, pastOperationsQuery } from "@/api/queries";
import { causeText } from "@/app/causes";
import { actorName } from "@/app/rights";
import { isSetting, settingLabel, settingText } from "@/app/settingText";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { SearchField, SelectField } from "@/components/Field";
import { EmptyState, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { type Locale, type Messages, useI18n } from "@/i18n/i18n";
import { formatAt, formatDuration, formatMoment } from "@/lib/format";
import { usePhone } from "@/lib/phone";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

type View = "activity" | "audit";

/** `who` is the kind of the author, then their name. `bad` only keeps the failures or the refusals. */
export type ActivitySearch = { view?: "audit"; q?: string; who?: string; bad?: true };

export const readActivitySearch = (search: Record<string, unknown>): ActivitySearch => ({
  ...(search.view === "audit" && { view: "audit" }),
  ...(!!search.q && { q: String(search.q) }),
  ...(!!search.who && { who: String(search.who) }),
  ...(!!search.bad && { bad: true }),
});

export function ActivityPage() {
  const { t } = useI18n();
  const { view = "activity" } = useSearch({ from: "/activity" });
  const navigate = useNavigate({ from: "/activity" });
  useTitle(t.activity.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.activity.title}>
        <SegmentedControl
          label={t.activity.view}
          value={view as View}
          onValueChange={(next) => navigate({ search: next === "audit" ? { view: "audit" } : {} })}
          segments={(["activity", "audit"] as const).map((value) => ({
            value,
            label: t.activity.views[value],
          }))}
        />
      </PageHeader>
      {view === "audit" ? (
        <Allowed need="admin" title={t.activity.denied}>
          <Audit />
        </Allowed>
      ) : (
        <Activity />
      )}
    </>
  );
}

const keyOf = (a: Actor) => `${a.kind}:${a.name ?? ""}`;

function toActor(who = ""): Actor | undefined {
  const [kind, ...name] = who.split(":");
  return kind ? { kind: kind as Actor["kind"], name: name.join(":") } : undefined;
}

type Line = {
  id: string;
  time: string;
  who: string;
  action: string;
  target: string;
  result: string;
  tone: string;
  details: ReactNode;
};

const taskTones = {
  pending: "text-muted",
  running: "text-warning",
  succeeded: "text-success",
  failed: "text-danger",
};
const auditTones = {
  done: "text-success",
  running: "text-warning",
  refused: "text-warning",
  failed: "text-danger",
};

/** The operations: what changed, and how it went. Everyone may read them. */
function Activity() {
  const { t, locale } = useI18n();
  const { q = "", who, bad } = useSearch({ from: "/activity" });
  const list = useQuery(pastOperationsQuery);
  const items = list.data?.items ?? [];
  const words = q.trim().toLowerCase();
  const name = (o: Operation) => (o.actor ? actorName(o.actor, t) : "–");
  const found = items
    .filter((o) => !who || (o.actor && keyOf(o.actor) === who))
    .filter((o) => `${t.operation[o.action]} ${o.instance} ${name(o)}`.toLowerCase().includes(words));
  const failed = found.filter((o) => o.status === "failed");
  const actors = new Map(items.flatMap((o) => (o.actor ? [[keyOf(o.actor), o.actor] as const] : [])));
  return (
    <>
      <Filters
        actors={[...actors.values()]}
        total={list.data && found.length}
        bad={list.data && failed.length}
        badLabel={t.activity.failures}
      />
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.activity.activity} note={t.activity.activityNote} flush>
        <Lines
          loading={list.isPending}
          empty={!items.length}
          lines={(bad ? failed : found).map((o) => ({
            id: o.id,
            time: formatMoment(o.created_at, locale),
            who: name(o),
            action: t.operation[o.action],
            target: o.instance,
            result: t.activity.taskResults[o.status],
            tone: taskTones[o.status],
            details: (
              <Facts
                items={[
                  ...(o.finished_at
                    ? [{ label: t.activity.lasted, value: formatDuration(o.created_at, o.finished_at) }]
                    : []),
                  ...(o.error
                    ? [
                        {
                          label: t.activity.message,
                          value: (
                            <>
                              {causeText(t, o.error)}
                              {causeText(t, o.error) !== o.error && (
                                <span className="block text-muted text-sm">{o.error}</span>
                              )}
                            </>
                          ),
                        },
                      ]
                    : []),
                  { label: t.activity.detail.type as string, value: t.type[o.type as keyof typeof t.type] },
                ]}
              />
            ),
          }))}
        />
      </Card>
    </>
  );
}

const actionText = (action: string, t: Messages) => t.activity.actions[action] ?? action;

function Audit() {
  const { t, locale } = useI18n();
  const { q = "", who, bad } = useSearch({ from: "/activity" });
  const words = useSettled(q.trim());
  // The server only knows the actions by their names in the API.
  const actions = words
    ? Object.keys(t.activity.actions).filter((a) =>
        actionText(a, t).toLowerCase().includes(words.toLowerCase()),
      )
    : [];
  const list = useInfiniteQuery(
    auditQuery({ q: words, actions, actor: toActor(who), result: bad ? "refused" : undefined }),
  );
  const pages = list.data?.pages ?? [];
  const items = pages.flatMap((p) => p.items);
  return (
    <>
      <Filters
        actors={pages[0]?.actors ?? []}
        total={pages[0]?.total}
        bad={pages[0]?.refused}
        badLabel={t.activity.refusals}
      />
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card title={t.activity.audit} note={t.activity.auditNote} flush>
        <Lines
          loading={list.isPending}
          empty={!words && !who && !bad && !items.length}
          lines={items.map((e) => ({
            id: String(e.id),
            time: formatMoment(e.time, locale),
            who: actorName(e.actor, t),
            action: actionText(e.action, t),
            target: e.target ?? "",
            result: t.activity.results[e.result],
            tone: auditTones[e.result],
            details: <Details e={e} />,
          }))}
        />
        {list.hasNextPage && (
          <div className="flex justify-center border-line border-t p-3">
            <Button busy={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>
              {t.activity.more}
            </Button>
          </div>
        )}
      </Card>
    </>
  );
}

/** The value, once the typing stops. */
function useSettled(value: string) {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), 250);
    return () => clearTimeout(timer);
  }, [value]);
  return settled;
}

function Filters({
  actors,
  total,
  bad,
  badLabel,
}: {
  actors: readonly Actor[];
  total?: number;
  bad?: number;
  badLabel: string;
}) {
  const { t } = useI18n();
  const search = useSearch({ from: "/activity" });
  const navigate = useNavigate({ from: "/activity" });
  const change = (next: Partial<Record<keyof ActivitySearch, unknown>>, replace = false) =>
    navigate({ search: readActivitySearch({ ...search, ...next }), replace });
  const options = actors.map((a) => ({ value: keyOf(a), label: actorName(a, t) }));
  const chosen = toActor(search.who);
  if (chosen && !options.some((o) => o.value === search.who)) {
    options.push({ value: keyOf(chosen), label: actorName(chosen, t) });
  }
  return (
    <div className="flex flex-wrap items-center gap-2">
      <SearchField
        className="flex-1 basis-64"
        label={t.activity.search}
        value={search.q ?? ""}
        onValueChange={(q) => change({ q }, true)}
      />
      <SelectField
        quietLabel
        className="w-60 max-sm:w-full"
        label={t.activity.who}
        options={[{ value: "", label: t.activity.everyone }, ...options]}
        value={search.who ?? ""}
        onValueChange={(who) => change({ who })}
      />
      <SegmentedControl
        look="separate"
        label={t.activity.filter}
        value={search.bad ? "bad" : "all"}
        onValueChange={(next) => change({ bad: next === "bad" })}
        segments={[
          { value: "all", label: t.activity.all, count: total },
          { value: "bad", label: badLabel, count: bad },
        ]}
      />
    </div>
  );
}

const cell = "border-line border-t px-3 py-1 font-normal";

/** One line for each event, which opens on what else is known. */
function Lines({ lines, loading, empty }: { lines: readonly Line[]; loading: boolean; empty: boolean }) {
  const { t } = useI18n();
  const id = useId();
  const { view } = useSearch({ from: "/activity" });
  const navigate = useNavigate({ from: "/activity" });
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const phone = usePhone();
  const toggle = (line: string) => {
    const next = new Set(open);
    if (!next.delete(line)) next.add(line);
    setOpen(next);
  };
  if (loading) {
    return (
      <div className="px-5 pb-5">
        <Skeleton lines={6} />
      </div>
    );
  }
  if (!lines.length) {
    return empty ? (
      <EmptyState title={t.activity.empty} />
    ) : (
      <EmptyState
        title={t.activity.noMatch}
        action={
          <Button onClick={() => navigate({ search: view ? { view } : {} })}>{t.activity.clear}</Button>
        }
      >
        {t.activity.noMatchHint}
      </EmptyState>
    );
  }
  const { title, time, who, action, target, result } = t.activity;
  const columns = [
    { label: time, width: "w-44" },
    { label: who, width: "w-48" },
    { label: action, width: "" },
    { label: target, width: "w-48" },
    { label: result, width: "w-28" },
  ];
  if (phone) {
    return (
      <ul aria-label={title} className="m-0 list-none p-0">
        {lines.map((l) => {
          const shown = open.has(l.id);
          const details = `${id}-${l.id}`;
          return (
            <li key={l.id} className="border-line border-t">
              <button
                type="button"
                aria-expanded={shown}
                aria-controls={shown ? details : undefined}
                onClick={() => toggle(l.id)}
                className="flex min-h-12 w-full items-center gap-3 px-4 py-1.5 text-left hover:bg-hover focus-visible:-outline-offset-3"
              >
                <span className="min-w-0 flex-1 break-words">
                  <span className="block">
                    {l.action} <span className="font-mono text-sm">{l.target}</span>
                  </span>
                  <span className="block text-muted text-sm">
                    {l.time}, {l.who}
                  </span>
                </span>
                <span className={clsx("flex-none font-semibold text-sm", l.tone)}>{l.result}</span>
                <ChevronRight
                  aria-hidden
                  size={16}
                  className={clsx("flex-none text-muted", shown && "rotate-90")}
                />
              </button>
              {shown && (
                <div id={details} className="bg-canvas px-4 py-2">
                  {l.details}
                </div>
              )}
            </li>
          );
        })}
      </ul>
    );
  }
  return (
    // biome-ignore lint/a11y/noNoninteractiveTabindex: a box that scrolls must be reachable by keyboard
    <section aria-label={title} tabIndex={0} className="overflow-x-auto focus-visible:-outline-offset-3">
      <table className="w-full min-w-200 table-fixed border-separate border-spacing-0 text-left">
        <thead>
          <tr>
            {columns.map((c) => (
              <th
                key={c.label}
                scope="col"
                className={clsx("h-9.5 px-3 font-normal text-muted text-xs", c.width)}
              >
                {c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {lines.map((l) => {
            const shown = open.has(l.id);
            const Chevron = shown ? ChevronDown : ChevronRight;
            const details = `${id}-${l.id}`;
            return (
              <Fragment key={l.id}>
                <tr className="hover:bg-hover">
                  <td className={clsx(cell, "pl-1.5")}>
                    <button
                      type="button"
                      aria-expanded={shown}
                      aria-controls={shown ? details : undefined}
                      aria-label={`${l.time}, ${t.activity.details(`${l.action} ${l.target}`.trim())}`}
                      onClick={() => toggle(l.id)}
                      className="flex min-h-8.5 items-center gap-1.5 rounded-sm px-1.5 hover:bg-track"
                    >
                      <Chevron aria-hidden size={16} className="flex-none text-muted" />
                      {l.time}
                    </button>
                  </td>
                  <td className={clsx(cell, "break-words")}>{l.who}</td>
                  <td className={clsx(cell, "break-words")}>{l.action}</td>
                  <td className={clsx(cell, "break-all font-mono text-sm")}>{l.target || "–"}</td>
                  <td className={clsx(cell, "font-semibold", l.tone)}>{l.result}</td>
                </tr>
                {shown && (
                  <tr id={details}>
                    <td colSpan={columns.length} className="bg-canvas px-10 py-2">
                      {l.details}
                    </td>
                  </tr>
                )}
              </Fragment>
            );
          })}
        </tbody>
      </table>
    </section>
  );
}

/** A length as Go writes it, « 1h2m3s », in our words. */
function toDuration(text: string) {
  const [, h = 0, m = 0, s = 0] = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/.exec(text) ?? [];
  const length = (+h * 3600 + +m * 60 + +s) * 1000;
  return formatDuration(new Date(0).toISOString(), new Date(length).toISOString());
}

/** Refused for a wrong password, or because the caller is not a person: any role may do it. */
const personal = new Set(["setUp", "changePassword", "prepareTotp", "enableTotp", "disableTotp"]);

const roleRefused = (e: AuditEntry) =>
  e.code === "forbidden" && !!e.role && !personal.has(e.action) && !e.details?.needs;

const explained = (e: AuditEntry) => roleRefused(e) || !!e.details?.needs || e.code === "code_required";

/** What an entry says in one sentence, when its parameters are not enough. */
function sentence(e: AuditEntry, t: Messages) {
  const d = e.details ?? {};
  const role = (name = "") => t.roles[name as "viewer" | "operator" | "admin"] ?? name;
  if (d.blocked) return t.activity.blocked;
  if (d.needs === "person" && e.actor.kind === "agent") return t.activity.agentOnly;
  if (d.needs === "person") return t.activity.personOnly;
  if (e.code === "code_required") return t.activity.halfLogin;
  if (roleRefused(e)) return t.activity.roleForbids(role(e.role), actionText(e.action, t));
  if (e.result !== "done") return undefined;
  if (e.action === "changeAccount" && d.from) return t.activity.becomes(role(d.from), role(d.role));
  if (e.action === "closeConsole" && d.lasted) return t.activity.console(toDuration(d.lasted));
  if (e.action === "openConsole") return t.activity.consoleOpened;
}

/** Already in the sentence, or of no use. */
const said = new Set(["blocked", "from", "lasted", "needs"]);

function detailText(key: string, value: string, t: Messages, locale: Locale) {
  if (key === "role") return t.roles[value as "viewer" | "operator" | "admin"] ?? value;
  if (key === "expires") return value === "never" ? t.tokens.eternal : formatAt(value, locale);
  if (key === "type") return t.type[value as "vm" | "ctr"] ?? value;
  if (key === "with" && value === "token") return t.actors.admin_token;
  if (isSetting(key, t)) return auditedSetting(key, value, t, locale);
  if (key === "mode") return t.console.modes[value as keyof typeof t.console.modes] ?? value;
  return value;
}

/** The audit keeps the words of a change, or JSON for what has none. */
function auditedSetting(name: string, value: string, t: Messages, locale: Locale) {
  if (value === "default") return t.config.usual;
  if (value === "changed") return t.config.hidden;
  if (["env", "env_secrets", "file_secrets"].includes(name)) return value;
  try {
    return settingText(name, JSON.parse(value), t, locale);
  } catch {
    return settingText(name, value, t, locale);
  }
}

function Details({ e }: { e: AuditEntry }) {
  const { t, locale } = useI18n();
  const text = sentence(e, t);
  const facts = Object.entries(e.details ?? {})
    .filter(([key]) => !said.has(key) && !(key === "role" && e.details?.from))
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([key, value]) => ({
      label: key === "role" ? t.roles.label : (t.activity.detail[key] ?? settingLabel(key, t)),
      value: <span className="break-all">{detailText(key, value, t, locale)}</span>,
    }));
  const origin = [
    e.actor.kind !== "routine" && t.activity.via[e.via],
    (e.actor.kind === "token" || e.actor.kind === "agent") && actorName(e.actor, t),
    e.address,
  ].filter(Boolean);
  return (
    <>
      {text && <p className="m-0 py-1.5 font-medium">{text}</p>}
      <Facts
        items={[
          { label: t.activity.origin, value: origin.join(", ") },
          ...facts,
          ...(e.message && !explained(e) ? [{ label: t.activity.message, value: e.message }] : []),
        ]}
      />
    </>
  );
}
