import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import clsx from "clsx";
import { CircleAlert, CircleCheck, TriangleAlert } from "lucide-react";
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { api, ask } from "@/api/client";
import { checkQuery, entrypointsQuery, nodeQuery } from "@/api/queries";
import { Button, type ButtonSize, type ButtonVariant } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { TextField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatNumber } from "@/lib/format";
import { useErrorText } from "./actions";
import {
  BalancingFields,
  CapacityFields,
  CertificateFields,
  type Choice,
  HealthFields,
  ListenFields,
  ProtectionFields,
  TargetFields,
  useScaling,
  useTargets,
  VisitorFields,
} from "./EntrypointFields";
import {
  addCommand,
  asksPassword,
  type Balancing,
  type Capacity,
  capacityOf,
  checkBalancing,
  checkCapacity,
  checkListen,
  checkProtection,
  checkText,
  entrypointHref,
  firstCapacity,
  freeName,
  isWeb,
  type Listen,
  newBalancing,
  newListen,
  sameCapacity,
  scaleCommand,
  suit,
  toBalancingChange,
  toListenChange,
  toScalingChange,
  usualPorts,
  type Wrong,
} from "./entrypoints";
import { useRights } from "./rights";

export const Fields = ({ children }: { children: ReactNode }) => (
  <div className="flex flex-col gap-4 pt-1">{children}</div>
);

type Draft = {
  /** Follows the target until it is typed. */
  name?: string;
  listen: Listen;
  balancing: Balancing;
  /** What suits the target until something is chosen. */
  capacity?: Capacity;
};

const newDraft = (target?: string, port?: number): Draft => ({
  listen: { ...newListen(target), ...(port && { targetPort: String(port) }) },
  balancing: newBalancing(),
});

/**
 * The button and its window. `target` is an instance chosen already, `among` the only
 * ones to offer, the first one chosen. Then the person stays on the page.
 */
export function CreateEntrypoint({
  target,
  among,
  variant = "primary",
  size,
}: {
  target?: string;
  among?: readonly Choice[];
  variant?: ButtonVariant;
  size?: ButtonSize;
}) {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const fresh = () => newDraft(target ?? among?.[0]?.name, among?.[0]?.port);
  const [draft, setDraft] = useState(fresh);
  return (
    <>
      <Button variant={variant} size={size} denied={denied("admin")} onClick={() => setOpen(true)}>
        {t.traffic.create}
      </Button>
      <Creation
        open={open}
        onOpenChange={setOpen}
        draft={draft}
        onDraft={setDraft}
        onDone={() => setDraft(fresh())}
        among={among}
      />
    </>
  );
}

