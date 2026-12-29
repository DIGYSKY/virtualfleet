import { type FormEvent, useId, useState } from "react";
import { type App, api, ask, type PreviewKind } from "@/api/client";
import { Button } from "@/components/Button";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import { Fields } from "./CreateEntrypoint";
import type { TriggersDraft } from "./previews";

const plain = { mono: true, autoComplete: "off", autoCapitalize: "none", spellCheck: false } as const;

/** What gets a preview by itself. */
export function PreviewTriggers({
  triggers: d,
  wrong,
  onChange,
}: {
  triggers: TriggersDraft;
  wrong: Record<string, string>;
  onChange: (triggers: TriggersDraft) => void;
}) {
  const { t } = useI18n();
  const set = (over: Partial<TriggersDraft>) => onChange({ ...d, ...over });
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
      <legend className="mb-1 p-0 font-semibold">{t.previews.triggers}</legend>
      <CheckboxField label={t.previews.pulls} checked={d.pulls} onCheckedChange={(pulls) => set({ pulls })} />
      {d.pulls && (
        <div className="flex flex-col gap-3 pl-7">
          <CheckboxField
            label={t.previews.drafts}
            checked={d.drafts}
            onCheckedChange={(drafts) => set({ drafts })}
          />
          <TextField
            label={t.previews.label}
            hint={t.previews.labelHint}
            autoComplete="off"
            value={d.label}
            onValueChange={(label) => set({ label })}
          />
        </div>
      )}
      <TextField
        {...plain}
        label={t.previews.branches}
        hint={t.previews.branchesHint}
        error={wrong.branches}
        value={d.branches}
        onValueChange={(branches) => set({ branches })}
      />
      <TextField
        {...plain}
        label={t.previews.tags}
        hint={t.previews.tagsHint}
        error={wrong.tags}
        value={d.tags}
        onValueChange={(tags) => set({ tags })}
      />
      <CheckboxField
        label={t.previews.follow}
        hint={t.previews.followHint}
        checked={d.follow}
        onCheckedChange={(follow) => set({ follow })}
      />
    </fieldset>
  );
}

type Named = Exclude<PreviewKind, "pull">;
const kinds: Named[] = ["branch", "tag", "commit"];

/** Asks for the preview of a branch, of a tag or of a commit. */
export function StartPreview({
  app,
  open,
  onOpenChange,
  onDone,
}: {
  app: App;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onDone: (kind: Named, name: string) => void;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const [kind, setKind] = useState<Named>("branch");
  const [ref, setRef] = useState("");
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const id = useId();
  const name = ref.trim();
  const wrong =
    kind === "commit"
      ? /^[0-9a-fA-F]{40}$/.test(name)
        ? undefined
        : t.previews.badCommit
      : name
        ? undefined
        : t.previews.badRef;
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (wrong) return;
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(
        api.POST("/apps/{name}/previews", {
          params: { path: { name: app.name } },
          body: { [kind]: name },
        }),
      );
      setRef("");
      setTried(false);
      onOpenChange(false);
      onDone(kind, kind === "commit" ? name.slice(0, 8) : name);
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
      title={t.previews.byHand}
      description={t.previews.byHandHint}
      footer={
        <>
          <Button disabled={busy} onClick={() => onOpenChange(false)}>
            {t.cancel}
          </Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.previews.make}
          </Button>
        </>
      }
    >
      <form id={id} noValidate onSubmit={submit}>
        <Fields>
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.previews.notMade}>
              {errorText(refusal)}
            </Notice>
          )}
          <SelectField
            label={t.previews.kind}
            options={kinds.map((value) => ({ value, label: t.previews.kinds[value] }))}
            value={kind}
            onValueChange={setKind}
          />
          <TextField
            {...plain}
            label={kind === "commit" ? t.previews.refCommit : t.previews.refName}
            error={tried ? wrong : undefined}
            value={ref}
            onValueChange={setRef}
          />
        </Fields>
      </form>
    </Dialog>
  );
}
