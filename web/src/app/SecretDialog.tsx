import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Dices, Plus } from "lucide-react";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type SharedSecret } from "@/api/client";
import { groupsQuery, operationsQuery, projectsQuery, secretsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, PasswordField, SelectField, TextAreaField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText, useFollow } from "./actions";
import { Fields } from "./CreateEntrypoint";
import { focusFirstError } from "./passwords";
import { useRights } from "./rights";
import {
  randomValue,
  relaunchCommand,
  secretCommand,
  secretKey,
  secretMistake,
  staleIn,
  userOf,
} from "./secrets";

const plain = { mono: true, autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;

/** The button and its window. In a form, what is typed there stays. */
export function CreateSecret({
  group,
  suggested,
  small,
  onCreated,
}: {
  /** The only one that it may be for. */
  group?: string;
  /** The name of the variable that it is for. */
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
        size={small ? "sm" : "md"}
        icon={<Plus aria-hidden size={16} />}
        denied={denied("admin")}
        onClick={() => {
          setRound(round + 1);
          setOpen(true);
        }}
      >
        {t.secrets.add}
      </Button>
      <SecretDialog
        key={round}
        group={group}
        suggested={suggested}
        open={open}
        onOpenChange={setOpen}
        onSaved={(s) => onCreated?.(s.name)}
      />
    </>
  );
}

/** Adds a secret, or changes one. Its value is never read again. */
export function SecretDialog({
  edited,
  group: fixed,
  suggested = "",
  open,
  onOpenChange,
  onSaved,
}: {
  edited?: SharedSecret;
  group?: string;
  suggested?: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSaved?: (saved: SharedSecret) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data: groups } = useQuery({ ...groupsQuery, enabled: open && !edited && !fixed });
  const { data: known } = useQuery({ ...secretsQuery, enabled: open });
  const [picked, setPicked] = useState("default");
  const [name, setName] = useState(
    suggested
      .toLowerCase()
      .replaceAll("_", "-")
      .replace(/^[^a-z0-9]+/, ""),
  );
  const [value, setValue] = useState("");
  const [lines, setLines] = useState(false);
  const [about, setAbout] = useState(edited?.description ?? "");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const group = edited?.group ?? fixed ?? picked;
  const badName = edited ? undefined : secretMistake(name, group, known?.items ?? [], t);
  const badValue = edited || value ? undefined : t.secrets.noValue;
  const newAbout = about.trim() !== (edited?.description ?? "") ? about.trim() : undefined;
  const unchanged = !!edited && !value && newAbout === undefined;

  const field = {
    className: "w-full",
    label: edited ? t.secrets.newValue : t.secrets.value,
    hint: edited && t.secrets.newValueHint,
    error: tried ? badValue : undefined,
    value,
    onValueChange: setValue,
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    e.stopPropagation(); // the form behind is another one
    if (unchanged) return;
    if (badName || badValue) {
      setTried(true);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    setRefusal(undefined);
    try {
      const saved = edited
        ? await ask(
            api.PATCH("/groups/{name}/secrets/{secret}", {
              params: { path: { name: group, secret: edited.name } },
              body: { ...(value && { value }), ...(newAbout !== undefined && { description: newAbout }) },
            }),
          )
        : await ask(
            api.POST("/groups/{name}/secrets", {
              params: { path: { name: group } },
              body: { name, value, ...(newAbout && { description: newAbout }) },
            }),
          );
      // The form behind reads it in the list.
      await client.invalidateQueries({ queryKey: secretsQuery.queryKey });
      onOpenChange(false);
      toast.success(edited ? t.secrets.saved(saved.name) : t.secrets.added(saved.name));
      onSaved?.(saved);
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
      title={edited ? t.secrets.editTitle(edited.name) : t.secrets.addTitle}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy} disabled={unchanged}>
            {edited ? t.secrets.save : t.secrets.addSubmit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <Fields>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={edited ? t.secrets.saveFailed : t.secrets.addFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          {!edited && (
            <>
              {!fixed && (
                <SelectField
                  label={t.secrets.group}
                  hint={t.secrets.groupHint}
                  options={[...new Set([...(groups?.items ?? []).map((g) => g.name), picked])]
                    .sort()
                    .map((one) => ({ value: one, label: one }))}
                  value={picked}
                  onValueChange={setPicked}
                />
              )}
              <TextField
                label={t.secrets.name}
                hint={t.secrets.nameHint}
                error={tried || name ? badName : undefined}
                {...plain}
                value={name}
                onValueChange={(next) => setName(next.trim())}
              />
            </>
          )}
          <div className="flex flex-col items-start gap-2">
            {lines ? (
              <TextAreaField {...field} mono />
            ) : (
              // A field of one line would join the lines of a key.
              <div
                className="w-full"
                onPaste={(e) => {
                  const text = e.clipboardData.getData("text");
                  if (!text.trim().includes("\n")) return;
                  e.preventDefault();
                  setLines(true);
                  setValue(text);
                }}
              >
                <PasswordField {...field} />
              </div>
            )}
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                icon={<Dices aria-hidden size={16} />}
                onClick={() => {
                  setLines(false);
                  setValue(randomValue());
                }}
              >
                {t.secrets.generate}
              </Button>
              {!lines && (
                <Button size="sm" onClick={() => setLines(true)}>
                  {t.secrets.lines}
                </Button>
              )}
            </div>
          </div>
          <TextField
            label={t.secrets.about}
            optional
            autoComplete="off"
            value={about}
            onValueChange={setAbout}
          />
          {!unchanged && (
            <CodeBlock
              label={t.create.command}
              code={secretCommand(edited ? "set" : "add", {
                group,
                name: edited?.name ?? name,
                value: !edited || !!value,
                about: edited ? newAbout : newAbout || undefined,
              })}
            />
          )}
        </Fields>
      </form>
    </Dialog>
  );
}

/** Offers to give the new value of a secret to what still has an earlier one. */
export function RelaunchDialog({
  secret: s,
  open,
  onOpenChange,
}: {
  secret: SharedSecret;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const follow = useFollow();
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const id = useId();
  const late = staleIn(s);
  const chosen = late.filter((u) => !left.has(userOf(u, t)));
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!chosen.length) return;
    setBusy(true);
    setRefusal(undefined);
    try {
      const done = await ask(
        api.POST("/groups/{name}/secrets/{secret}/relaunch", {
          params: { path: { name: s.group, secret: s.name }, query: { restart: true } },
          body: {
            instances: chosen.flatMap((u) => u.instance || []),
            apps: chosen.flatMap((u) => u.app || []),
          },
        }),
      );
      if ("operations" in done) for (const o of done.operations) follow(o);
      for (const { queryKey } of [secretsQuery, projectsQuery, operationsQuery])
        client.invalidateQueries({ queryKey });
      onOpenChange(false);
      toast.success(t.secrets.relaunched);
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
      title={t.secrets.relaunchTitle(s.name)}
      description={t.secrets.relaunchHint}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.secrets.later}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy} disabled={!chosen.length}>
            {t.secrets.relaunchSubmit(chosen.length)}
          </Button>
        </>
      }
    >
      <form id={id} noValidate onSubmit={submit}>
        <Fields>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.secrets.relaunchFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          {!late.length && <p className="m-0">{t.secrets.upToDate}</p>}
          {late.map((u) => {
            const label = userOf(u, t);
            return (
              <CheckboxField
                key={label}
                label={label}
                hint={u.app ? t.secrets.relaunchApp : t.secrets.relaunchInstance}
                checked={!left.has(label)}
                onCheckedChange={(on) =>
                  setLeft((now) => new Set(on ? [...now].filter((one) => one !== label) : [...now, label]))
                }
              />
            );
          })}
          {chosen.length > 0 && <CodeBlock label={t.create.command} code={relaunchCommand(s, chosen)} />}
        </Fields>
      </form>
    </Dialog>
  );
}

/** The value, out of the cache of the queries: it goes away with the window. */
export function RevealDialog({
  secret: s,
  value,
  open,
  onOpenChange,
}: {
  secret: SharedSecret;
  value: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t.secrets.revealTitle(secretKey(s))}
      description={t.secrets.revealHint}
      footer={<Button onClick={() => onOpenChange(false)}>{t.close}</Button>}
    >
      <CodeBlock code={value} label={t.secrets.value} />
    </Dialog>
  );
}