/** The same window, asked for from elsewhere. */
export function EntrypointWindow({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [draft, setDraft] = useState(() => newDraft());
  return (
    <Creation
      open={open}
      onOpenChange={onOpenChange}
      draft={draft}
      onDraft={setDraft}
      onDone={() => setDraft(newDraft())}
    />
  );
}

function Creation({
  open,
  onOpenChange,
  draft,
  onDraft,
  onDone,
  among,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  draft: Draft;
  onDraft: (change: (now: Draft) => Draft) => void;
  onDone: () => void;
  among?: readonly Choice[];
}) {
  const { t } = useI18n();
  const router = useRouter();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data: others } = useQuery({ ...entrypointsQuery, enabled: open });
  const { listen, balancing } = draft;
  const { vm, scaling } = useScaling(listen.target, open);
  const [tried, setTried] = useState(0);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLElement>(null);
  const formId = useId();

  const name = draft.name ?? freeName(listen.target, others?.items);
  const capacity = draft.capacity ?? firstCapacity(scaling);
  const shared = !!scaling?.local_state.length;
  const taken = others?.items.some((e) => e.name === name);
  const all = {
    listen: { ...checkListen(listen, t, false, vm), ...checkProtection(listen, t) },
    balancing: checkBalancing(balancing, t),
    capacity: vm ? {} : checkCapacity(capacity, shared, t),
  };
  const badName = !name
    ? t.traffic.noName
    : name.length > 50 || !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(name)
      ? t.create.badName
      : taken
        ? t.traffic.taken(name)
        : "";
  const count = [all.listen, all.balancing, all.capacity].flatMap(Object.keys).length + (badName ? 1 : 0);
  const none: Wrong = {};
  const wrong = tried ? all : { listen: none, balancing: none, capacity: none };

  const change = (next: Partial<Draft>) => {
    setRefusal(undefined);
    onDraft((now) => ({ ...now, ...next }));
  };
  const editListen = (next: Partial<Listen>) => {
    const after = { ...listen, ...next };
    if (next.target && !isWeb(after) && !listen.port) after.port = after.targetPort;
    change({
      listen: after,
      ...(next.target && { capacity: undefined }),
      ...(next.protocol && { balancing: suit(balancing, listen.protocol, next.protocol) }),
    });
  };
  const close = (next: boolean) => {
    setTried(0);
    setRefusal(undefined);
    onOpenChange(next);
  };

  // To the first mistake, each time the creation is asked for.
  useEffect(() => {
    if (tried) form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }, [tried]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (count) {
      setTried((n) => n + 1);
      return;
    }
    setBusy(true);
    try {
      const unchanged = scaling && sameCapacity(capacity, capacityOf(scaling));
      await ask(
        api.POST("/entrypoints", {
          body: {
            name,
            entrypoint: { ...toListenChange(listen), ...toBalancingChange(balancing) },
            ...(!vm && !unchanged && { scaling: toScalingChange(capacity) }),
          },
        }),
      );
      await client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      client.invalidateQueries({ queryKey: ["scaling"] });
      close(false);
      onDone();
      toast.success(t.traffic.created(name));
      if (!among) router.history.push(entrypointHref(name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  const single = { ...capacity, mode: "fixed" as const, count: 1 };
  const scales =
    !vm && (capacity.mode === "auto" || capacity.count > 1 || (scaling?.instances.length ?? 1) > 1);
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      size="workspace"
      initialFocus={first}
      title={t.traffic.create}
      footer={
        <>
          <Button onClick={() => close(false)}>{t.cancel}</Button>
          <Button type="submit" form={formId} variant="primary" busy={busy}>
            {t.traffic.submit}
          </Button>
        </>
      }
    >
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_22rem]">
        <form
          id={formId}
          ref={form}
          noValidate
          onSubmit={submit}
          className="grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(22rem,100%),1fr))] items-start gap-5"
        >
          <Card title={t.traffic.target}>
            <Fields>
              <TargetFields
                value={listen}
                edit={editListen}
                wrong={wrong.listen}
                first={first}
                among={among}
              />
              <TextField
                label={t.traffic.entryName}
                hint={t.create.nameHint}
                error={(tried || taken) && badName ? badName : undefined}
                mono
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                value={name}
                onValueChange={(next) => change({ name: next.trim() })}
              />
            </Fields>
          </Card>
          <Card title={t.traffic.listen}>
            <Fields>
              <ListenFields value={listen} edit={editListen} wrong={wrong.listen} />
              <ProtectionFields value={listen} edit={editListen} wrong={wrong.listen} />
              <VisitorFields value={listen} edit={editListen} />
            </Fields>
          </Card>
          {listen.protocol === "https" && (
            <Card title={t.traffic.certificate}>
              <Fields>
                <CertificateFields value={listen} edit={editListen} wrong={wrong.listen} />
              </Fields>
            </Card>
          )}
          <Card title={t.traffic.check}>
            <Fields>
              <HealthFields
                protocol={listen.protocol}
                value={balancing}
                edit={(next) => change({ balancing: { ...balancing, ...next } })}
                wrong={wrong.balancing}
              />
            </Fields>
          </Card>
          <Card title={t.traffic.balancing} className="col-span-full">
            <Fields>
              <BalancingFields
                protocol={listen.protocol}
                value={balancing}
                edit={(next) => change({ balancing: { ...balancing, ...next } })}
                wrong={wrong.balancing}
              />
            </Fields>
          </Card>
          {!vm && (
            <Card title={t.traffic.capacity} className="col-span-full">
              <Fields>
                <CapacityFields
                  protocol={listen.protocol}
                  target={listen.target}
                  scaling={scaling}
                  value={capacity}
                  edit={(next) => change({ capacity: { ...capacity, ...next } })}
                  wrong={wrong.capacity}
                />
              </Fields>
            </Card>
          )}
        </form>
        <aside className="flex min-w-0 flex-col gap-5 xl:sticky xl:top-0">
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.create.failed}>
              {errorText(refusal)}
            </Notice>
          )}
          {tried > 0 && count > 0 && <Notice tone="danger" title={t.create.fix(count)} />}
          <Route
            name={name}
            listen={listen}
            capacity={vm ? single : capacity}
            existing={scaling?.instances ?? []}
          />
          <Verifications
            listen={listen}
            balancing={balancing}
            ready={open && !!listen.target && !Object.keys(omitFiles(all.listen)).length}
          />
          <CodeBlock
            label={t.create.command}
            code={[
              addCommand(name, listen, balancing),
              ...(scales ? [scaleCommand(listen.target, capacity)] : []),
            ].join("\n")}
          />
        </aside>
      </div>
    </Dialog>
  );
}

/** What the checks of the server say nothing about. */
const omitFiles = ({ chain, key, password, allow, ...rest }: Wrong) => rest;

