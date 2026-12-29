import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { ApiError, api, ask, type Schemas } from "@/api/client";
import { networksQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { SelectField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useToast } from "@/components/Toast";
import { type Messages, useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import {
  type Around,
  cardOf,
  checkNetwork,
  lanOf,
  type NetworkDraft,
  type NetworkWrong,
  networkCommand,
  newNetwork,
  sixOf,
  staysApart,
  toNetworkCreate,
  wired,
  writeRange,
} from "./networks";
import { focusFirstError } from "./passwords";
import { useRights } from "./rights";

const kinds = ["nat", "isolated", "bridge"] as const;
const sixes = ["none", "private", "public"] as const;

/** What the server alone can know about a range, next to its field. */
function refusedRange(error: unknown, t: Messages) {
  if (!(error instanceof ApiError) || error.code !== "range_in_use") return undefined;
  if (error.details.by === "lan") return t.networks.lanRange;
  if (error.details.range6 && !error.details.network) return t.networks.routeRange6;
  return error.details.network ? t.networks.usedRange(error.details.network) : t.networks.routeRange;
}

/** The button and its window. */
export function CreateNetwork({ around }: { around: Around }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(newNetwork);
  return (
    <>
      <Button variant="primary" denied={denied("admin")} onClick={() => setOpen(true)}>
        {t.networks.create}
      </Button>
      <Creation
        open={open}
        onOpenChange={setOpen}
        around={around}
        draft={draft}
        onDraft={setDraft}
        onDone={() => setDraft(newNetwork())}
      />
    </>
  );
}

/** The same window, asked for from elsewhere. */
export function NetworkWindow({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { data } = useQuery(networksQuery);
  const [draft, setDraft] = useState(newNetwork);
  if (!data) return null;
  return (
    <Creation
      open={open}
      onOpenChange={onOpenChange}
      around={aroundOf(data)}
      draft={draft}
      onDraft={setDraft}
      onDone={() => setDraft(newNetwork())}
    />
  );
}

/** What a new network must stay away from. */
export const aroundOf = (list: Schemas["NetworkList"]): Around => ({
  networks: list.items,
  cards: list.cards,
  free: list.free_range ?? "",
  free6: list.free_range6 ?? "",
});

function Creation({
  open,
  onOpenChange,
  around,
  draft,
  onDraft,
  onDone,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  around: Around;
  draft: NetworkDraft;
  onDraft: (next: NetworkDraft) => void;
  onDone: () => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const all = checkNetwork(draft, around, t);
  const wrong: NetworkWrong = tried ? all : {};
  const rangeRefusal = refusedRange(refusal, t);
  // Two ranges, and the server says which one it refuses.
  const about6 = refusal instanceof ApiError && !!refusal.details.range6;
  const six = sixOf(draft);
  const card = cardOf(draft, around);
  const lan = lanOf(card);
  const cards = wired(around.cards);
  const body = toNetworkCreate(draft, around);
  const bridge = draft.kind === "bridge";

  const edit = (next: Partial<NetworkDraft>) => {
    setRefusal(undefined);
    onDraft({ ...draft, ...next });
  };
  const close = (next: boolean) => {
    setTried(false);
    setRefusal(undefined);
    onOpenChange(next);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(all).length) return focusFirstError(form.current);
    setBusy(true);
    try {
      await ask(api.POST("/networks", { body }));
      await client.invalidateQueries({ queryKey: networksQuery.queryKey });
      close(false);
      onDone();
      toast.success(t.networks.created(draft.name));
    } catch (failure) {
      setRefusal(failure);
      if (refusedRange(failure, t)) focusFirstError(form.current);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      busy={busy}
      title={t.networks.create}
      footer={
        <>
          <Button onClick={() => close(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.networks.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <div className="flex flex-col gap-1.25">
          <span aria-hidden className="font-medium">
            {t.networks.for}
          </span>
          <SegmentedControl
            label={t.networks.for}
            value={draft.type}
            onValueChange={(type) => edit({ type })}
            segments={(["ctr", "vm"] as const).map((value) => ({ value, label: t.networks.forWhom[value] }))}
          />
        </div>
        <SelectField
          label={t.networks.kind}
          hint={t.networks.explain[draft.kind]}
          options={kinds.map((value) => ({ value, label: t.networks.kinds[value] }))}
          value={draft.kind}
          onValueChange={(kind) => edit({ kind })}
        />
        <TextField
          label={t.networks.name}
          hint={t.create.nameHint}
          error={wrong.name}
          mono
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={draft.name}
          onValueChange={(name) => edit({ name: name.trim() })}
        />
        {!bridge && (
          <TextField
            label={t.networks.range}
            hint={draft.range === undefined && around.free ? t.networks.rangeHint : undefined}
            error={wrong.range ?? (about6 ? undefined : rangeRefusal)}
            mono
            autoComplete="off"
            inputMode="url"
            value={draft.range ?? around.free}
            onValueChange={(range) => edit({ range })}
          />
        )}
        {!bridge && (
          <SelectField
            label={t.networks.six}
            hint={t.networks.explain6[six]}
            options={sixes
              .filter((value) => value !== "public" || draft.kind === "nat")
              .map((value) => ({ value, label: t.networks.sixes[value] }))}
            value={six}
            onValueChange={(next) => edit({ six: next, range6: undefined })}
          />
        )}
        {six !== "none" && (
          <TextField
            label={t.networks.range6}
            hint={
              six === "public"
                ? t.networks.publicHint
                : draft.range6 === undefined && around.free6
                  ? t.networks.rangeHint
                  : undefined
            }
            error={wrong.range6 ?? (about6 ? rangeRefusal : undefined)}
            mono
            autoComplete="off"
            autoCapitalize="off"
            inputMode="url"
            value={draft.range6 ?? (six === "private" ? around.free6 : "")}
            onValueChange={(range6) => edit({ range6 })}
          />
        )}
        {bridge &&
          (cards.length ? (
            <SelectField
              label={t.networks.card}
              error={wrong.card}
              options={cards.map((c) => ({
                value: c.name,
                label: [c.name, ...(c.addresses ?? []).map((a) => a.replace(/\/.*/, ""))].join(", "),
              }))}
              value={card?.name ?? ""}
              onValueChange={(next) => edit({ card: next })}
            />
          ) : (
            <Notice tone="warning" title={t.networks.noCard} />
          ))}
        {bridge && draft.type === "ctr" && card && (
          <TextField
            label={t.networks.taken}
            hint={lan && t.networks.takenHint(writeRange(lan))}
            error={wrong.taken}
            mono
            autoComplete="off"
            inputMode="url"
            value={draft.taken}
            onValueChange={(taken) => edit({ taken })}
          />
        )}
        {bridge && card && (
          <Notice
            tone={staysApart(draft, around) ? "warning" : "info"}
            title={staysApart(draft, around) ? t.networks.apart : t.networks.untouched}
          >
            {staysApart(draft, around) && (
              <>
                {t.networks.apartHint} {draft.type === "vm" && t.networks.bridgeFirst} {t.networks.untouched}
              </>
            )}
          </Notice>
        )}
        {refusal !== undefined && !rangeRefusal && (
          <Notice tone="danger" announce title={t.networks.createFailed}>
            {errorText(refusal)}
          </Notice>
        )}
        <CodeBlock label={t.create.command} code={networkCommand(body)} />
      </form>
    </Dialog>
  );
}
