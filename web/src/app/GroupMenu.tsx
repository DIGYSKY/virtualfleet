import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronDown, Ellipsis } from "lucide-react";
import { type FormEvent, useId, useState } from "react";
import { api, ask, type Group, type Operation, type Schemas } from "@/api/client";
import { groupsQuery, instancesQuery, operationsQuery, secretsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { TextField } from "@/components/Field";
import { Menu, type MenuAction } from "@/components/Menu";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { actionIcons, useErrorText, useFollow } from "./actions";
import { GroupDialog } from "./GroupDialog";
import { checkGroupName, copyName } from "./groups";
import { useRemoval } from "./removal";
import { useRights } from "./rights";

type Verb = "start" | "stop" | "restart";

/** Everything that can be asked of a group, on its card and above its instances. */
export function GroupMenu({ group: g, compact }: { group: Group; compact?: boolean }) {
  const { t } = useI18n();
  const { can, denied } = useRights();
  const { data: secrets } = useQuery({ ...secretsQuery, enabled: can("admin") });
  const kept = secrets?.items.filter((s) => s.group === g.name).length;
  const toast = useToast();
  const client = useQueryClient();
  const errorText = useErrorText();
  const follow = useFollow();
  const [round, setRound] = useState(0);
  const [open, setOpen] = useState<"change" | "copy">();
  const [order, setOrder] = useState<{ verb: "stop" | "restart"; plan: Schemas["Plan"] }>();
  const [ordering, setOrdering] = useState(false);
  const removal = useRemoval<string>({
    call: (name) => ask(api.DELETE("/groups/{name}", { params: { path: { name } } })),
    done: t.groups.removed,
    failed: t.groups.removeFailed,
    refresh: [groupsQuery.queryKey],
  });

  const send = async (verb: Verb, dry_run: boolean) => {
    const params = { path: { name: g.name }, query: { dry_run } };
    try {
      return await ask<unknown>(api.POST(`/groups/{name}/${verb}`, { params }));
    } catch (error) {
      toast.failure(t.groups.failed[verb](g.name), errorText(error));
    }
  };
  const carryOut = async (verb: Verb) => {
    const done = (await send(verb, false)) as { items: Operation[] } | undefined;
    if (!done) return;
    for (const operation of done.items) follow(operation);
    client.invalidateQueries({ queryKey: operationsQuery.queryKey });
    if (verb === "start") toast.success(t.groups.started(g.name));
  };
  const confirm = async (verb: "stop" | "restart") => {
    const plan = await send(verb, true);
    if (!plan) return;
    setOrder({ verb, plan: plan as Schemas["Plan"] });
    setOrdering(true);
  };
  const show = (what: "change" | "copy") => {
    setRound(round + 1);
    setOpen(what);
  };

  const all = g.usage.instances;
  const still = g.running ? undefined : all ? t.groups.noneRuns : t.groups.empty;
  const actions: MenuAction[] = [
    {
      label: t.actions.start,
      icon: actionIcons.start,
      denied: denied("operator") ?? (!all ? t.groups.empty : g.running >= all ? t.groups.allRun : undefined),
      onSelect: () => carryOut("start"),
    },
    {
      label: t.actions.stop,
      icon: actionIcons.stop,
      denied: denied("operator") ?? still,
      onSelect: () => confirm("stop"),
    },
    {
      label: t.actions.restart,
      icon: actionIcons.restart,
      denied: denied("operator") ?? still,
      onSelect: () => confirm("restart"),
    },
    {
      label: t.groups.change,
      icon: actionIcons.change,
      denied: denied("admin"),
      onSelect: () => show("change"),
    },
    {
      label: t.groups.copy,
      icon: actionIcons.clone,
      denied: denied("admin") ?? (g.project ? t.groups.notProject : undefined),
      onSelect: () => show("copy"),
    },
    {
      label: t.groups.remove,
      icon: actionIcons.delete,
      danger: true,
      denied:
        denied("admin") ??
        (g.name === "default"
          ? t.groups.keepDefault
          : g.project
            ? t.groups.withProject
            : all
              ? t.groups.notEmpty(all)
              : kept
                ? t.secrets.of(kept)
                : undefined),
      onSelect: () => removal.ask(g.name),
    },
  ];
  return (
    <>
      <Menu
        trigger={
          compact ? (
            <Button size="xs" variant="quiet" aria-label={t.groups.menuOf(g.name)} className="-mr-3">
              <Ellipsis aria-hidden size={16} />
            </Button>
          ) : (
            <Button
              size="sm"
              aria-label={t.groups.menuOf(g.name)}
              icon={<ChevronDown aria-hidden size={14} />}
            >
              {t.groups.menu}
            </Button>
          )
        }
        actions={actions}
      />
      <GroupDialog
        key={`change ${round}`}
        edited={g}
        open={open === "change"}
        onOpenChange={() => setOpen(undefined)}
      />
      <CopyDialog key={`copy ${round}`} group={g} open={open === "copy"} close={() => setOpen(undefined)} />
      <ConfirmDialog
        open={ordering}
        onOpenChange={setOrdering}
        title={t.groups.confirm[order?.verb ?? "stop"](g.name)}
        action={t.actions[order?.verb ?? "stop"]}
        onConfirm={() => {
          setOrdering(false);
          if (order) carryOut(order.verb);
        }}
      >
        <div className="flex flex-col gap-2">
          <p className="m-0">{t.groups.how[order?.verb ?? "stop"]}</p>
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {order?.plan.interrupts?.map((name) => (
              <li key={name} className="break-all font-mono text-sm">
                {name}
              </li>
            ))}
          </ul>
          {order?.plan.unlisted && <p className="m-0">{t.groups.more}</p>}
        </div>
      </ConfirmDialog>
      <ConfirmDialog {...removal.dialog} title={t.groups.removeTitle(g.name)} action={t.groups.remove}>
        {t.groups.removeBody}
      </ConfirmDialog>
    </>
  );
}

function CopyDialog({ group: g, open, close }: { group: Group; open: boolean; close: () => void }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const follow = useFollow();
  const id = useId();
  const { data: groups } = useQuery({ ...groupsQuery, enabled: open });
  const { data: instances } = useQuery({ ...instancesQuery, enabled: open });
  const [name, setName] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();

  const known = (groups?.items ?? []).map((one) => one.name);
  const mistake = checkGroupName(name, known, t);
  const members = (instances?.items ?? []).filter(
    (i) => i.ownership === "managed" && i.group === g.name && !i.origin,
  );
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (g.running) return;
    if (mistake) return setTried(true);
    setBusy(true);
    setRefusal(undefined);
    try {
      const params = { path: { name: g.name } };
      const done = await ask<unknown>(api.POST("/groups/{name}/copy", { params, body: { name } }));
      for (const o of (done as Schemas["GroupChanged"]).operations) follow(o);
      client.invalidateQueries({ queryKey: groupsQuery.queryKey });
      client.invalidateQueries({ queryKey: instancesQuery.queryKey });
      close();
      toast.success(t.groups.copied(name));
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      busy={busy}
      title={t.groups.copyTitle(g.name)}
      footer={
        <>
          <Button disabled={busy} onClick={close}>
            {t.cancel}
          </Button>
          <Button
            type="submit"
            form={id}
            variant="primary"
            busy={busy}
            disabled={g.running > 0}
            focusableWhenDisabled
          >
            {t.groups.copySubmit}
          </Button>
        </>
      }
    >
      <form id={id} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
        {g.running > 0 && (
          <Notice tone="warning" title={t.groups.stopFirst}>
            {t.groups.stopFirstHint}
          </Notice>
        )}
        <TextField
          label={t.groups.copyName}
          hint={t.groups.copyHint}
          error={tried || known.includes(name) ? mistake || undefined : undefined}
          mono
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={name}
          onValueChange={(next) => {
            setRefusal(undefined);
            setName(next.trim());
          }}
        />
        {!mistake && members.length > 0 && (
          <div>
            <p className="m-0 font-medium">{t.groups.copies}</p>
            <ul className="m-0 mt-1 flex list-none flex-col gap-1 p-0 text-sm">
              {members.map((i) => (
                <li key={`${i.type}/${i.name}`} className="break-words">
                  {t.groups.copiesTo(i.name, copyName(i.name, g.name, name))}
                </li>
              ))}
            </ul>
          </div>
        )}
        {members.length > 1 && (
          <p className="m-0 text-muted text-sm">{g.isolated ? t.groups.copyNames : t.groups.copyShared}</p>
        )}
        <p className="m-0 text-muted text-sm">{t.groups.copyRest}</p>
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.groups.copyFailed}>
            {errorText(refusal)}
          </Notice>
        )}
        <CodeBlock label={t.create.command} code={`vfctl clone group ${g.name} ${name || "NAME"}`} />
      </form>
    </Dialog>
  );
}
