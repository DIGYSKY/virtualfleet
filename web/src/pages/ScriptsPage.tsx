import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Script } from "@/api/client";
import { scriptsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { nameMistake } from "@/app/draft";
import { type TemplateId, templates } from "@/app/library";
import { focusFirstError } from "@/app/passwords";
import { useRemoval } from "@/app/removal";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { SelectField, TextAreaField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { formatDay } from "@/lib/format";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

const path = (name: string) => ({ params: { path: { name } } });

export function ScriptsPage() {
  const { t } = useI18n();
  useTitle(t.library.title, t.settings.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.settings.title} />
      <Allowed need="admin" title={t.library.title}>
        <Scripts />
      </Allowed>
    </>
  );
}

function Scripts() {
  const { t, locale } = useI18n();
  const list = useQuery(scriptsQuery);
  const items = list.data?.items ?? [];
  // The window keeps its content while it closes.
  const [edited, setEdited] = useState<Script>();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const edit = (s?: Script) => {
    setEdited(s);
    setRound(round + 1);
    setOpen(true);
  };
  const removal = useRemoval<Script>({
    call: (s) => ask(api.DELETE("/scripts/{name}", path(s.name))),
    done: (s) => t.library.removed(s.name),
    failed: (s) => t.library.removeFailed(s.name),
    refresh: [scriptsQuery.queryKey],
  });
  const columns: Column<Script>[] = [
    {
      id: "name",
      header: t.library.name,
      width: "38%",
      sortBy: (s) => s.name,
      cell: (s) => (
        <span className="break-words">
          <span className="font-medium">{s.name}</span>
          {s.description && <span className="block text-muted text-sm">{s.description}</span>}
        </span>
      ),
    },
    {
      id: "asks",
      header: t.library.asks,
      cell: (s) =>
        s.inputs.length ? (
          <span className="break-all font-mono text-sm">{s.inputs.map((i) => i.name).join(", ")}</span>
        ) : (
          <span className="text-muted">{t.library.asksNothing}</span>
        ),
    },
    {
      id: "changed",
      header: t.library.changed,
      width: "16%",
      sortBy: (s) => s.changed_at,
      cell: (s) => formatDay(s.changed_at, locale),
    },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      cell: (s) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          <Button size="sm" aria-label={t.library.editOf(s.name)} onClick={() => edit(s)}>
            {t.library.edit}
          </Button>
          <Button
            size="sm"
            className="text-danger!"
            aria-label={t.library.removeOf(s.name)}
            onClick={() => removal.ask(s)}
          >
            {t.library.remove}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.library.title}
        note={t.library.note}
        actions={<Button onClick={() => edit()}>{t.library.add}</Button>}
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={3} />
          </div>
        ) : items.length ? (
          <Table label={t.library.title} columns={columns} rows={items} rowKey={(s) => s.name} />
        ) : (
          !list.isError && <EmptyState title={t.library.empty}>{t.library.emptyHint}</EmptyState>
        )}
      </Card>
      <ScriptDialog key={round} open={open} onOpenChange={setOpen} edited={edited} known={items} />
      <ConfirmDialog
        {...removal.dialog}
        title={t.library.removeTitle(removal.target?.name ?? "")}
        action={t.library.remove}
      >
        {t.library.removeBody}
      </ConfirmDialog>
    </>
  );
}

function ScriptDialog({
  open,
  onOpenChange,
  edited,
  known,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: Script;
  known: readonly Script[];
}) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [name, setName] = useState(edited?.name ?? "");
  const [about, setAbout] = useState(edited?.description ?? "");
  const [text, setText] = useState(edited?.text ?? "");
  const [template, setTemplate] = useState<TemplateId | "none">("none");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const models = templates(locale);
  const untouched = !text.trim() || (template !== "none" && text === models[template].text);
  const badName = edited
    ? ""
    : known.some((s) => s.name === name.trim())
      ? t.library.known
      : nameMistake(name.trim(), [], t);
  const badText = text.trim() ? "" : t.library.noText;

  const start = (from: TemplateId | "none") => {
    setTemplate(from);
    setName(from === "none" ? "" : models[from].name);
    setAbout(from === "none" ? "" : t.library.templates[from]);
    setText(from === "none" ? "" : models[from].text);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (badName || badText) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      const body = { text, ...(about.trim() && { description: about.trim() }) };
      const kept = await ask(api.PUT("/scripts/{name}", { ...path(name.trim()), body }));
      client.invalidateQueries({ queryKey: scriptsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.library.kept(kept.name));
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
      size="workspace"
      busy={busy}
      title={edited ? t.library.editOf(edited.name) : t.library.add}
      description={edited && t.library.editHint}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.library.submit}
          </Button>
        </>
      }
    >
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_22rem]">
        <form id={id} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
          {!edited && (
            <>
              <SelectField
                label={t.library.template}
                hint={untouched ? t.library.templateHint : t.library.templateKept}
                disabled={!untouched}
                options={(["none", "docker", "ssh", "updates"] as const).map((value) => ({
                  value,
                  label: t.library.templates[value],
                }))}
                value={template}
                onValueChange={start}
              />
              <TextField
                label={t.library.name}
                error={tried ? badName || undefined : undefined}
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                value={name}
                onValueChange={setName}
              />
            </>
          )}
          <TextField
            label={t.library.about}
            hint={t.library.aboutHint}
            optional
            autoComplete="off"
            maxLength={500}
            value={about}
            onValueChange={setAbout}
          />
          <TextAreaField
            label={t.library.text}
            hint={t.library.textHint}
            error={tried ? badText || undefined : undefined}
            mono
            rows={18}
            value={text}
            onValueChange={setText}
          />
        </form>
        <aside className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-0">
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.library.refused}>
              {errorText(refusal)}
            </Notice>
          )}
          <CodeBlock label={t.library.declare} code={t.library.declareExample} />
          <p className="m-0 text-muted text-sm">
            {t.library.declareHint} {t.library.declareAfter}
          </p>
          <CodeBlock
            label={t.create.command}
            code={`vfctl add script ${name.trim() || "…"} file=…${about.trim() && ` ${quote(`about=${about.trim()}`)}`}`}
          />
        </aside>
      </div>
    </Dialog>
  );
}
