import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { type App, api, ask } from "@/api/client";
import { projectsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { BuildFields, PortField, SourceFields } from "./AppFields";
import { actionIcons, useErrorText } from "./actions";
import { Reading, useOutline } from "./ComposeFields";
import { Fields } from "./CreateEntrypoint";
import { focusFirstError } from "./passwords";
import { type BuildDraft, buildOf, checkBuild, setAppCommand, settle, toAppChange } from "./projects";
import { useRights } from "./rights";
import { SecretScope } from "./SecretChoice";

/** Changes how an app is built. Its container and its domain have their own pages. */
export function ChangeApp({ app, label }: { app: App; label?: string }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return (
    <>
      <Button
        variant={label ? "quiet" : undefined}
        size={label ? "sm" : undefined}
        icon={label ? undefined : actionIcons.change}
        denied={denied("admin")}
        aria-label={label ? undefined : t.apps.edit}
        onClick={() => {
          setRound(round + 1);
          setOpen(true);
        }}
      >
        {label ?? t.actions.change}
      </Button>
      <Change key={round} app={app} open={open} onOpenChange={setOpen} />
    </>
  );
}

function Change({
  app,
  open,
  onOpenChange,
}: {
  app: App;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  // The app may be read again meanwhile: what is typed is compared with what was shown.
  const [before] = useState(() => buildOf(app));
  const [draft, setDraft] = useState<BuildDraft>(before);
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const [kept] = useState(() => new Set(app.secret_names));
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const { outline, reading, error } = useOutline(draft, open);
  const { data: projects } = useQuery(projectsQuery);
  const home = projects?.items.find((p) => p.name === app.project)?.vm;
  const after = settle(draft, outline);
  const all = checkBuild(draft, t, outline);
  const change = toAppChange(before, after);
  const changed = Object.keys(change).length > 0;
  const part = {
    value: after,
    edit: (next: Partial<BuildDraft>) => {
      setRefusal(undefined);
      setDraft((now) => ({ ...now, ...next }));
    },
    wrong: tried ? all : {},
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (Object.keys(all).length) {
      setTried(true);
      focusFirstError(form.current);
      return;
    }
    setBusy(true);
    try {
      await ask(api.PATCH("/apps/{name}", { params: { path: { name: app.name } }, body: change }));
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.apps.saved, t.apps.savedHint);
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
      title={t.apps.editTitle(app.name)}
      description={t.apps.editHint}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy} disabled={!changed}>
            {t.apps.save}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit}>
        <SecretScope value={app.project}>
          <Fields>
            {refusal !== undefined && (
              <Notice tone="danger" announce title={t.apps.saveFailed}>
                {errorText(refusal)}
              </Notice>
            )}
            <SourceFields {...part} />
            <PortField {...part} outline={outline} />
            {(reading || error) && <Reading outline={outline} reading={reading} error={error} />}
            <BuildFields {...part} advanced outline={outline} kept={kept} home={home} />
            {changed && (
              <CodeBlock
                label={t.create.command}
                code={setAppCommand(app.name, change, !!app.compose || !!app.script)}
              />
            )}
          </Fields>
        </SecretScope>
      </form>
    </Dialog>
  );
}
