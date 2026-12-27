import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter } from "@tanstack/react-router";
import clsx from "clsx";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { ApiError, api, ask, type Entrypoint, type EntrypointInstance, type Scaling } from "@/api/client";
import {
  entrypointHistoryQuery,
  entrypointQuery,
  entrypointsQuery,
  instanceQuery,
  nodeQuery,
} from "@/api/queries";
import { useAct, useErrorText, useFollow } from "@/app/actions";
import { CreateEntrypoint, Fields, Verifications } from "@/app/CreateEntrypoint";
import { lookOf, needsRepair } from "@/app/domains";
import {
  BalancingFields,
  CapacityFields,
  CertificateFields,
  HealthFields,
  ListenFields,
  TargetFields,
  useScaling,
  VisitorFields,
} from "@/app/EntrypointFields";
import {
  available,
  type Balancing,
  balancingOf,
  type Capacity,
  capacityOf,
  checkBalancing,
  checkCapacity,
  checkListen,
  errorShare,
  healthOf,
  isWeb,
  type Listen,
  listenCommand,
  listening,
  listenOf,
  needsAttention,
  roleLooks,
  sameBalancing,
  sameCapacity,
  sameGroups,
  scaleCommand,
  setCommand,
  toBalancingChange,
  toListenChange,
  toScalingChange,
} from "@/app/entrypoints";
import { lineOf } from "@/app/load";
import { ReachNotice } from "@/app/Reach";
import { useRenew } from "@/app/renew";
import { useRepair } from "@/app/repair";
import { ReadOnly, useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button, buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import { Chart } from "@/components/Chart";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { Figure, FigureRow } from "@/components/Figure";
import { Breadcrumbs } from "@/components/Navigation";
import { Notice, Skeleton } from "@/components/Notice";
import { StateBadge } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt, formatDay, formatNumber, formatPercent, formatRate } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";
import { NotFoundPage } from "./NotFoundPage";
import { PeriodChoice, usePeriod } from "./PeriodChoice";

export function EntrypointPage() {
  const { t } = useI18n();
  const { name } = useParams({ from: "/traffic/$name" });
  const node = useQuery(nodeQuery);
  const found = useQuery(entrypointQuery(name));
  useTitle(name);

  if (found.error instanceof ApiError && found.error.code === "not_found") return <NotFoundPage />;
  return (
    <>
      <Breadcrumbs
        items={[
          { label: node.data?.name ?? t.nav.node, href: "/" },
          { label: t.traffic.title, href: "/traffic" },
          { label: name },
        ]}
      />
      {found.isError && <LoadFailure error={found.error} retry={found.refetch} />}
      {found.data ? <Details key={name} e={found.data} /> : found.isPending && <Skeleton lines={6} />}
    </>
  );
}

