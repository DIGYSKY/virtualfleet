import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { type FormEvent, type ReactNode, useId, useRef, useState } from "react";
import { api, ask, type Project, type Schemas } from "@/api/client";
import { groupsQuery, projectsQuery } from "@/api/queries";
import { Button, type ButtonVariant } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextAreaField, TextField } from "@/components/Field";
import type { MenuAction } from "@/components/Menu";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { formatNumber, formatSize } from "@/lib/format";
import { actionIcons, useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import { isKey, stops } from "./draft";
import { focusFirstError } from "./passwords";
import {
  allRights,
  type HomeDraft,
  homeWords,
  keysOf,
  newHome,
  projectHref,
  projectMistake,
  type Right,
  toHome,
} from "./projects";
import { useRights } from "./rights";

/** Creates a project, or changes one: what it is for, and its rights. The button and its window. */
export function ProjectDialog({
  known = [],
  variant = "primary",
}: {
  known?: readonly Project[];
  variant?: ButtonVariant;
}) {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return (
    <>
      <Button
        variant={variant}
        denied={denied("admin")}
        onClick={() => {
          setRound(round + 1);
          setOpen(true);
        }}
      >
        {t.projects.create}
      </Button>
      <Window key={round} known={known} open={open} onOpenChange={setOpen} />
    </>
  );
}

/** Changing a project: what asks for it, and its window. */
export function useEditProject(p: Project): { action: MenuAction; window: ReactNode } {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return {
    action: {
      label: t.projects.edit,
      icon: actionIcons.change,
      denied: denied("admin"),
      onSelect: () => {
        setRound(round + 1);
        setOpen(true);
      },
    },
    window: <Window key={round} edited={p} known={[]} open={open} onOpenChange={setOpen} />,
  };
}

function Window({
  edited,
  known,
  open,
  onOpenChange,
}: {
  edited?: Project;
  known: readonly Project[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const router = useRouter();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [name, setName] = useState(edited?.name ?? "");
  const [description, setDescription] = useState(edited?.description ?? "");
  const had = edited?.rights ?? [];
  const [rights, setRights] = useState<readonly Right[]>(had);
  const [home, setHome] = useState<HomeDraft>();
  const [isolated, setIsolated] = useState(true);
  const groups = useQuery({ ...groupsQuery, enabled: open && !edited });
  // Its rules stay, whatever is asked here.
  const group = groups.data?.items.find((g) => g.name === name && name !== "default");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const taken = !edited && known.some((p) => p.name === name);
  const mistake = edited ? "" : projectMistake(name, known, t);
  const badKey = !!home && !keysOf(home).every(isKey);
  const text = description.trim();
  // Only what changes: someone else may change the rest meanwhile.
  const change: Schemas["ProjectChange"] = {
    ...(text !== (edited?.description ?? "") && { description: text }),
    ...((rights.length !== had.length || rights.some((right) => !had.includes(right))) && {
      rights: [...rights],
    }),
  };
  const words = edited
    ? [
        ...["vfctl", "set", "project", name],
        ...(change.description === undefined ? [] : [`desc=${text}`]),
        ...(change.rights ? [`rights=${rights.join(",") || "none"}`] : []),
      ]
    : [
        "vfctl",
        "add",
        "project",
        name || "NAME",
        ...(text ? [`desc=${text}`] : []),
        ...(isolated || group ? [] : ["isolated=off"]),
        ...(home ? homeWords(home) : []),
      ];

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (mistake || badKey) {
      setTried(true);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    try {
      await ask(
        edited
          ? api.PATCH("/projects/{name}", { params: { path: { name } }, body: change })
          : api.POST("/projects", {
              body: {
                name,
                description: text,
                ...(!group && { isolated }),
                ...(home && { vm: toHome(home) }),
              },
            }),
      );
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      client.invalidateQueries({ queryKey: groupsQuery.queryKey });
      onOpenChange(false);
      toast.success(edited ? t.projects.saved : t.projects.created(name));
      if (!edited) router.history.push(projectHref(name));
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
      title={edited ? t.projects.edit : t.projects.create}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button
            type="submit"
            form={id}
            variant="primary"
            busy={busy}
            disabled={!!edited && !Object.keys(change).length}
          >
            {edited ? t.projects.save : t.projects.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <Fields>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={edited ? t.projects.saveFailed : t.projects.createFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          {!edited && (
            <TextField
              label={t.projects.name}
              hint={t.projects.nameHint}
              error={(tried || taken) && mistake ? mistake : undefined}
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
          )}
          <TextField
            label={t.projects.description}
            optional
            maxLength={500}
            value={description}
            onValueChange={setDescription}
          />
          {!edited &&
            (group && !taken ? (
              <p className="m-0 text-muted text-sm">{t.projects.keepsGroup(group.isolated)}</p>
            ) : (
              <CheckboxField
                label={t.projects.isolateNew}
                hint={t.projects.isolateHint}
                checked={isolated}
                onCheckedChange={setIsolated}
              />
            ))}
          {!edited && <HomeFields value={home} onChange={setHome} badKey={tried && badKey} />}
          {edited && !edited.vm && (
            <fieldset className="m-0 flex flex-col gap-3 border-0 p-0">
              <legend className="p-0 font-medium">{t.compose.projectRights}</legend>
              <p className="m-0 text-muted text-sm">{t.compose.projectRightsHint}</p>
              {allRights.map((right) => (
                <CheckboxField
                  key={right}
                  label={t.compose.right[right]}
                  hint={t.compose.rightHint[right]}
                  checked={rights.includes(right)}
                  onCheckedChange={(on) =>
                    setRights(allRights.filter((r) => (r === right ? on : rights.includes(r))))
                  }
                />
              ))}
            </fieldset>
          )}
          {(!edited || Object.keys(change).length > 0) && (
            <CodeBlock label={t.create.command} code={words.map(quote).join(" ")} />
          )}
        </Fields>
      </form>
    </Dialog>
  );
}

/** Gives the project a VM of its own, or not. */
function HomeFields({
  value,
  onChange,
  badKey,
}: {
  value?: HomeDraft;
  onChange: (value?: HomeDraft) => void;
  badKey: boolean;
}) {
  const { t, locale } = useI18n();
  const size = (n: number) => formatSize(n, locale);
  const choice = (key: "vcpu" | "memory" | "disk", values: readonly number[], show: (n: number) => string) =>
    value && (
      <SelectField
        label={t.script[key]}
        options={values.map((n) => ({ value: String(n), label: show(n) }))}
        value={value[key]}
        onValueChange={(next) => onChange({ ...value, [key]: next })}
      />
    );
  return (
    <>
      <CheckboxField
        label={t.projects.own}
        hint={t.projects.ownHint}
        checked={!!value}
        onCheckedChange={(on) => onChange(on ? newHome : undefined)}
      />
      {value && (
        <>
          <div className="grid grid-cols-[repeat(auto-fit,minmax(min(8rem,100%),1fr))] items-start gap-4">
            {choice("vcpu", stops.vm.vcpu, (n) => t.create.cores(formatNumber(n, locale)))}
            {choice(
              "memory",
              stops.vm.memory.filter((n) => n >= 2 ** 30),
              size,
            )}
            {choice("disk", stops.disk, size)}
          </div>
          <TextAreaField
            label={t.create.keys}
            hint={t.create.keysHint}
            optional
            error={badKey ? t.create.badKey : undefined}
            mono
            rows={3}
            value={value.keys}
            onValueChange={(keys) => onChange({ ...value, keys })}
          />
          <p className="m-0 text-muted text-sm">{t.projects.ownForGood}</p>
        </>
      )}
    </>
  );
}
