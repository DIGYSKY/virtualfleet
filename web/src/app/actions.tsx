import { type QueryClient, useQuery, useQueryClient } from "@tanstack/react-query";
import clsx from "clsx";
import { Copy, Download, OctagonX, Pencil, Play, Plus, RotateCcw, Square, Trash2 } from "lucide-react";
import { createContext, type ReactNode, useCallback, useContext, useMemo, useState } from "react";
import {
  ApiError,
  api,
  ask,
  type Instance,
  type InstanceType,
  type Operation,
  type Schemas,
} from "@/api/client";
import {
  deletionQuery,
  entrypointsQuery,
  followOperation,
  instanceQuery,
  instancesQuery,
  operationsQuery,
  projectsQuery,
} from "@/api/queries";
import { ConfirmDialog } from "@/components/Dialog";
import { CheckboxField } from "@/components/Field";
import type { MenuAction } from "@/components/Menu";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { AdoptDialog } from "./AdoptDialog";
import { ChangeDialog } from "./ChangeDialog";
import { CloneDialog } from "./CloneDialog";
import { CreateDialog } from "./CreateDialog";
import { listening } from "./entrypoints";
import { type Action, actionsFor, byName, childrenOf, instanceKey, isLost } from "./instances";
import { type Impact, impactOf } from "./orders";
import { roleFor, useRights } from "./rights";

/** What our words say in full. */
const complete = new Set([
  "forbidden",
  "code_required",
  "too_many_attempts",
  "weak_password",
  "last_admin",
  "totp_required",
  "local_only",
]);

export function useErrorText() {
  const { t } = useI18n();
  return useCallback(
    (error: unknown) => {
      const known = error instanceof ApiError ? error : new ApiError("internal");
      if (complete.has(known.code)) return t.errors[known.code];
      const { host, addresses, busy } = known.details;
      if (busy && t.updates.busy[busy]) return t.updates.busy[busy];
      if (known.code === "domain_in_use" && host && addresses) return t.subdomains.foreign(host, addresses);
      // The server explains in English: its words only add to ours.
      return [t.errors[known.code] ?? t.errors.internal, known.message].filter(Boolean).join(" ");
    },
    [t],
  );
}

export const actionIcons = {
  start: <Play aria-hidden size={16} />,
  stop: <Square aria-hidden size={16} />,
  restart: <RotateCcw aria-hidden size={16} />,
  change: <Pencil aria-hidden size={16} />,
  clone: <Copy aria-hidden size={16} />,
  delete: <Trash2 aria-hidden size={16} />,
  adopt: <Download aria-hidden size={16} />,
};

/** The operations whose end will be told: forcing a stop gives the same one again. */
const told = new WeakMap<QueryClient, Set<string>>();

/** Tells how an operation ended, wherever the person is by then. */
export function useFollow() {
  const { t } = useI18n();
  const toast = useToast();
  const client = useQueryClient();
  const errorText = useErrorText();
  return async (asked: Operation) => {
    client.invalidateQueries({ queryKey: operationsQuery.queryKey });
    const followed = told.get(client) ?? new Set();
    told.set(client, followed);
    if (followed.has(asked.id)) return;
    followed.add(asked.id);
    try {
      const done = await followOperation(asked.id);
      if (done.status === "failed") toast.failure(t.done.failed[done.action](done.instance), done.error);
      else toast.success(t.done.succeeded[done.action](done.instance));
      return done;
    } catch (error) {
      toast.failure(t.done.unknown[asked.action](asked.instance), errorText(error));
    } finally {
      followed.delete(asked.id);
    }
  };
}

type Act = (i: Instance, action: Action) => void;
/** `onSent` runs once the person has agreed, not when they step back. */
type ActOnAll = (all: readonly Instance[], action: Order, onSent?: () => void) => void;
type Force = (i: Instance) => void;
const ActionsContext = createContext<{ run: Act; runAll: ActOnAll; force: Force } | null>(null);

/** What is asked at once, once the person has agreed to a stop. */
type Order = Extract<Action, "start" | "stop" | "restart">;

/** Opens the window that creates an instance, on the node or in another instance. */
type Create = (type: InstanceType, parent?: Instance) => void;
const CreateContext = createContext<Create | null>(null);

export function useCreate() {
  const create = useContext(CreateContext);
  if (!create) throw new Error("useCreate needs an ActionsProvider");
  return create;
}

/** Opens the window that adopts these instances, or the progress of an adoption. */
type Adopt = (what: readonly Instance[] | string) => void;
const AdoptContext = createContext<Adopt | null>(null);

