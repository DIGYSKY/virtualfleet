import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { ApiError, api, ask, type Instance, type InstanceType } from "@/api/client";
import { instancesQuery, loadQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { Meter } from "@/components/Meter";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import { formatSize, parseSize } from "@/lib/format";
import { useErrorText, useFollow } from "./actions";
import { check, type Draft, fullName, moveTo, newDraft, toCommand, toRequest } from "./draft";
import { type Edit, InstanceForm, usePools, useUsualPool } from "./InstanceForm";
import { byName } from "./instances";
import { useInstanceLoads } from "./load";
import { runsDocker, settingValue, touched, usesImage } from "./settings";

/** Closing keeps what was typed, until the page is left. */
export function CreateDialog({
  type,
  parent,
  asked: key,
  open,
  onOpenChange,
  onSwitch,
}: {
  type: InstanceType;
  /** Where to create it. Without one, the last choice stays. */
  parent?: Instance;
  /** Another number each time the window is asked for. */
  asked: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Creates the other kind instead. */
  onSwitch: (type: InstanceType) => void;
}) {
  const { t } = useI18n();
  const router = useRouter();
  const client = useQueryClient();
  const errorText = useErrorText();
  const follow = useFollow();
  const { data: instances } = useQuery(instancesQuery);
  const [drafts, setDrafts] = useState({ vm: newDraft("vm"), ctr: newDraft("ctr") });
  const [advanced, setAdvanced] = useState(false);
  const [tried, setTried] = useState(0);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLInputElement>(null);
  const formId = useId();

  // biome-ignore lint/correctness/useExhaustiveDependencies: only when it is asked for
  useEffect(() => {
    if (parent)
      setDrafts((now) => ({ ...now, [type]: { ...now[type], ...moveTo(parent.name, parent.group) } }));
  }, [key]);

  const draft = drafts[type];
  const all = check(draft, instances?.items ?? [], t);
  // Nothing is wrong yet in a form that was just opened, except a name already taken.
  const wrong = tried ? all : draft.name && all.name ? { name: all.name } : {};
  const mistakes = Object.keys(wrong).length;
  const request = toRequest(draft);
  const edit: Edit = (change) => {
    setRefusal(undefined);
    setDrafts((now) => ({ ...now, [type]: { ...now[type], ...change } }));
  };
  const change = (next: boolean) => {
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
    if (Object.keys(all).length) {
      // A mistake may be in a field of the advanced mode.
      if (Object.keys(all).some((field) => isAdvanced(field, type))) setAdvanced(true);
      setTried((n) => n + 1);
      return;
    }
    setBusy(true);
    try {
      const asked = await ask(api.POST("/instances", { body: request }));
      if (!("id" in asked)) throw new ApiError("internal");
      await client.invalidateQueries({ queryKey: instancesQuery.queryKey });
      change(false);
      router.history.push(`/instances/${encodeURIComponent(request.name)}`);
      // After a failure, the window opens again with everything that was typed.
      follow(asked).then((done) => {
        if (done?.status === "failed") return;
        setDrafts((now) =>
          fullName(now[type]) === asked.instance ? { ...now, [type]: newDraft(type) } : now,
        );
      });
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  const changed = touched(draft);
  const more = changed.length + draft.disks.length + draft.nics.length;
  const docker = runsDocker(draft);
  const privileged = type === "ctr" && !draft.parent && settingValue("privileged", draft) === true;
  return (
    <Dialog
      open={open}
      onOpenChange={change}
      size="workspace"
      initialFocus={first}
      busy={busy}
      title={t.create[type]}
      toolbar={<Level advanced={advanced} onChange={setAdvanced} />}
      footer={
        <>
          <Button onClick={() => change(false)}>{t.cancel}</Button>
          <Button type="submit" form={formId} variant="primary" busy={busy}>
            {t.create.submit[type]}
          </Button>
        </>
      }
    >
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_22rem]">
        <form id={formId} ref={form} noValidate onSubmit={submit} className="min-w-0">
          <InstanceForm
            draft={draft}
            edit={edit}
            wrong={wrong}
            advanced={advanced}
            edited={new Set(changed)}
            first={first}
          />
        </form>
        <aside className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-0">
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.create.failed}>
              {errorText(refusal)}
            </Notice>
          )}
          {tried > 0 && mistakes > 0 && <Notice tone="danger" title={t.create.fix(mistakes)} />}
          {type === "vm" && usesImage(draft) && !draft.keys.trim() && !draft.password && (
            <Notice tone="warning" title={t.create.noKey} />
          )}
          {type === "vm" && usesImage(draft) && !!draft.keys.trim() && !draft.password && (
            <Notice title={t.create.noConsole}>{t.create.noConsoleHint}</Notice>
          )}
          {(docker || privileged) && (
            <Notice
              tone="warning"
              title={docker ? t.config.dockerTitle : t.config.privilegedTitle}
              actions={<Button onClick={() => onSwitch("vm")}>{t.create.vm}</Button>}
            >
              {docker ? t.config.dockerHint : t.config.privilegedHint}
            </Notice>
          )}
          {more > 0 && (
            <div className="flex flex-wrap items-center justify-between gap-x-3">
              <span>{t.config.changed(more)}</span>
              <Button variant="quiet" size="sm" onClick={() => edit({ settings: {}, disks: [], nics: [] })}>
                {t.config.reset}
              </Button>
            </div>
          )}
          <Recap draft={draft} />
          <CodeBlock label={t.create.command} code={toCommand(request, draft.scripts)} />
          <p className="m-0 text-muted text-sm">
            {t.create.commandHint} {t.create.download} {t.create.afterwards}
          </p>
        </aside>
      </div>
    </Dialog>
  );
}

