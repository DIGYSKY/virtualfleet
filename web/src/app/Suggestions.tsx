import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { type App, api, ask, type Schemas } from "@/api/client";
import { projectsQuery, releasesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, PasswordField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import { focusFirstError } from "./passwords";
import { suggestionCommands } from "./projects";
import { useRights } from "./rights";
import { SecretScope, ValueOrSecret } from "./SecretChoice";

type Suggestion = Schemas["Suggestion"];

const keyOf = (s: Suggestion) => `${s.kind} ${s.name ?? ""}`;

function useAnswer(app: App) {
  const client = useQueryClient();
  return async (answers: Schemas["SuggestionAnswers"]) => {
    await ask(api.POST("/apps/{name}/suggestions", { params: { path: { name: app.name } }, body: answers }));
    await Promise.all([
      client.invalidateQueries({ queryKey: projectsQuery.queryKey }),
      client.invalidateQueries({ queryKey: releasesQuery(app.name).queryKey }),
    ]);
  };
}

/** What the Dockerfile of the last version asks for, and that the app does not have. */
export function Suggestions({ app }: { app: App }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const toast = useToast();
  const errorText = useErrorText();
  const answer = useAnswer(app);
  // The window keeps the list that it opened with: another version may bring its own.
  const [shown, setShown] = useState<Suggestion[]>([]);
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const [busy, setBusy] = useState(false);
  const list = app.suggestions ?? [];
  const ignore = async () => {
    setBusy(true);
    try {
      await answer({ ignore: list.map(({ kind, name }) => ({ kind, name })) });
      toast.success(t.image.ignored);
    } catch (error) {
      toast.failure(t.image.failed, errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      {list.length > 0 && (
        <Notice
          tone="warning"
          title={t.image.title}
          actions={
            <>
              <Button
                variant="primary"
                denied={denied("admin")}
                onClick={() => {
                  setShown(list);
                  setRound(round + 1);
                  setOpen(true);
                }}
              >
                {t.image.see}
              </Button>
              <Button busy={busy} denied={denied("admin")} onClick={ignore}>
                {t.image.ignoreAll}
              </Button>
            </>
          }
        >
          <ul className="m-0 list-disc pl-5">
            {list.map((s) => (
              <li key={keyOf(s)} className="break-words">
                {t.image.asks[s.kind](s.name ?? "", s.value ?? "", s.before ?? "")}
              </li>
            ))}
          </ul>
          <p className="m-0 mt-1">{t.image.hint}</p>
        </Notice>
      )}
      <Choice key={round} app={app} list={shown} open={open} onOpenChange={setOpen} />
    </>
  );
}

function Choice({
  app,
  list,
  open,
  onOpenChange,
}: {
  app: App;
  list: readonly Suggestion[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const errorText = useErrorText();
  const answer = useAnswer(app);
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set());
  const [values, setValues] = useState<Record<string, string>>({});
  const [shared, setShared] = useState<Record<string, string | undefined>>({});
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const typedFor = (s: Suggestion) => values[keyOf(s)] ?? s.value ?? "";
  const taken = list.filter((s) => !left.has(keyOf(s)));
  // An empty variable may be on purpose, unless it is a secret.
  const lacks = (s: Suggestion) => {
    const secret = shared[keyOf(s)];
    if (secret !== undefined) return !secret;
    return s.kind !== "port" && !typedFor(s).trim() && (s.kind !== "variable" || !!s.secret);
  };
  const answers: Schemas["SuggestionAnswers"] = {
    ...(taken.length && {
      accept: taken.map((s) => ({
        kind: s.kind,
        ...(s.name && { name: s.name }),
        ...(shared[keyOf(s)] !== undefined
          ? { secret: shared[keyOf(s)] }
          : typedFor(s) !== (s.value ?? "") && { value: typedFor(s) }),
      })),
    }),
    ...(taken.length < list.length && {
      ignore: list
        .filter((s) => left.has(keyOf(s)))
        .map((s) => ({ kind: s.kind, ...(s.name && { name: s.name }) })),
    }),
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (taken.some(lacks)) {
      setTried(true);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    try {
      await answer(answers);
      onOpenChange(false);
      toast.success(taken.length ? t.image.accepted : t.image.ignored);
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
      title={t.image.dialog(app.name)}
      description={t.image.dialogHint}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {taken.length ? t.image.accept : t.image.ignore}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <SecretScope value={app.project}>
          <Fields>
            {refusal !== undefined && (
              <Notice tone="danger" announce title={t.image.failed}>
                {errorText(refusal)}
              </Notice>
            )}
            {list.map((s) => {
              const key = keyOf(s);
              const name = s.name ?? "";
              const field = {
                label: s.kind === "volume" ? t.image.volumeOf(name) : t.image.valueOf(name),
                hint: s.secret ? t.image.secret : undefined,
                error: tried && lacks(s) ? t.image.needed : undefined,
                value: typedFor(s),
                onValueChange: (value: string) => {
                  setRefusal(undefined);
                  setValues((now) => ({ ...now, [key]: value }));
                },
              };
              const input = s.secret ? (
                <PasswordField {...field} />
              ) : (
                <TextField {...field} mono autoComplete="off" autoCapitalize="off" spellCheck={false} />
              );
              return (
                <div key={key} className="flex flex-col gap-2">
                  <CheckboxField
                    label={t.image.asks[s.kind](name, s.value ?? "", s.before ?? "")}
                    hint={`${t.image.from(s.file)}${s.kind === "port" ? ` ${t.image.portFollows}` : ""}`}
                    checked={!left.has(key)}
                    onCheckedChange={(on) =>
                      setLeft((now) => new Set(on ? [...now].filter((k) => k !== key) : [...now, key]))
                    }
                  />
                  {s.kind !== "port" && !left.has(key) && (
                    <div className="pl-7">
                      {s.kind === "variable" ? (
                        <ValueOrSecret
                          variable={name}
                          shared={shared[key]}
                          error={tried && lacks(s) ? t.secrets.choose : undefined}
                          onChange={(next) => {
                            setRefusal(undefined);
                            setShared((now) => ({ ...now, [key]: next }));
                          }}
                        >
                          {input}
                        </ValueOrSecret>
                      ) : (
                        input
                      )}
                    </div>
                  )}
                </div>
              );
            })}
            <CodeBlock
              label={t.create.command}
              code={suggestionCommands(app.name, answers, list).join("\n")}
            />
          </Fields>
        </SecretScope>
      </form>
    </Dialog>
  );
}