export function useAdopt() {
  const adopt = useContext(AdoptContext);
  if (!adopt) throw new Error("useAdopt needs an ActionsProvider");
  return adopt;
}

/** What stops with an instance. `more`: an engine does not answer, and nobody can list the rest. */
type Stops = { names: string[]; more: boolean };

/** Carries out the actions of every screen, and asks before a deletion. */
export function ActionsProvider({
  children: content,
  onDeleted,
}: {
  children: ReactNode;
  onDeleted: (name: string) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const client = useQueryClient();
  const errorText = useErrorText();
  const follow = useFollow();
  // The target outlives the dialog, which still shows its name while closing.
  const [target, setTarget] = useState<Instance | null>(null);
  const [open, setOpen] = useState(false);
  const [dialog, setDialog] = useState<"change" | "clone" | "delete">("delete");
  const [asking, setAsking] = useState(false);
  const [keep, setKeep] = useState(false);
  const [adoption, setAdoption] = useState<{ key: number; open: boolean; what: Parameters<Adopt>[0] }>({
    key: 0,
    open: false,
    what: [],
  });

  const [creation, setCreation] = useState<{ key: number; type: InstanceType; parent?: Instance }>({
    key: 0,
    type: "vm",
  });
  const [creating, setCreating] = useState(false);
  const create: Create = (type, parent) => {
    setCreation((now) => ({ key: now.key + 1, type, parent }));
    setCreating(true);
  };
  /** Orders that stop instances, until the person agrees. */
  const [order, setOrder] = useState<{
    action: Exclude<Order, "start">;
    targets: readonly Instance[];
    plan: Stops;
    /** Absent when it could not be read. */
    impact?: Impact;
    onSent?: () => void;
  }>();
  const [ordering, setOrdering] = useState(false);
  const [forced, setForced] = useState<Instance>();
  const [forcing, setForcing] = useState(false);

  // What goes away with an instance.
  const { data: instances } = useQuery(instancesQuery);
  const children = target ? childrenOf(target, instances?.items) : [];
  const { data: detail } = useQuery({
    ...instanceQuery(target?.name ?? ""),
    enabled: open && dialog === "delete" && !!target?.inside?.length,
  });
  const silent = detail?.engines?.some((e) => e.state === "failed");
  const { data: plan } = useQuery({
    ...deletionQuery(target?.name ?? "", target?.type ?? "vm"),
    enabled: open && dialog === "delete" && !!target && !isLost(target),
  });
  const volumes = plan && (plan.volumes ?? []);
  const { data: entrypoints } = useQuery({ ...entrypointsQuery, enabled: open && dialog === "delete" });
  const leaving =
    target &&
    t.traffic.leaving(
      instances?.items.filter((i) => i.origin === target.name).length ?? 0,
      (entrypoints?.items ?? [])
        .filter((e) => e.target === target.name)
        .map(listening)
        .join(", "),
    );

  const adopt: Adopt = (what) => {
    setAdoption((now) => ({ key: now.key + 1, open: true, what }));
  };

  const send = async (
    i: Instance,
    action: Exclude<Action, "change" | "clone" | "adopt">,
    how: { keep_volumes?: boolean; forget?: boolean; timeout?: number } = {},
  ) => {
    const params = { path: { name: i.name }, query: { type: i.type } };
    try {
      const asked = await ask<unknown>(
        action === "delete"
          ? api.DELETE("/instances/{name}", {
              params: { ...params, query: { ...params.query, ...how } },
            })
          : api.POST(`/instances/{name}/${action}`, {
              params: { ...params, query: { ...params.query, ...how } },
            }),
      );
      return asked as Operation;
    } catch (error) {
      toast.failure(t.done.failed[action](i.name), errorText(error));
    }
  };

  const carryOut = async (i: Instance, action: Order) => {
    const asked = await send(i, action);
    if (asked) await follow(asked);
  };

  const runAll: ActOnAll = async (all, action, onSent) => {
    if (action === "start") {
      for (const i of all) carryOut(i, action);
      onSent?.();
      return;
    }
    // What runs inside another one follows it.
    const targets = all.filter((i) => !all.some((p) => p.name === i.parent && p.ownership === "managed"));
    const plan: Stops = { names: [], more: false };
    for (const i of targets) {
      if (!i.inside?.length) continue;
      try {
        const params = { path: { name: i.name }, query: { type: i.type, dry_run: true } };
        const found = await ask<unknown>(api.POST(`/instances/{name}/${action}`, { params }));
        const { interrupts = [], unlisted } = found as Schemas["Plan"];
        plan.names.push(...interrupts);
        plan.more ||= !!unlisted;
      } catch (error) {
        toast.failure(t.done.failed[action](i.name), errorText(error));
        return;
      }
    }
    if (!targets.length) return;
    const impact = await Promise.all([
      client.fetchQuery(entrypointsQuery),
      client.fetchQuery(projectsQuery),
      client.fetchQuery(instancesQuery),
    ]).then(
      ([entrypoints, projects, instances]) =>
        impactOf([...targets.map((i) => i.name), ...plan.names], {
          entrypoints: entrypoints.items,
          projects: projects.items,
          instances: instances.items,
        }),
      // It is not a reason to refuse a stop: the window says that it does not know.
      () => undefined,
    );
    setOrder({ action, targets, plan, impact, onSent });
    setOrdering(true);
  };

  const run: Act = (i, action) => {
    if (action === "adopt") return adopt([i]);
    if (action === "delete" || action === "change" || action === "clone") {
      setKeep(false);
      setTarget(i);
      setDialog(action);
      setOpen(true);
      return;
    }
    return runAll([i], action);
  };

  const confirm = async (i: Instance) => {
    setAsking(true);
    const asked = await send(i, "delete", isLost(i) ? { forget: true } : { keep_volumes: keep });
    setAsking(false);
    if (!asked) return;
    setOpen(false);
    const done = await follow(asked);
    if (done?.status === "succeeded") onDeleted(i.name);
  };

  const force: Force = (i) => {
    setForced(i);
    setForcing(true);
  };
  const within = forced ? childrenOf(forced, instances?.items).filter((c) => c.state === "running") : [];

  const names = order?.targets.map((i) => i.name) ?? [];
  return (
    <ActionsContext value={{ run, runAll, force }}>
      <AdoptContext value={adopt}>
        <CreateContext value={create}>{content}</CreateContext>
      </AdoptContext>
      <CreateDialog
        type={creation.type}
        parent={creation.parent}
        asked={creation.key}
        open={creating}
        onOpenChange={setCreating}
        onSwitch={create}
      />
      <ConfirmDialog
        open={ordering}
        onOpenChange={setOrdering}
        title={order?.action === "restart" ? t.inside.confirmRestart(names) : t.inside.confirmStop(names)}
        action={t.actions[order?.action ?? "stop"]}
        danger={order?.action !== "restart"}
        onConfirm={() => {
          setOrdering(false);
          for (const i of order?.targets ?? []) if (order) carryOut(i, order.action);
          order?.onSent?.();
        }}
      >
        <div className="flex flex-col gap-2">
          {names.length > 1 && (
            <ul className="m-0 flex list-none flex-col gap-1 p-0">
              {names.map((name) => (
                <li key={name} className="break-all font-mono text-sm">
                  {name}
                </li>
              ))}
            </ul>
          )}
          {!!order?.plan.names.length && (
            <p className="m-0 break-words">
              {order.action === "restart"
                ? t.inside.restarts(order.plan.names)
                : t.inside.stops(order.plan.names)}
            </p>
          )}
          {order?.plan.more && <p className="m-0">{t.inside.unknown}</p>}
          {order && !order.impact && <p className="m-0">{t.order.unsure}</p>}
          {!!order?.impact?.down.length && (
            <p className="m-0 break-words font-medium">{t.order.down[order.action](order.impact.down)}</p>
          )}
          {order?.impact?.users.map(({ app, at }) => (
            <p key={app} className="m-0 break-words font-medium">
              {t.order.users(app, at)}
            </p>
          ))}
          <p className="m-0 text-muted">{t.order.kept}</p>
        </div>
      </ConfirmDialog>
      <ConfirmDialog
        open={forcing}
        onOpenChange={setForcing}
        title={t.force.title(forced?.name ?? "")}
        action={t.force.action}
        danger
        onConfirm={async () => {
          setForcing(false);
          const asked = forced && (await send(forced, "stop", { timeout: 0 }));
          if (asked) await follow(asked);
        }}
      >
        <div className="flex flex-col gap-2">
          <p className="m-0">{t.force.risk[forced?.type ?? "vm"]}</p>
          {within.length > 0 && (
            <p className="m-0 break-words font-medium">{t.inside.stops(within.map((c) => c.name))}</p>
          )}
        </div>
      </ConfirmDialog>
      <AdoptDialog
        key={adoption.key}
        what={adoption.what}
        open={adoption.open}
        onOpenChange={(open) => setAdoption((now) => ({ ...now, open }))}
      />
      {target && (
        <>
          <ChangeDialog target={target} open={open && dialog === "change"} onOpenChange={setOpen} />
          <CloneDialog target={target} open={open && dialog === "clone"} onOpenChange={setOpen} />
        </>
      )}
      <ConfirmDialog
        open={open && dialog === "delete"}
        onOpenChange={setOpen}
        title={t.deletion.title(target?.name ?? "")}
        action={t.actions.delete}
        danger
        busy={asking}
        typeName={target?.name}
        onConfirm={() => target && confirm(target)}
      >
        <div className="flex flex-col gap-3">
          <p className="m-0">
            {target && isLost(target)
              ? t.inside.forgets(target.parent ?? "")
              : target?.type === "vm"
                ? t.deletion.vm
                : t.deletion.ctr}
          </p>
          {leaving && <p className="m-0 font-medium">{leaving}</p>}
          {children.length > 0 && (
            <p className="m-0 break-words font-medium">{t.inside.deletes(children.map((c) => c.name))}</p>
          )}
          {target && !isLost(target) && (
            <p className={clsx("m-0 break-words", volumes?.length && !keep && "font-medium")}>
              {!volumes
                ? t.deletion.unsure[target.type]
                : !volumes.length
                  ? t.deletion.nothing[target.type]
                  : keep
                    ? t.deletion.keeps(volumes)
                    : t.deletion.erases(volumes)}
            </p>
          )}
          {silent && <p className="m-0">{t.inside.unknown}</p>}
          {target && !isLost(target) && volumes?.length !== 0 && (
            <CheckboxField
              label={target.type === "vm" ? t.deletion.keepDisks : t.deletion.keepVolumes}
              checked={keep}
              onCheckedChange={setKeep}
            />
          )}
        </div>
      </ConfirmDialog>
    </ActionsContext>
  );
}

function useActions() {
  const actions = useContext(ActionsContext);
  if (!actions) throw new Error("useAct needs an ActionsProvider");
  return actions;
}
export const useAct = () => useActions().run;
export const useActOnAll = () => useActions().runAll;
export const useForce = () => useActions().force;

/** The stop of an instance that is not over, or that failed and left it running. */
export function useStopping() {
  const { data } = useQuery(operationsQuery);
  return (i: Instance) => {
    if (i.ownership !== "managed") return;
    const last = data?.items.find((o) => o.instance === i.name && o.type === i.type);
    if (last?.action !== "stop" || last.status === "succeeded") return;
    if (last.status === "failed" && !["running", "paused", "restarting"].includes(i.state)) return;
    return last;
  };
}

/** Why an action cannot be asked now, for the buttons that stay visible. */
export function useDenied() {
  const { t } = useI18n();
  const { denied } = useRights();
  const { data } = useQuery(instancesQuery);
  return (i: Instance, action: Action) => {
    const parent = byName(data?.items, i.parent);
    return (
      denied(roleFor(action)) ??
      (action === "delete" && i.protected ? t.protectedHint : undefined) ??
      (parent && parent.state !== "running" ? t.inside.parentOff(parent.name) : undefined)
    );
  };
}

/** The same actions for the tree, the list and the page of an instance. */
export function useMenuActions() {
  const { t } = useI18n();
  const act = useAct();
  const create = useCreate();
  const why = useDenied();
  const force = useForce();
  const stopping = useStopping();
  const { denied } = useRights();
  return (i: Instance): MenuAction[] => [
    ...(stopping(i)
      ? [
          {
            label: t.force.action,
            icon: <OctagonX aria-hidden size={16} />,
            danger: true,
            denied: why(i, "stop"),
            onSelect: () => force(i),
          },
        ]
      : []),
    ...actionsFor(i).map((action) => ({
      label: t.actions[action],
      icon: actionIcons[action],
      danger: action === "delete",
      denied: why(i, action),
      onSelect: () => act(i, action),
    })),
    ...(i.inside ?? []).map((type) => ({
      label: t.inside.create[type],
      icon: <Plus aria-hidden size={16} />,
      denied: denied("admin") ?? (i.state === "running" ? undefined : t.inside.parentOff(i.name)),
      onSelect: () => create(type, i),
    })),
  ];
}

/** The instances with an operation in progress. */
export function useBusy(operations: readonly Operation[] | undefined) {
  return useMemo(() => {
    const open = operations?.filter((o) => o.status === "pending" || o.status === "running") ?? [];
    const keys = new Set(open.map((o) => instanceKey({ name: o.instance, type: o.type as InstanceType })));
    return (i: Instance) => keys.has(instanceKey(i));
  }, [operations]);
}
