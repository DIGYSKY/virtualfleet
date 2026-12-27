import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import clsx from "clsx";
import { Check, CircleDashed, LoaderCircle, TriangleAlert } from "lucide-react";
import { type FormEvent, type ReactNode, useId, useRef, useState } from "react";
import { api, ask, type Instance } from "@/api/client";
import { adoptionPlanQuery, adoptionQuery, adoptionsQuery, groupsQuery, instancesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { formatSeconds } from "@/lib/format";
import { useSettled } from "@/lib/useSettled";
import { useErrorText } from "./actions";
import {
  type Adoption,
  type AdoptionCreate,
  type AdoptionItem,
  type AdoptionPlan,
  adoptable,
  adoptionCommand,
  agreement,
  byProject,
  companions,
  type Line,
  lines,
  listNames,
  usualGroup,
  whyRenamed,
} from "./adoption";
import { GroupField } from "./GroupField";
import { instanceKey, viewHref } from "./instances";

type Props = {
  /** The instances to choose at first, or the adoption to follow. */
  what: readonly Instance[] | string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

/** Takes over instances that VirtualFleet did not create: first the plan, then its progress. */
export function AdoptDialog({ what, open, onOpenChange }: Props) {
  const [id, setId] = useState(typeof what === "string" ? what : "");
  if (id) return <Progress id={id} open={open} onOpenChange={onOpenChange} />;
  return (
    <Choice
      first={typeof what === "string" ? [] : what}
      open={open}
      onOpenChange={onOpenChange}
      onStarted={setId}
    />
  );
}

const byName = (names: Iterable<string>) => new Set(names);

function Choice({
  first,
  open,
  onOpenChange,
  onStarted,
}: {
  first: readonly Instance[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onStarted: (id: string) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const errorText = useErrorText();
  const form = useId();
  const { data: groups } = useQuery({ ...groupsQuery, enabled: open });
  const { data } = useQuery({ ...instancesQuery, enabled: open });
  const all = data?.items ?? [];
  const external = all.filter(adoptable);
  const [picked, setPicked] = useState<ReadonlySet<string>>();
  const [typedGroup, setTypedGroup] = useState<string>();
  const [names, setNames] = useState<Record<string, string>>({});
  const [accepted, setAccepted] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const footer = useRef<HTMLDivElement>(null);

  // A container goes with those that share its network.
  const keys = picked ?? byName(first.flatMap((i) => companions(i, external)).map(instanceKey));
  const chosen = external.filter((i) => keys.has(instanceKey(i)));
  // Their project names the group, once it exists.
  const usual = usualGroup(chosen);
  const group = typedGroup ?? (groups?.items.some((g) => g.name === usual) ? usual : "default");
  const body: AdoptionCreate = {
    instances: chosen.map((i) => ({
      name: i.name,
      type: i.type,
      ...(names[instanceKey(i)] !== undefined && { as: names[instanceKey(i)] || "-" }),
    })),
    group: group || "default",
  };
  const asked = useSettled(JSON.stringify(body));
  const found = useQuery({ ...adoptionPlanQuery(JSON.parse(asked)), enabled: open && asked !== none(asked) });
  const settled = asked === JSON.stringify(body) && !found.isPlaceholderData;
  const plan = chosen.length ? found.data : undefined;
  const fine = !!plan && settled && !found.isError && !plan.problems.length;
  const agreed = !!plan && accepted === agreement(plan);

  const pick = (next: Iterable<string>) => {
    setRefusal(undefined);
    setTried(false);
    setPicked(new Set(next));
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!fine || busy) return;
    if (!agreed) {
      setTried(true);
      footer.current?.querySelector<HTMLElement>("[role=checkbox]")?.focus();
      return;
    }
    setBusy(true);
    setRefusal(undefined);
    try {
      const started = await ask(api.POST("/adoptions", { body: { ...body, restart: true } }));
      client.setQueryData(adoptionQuery(started.id).queryKey, started);
      client.invalidateQueries({ queryKey: adoptionsQuery.queryKey });
      onStarted(started.id);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="workspace"
      title={t.adoption.title}
      busy={busy}
      footer={
        <div ref={footer} className="flex flex-1 flex-wrap items-center gap-x-4 gap-y-2.5">
          <CheckboxField
            className="mr-auto"
            label={plan && !plan.pause ? t.adoption.acceptCalm : t.adoption.accept(chosen.length)}
            error={tried && !agreed ? t.adoption.mustAccept : undefined}
            disabled={!fine}
            checked={fine && agreed}
            onCheckedChange={(on) => setAccepted(on && plan ? agreement(plan) : "")}
          />
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={form}
            variant="primary"
            busy={busy}
            disabled={!fine}
            focusableWhenDisabled
          >
            {t.adoption.submit(chosen.length)}
          </Button>
        </div>
      }
    >
      <form
        id={form}
        noValidate
        onSubmit={submit}
        className="grid items-start gap-5 lg:grid-cols-[17rem_minmax(0,1fr)] xl:grid-cols-[17rem_minmax(0,1fr)_21rem]"
      >
        <div className="flex min-w-0 flex-col gap-4">
          <Picker external={external} all={all} keys={keys} onPick={pick} loading={!data} />
          <GroupField
            label={t.adoption.group}
            value={group}
            suggested={usual === "default" ? undefined : usual}
            onValueChange={setTypedGroup}
          />
        </div>
        <div className="flex min-w-0 flex-col gap-5" aria-busy={!settled}>
          {!chosen.length ? (
            <Card>
              <EmptyState title={t.adoption.pick} />
            </Card>
          ) : found.isError ? (
            <Notice tone="danger" announce title={t.adoption.failed}>
              {errorText(found.error)}
            </Notice>
          ) : plan ? (
            <Plan
              plan={plan}
              names={names}
              onName={(item, name) => setNames((now) => ({ ...now, [item]: name.trim() }))}
            />
          ) : (
            <Card>
              <Skeleton lines={6} />
            </Card>
          )}
        </div>
        <aside className="flex min-w-0 flex-col gap-4 lg:col-start-2 xl:sticky xl:top-0 xl:col-start-3">
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.adoption.refused}>
              {errorText(refusal)}
            </Notice>
          )}
          {plan && !found.isError && plan.problems.length > 0 && (
            <Problems plan={plan} external={external} onAdd={(i) => pick([...keys, instanceKey(i)])} />
          )}
          {plan && !found.isError && <Recap plan={plan} />}
          <CodeBlock label={t.create.command} code={adoptionCommand(body, all)} />
          <p className="m-0 text-muted text-sm">{t.adoption.withoutApply}</p>
        </aside>
      </form>
    </Dialog>
  );
}

/** Without an instance, there is nothing to ask. */
const none = (asked: string) => ((JSON.parse(asked) as AdoptionCreate).instances.length ? "" : asked);

function Picker({
  external,
  all,
  keys,
  onPick,
  loading,
}: {
  external: readonly Instance[];
  all: readonly Instance[];
  keys: ReadonlySet<string>;
  onPick: (keys: string[]) => void;
  loading: boolean;
}) {
  const { t } = useI18n();
  const about = (i: Instance) => {
    if (i.ownership === "orphan") return t.adoption.orphan;
    if (i.holder) return t.adoption.through(i.holder);
    const sharers = i.type === "ctr" ? all.filter((x) => x.holder === i.name).map((x) => x.name) : [];
    return sharers.length ? t.adoption.sharedWith(listNames(sharers, t)) : t.adoption.alone;
  };
  if (loading) return <Skeleton lines={4} />;
  if (!external.length) return <p className="m-0 text-muted">{t.adoption.nothing}</p>;
  return (
    <div className="flex flex-col gap-4">
      <h3 className="heading m-0 text-lg">{t.adoption.choose}</h3>
      {byProject(external).map(({ name, instances }) => (
        <fieldset key={name} className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
          <legend className="mb-1.5 break-all p-0 text-muted text-sm">
            {name ? t.adoption.project(name) : t.adoption.others}
          </legend>
          {instances.map((i) => {
            const key = instanceKey(i);
            const on = keys.has(key);
            return (
              <CheckboxField
                key={key}
                className={clsx(
                  "wrap-anywhere rounded-md border px-3 py-2",
                  on ? "border-accent bg-accent-soft" : "border-line bg-surface",
                )}
                label={i.name}
                hint={[t.type[i.type], about(i)].join(". ")}
                checked={on}
                onCheckedChange={(next) =>
                  onPick(next ? [...keys, key] : [...keys].filter((other) => other !== key))
                }
              />
            );
          })}
        </fieldset>
      ))}
    </div>
  );
}

/** An estimate, without its zeros. */
const span = (seconds: number) => formatSeconds(seconds).replace(/ 00$/, "");

const Name = ({ children }: { children: ReactNode }) => (
  <span className="break-all font-medium font-mono text-sm">{children}</span>
);

function Part<Row>({
  title,
  hint,
  columns,
  rows,
  rowKey,
}: {
  title: string;
  hint: string;
  columns: readonly Column<Row>[];
  rows: readonly Row[];
  rowKey: (row: Row) => string;
}) {
  if (!rows.length) return null;
  return (
    <Card flush title={title}>
      <p className="m-0 px-5 pb-2 text-muted text-sm">{hint}</p>
      <Table label={title} fixed minWidth={520} columns={columns} rows={rows} rowKey={rowKey} />
    </Card>
  );
}

type Element = { key: string; name: ReactNode; by: string; type: string };

function Plan({
  plan,
  names,
  onName,
}: {
  plan: AdoptionPlan;
  names: Record<string, string>;
  onName: (item: string, name: string) => void;
}) {
  const { t } = useI18n();
  const words = t.adoption;
  const key = (i: AdoptionItem) => instanceKey(i);
  const what = (i: AdoptionItem) => {
    if (!i.recreated) return i.pause ? words.renames : words.keepsRunning;
    if (!i.running) return words.stopped;
    if (i.holder) return words.after(i.holder);
    return i.sharers.length ? words.first(listNames(i.sharers, t), i.sharers.length > 1) : words.turn;
  };
  const steps = (header: string): Column<AdoptionItem>[] => [
    { id: "name", header, width: "30%", cell: (i) => <Name>{i.as}</Name> },
    { id: "what", header: words.what, cell: what },
    {
      id: "pause",
      header: words.pause,
      width: "8.5rem",
      cell: (i) => (i.pause ? span(i.pause) : words.noPause),
    },
  ];
  const renamed = plan.items.filter((i) => i.as !== i.name || names[key(i)] !== undefined);
  const problem = (i: AdoptionItem) => {
    const found = plan.problems.find(
      (p) => p.instance === i.name && (p.code === "name" || p.code === "name_taken"),
    );
    if (!found) return undefined;
    return found.code === "name" ? t.create.badName : t.create.taken(i.as);
  };
  const owned = plan.items.flatMap((i) => i.owned ?? []);
  const kept: Element[] = plan.items.flatMap((i) => [
    ...i.volumes.map((v) => ({
      key: `${key(i)} ${v.target}`,
      name: v.source ? <Name>{v.source}</Name> : words.anonymous,
      by: i.as,
      type:
        i.type === "vm"
          ? words.types.disk
          : v.source?.startsWith("/")
            ? words.types.folder
            : words.types.volume,
    })),
    ...(i.ports.length
      ? [
          {
            key: `${key(i)} ports`,
            name: <Name>{i.ports.map((p) => p.host || p.container).join(", ")}</Name>,
            by: i.as,
            type: words.types.port,
          },
        ]
      : []),
    ...(i.variables
      ? [{ key: `${key(i)} env`, name: words.variables(i.variables), by: i.as, type: words.types.env }]
      : []),
  ]);
  const rest = plan.projects.flatMap((p) => p.rest);
  const networks = [
    ...new Set(plan.items.filter((i) => i.type === "ctr" && !i.holder).flatMap((i) => i.networks)),
  ].filter((n) => !["bridge", "host", "none"].includes(n));
  const left = [
    ...plan.projects.flatMap((p) =>
      p.files.map((file) => ({ key: file, name: file, know: words.compose, type: words.types.file })),
    ),
    ...networks.map((n) => ({
      key: `network ${n}`,
      name: n,
      know: rest.length ? words.networkRest : words.network,
      type: words.types.network,
    })),
    ...rest.map((n) => ({ key: `rest ${n}`, name: n, know: words.rest, type: words.types.container })),
  ];
  return (
    <>
      <Part
        title={words.recreated}
        hint={words.recreatedHint}
        columns={steps(words.container)}
        rows={plan.items.filter((i) => i.recreated)}
        rowKey={key}
      />
      <Part
        title={words.marked}
        hint={words.markedHint}
        columns={steps(words.instance)}
        rows={plan.items.filter((i) => !i.recreated)}
        rowKey={key}
      />
      {plan.items.map((i) => (
        <Warnings key={key(i)} i={i} />
      ))}
      <Part
        title={words.renamed}
        hint={words.renamedHint}
        columns={[
          { id: "name", header: words.current, width: "30%", cell: (i) => <Name>{i.name}</Name> },
          { id: "why", header: words.reason, cell: (i) => whyRenamed(i.name, t) },
          {
            id: "next",
            header: words.next,
            width: "14rem",
            cell: (i) => (
              <TextField
                quietLabel
                className="py-1"
                label={words.nextOf(i.name)}
                error={problem(i)}
                mono
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                value={names[key(i)] ?? i.as}
                onValueChange={(name) => onName(key(i), name)}
              />
            ),
          },
        ]}
        rows={renamed}
        rowKey={key}
      />
      <Part
        title={words.kept}
        hint={owned.length ? words.keptOwned(listNames(owned, t)) : words.keptHint}
        columns={[
          { id: "name", header: words.item, width: "45%", cell: (e: Element) => e.name },
          { id: "by", header: words.usedBy, cell: (e) => <span className="break-all">{e.by}</span> },
          { id: "type", header: words.type, width: "10rem", cell: (e) => e.type },
        ]}
        rows={kept}
        rowKey={(e) => e.key}
      />
      <Part
        title={words.left}
        hint={words.leftHint}
        columns={[
          { id: "name", header: words.item, width: "35%", cell: (e) => <Name>{e.name}</Name> },
          { id: "know", header: words.know, cell: (e) => <span className="block py-1.5">{e.know}</span> },
          { id: "type", header: words.type, width: "7rem", cell: (e) => e.type },
        ]}
        rows={left}
        rowKey={(e) => e.key}
      />
    </>
  );
}

function Warnings({ i }: { i: AdoptionItem }) {
  const { t } = useI18n();
  return (
    <>
      {!!i.lost_count && (
        <Notice tone="warning" title={t.adoption.lost(i.name, i.lost_count)}>
          <span className="break-words">{t.adoption.lostHint((i.lost ?? []).join(", "))}</span>
        </Notice>
      )}
      {i.image_moved && (
        <Notice title={t.adoption.moved(i.name)}>{t.adoption.movedHint(i.image ?? "")}</Notice>
      )}
      {i.warning && <Notice title={t.adoption.unusual(i.name)}>{i.warning}</Notice>}
    </>
  );
}

/** Why it cannot start, and the instances that are missing. */
function Problems({
  plan,
  external,
  onAdd,
}: {
  plan: AdoptionPlan;
  external: readonly Instance[];
  onAdd: (i: Instance) => void;
}) {
  const { t } = useI18n();
  const missing = external.filter(
    (i) =>
      i.type === "ctr" &&
      plan.problems.some(
        (p) => (p.code === "needs_holder" || p.code === "needs_sharer") && p.other === i.name,
      ),
  );
  return (
    <Notice
      tone="danger"
      announce
      title={t.adoption.blocked}
      actions={
        missing.length > 0 &&
        missing.map((i) => (
          <Button key={i.name} onClick={() => onAdd(i)}>
            {t.adoption.addToo(i.name)}
          </Button>
        ))
      }
    >
      <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
        {plan.problems.map((p) => (
          <li key={`${p.code} ${p.instance} ${p.other}`} className="break-words">
            {t.adoption.problems[p.code](p.instance, p.other ?? "")}
          </li>
        ))}
      </ul>
    </Notice>
  );
}

function Recap({ plan }: { plan: AdoptionPlan }) {
  const { t } = useI18n();
  return (
    <Card title={t.adoption.cut}>
      <div className="heading text-2xl">{plan.pause ? span(plan.pause) : t.adoption.noPause}</div>
      <p className="m-0 text-muted text-sm">{plan.pause ? t.adoption.cutHint : t.adoption.cutNone}</p>
      <h3 className="m-0 mt-4 font-semibold text-base">{t.adoption.safe}</h3>
      <p className="m-0 text-muted text-sm">
        {plan.items.some((i) => i.recreated) ? t.adoption.safeHint : t.adoption.safeMarked}
      </p>
    </Card>
  );
}

function Progress({
  id,
  open,
  onOpenChange,
}: {
  id: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const router = useRouter();
  const errorText = useErrorText();
  const { data: a, error } = useQuery({ ...adoptionQuery(id), enabled: open });
  const [busy, setBusy] = useState<"retry" | "undo">();
  const [refusal, setRefusal] = useState<unknown>();
  const { data: instances } = useQuery({ ...instancesQuery, enabled: open });

  const send = async (what: "retry" | "undo") => {
    setBusy(what);
    setRefusal(undefined);
    try {
      const next = await ask(api.POST(`/adoptions/{id}/${what}`, { params: { path: { id } } }));
      client.setQueryData(adoptionQuery(id).queryKey, next);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(undefined);
    }
  };
  const go = (href: string) => {
    onOpenChange(false);
    router.history.push(href);
  };
  const stays = a?.undoing ? a.items.filter((i) => i.status === "settled").map((i) => i.name) : [];
  const over = a?.status === "done" || a?.status === "undone";
  const broken = a?.status === "paused" ? a.items.find((i) => i.failure) : undefined;
  const known = instances?.items.find((i) => i.name === broken?.name && i.type === broken?.type);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="form"
      title={a ? headline(a, t.adoption) : t.adoption.status.running}
      footer={
        over ? (
          <Button
            variant="primary"
            onClick={() =>
              go(
                a.status === "done"
                  ? `/instances?group=${encodeURIComponent(a.group)}`
                  : "/instances?show=external",
              )
            }
          >
            {t.adoption.see}
          </Button>
        ) : (
          <Button onClick={() => onOpenChange(false)}>{t.close}</Button>
        )
      }
    >
      <div className="flex flex-col gap-5">
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.adoption.refused}>
            {errorText(refusal)}
          </Notice>
        )}
        {error && !a && (
          <Notice tone="danger" title={t.adoption.failed}>
            {errorText(error)}
          </Notice>
        )}
        {!a && !error && <Skeleton lines={5} />}
        {a && broken && (
          <Notice
            tone="danger"
            announce
            title={t.adoption.broke[stage(a, broken)](a.undoing ? broken.former : broken.name)}
            actions={
              <>
                {a.can_undo && (
                  <Button busy={busy === "undo"} disabled={!!busy} onClick={() => send("undo")}>
                    {t.adoption.undo}
                  </Button>
                )}
                <Button busy={busy === "retry"} disabled={!!busy} onClick={() => send("retry")}>
                  {t.adoption.retry(broken.name)}
                </Button>
                {broken.type === "ctr" && known && (
                  <Button variant="quiet" onClick={() => go(viewHref(known, "logs"))}>
                    {t.adoption.logs}
                  </Button>
                )}
              </>
            }
          >
            <Situation a={a} broken={broken} />
          </Notice>
        )}
        {a && !broken && (
          <p role="status" className="m-0">
            {a.status === "done"
              ? t.adoption.done(a.items.length, a.group)
              : a.status === "undone"
                ? stays.length
                  ? t.adoption.stays(listNames(stays, t))
                  : t.adoption.undone
                : t.adoption.background}
          </p>
        )}
        {a && <Steps list={lines(a, t)} />}
      </div>
    </Dialog>
  );
}

