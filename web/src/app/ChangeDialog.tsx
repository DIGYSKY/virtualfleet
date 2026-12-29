import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useEffect, useId, useMemo, useRef, useState } from "react";
import { ApiError, api, ask, type Instance, type InstanceDetail, type Schemas } from "@/api/client";
import { instanceQuery, instancesQuery, planQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { Tag } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { useSettled } from "@/lib/useSettled";
import { useErrorText, useFollow } from "./actions";
import { isAdvanced, Level } from "./CreateDialog";
import { check, draftOf, toChange, toSetCommand } from "./draft";
import { type Edit, InstanceForm } from "./InstanceForm";
import { settingKeys, settingValue } from "./settings";
import { changedNames, settingLabel, settingText } from "./settingText";

type Props = { target: Instance; open: boolean; onOpenChange: (open: boolean) => void };

/** Changes an instance, once what it costs is on screen. */
export function ChangeDialog(props: Props) {
  return props.open ? <Opened {...props} /> : null;
}

function Opened({ target, open, onOpenChange }: Props) {
  const { t } = useI18n();
  // What the page behind knows may be old, and would undo what changed since.
  const found = useQuery({ ...instanceQuery(target.name), refetchOnMount: "always" });
  const errorText = useErrorText();
  const current = found.isFetchedAfterMount && !found.isFetching ? found.data : undefined;
  // What it was when the window opened: the page behind may change meanwhile.
  const [shown, setShown] = useState<InstanceDetail>();
  useEffect(() => {
    if (current?.settings) setShown((now) => now ?? current);
  }, [current]);

  if (shown) return <ChangeForm i={shown} onOpenChange={onOpenChange} />;
  return (
    <Dialog open={open} onOpenChange={onOpenChange} size="workspace" title={t.change.title(target.name)}>
      {found.isError ? (
        <Notice tone="danger" title={errorText(found.error)} />
      ) : current && !current.settings ? (
        <Notice title={t.change.adminOnly} />
      ) : (
        <Skeleton lines={8} />
      )}
    </Dialog>
  );
}

function ChangeForm({ i, onOpenChange }: { i: InstanceDetail; onOpenChange: (open: boolean) => void }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const errorText = useErrorText();
  const follow = useFollow();
  const { data: instances } = useQuery(instancesQuery);
  const before = useMemo(() => draftOf(i), [i]);
  const [draft, setDraft] = useState(before);
  const [advanced, setAdvanced] = useState(false);
  const [tried, setTried] = useState(0);
  const [now, setNow] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLInputElement>(null);
  const formId = useId();

  const wrong = check(draft, instances?.items ?? [], t);
  const mistakes = Object.keys(wrong).length;
  const change = mistakes ? {} : toChange(before, draft);
  const some = Object.keys(change).length > 0;
  const asked = JSON.stringify([change, now]);
  const settled = useSettled(asked, 350);
  const plan = useQuery({ ...planQuery(i.name, change, now), enabled: some && settled === asked });
  const waiting = some && (settled !== asked || plan.isPending);
  const effects = new Set(some ? plan.data?.changes?.map((c) => c.effect) : []);
  const runs = i.state === "running" || i.state === "paused" || i.state === "restarting";
  const recreates = effects.has("recreate");
  const interrupts = some && !waiting ? (plan.data?.interrupts ?? []) : [];
  const chooses = effects.has("restart") && runs && i.type === "vm";
  const edited = new Set(settingKeys.filter((key) => settingValue(key, draft) !== settingValue(key, before)));
  const edit: Edit = (next) => {
    setRefusal(undefined);
    setDraft((d) => ({ ...d, ...next }));
  };

  useEffect(() => {
    if (tried) form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }, [tried]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (mistakes) {
      if (Object.keys(wrong).some((field) => isAdvanced(field, i.type))) setAdvanced(true);
      setTried((n) => n + 1);
      return;
    }
    // Nothing starts before the person could read what it costs.
    if (!some || waiting || !plan.data || busy) return;
    setBusy(true);
    try {
      const operation = await ask(
        api.PATCH("/instances/{name}", {
          params: { path: { name: i.name }, query: { restart: interrupts.length > 0 } },
          body: change as Schemas["InstanceChange"],
        }),
      );
      if (!("id" in operation)) throw new ApiError("internal");
      await client.invalidateQueries({ queryKey: instancesQuery.queryKey });
      onOpenChange(false);
      follow(operation);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };

  const problem = refusal ?? (some && !waiting ? plan.error : undefined);
  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      size="workspace"
      initialFocus={first}
      busy={busy}
      title={t.change.title(i.name)}
      toolbar={<Level advanced={advanced} onChange={setAdvanced} />}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            busy={busy}
            disabled={!mistakes && (!some || waiting || !!plan.error)}
            focusableWhenDisabled
          >
            {recreates ? t.change.submitRecreate : chooses && now ? t.change.submitRestart : t.change.submit}
          </Button>
        </>
      }
    >
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_24rem]">
        <form id={formId} ref={form} noValidate onSubmit={submit} className="min-w-0">
          <InstanceForm
            draft={draft}
            edit={edit}
            wrong={wrong}
            advanced={advanced}
            before={before}
            edited={edited}
            first={first}
          />
        </form>
        <aside className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-0">
          {!!problem && (
            <Notice tone="danger" announce title={t.change.refused}>
              {errorText(problem)}
            </Notice>
          )}
          {tried > 0 && mistakes > 0 && <Notice tone="danger" title={t.create.fix(mistakes)} />}
          {!waiting && (recreates || interrupts.length > 0) && (
            <Notice
              tone="warning"
              title={interrupts.length ? t.change.interrupts(interrupts) : t.change.replaced}
            >
              {recreates && t.change.recreate}
            </Notice>
          )}
          <Card title={t.change.plan}>
            <div aria-live="polite">
              {!some ? (
                <p className="m-0 text-muted">{t.change.nothing}</p>
              ) : waiting ? (
                <p className="m-0 text-muted">{t.change.checking}</p>
              ) : (
                plan.data && <Changes plan={plan.data} group={change.group as string} from={i.group} />
              )}
            </div>
          </Card>
          {chooses && (
            <div className="flex flex-col gap-1.25">
              <span className="font-medium">{t.change.when}</span>
              <SegmentedControl
                label={t.change.when}
                value={now ? "now" : "later"}
                onValueChange={(when) => setNow(when === "now")}
                segments={[
                  { value: "later", label: t.change.later },
                  { value: "now", label: t.change.now },
                ]}
              />
            </div>
          )}
          {some && <CodeBlock label={t.create.command} code={toSetCommand(before, change)} />}
          {i.type === "vm" && <p className="m-0 text-muted text-sm">{t.change.fixed}</p>}
        </aside>
      </div>
    </Dialog>
  );
}

