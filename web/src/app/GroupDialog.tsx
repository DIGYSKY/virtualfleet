import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useRef, useState } from "react";
import { api, ask, type Group } from "@/api/client";
import { groupsQuery, networksQuery, poolsQuery, projectsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText, useFollow } from "./actions";
import {
  checkGroup,
  type GroupDraft,
  type GroupWrong,
  groupCommand,
  groupDraft,
  movesInstances,
  newGroup,
  toGroupChange,
} from "./groups";
import { commonNetwork } from "./networks";
import { focusFirstError } from "./passwords";
import { useRights } from "./rights";

/** The button and the window that create a group. `suggested`: a name to start from. */
export function CreateGroup({
  suggested,
  small,
  onCreated,
}: {
  suggested?: string;
  small?: boolean;
  onCreated?: (name: string) => void;
}) {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return (
    <>
      <Button
        variant={small ? "secondary" : "primary"}
        size={small ? "sm" : "md"}
        denied={denied("admin")}
        onClick={() => {
          setRound(round + 1);
          setOpen(true);
        }}
      >
        {t.groups.create}
      </Button>
      <GroupDialog
        key={round}
        suggested={suggested}
        open={open}
        onOpenChange={setOpen}
        onCreated={onCreated}
      />
    </>
  );
}

/** Creates a group, or changes its rules. A new key forgets what was typed. */
export function GroupDialog({
  edited,
  suggested,
  open,
  onOpenChange,
  onCreated,
}: {
  edited?: Group;
  suggested?: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (name: string) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const follow = useFollow();
  const { data: groups } = useQuery({ ...groupsQuery, enabled: open });
  const [first] = useState(() => (edited ? groupDraft(edited) : newGroup(suggested)));
  const [draft, setDraft] = useState(first);
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  /** The instances that stop, once the server has named them. */
  const [stops, setStops] = useState<string[]>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const known = edited ? [] : (groups?.items ?? []).map((g) => g.name);
  const all = checkGroup(draft, known, t);
  const change = toGroupChange(edited ? first : newGroup(), draft);
  const wrong: GroupWrong = tried ? all : {};
  const edit = (next: Partial<GroupDraft>) => {
    setRefusal(undefined);
    setStops(undefined);
    setDraft((now) => ({ ...now, ...next }));
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    // The window may be opened from another form, which gets the event too.
    e.stopPropagation();
    if (Object.keys(all).length) {
      setTried(true);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    setRefusal(undefined);
    try {
      if (!edited) {
        await ask(api.POST("/groups", { body: { ...change, name: draft.name } }));
      } else {
        const path = { name: edited.name };
        if (movesInstances(change) && !stops) {
          const query = { restart: true, dry_run: true };
          const plan = await ask<unknown>(
            api.PATCH("/groups/{name}", { params: { path, query }, body: change }),
          );
          const { interrupts = [] } = plan as { interrupts?: string[] };
          if (interrupts.length) {
            setStops(interrupts);
            return;
          }
        }
        const done = await ask<unknown>(
          api.PATCH("/groups/{name}", { params: { path, query: { restart: !!stops } }, body: change }),
        );
        for (const o of (done as { operations: Parameters<typeof follow>[0][] }).operations) follow(o);
      }
      await client.invalidateQueries({ queryKey: groupsQuery.queryKey });
      if (edited?.project) client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      onOpenChange(false);
      toast.success(edited ? t.groups.saved(edited.name) : t.groups.created(draft.name));
      if (!edited) onCreated?.(draft.name);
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
      busy={busy}
      title={edited ? t.groups.changeTitle(edited.name) : t.groups.create}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={id}
            variant="primary"
            busy={busy}
            disabled={!!edited && !Object.keys(change).length}
            focusableWhenDisabled
          >
            {!edited ? t.groups.submit : stops ? t.groups.saveAndStop : t.groups.save}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
        {!edited && (
          <TextField
            label={t.groups.name}
            hint={t.create.nameHint}
            error={wrong.name ?? (known.includes(draft.name) ? all.name : undefined)}
            mono
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={draft.name}
            onValueChange={(name) => edit({ name: name.trim() })}
          />
        )}
        <TextField
          label={t.groups.description}
          optional
          maxLength={500}
          value={draft.description}
          onValueChange={(description) => edit({ description })}
        />
        <Rules draft={draft} edit={edit} wrong={wrong} />
        {stops && (
          <Notice tone="warning" announce title={t.groups.moves(stops.length)}>
            <span className="break-words">
              {t.groups.movesHint} {stops.join(", ")}.
            </span>
          </Notice>
        )}
        {refusal !== undefined && (
          <Notice tone="danger" announce title={edited ? t.groups.saveFailed : t.groups.createFailed}>
            {errorText(refusal)}
          </Notice>
        )}
        {(!edited || Object.keys(change).length > 0) && (
          <CodeBlock
            label={t.create.command}
            code={groupCommand(edited ? "set" : "add", draft.name, change)}
          />
        )}
      </form>
    </Dialog>
  );
}

function Rules({
  draft,
  edit,
  wrong,
}: {
  draft: GroupDraft;
  edit: (next: Partial<GroupDraft>) => void;
  wrong: GroupWrong;
}) {
  const { t } = useI18n();
  const { data: networks } = useQuery(networksQuery);
  const { data: groups } = useQuery(groupsQuery);
  const { data: pools } = useQuery(poolsQuery);
  // The network of an isolated group is for nobody else.
  const own = new Set(groups?.items.flatMap((g) => g.networks.map((n) => `${n.type}/${n.name}`)));
  const choices = (type: "ctr" | "vm", value: string) => {
    const engine = type === "vm" ? "libvirt" : "docker";
    const names = (networks?.items ?? [])
      .filter((n) => n.engine === engine && !n.default && !own.has(`${type}/${n.name}`))
      .filter((n) => type === "vm" || n.name !== commonNetwork) // already the one of everybody
      .map((n) => n.name);
    return choose(names, value, t.groups.everybody);
  };
  const number = (key: "vcpu" | "memory" | "disk" | "instances", label: string, hint?: string) => (
    <TextField
      label={label}
      hint={hint}
      error={wrong[key]}
      autoComplete="off"
      inputMode={key === "instances" ? "numeric" : key === "vcpu" ? "decimal" : undefined}
      value={draft[key]}
      onValueChange={(value) => edit({ [key]: value.trim() })}
    />
  );
  return (
    <>
      <Part title={t.groups.network}>
        {draft.name === "default" ? (
          <p className="m-0 text-muted text-sm">{t.groups.defaultStays}</p>
        ) : draft.previews ? (
          <p className="m-0 text-muted text-sm">{t.previews.groupStays}</p>
        ) : (
          <CheckboxField
            label={t.groups.isolate}
            hint={t.groups.isolateHint}
            checked={draft.isolated}
            onCheckedChange={(isolated) => edit({ isolated })}
          />
        )}
        {draft.isolated && (
          <CheckboxField
            label={t.groups.internet}
            hint={t.groups.internetHint}
            checked={draft.internet}
            onCheckedChange={(internet) => edit({ internet })}
          />
        )}
      </Part>
      <Part title={t.groups.rules} hint={t.groups.rulesHint}>
        <Pair>
          {!draft.isolated && (
            <>
              <SelectField
                label={t.groups.networkOf.ctr}
                options={choices("ctr", draft.containerNetwork)}
                value={draft.containerNetwork}
                onValueChange={(containerNetwork) => edit({ containerNetwork })}
              />
              <SelectField
                label={t.groups.networkOf.vm}
                options={choices("vm", draft.vmNetwork)}
                value={draft.vmNetwork}
                onValueChange={(vmNetwork) => edit({ vmNetwork })}
              />
            </>
          )}
          <SelectField
            label={t.groups.pool}
            options={choose(
              (pools?.items ?? []).map((p) => p.name),
              draft.pool,
              t.groups.usualPool,
            )}
            value={draft.pool}
            onValueChange={(pool) => edit({ pool })}
          />
        </Pair>
      </Part>
      <Part title={t.groups.quotas} hint={t.groups.quotasHint}>
        <Pair>
          {number("vcpu", t.groups.cpu)}
          {number("memory", t.groups.memory, t.groups.sizeHint)}
          {number("disk", t.groups.disk, t.groups.sizeHint)}
          {number("instances", t.groups.instances)}
        </Pair>
        {(draft.vcpu || draft.memory) && <p className="m-0 text-muted text-sm">{t.groups.quotaLimits}</p>}
      </Part>
    </>
  );
}

const choose = (names: readonly string[], value: string, none: string) => [
  { value: "", label: none },
  ...[...new Set([...names, ...(value ? [value] : [])])].sort().map((name) => ({ value: name, label: name })),
];

const Pair = ({ children }: { children: ReactNode }) => (
  <div className="grid grid-cols-[repeat(auto-fit,minmax(min(13rem,100%),1fr))] items-start gap-4">
    {children}
  </div>
);

const Part = ({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) => (
  <fieldset className="m-0 flex min-w-0 flex-col gap-3 border-0 border-line border-t p-0 pt-3">
    <legend className="float-left p-0 font-medium">{title}</legend>
    {hint && <p className="m-0 text-muted text-sm">{hint}</p>}
    {children}
  </fieldset>
);