function Details({ e }: { e: Entrypoint }) {
  const { t, locale } = useI18n();
  const { vm, scaling } = useScaling(e.target);
  const [listen, setListen] = useState(false);
  const { denied } = useRights();
  const mono = "break-all font-mono text-sm";
  return (
    <>
      <header className="flex flex-wrap items-center justify-between gap-3.5">
        <div className="min-w-0">
          <h1 className="heading m-0 break-words text-2xl">{e.name}</h1>
          <div className="mt-1 text-muted">
            {t.traffic.lead[e.protocol]}, <span className={mono}>{listening(e)}</span> {t.traffic.to}{" "}
            <Link
              href={`/instances/${encodeURIComponent(e.target)}`}
              className={`${mono} text-accent underline-offset-3 hover:underline`}
            >
              {e.target}:{e.target_port}
            </Link>
            {!!e.from?.length && `, ${t.traffic.onlyFor(e.from)}`}
            {e.password && <span className="block">{t.previews.protected}</span>}
          </div>
          {e.reach?.state === "confirmed" && (
            <div className="mt-1 text-muted text-sm">
              {e.reach.visited_at ? t.reach.visited(formatAt(e.reach.visited_at, locale)) : t.reach.confirmed}
            </div>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          <Link href="/traffic" className={buttonClass()}>
            {t.traffic.seeAll}
          </Link>
          <Button denied={denied("admin")} onClick={() => setListen(true)}>
            {t.traffic.changeListen}
          </Button>
          <Deletion e={e} />
          <CreateEntrypoint />
        </div>
      </header>
      <Problems e={e} scaling={scaling} />
      <Figures e={e} />
      <Live e={e} />
      <ReadOnly need="admin">
        <Choices e={e} vm={vm} scaling={scaling} onCertificate={() => setListen(true)} />
      </ReadOnly>
      <ListenDialog e={e} open={listen} onOpenChange={setListen} />
    </>
  );
}

/** What is wrong with the record of its domain. */
function SubdomainProblem({ e }: { e: Entrypoint }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const { repair, repairing } = useRepair();
  const d = e.subdomain;
  const look = d && lookOf(d, t);
  if (!d || !look || !needsRepair(d)) return null;
  const again = d.state === "failed" ? t.subdomains.retry : t.subdomains.repair;
  return (
    <Notice
      tone={look.look === "failed" ? "danger" : "warning"}
      title={`${d.host} : ${look.text}`}
      actions={
        <Button busy={repairing === d.host} denied={denied("admin")} onClick={() => repair(d.host)}>
          {again}
        </Button>
      }
    >
      <span className="break-words">{look.why}</span>
    </Notice>
  );
}

/** What is wrong, and what can be done about it. */
function Problems({ e, scaling }: { e: Entrypoint; scaling?: Scaling }) {
  const { t, locale } = useI18n();
  const act = useAct();
  const { renew, renewing } = useRenew();
  const { denied } = useRights();
  const health = healthOf(e, t, locale);
  const { data: target } = useQuery({ ...instanceQuery(e.target), enabled: health.fix === "start" });
  const c = e.certificate;
  return (
    <>
      {needsAttention(health) && (
        <Notice
          tone={health.look === "failed" ? "danger" : "warning"}
          title={health.text}
          actions={
            health.fix === "renew" ? (
              <Button busy={renewing === e.name} denied={denied("admin")} onClick={() => renew(e.name)}>
                {t.traffic.renew}
              </Button>
            ) : (
              health.fix === "start" &&
              target && (
                <Button denied={denied("operator")} onClick={() => act(target, "start")}>
                  {t.actions.start} {e.target}
                </Button>
              )
            )
          }
        >
          <p className="m-0 break-words">
            {health.why}{" "}
            {c?.next_try && health.fix === "renew" && t.traffic.nextTry(formatAt(c.next_try, locale))}
          </p>
          {health.fix === "renew" && c?.failure && (
            <p className="m-0 mt-1 break-words text-muted text-sm">{c.failure}</p>
          )}
        </Notice>
      )}
      <SubdomainProblem e={e} />
      <ReachNotice e={e} />
      {e.redirect_problem && (
        <Notice tone="warning" title={t.traffic.redirectProblem}>
          <span className="break-words">{e.redirect_problem}</span>
        </Notice>
      )}
      {scaling?.problem && (
        <Notice tone="warning" title={t.traffic.scalingProblem}>
          <span className="break-words">{scaling.problem}</span>
        </Notice>
      )}
    </>
  );
}

const milliseconds = (seconds: number | null | undefined, format: (n: number) => string) =>
  seconds == null ? "–" : `${format(seconds * 1000)} ms`;

function Figures({ e }: { e: Entrypoint }) {
  const { t, locale } = useI18n();
  const [period, setPeriod] = usePeriod();
  const history = useQuery(entrypointHistoryQuery(e.name, period));
  const web = isWeb(e);
  const rate = (n: number) => formatRate(n, locale);
  const over = t.measures.periods[period];
  const what = web ? t.traffic.requests : t.traffic.connections;

  const past = history.data;
  const requests = lineOf(past, "requests", what);
  const errors = lineOf(past, "errors", t.traffic.errors);
  const total = (values?: readonly (number | null)[]) =>
    (values ?? []).reduce<number>((n, v) => n + (v ?? 0), 0);
  const [all, bad] = [total(requests?.mean as number[]), total(errors?.mean as number[])];
  const peak = Math.max(
    0,
    ...((requests?.peak ?? requests?.mean ?? []) as (number | null)[]).map((v) => v ?? 0),
  );
  const ready = available(e);
  const { active, waiting } = e.traffic;
  return (
    <section
      aria-label={t.measures.title}
      className="min-w-0 overflow-hidden rounded-lg border border-line bg-surface"
    >
      <FigureRow bare>
        <Figure
          label={what}
          value={rate(e.traffic.requests)}
          unit="/s"
          note={past && t.traffic.peak(rate(peak), over)}
        />
        <Figure
          label={t.traffic.latency}
          value={web ? milliseconds(e.traffic.latency, rate) : "–"}
          note={web ? t.traffic.latencyHint : undefined}
        />
        <Figure
          label={t.traffic.errors}
          value={formatPercent(errorShare(e.traffic), locale)}
          note={
            past &&
            t.traffic.errorsOver(formatPercent(errorShare({ requests: all, errors: bad }), locale), over)
          }
        />
        <Figure
          label={t.traffic.active}
          value={formatNumber(active, locale)}
          unit=""
          note={[
            e.max_active
              ? t.traffic.activeOf(formatNumber(e.max_active * Math.max(1, ready), locale))
              : t.traffic.noLimit,
            waiting ? t.traffic.waiting(formatNumber(waiting, locale)) : "",
          ]
            .filter(Boolean)
            .join(" ")}
        />
      </FigureRow>
      <div className="px-5 pt-4 pb-3">
        <PeriodChoice value={period} onChange={setPeriod} />
      </div>
      {past ? (
        <Chart
          compact
          from={past.from}
          step={past.step}
          stale={history.isPlaceholderData}
          label={t.measures.over(what, over)}
          lines={requests ? [requests] : []}
          format={(v) => t.traffic.perSecond(rate(v))}
        />
      ) : (
        <div className="h-27.5" />
      )}
    </section>
  );
}

const parts = ["bg-share", "bg-share-external", "bg-share-system"];

/** Who receives what, now. */
function Live({ e }: { e: Entrypoint }) {
  const { t, locale } = useI18n();
  const toast = useToast();
  const client = useQueryClient();
  const errorText = useErrorText();
  const { denied } = useRights();
  const [moving, setMoving] = useState("");
  const total = e.instances.reduce((n, i) => n + i.traffic.requests, 0);
  const share = (i: EntrypointInstance) => formatPercent((i.traffic.requests / total) * 100, locale);
  const ready = available(e);

  const move = async (i: EntrypointInstance) => {
    setMoving(i.name);
    const params = { path: { name: e.name, instance: i.name } };
    try {
      const after = await ask(
        i.paused
          ? api.DELETE("/entrypoints/{name}/instances/{instance}/paused", { params })
          : api.PUT("/entrypoints/{name}/instances/{instance}/paused", { params }),
      );
      client.setQueryData(entrypointQuery(e.name).queryKey, after);
    } catch (error) {
      toast.failure(t.traffic.moveFailed(i.name), errorText(error));
    } finally {
      setMoving("");
    }
  };

  const columns: Column<EntrypointInstance>[] = [
    {
      id: "name",
      header: t.traffic.instance,
      width: "24%",
      cell: (i) => (
        <Link
          href={`/instances/${encodeURIComponent(i.name)}`}
          className="break-all font-mono text-ink text-sm underline-offset-3 hover:underline"
        >
          {i.name}
        </Link>
      ),
    },
    {
      id: "state",
      header: t.traffic.state,
      cell: (i) => (
        <>
          <StateBadge state={roleLooks[i.state]}>{t.traffic.roles[i.state]}</StateBadge>
          {i.failure && i.state === "failing" && (
            <div className="break-words text-muted text-sm">{i.failure}</div>
          )}
        </>
      ),
    },
    {
      id: "requests",
      header: isWeb(e) ? t.traffic.requests : t.traffic.connections,
      width: "9.5rem",
      cell: (i) => {
        const value = t.traffic.perSecond(formatRate(i.traffic.requests, locale));
        return total && i.traffic.requests ? t.traffic.ofShare(value, share(i)) : value;
      },
    },
    {
      id: "active",
      header: t.traffic.active,
      width: "7.5rem",
      cell: (i) => {
        const active = formatNumber(i.traffic.active, locale);
        return e.max_active ? t.traffic.of(active, formatNumber(e.max_active, locale)) : active;
      },
    },
    {
      id: "latency",
      header: t.traffic.latency,
      width: "6rem",
      cell: (i) => (isWeb(e) ? milliseconds(i.traffic.latency, (n) => formatRate(n, locale)) : "–"),
    },
    {
      id: "action",
      header: t.traffic.action,
      width: "8rem",
      align: "end",
      cell: (i) => {
        const last = !i.paused && i.state === "receiving" && ready < 2;
        return (
          <Button
            size="sm"
            className="min-w-24"
            busy={moving === i.name}
            disabled={last}
            denied={denied("operator")}
            title={last ? t.traffic.lastOne : undefined}
            aria-label={(i.paused ? t.traffic.putBackOf : t.traffic.takeOutOf)(i.name)}
            onClick={() => move(i)}
          >
            {i.paused ? t.traffic.putBack : t.traffic.takeOut}
          </Button>
        );
      },
    },
  ];
  return (
    <Card flush title={t.traffic.live}>
      <div className="px-5 pt-1 pb-3">
        {total > 0 ? (
          // The table below gives the same shares as text.
          <div aria-hidden className="flex h-10 gap-0.75">
            {e.instances.map(
              (i, n) =>
                i.traffic.requests > 0 && (
                  <div
                    key={i.name}
                    title={`${i.name}, ${share(i)}`}
                    className={clsx(
                      "@container flex min-w-1 basis-0 items-center overflow-hidden rounded-sm text-on-action",
                      parts[n % parts.length],
                    )}
                    style={{ flexGrow: i.traffic.requests }}
                  >
                    <span className="hidden min-w-0 flex-1 items-center justify-between gap-2 px-2.5 @min-[5rem]:flex">
                      <span className="truncate font-mono text-xs">{i.name}</span>
                      <strong className="font-semibold">{share(i)}</strong>
                    </span>
                  </div>
                ),
            )}
          </div>
        ) : (
          <p className="m-0 text-muted">{t.traffic.quiet}</p>
        )}
      </div>
      <Table
        label={t.traffic.live}
        fixed
        minWidth={820}
        columns={columns}
        rows={e.instances}
        rowKey={(i) => i.name}
      />
    </Card>
  );
}

/** What can be changed on the spot. Nothing moves before « Appliquer ». */
function Choices({
  e,
  vm,
  scaling,
  onCertificate,
}: {
  e: Entrypoint;
  vm: boolean;
  scaling?: Scaling;
  onCertificate: () => void;
}) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const follow = useFollow();
  const [balancing, setBalancing] = useState<Balancing>();
  const [capacity, setCapacity] = useState<Capacity>();
  const [busy, setBusy] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const web = isWeb(e);
  const c = e.certificate;

  const saved = { balancing: balancingOf(e), capacity: scaling && capacityOf(scaling) };
  const asked = { balancing: balancing ?? saved.balancing, capacity: capacity ?? saved.capacity };
  const shared = !!scaling?.local_state.length;
  const wrong = {
    balancing: checkBalancing(asked.balancing, t),
    // What was accepted before is not asked again.
    capacity: asked.capacity && capacity ? checkCapacity(asked.capacity, shared, t) : {},
  };
  const count = Object.keys(wrong.balancing).length + Object.keys(wrong.capacity).length;
  const moved = {
    balancing: !sameBalancing(asked.balancing, saved.balancing),
    capacity: !!asked.capacity && !!saved.capacity && !sameCapacity(asked.capacity, saved.capacity),
  };
  const dirty = moved.balancing || moved.capacity;

  const apply = async (event: FormEvent) => {
    event.preventDefault();
    if (count) {
      form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
      return;
    }
    if (!dirty) return;
    setBusy(true);
    let half = false;
    try {
      if (moved.balancing) {
        await ask(
          api.PATCH("/entrypoints/{name}", {
            params: { path: { name: e.name } },
            body: toBalancingChange(asked.balancing),
          }),
        );
        half = true;
      }
      await client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      setBalancing(undefined);
      if (moved.capacity && asked.capacity) {
        const started = await ask(
          api.PUT("/instances/{name}/scaling", {
            params: { path: { name: e.target } },
            body: toScalingChange(asked.capacity),
          }),
        );
        if ("operations" in started) for (const o of started.operations) follow(o);
        await client.invalidateQueries({ queryKey: ["scaling"] });
      }
      setCapacity(undefined);
      toast.success(t.traffic.applied(e.name));
    } catch (error) {
      toast.failure(half ? t.traffic.partly : t.traffic.applyFailed(e.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };

  const day = c?.expires_at && formatDay(c.expires_at, locale);
  const last = scaling?.last_change;
  return (
    <form ref={form} noValidate onSubmit={apply} className="flex min-w-0 flex-col gap-4.5">
      {!vm && (
        <Card
          title={t.traffic.capacity}
          note={
            last &&
            scaling?.auto &&
            t.traffic.lastChange(formatAt(last.time, locale), last.added, last.instances)
          }
        >
          <Fields>
            {asked.capacity ? (
              <CapacityFields
                live
                web={web}
                target={e.target}
                scaling={scaling}
                value={asked.capacity}
                edit={(next) => asked.capacity && setCapacity({ ...asked.capacity, ...next })}
                wrong={wrong.capacity}
              />
            ) : (
              <Skeleton lines={5} />
            )}
          </Fields>
        </Card>
      )}
      <Card title={t.traffic.balancing}>
        <Fields>
          <BalancingFields
            web={web}
            value={asked.balancing}
            edit={(next) => setBalancing({ ...asked.balancing, ...next })}
            wrong={wrong.balancing}
          />
          <fieldset className="m-0 flex min-w-0 flex-col gap-4 border-0 border-line border-t p-0 pt-3">
            <legend className="float-left p-0 font-medium">{t.traffic.check}</legend>
            <HealthFields
              web={web}
              value={asked.balancing}
              edit={(next) => setBalancing({ ...asked.balancing, ...next })}
              wrong={wrong.balancing}
            />
          </fieldset>
          {c && (
            <div className="flex flex-wrap items-center justify-between gap-2 border-line border-t pt-3">
              <span>
                <strong className="block font-semibold">
                  {c.auto ? t.traffic.certificateAuto : t.traffic.certificateOwn}
                </strong>
                <span className="text-muted text-sm">
                  {c.state === "valid" && day
                    ? c.auto
                      ? t.traffic.autoState(e.host ?? "", day)
                      : t.traffic.ownState(day)
                    : healthOf(e, t, locale).text}
                </span>
              </span>
              <Button onClick={onCertificate}>{t.traffic.change}</Button>
            </div>
          )}
        </Fields>
      </Card>
      <Card>
        <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
          <div className="min-w-0 flex-1 basis-96">
            <CodeBlock
              label={t.traffic.commands}
              code={[
                setCommand(e.name, asked.balancing),
                ...(asked.capacity ? [scaleCommand(e.target, asked.capacity)] : []),
              ].join("\n")}
            />
          </div>
          <span
            role="status"
            className={clsx("font-medium", count ? "text-danger" : dirty ? "text-warning" : "text-muted")}
          >
            {count ? t.create.fix(count) : dirty ? t.traffic.dirty : t.traffic.clean}
          </span>
          <div className="flex flex-wrap gap-2">
            {(dirty || count > 0) && (
              <Button
                disabled={busy}
                onClick={() => {
                  setBalancing(undefined);
                  setCapacity(undefined);
                }}
              >
                {t.traffic.reset}
              </Button>
            )}
            <Button type="submit" variant="primary" busy={busy} disabled={!dirty} focusableWhenDisabled>
              {t.traffic.apply}
            </Button>
          </div>
        </div>
      </Card>
    </form>
  );
}

function ListenDialog({
  e,
  open,
  onOpenChange,
}: {
  e: Entrypoint;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const formId = useId();
  const form = useRef<HTMLFormElement>(null);
  const [draft, setDraft] = useState<Listen>();
  const [tried, setTried] = useState(0);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();

  const saved = listenOf(e);
  const listen = draft ?? saved;
  const own = e.certificate?.auto === false;
  const all = checkListen(listen, t, own);
  const wrong = tried ? all : {};
  const count = Object.keys(all).length;
  const edit = (next: Partial<Listen>) => {
    setRefusal(undefined);
    setDraft({ ...listen, ...next });
  };
  const close = (next: boolean) => {
    setDraft(undefined);
    setTried(0);
    setRefusal(undefined);
    onOpenChange(next);
  };
  useEffect(() => {
    if (tried) form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }, [tried]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (count) {
      setTried((n) => n + 1);
      return;
    }
    setBusy(true);
    try {
      const change = toListenChange(listen);
      // To ask for HTTPS again would replace a certificate of the person by an automatic one.
      if (listen.protocol === saved.protocol) {
        delete change.protocol;
        if (listen.certificate === "auto" && !own) delete change.certificate;
      }
      if (sameGroups(listen, saved)) delete change.from;
      else change.from = [...listen.from];
      await ask(api.PATCH("/entrypoints/{name}", { params: { path: { name: e.name } }, body: change }));
      await client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      client.invalidateQueries({ queryKey: ["scaling"] });
      close(false);
      toast.success(t.traffic.applied(e.name));
    } catch (error) {
      setRefusal(error);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      title={t.traffic.changeTitle(e.name)}
      footer={
        <>
          <Button onClick={() => close(false)}>{t.cancel}</Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            busy={busy}
            disabled={!draft}
            focusableWhenDisabled
          >
            {t.traffic.apply}
          </Button>
        </>
      }
    >
      <form id={formId} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.traffic.applyFailed(e.name)}>
            {errorText(refusal)}
          </Notice>
        )}
        <ListenFields value={listen} edit={edit} wrong={wrong} saved={e} />
        <TargetFields value={listen} edit={edit} wrong={wrong} />
        <VisitorFields value={listen} edit={edit} />
        {listen.protocol === "https" && (
          <CertificateFields value={listen} edit={edit} wrong={wrong} own={own} />
        )}
        {draft && (
          <Verifications
            entrypoint={e.name}
            listen={listen}
            balancing={balancingOf(e)}
            ready={open && !all.host && !all.port && !all.target && !all.targetPort}
          />
        )}
        <CodeBlock label={t.create.command} code={listenCommand(e.name, listen, saved)} />
      </form>
    </Dialog>
  );
}

function Deletion({ e }: { e: Entrypoint }) {
  const { t } = useI18n();
  const router = useRouter();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const confirm = async () => {
    setBusy(true);
    try {
      await ask(api.DELETE("/entrypoints/{name}", { params: { path: { name: e.name } } }));
      setOpen(false);
      router.history.push("/traffic");
      client.invalidateQueries({ queryKey: entrypointsQuery.queryKey, exact: true });
      toast.success(t.traffic.deleted(e.name));
    } catch (error) {
      toast.failure(t.traffic.deleteFailed(e.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button className="text-danger!" denied={denied("admin")} onClick={() => setOpen(true)}>
        {t.traffic.delete}
      </Button>
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title={t.traffic.deleteTitle(e.name)}
        action={t.traffic.delete}
        danger
        busy={busy}
        onConfirm={confirm}
      >
        {t.traffic.deleteBody(listening(e), e.target)}{" "}
        {e.subdomain &&
          !e.subdomain.asked &&
          e.subdomain.state !== "foreign" &&
          t.subdomains.goesToo(e.subdomain.host)}
      </ConfirmDialog>
    </>
  );
}