const tones = { live: "neutral", restart: "warning", recreate: "warning" } as const;

type ChangesProps = {
  plan: Schemas["Plan"];
  group?: string;
  from?: string;
  /** Leaves out when it changes: the engine has nothing to do. */
  known?: boolean;
};

/** Each setting that changes: what it was, what it becomes, and when. */
export function Changes({ plan, group, from, known }: ChangesProps) {
  const { t, locale } = useI18n();
  const lines = [
    ...(group ? [{ setting: "group", before: from, after: group, effect: "live" as const }] : []),
    ...(plan.changes ?? []),
  ];
  return (
    <ul className="m-0 flex list-none flex-col gap-2.5 p-0">
      {lines.map((c) => (
        <li key={c.setting} className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
          <span className="font-medium">{settingLabel(c.setting, t)}</span>
          {!known && <Tag tone={tones[c.effect]}>{t.change.effect[c.effect]}</Tag>}
          <span className="w-full break-words text-sm">
            {["env", "env_secrets", "file_secrets"].includes(c.setting) ? (
              changedNames(c.before, c.after).join(", ")
            ) : c.setting === "password" ? null : ( // never shown
              <>
                <span className="text-muted">{settingText(c.setting, c.before, t, locale)}</span>{" "}
                <span aria-hidden>→</span>
                <span className="sr-only">{t.change.becomes}</span>{" "}
                {settingText(c.setting, c.after, t, locale)}
              </>
            )}
          </span>
        </li>
      ))}
    </ul>
  );
}