/** From the visitor to the instances. */
function Route({
  name,
  listen,
  capacity,
  existing,
}: {
  name: string;
  listen: Listen;
  capacity: Capacity;
  existing: string[];
}) {
  const { t, locale } = useI18n();
  const { data: node } = useQuery(nodeQuery);
  const target = useTargets().find((i) => i.name === listen.target);
  const auto = capacity.mode === "auto";
  const [min, max] = auto
    ? [Number(capacity.min) || 1, Number(capacity.max) || 1]
    : [capacity.count, capacity.count];
  const planned = Math.min(50, Math.max(1, auto ? Math.min(Math.max(min, existing.length), max) : min));
  const names = [...existing];
  if (!names.length && listen.target) names.push(listen.target);
  for (let n = 0; listen.target && names.length < planned; n++) {
    const next = `${listen.target}-replica-${n}`;
    if (!names.includes(next)) names.push(next);
  }
  const port = listen.targetPort && `:${listen.targetPort}`;
  const hops = t.traffic.hops;
  const shown = names.slice(0, Math.min(3, planned));
  const steps = [
    {
      title: `${(isWeb(listen) && listen.host) || listen.address || node?.name || t.traffic.node}:${listen.port || usualPorts[listen.protocol]}`,
      note: hops[listen.protocol],
    },
    { title: name || t.traffic.unnamed, note: hops.entry },
    ...shown.map((n, i) => ({
      title: `${n}${port}`,
      note:
        i > 0 && !existing.includes(n)
          ? hops.new
          : i === 0 && target && target.state !== "running"
            ? hops.stopped
            : hops.running,
    })),
    ...(planned > 3 ? [{ title: hops.others(planned - 3), note: hops.news }] : []),
    ...(auto && max > planned ? [{ title: hops.upTo(formatNumber(max, locale)), note: hops.load }] : []),
  ];
  return (
    <section>
      <h2 className="heading m-0 text-lg">{t.traffic.route}</h2>
      <ol className="m-0 mt-2.5 list-none p-0">
        {steps.map((s) => (
          <li
            key={s.title}
            className="relative ml-1.5 border-gauge border-l-2 pb-3 pl-4 last:border-transparent"
          >
            <span aria-hidden className="absolute top-1 -left-1.75 size-3 rounded-full bg-gauge" />
            <strong className="break-all font-mono font-semibold text-sm">{s.title}</strong>
            <div className="text-muted text-sm">{s.note}</div>
          </li>
        ))}
      </ol>
    </section>
  );
}

/** The value, once it has stopped changing for a moment. */
function useSettled<T>(value: T, delay = 400) {
  const [settled, setSettled] = useState(value);
  const key = JSON.stringify(value);
  // biome-ignore lint/correctness/useExhaustiveDependencies: the content matters, not the object
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [key, delay]);
  return settled;
}

const looks = {
  ok: { Icon: CircleCheck, color: "text-success" },
  warning: { Icon: TriangleAlert, color: "text-warning" },
  failed: { Icon: CircleAlert, color: "text-danger" },
};

/** The port, the domain and the container, tried by the server before anything is created. */
export function Verifications({
  listen,
  balancing,
  ready,
  entrypoint,
}: {
  listen: Listen;
  balancing: Balancing;
  ready: boolean;
  entrypoint?: string;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  // Without a domain, a certificate of the person is needed to know anything.
  const possible = ready && (listen.protocol !== "https" || !!listen.host || !!listen.chain);
  // The password and the addresses have nothing to be tried, and a password goes no
  // further than it must.
  const { password, allow, ...where } = toListenChange(listen);
  const wanted = {
    ...where,
    ...(entrypoint && !asksPassword(listen) && { password: "" }), // HTTP is refused with one
    check: toBalancingChange(balancing).check,
  };
  const asked = useSettled(wanted);
  const settled = JSON.stringify(asked) === JSON.stringify(wanted);
  const found = useQuery({ ...checkQuery(asked, entrypoint), enabled: possible && settled });
  return (
    <section>
      <h2 className="heading m-0 text-lg">{t.traffic.verifications}</h2>
      <div role="status" className={clsx("mt-1", found.isPlaceholderData && "opacity-60")}>
        {!possible ? (
          <p className="m-0 text-muted text-sm">{t.traffic.verifyLater}</p>
        ) : found.isError ? (
          <p className="m-0 break-words text-danger text-sm">{errorText(found.error)}</p>
        ) : !found.data ? (
          <Skeleton lines={2} />
        ) : (
          <ul className="m-0 list-none p-0">
            {found.data.items
              // The capacity says it already, where the choice is made.
              .filter((r) => r.subject !== "state")
              .map((r) => {
                const { Icon, color } = looks[r.status];
                return (
                  <li key={r.subject} className="mt-2 flex gap-2.5">
                    <Icon aria-hidden size={18} className={clsx("mt-0.5 flex-none", color)} />
                    <span className="min-w-0 break-words">
                      <span className="sr-only">{t.traffic.outcome[r.status]} : </span>
                      {checkText(r, t)}
                    </span>
                  </li>
                );
              })}
          </ul>
        )}
      </div>
    </section>
  );
}