/** The standard and advanced modes. */
export function Level({ advanced, onChange }: { advanced: boolean; onChange: (advanced: boolean) => void }) {
  const { t } = useI18n();
  return (
    <SegmentedControl
      label={t.create.level}
      value={advanced ? "advanced" : "standard"}
      onValueChange={(level) => onChange(level === "advanced")}
      segments={[
        { value: "standard", label: t.create.standard },
        { value: "advanced", label: t.create.advanced },
      ]}
    />
  );
}

const standard = new Set(["name", "group", "image", "sum", "user", "password", "keys"]);

/** Whether a mistake is in a field that only the advanced mode shows. */
export const isAdvanced = (field: string, type: InstanceType) =>
  !standard.has(field) &&
  !field.startsWith("value.") &&
  (type === "vm" || !/^(port\.\d+\.container|volume\.|env\.)/.test(field));

/** What the node will have left. */
function Recap({ draft }: { draft: Draft }) {
  const { t, locale } = useI18n();
  const { data: load } = useQuery(loadQuery);
  const pools = usePools();
  const usualPool = useUsualPool();
  const { data: instances } = useQuery(instancesQuery);
  const loads = useInstanceLoads();
  const parent = byName(instances?.items, draft.parent);
  // What runs inside an instance is taken from what it already has.
  const memoryBar = draft.parent
    ? parent?.memory && {
        label: t.inside.memoryOf(draft.parent),
        used: loads.of(parent)?.memory ?? 0,
        capacity: parent.memory,
      }
    : load?.node && {
        label: t.config.nodeMemory,
        used: load.node.memory,
        capacity: load.node.memory_total,
      };
  const vm = draft.type === "vm";
  const size = (n: number) => formatSize(n, locale);
  const wanted = new Map<string, number>();
  if (vm && !draft.parent) {
    const main = draft.pool || usualPool;
    const own = settingValue("source", draft) === "disk" ? 0 : draft.disk;
    for (const [pool, bytes] of [
      [main, own] as const,
      ...draft.disks.map((d) => [d.pool || main, parseSize(d.size) ?? 0] as const),
    ])
      wanted.set(pool, (wanted.get(pool) ?? 0) + bytes);
  }
  const bars = [
    ...(memoryBar && draft.memory ? [{ ...memoryBar, more: draft.memory }] : []),
    ...pools
      .filter((p) => wanted.get(p.name))
      .map((p) => ({ ...p, label: t.config.poolUse(p.name), more: wanted.get(p.name) ?? 0 })),
  ];
  if (!bars.length) return null;
  const short = bars.find((b) => b.used + b.more > b.capacity);
  const memory = !!short && short.label === (memoryBar || undefined)?.label;
  const free = short ? size(Math.max(0, short.capacity - short.used)) : "";
  return (
    <>
      {short && (
        <Notice
          tone="warning"
          title={
            memory
              ? draft.parent
                ? t.inside.tooMuchMemory(draft.parent, free)
                : t.config.tooMuchMemory(free)
              : t.config.tooMuchDisk((short as { name?: string }).name ?? "")
          }
        >
          {!memory && t.config.thin}
        </Notice>
      )}
      <Card title={t.config.afterwards}>
        <div className="flex flex-col gap-4 pt-1">
          {bars.map((b) => (
            <Meter
              key={b.label}
              label={b.label}
              value={(b.used / b.capacity) * 100}
              added={(b.more / b.capacity) * 100}
              text={t.detail.of(size(b.used + b.more), size(b.capacity))}
              tone={b.used + b.more > b.capacity ? "warning" : "normal"}
            />
          ))}
          <div className="flex flex-wrap gap-x-4 gap-y-1 text-muted text-sm">
            <Key className="bg-gauge-other">{t.config.used}</Key>
            <Key className="bg-gauge">{t.config.added[draft.type]}</Key>
          </div>
        </div>
      </Card>
    </>
  );
}

const Key = ({ className, children }: { className: string; children: ReactNode }) => (
  <span className="flex items-center gap-1.5">
    <span aria-hidden className={`size-3 rounded-sm ${className}`} />
    {children}
  </span>
);