const stage = (a: Adoption, broken: Adoption["items"][number]) =>
  a.undoing ? "release" : broken.status === "waiting" ? "adopt" : "settle";

const headline = (a: Adoption, t: ReturnType<typeof useI18n>["t"]["adoption"]) =>
  !a.undoing || a.status === "undone" ? t.status[a.status] : a.status === "paused" ? t.undoPaused : t.undoing;

/** Where everyone stands, after a failure. */
function Situation({ a, broken }: { a: Adoption; broken: Adoption["items"][number] }) {
  const { t } = useI18n();
  const words = t.adoption;
  const others = a.items.filter((i) => i !== broken);
  const names = (status: string) => others.filter((i) => i.status === status).map((i) => i.name);
  const [adopted, waiting] = [names("adopted"), names("waiting")];
  const at = stage(a, broken);
  return (
    <>
      <p className="m-0 break-words">{broken.failure}</p>
      {at === "adopt" && (
        <p className="m-0 mt-1.5">
          {[
            adopted.length > 0 && words.already(listNames(adopted, t), adopted.length > 1),
            waiting.length > 0 && words.untouched(listNames(waiting, t), waiting.length > 1),
            broken.recreated && words.intact(broken.former),
          ]
            .filter(Boolean)
            .join(" ")}
        </p>
      )}
      {at === "settle" && <p className="m-0 mt-1.5">{words.allWork}</p>}
    </>
  );
}

const marks = {
  waiting: { Icon: CircleDashed, color: "text-muted" },
  doing: { Icon: LoaderCircle, color: "animate-spin text-warning motion-reduce:animate-none" },
  done: { Icon: Check, color: "text-success" },
  failed: { Icon: TriangleAlert, color: "text-danger" },
};

function Steps({ list }: { list: readonly Line[] }) {
  const { t } = useI18n();
  return (
    <ol aria-label={t.adoption.steps} className="m-0 list-none rounded-lg border border-line bg-surface p-0">
      {list.map((line) => {
        const { Icon, color } = marks[line.progress];
        return (
          <li
            key={line.key}
            aria-current={line.progress === "doing" ? "step" : undefined}
            className="flex items-center gap-3 border-line border-t px-4 py-2.5 first:border-t-0"
          >
            <Icon aria-hidden size={18} className={clsx("flex-none", color)} />
            <span className="min-w-0 flex-1 break-words">{line.label}</span>
            <span className="text-muted text-sm">{t.adoption.progress[line.progress]}</span>
          </li>
        );
      })}
    </ol>
  );
}
