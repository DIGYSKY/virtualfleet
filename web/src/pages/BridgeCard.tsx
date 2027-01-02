import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useEffect, useId, useState } from "react";
import { api, ask, type Bridge, type BridgeList, type Schemas } from "@/api/client";
import { bridgesQuery, networksQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { wired } from "@/app/networks";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { CheckboxField, SelectField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";

type Trial = NonNullable<BridgeList["trial"]>;

/**
 * The bridges that lead the node and its VMs to the same local network. The page has it twice:
 * `first` shows it above the networks while there is something to answer or to read.
 */
export function BridgeCard({ first = false }: { first?: boolean }) {
  const { t } = useI18n();
  const { data } = useQuery(bridgesQuery);
  const { data: networks } = useQuery(networksQuery);
  if (!data || !networks || first !== !!data.trial) return null;
  const { items, trial } = data;
  const busy = trial && ["applying", "waiting", "undoing"].includes(trial.phase);
  const cards = wired(networks.cards).filter((c) => !c.bridge && c.addresses?.length);
  // Whoever made a bridge without VirtualFleet needs nothing here.
  const settled = networks.cards.some((c) => c.bridge && c.addresses?.length);
  if (!items.length && !trial && (settled || !cards.length)) return null;
  return (
    <Card title={t.bridges.title} actions={!busy && !settled && !!cards.length && <Creation />}>
      <div className="flex flex-col gap-3">
        {trial && <Progress key={trial.phase} trial={trial} />}
        {items.length ? (
          <>
            <ul aria-label={t.bridges.list} className="m-0 list-none p-0">
              {items.map((b) => (
                <li
                  key={b.name}
                  data-spot={b.name}
                  className="flex min-h-8.5 flex-wrap items-center justify-between gap-x-4 gap-y-1 border-line border-t py-1 first:border-t-0"
                >
                  <span>
                    <span className="font-mono">{b.name}</span>
                    <span className="text-muted text-sm">
                      , {t.bridges.holds(b.card)}, {t.bridges.usedBy(b.networks)}
                    </span>
                  </span>
                  <Removal bridge={b} busy={!!busy} />
                </li>
              ))}
            </ul>
            <p className="m-0 text-muted text-sm">{t.bridges.next}</p>
          </>
        ) : (
          <p className="m-0 max-w-160">{t.bridges.why}</p>
        )}
      </div>
    </Card>
  );
}

/** Gives the answer of the server to whoever shows the bridges. */
function useAnswer() {
  const client = useQueryClient();
  return (list: BridgeList | Schemas["Plan"]) => {
    if ("items" in list) client.setQueryData(bridgesQuery.queryKey, list);
    client.invalidateQueries({ queryKey: networksQuery.queryKey });
  };
}

/** What becomes of the last change. */
function Progress({ trial }: { trial: Trial }) {
  const { t } = useI18n();
  if (trial.phase === "waiting") return <Question trial={trial} />;
  if (trial.phase === "undone")
    return (
      <Notice tone="warning" title={t.bridges.undone[trial.action]}>
        {t.bridges.causes[trial.cause ?? "failed"]}
        {trial.cause === "failed" && trial.reason && <Detail text={trial.reason} />}
      </Notice>
    );
  if (trial.phase === "broken")
    return (
      <Notice tone="danger" title={t.bridges.broken}>
        {t.bridges.brokenBody}
        {trial.reason && <Detail text={trial.reason} />}
      </Notice>
    );
  return (
    <Notice announce title={trial.phase === "undoing" ? t.bridges.undoing : t.bridges.changing[trial.action]}>
      {t.bridges.changingBody}
    </Notice>
  );
}

/** The server explains in English. */
const Detail = ({ text }: { text: string }) => (
  <div lang="en" className="mt-1 break-words font-mono text-sm">
    {text}
  </div>
);

function Question({ trial }: { trial: Trial }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const toast = useToast();
  const errorText = useErrorText();
  const client = useQueryClient();
  const answered = useAnswer();
  const [busy, setBusy] = useState<"keep" | "undo">();
  const left = useCountdown(trial.remaining ?? 0);
  const settle = async (choice: "keep" | "undo") => {
    setBusy(choice);
    const params = { path: { name: trial.bridge } };
    try {
      answered(
        await ask(
          choice === "keep"
            ? api.POST("/bridges/{name}/keep", { params })
            : api.POST("/bridges/{name}/undo", { params }),
        ),
      );
      if (choice === "keep") toast.success(t.bridges.kept[trial.action]);
    } catch (error) {
      toast.failure(t.bridges.settleFailed, errorText(error));
      client.invalidateQueries({ queryKey: bridgesQuery.queryKey });
    } finally {
      setBusy(undefined);
    }
  };
  return (
    <Notice
      tone="warning"
      title={t.bridges.waiting[trial.action]}
      actions={
        <>
          <Button
            variant="primary"
            denied={denied("admin")}
            busy={busy === "keep"}
            disabled={!!busy}
            onClick={() => settle("keep")}
          >
            {t.bridges.keep}
          </Button>
          <Button
            denied={denied("admin")}
            busy={busy === "undo"}
            disabled={!!busy}
            onClick={() => settle("undo")}
          >
            {t.bridges.undo}
          </Button>
        </>
      }
    >
      <span role="status">{t.bridges.waitingBody}</span> {t.bridges.left(left)}
    </Notice>
  );
}

/** Counts down between two answers of the server. */
function useCountdown(seconds: number) {
  const [left, setLeft] = useState(seconds);
  useEffect(() => {
    const end = Date.now() + seconds * 1000;
    setLeft(seconds);
    const timer = setInterval(() => setLeft(Math.max(0, Math.round((end - Date.now()) / 1000))), 1000);
    return () => clearInterval(timer);
  }, [seconds]);
  return left;
}

function Creation() {
  const { t } = useI18n();
  const { denied } = useRights();
  const errorText = useErrorText();
  const answered = useAnswer();
  const { data: networks } = useQuery(networksQuery);
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const [accepted, setAccepted] = useState(false);
  const id = useId();
  const cards = wired(networks?.cards ?? []).filter((c) => !c.bridge && c.addresses?.length);
  // The one that leads to the Internet, usually.
  const card = chosen ?? (cards.find((c) => c.gateway) ?? cards[0])?.name ?? "";
  const moved = (networks?.items ?? []).filter(
    (n) => n.engine === "libvirt" && n.kind === "bridge" && n.interface === card && n.members.length,
  );
  // Its warnings are about the firewall, in the words of the server.
  const plan = useQuery({
    queryKey: ["bridge-plan", card],
    queryFn: ({ signal }) =>
      ask(api.POST("/bridges", { params: { query: { dry_run: true } }, body: { card }, signal })),
    enabled: open && !!card,
    gcTime: 0,
    retry: false,
  });
  const warnings = (plan.data && "warnings" in plan.data && plan.data.warnings) || [];
  const toggle = (next: boolean) => {
    setAccepted(false);
    setRefusal(undefined);
    setOpen(next);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setRefusal(undefined);
    try {
      answered(await ask(api.POST("/bridges", { body: { card, accept_firewall: accepted } })));
      toggle(false);
    } catch (error) {
      setRefusal(error);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button size="sm" denied={denied("admin")} onClick={() => toggle(true)}>
        {t.bridges.create}
      </Button>
      <Dialog
        open={open}
        onOpenChange={toggle}
        busy={busy}
        title={t.bridges.create}
        footer={
          <>
            <Button onClick={() => toggle(false)}>{t.cancel}</Button>
            <Button
              type="submit"
              form={id}
              variant="primary"
              busy={busy}
              disabled={!!warnings.length && !accepted}
            >
              {t.bridges.submit}
            </Button>
          </>
        }
      >
        <form id={id} onSubmit={submit} className="flex flex-col gap-4">
          <p className="m-0">{t.bridges.why}</p>
          <SelectField
            label={t.networks.card}
            options={cards.map((c) => ({
              value: c.name,
              label: [c.name, ...(c.addresses ?? []).map((a) => a.replace(/\/.*/, ""))].join(", "),
            }))}
            value={card}
            onValueChange={(next) => {
              setRefusal(undefined);
              setAccepted(false);
              setChosen(next);
            }}
          />
          {!!moved.length && <Notice title={t.bridges.follow(moved.map((n) => n.name))} />}
          <Notice tone="warning" title={t.bridges.cut}>
            {t.bridges.cutBody}
          </Notice>
          {!!warnings.length && (
            <Notice tone="danger" announce title={t.bridges.blind}>
              {t.bridges.blindBody(card)}
              {warnings.map((w) => (
                <Detail key={w} text={w} />
              ))}
              <CheckboxField
                className="mt-3"
                label={t.bridges.blindAccept}
                checked={accepted}
                onCheckedChange={setAccepted}
              />
            </Notice>
          )}
          {refusal !== undefined && (
            <Notice tone="danger" announce title={t.bridges.createFailed}>
              {errorText(refusal)}
            </Notice>
          )}
          <CodeBlock
            label={t.create.command}
            code={`vfctl add bridge ${card}${accepted ? " firewall=ignore" : ""}`}
          />
        </form>
      </Dialog>
    </>
  );
}

function Removal({ bridge: b, busy: changing }: { bridge: Bridge; busy: boolean }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const toast = useToast();
  const errorText = useErrorText();
  const answered = useAnswer();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  // Its warnings are about the firewall, in the words of the server.
  const plan = useQuery({
    queryKey: ["bridge-removal", b.name],
    queryFn: ({ signal }) =>
      ask(
        api.DELETE("/bridges/{name}", {
          params: { path: { name: b.name }, query: { dry_run: true } },
          signal,
        }),
      ),
    enabled: open,
    gcTime: 0,
    retry: false,
  });
  const warnings = (plan.data && "warnings" in plan.data && plan.data.warnings) || [];
  const remove = async () => {
    setBusy(true);
    try {
      answered(await ask(api.DELETE("/bridges/{name}", { params: { path: { name: b.name } } })));
      setOpen(false);
    } catch (error) {
      toast.failure(t.bridges.removeFailed(b.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button
        size="sm"
        aria-label={t.bridges.removeOf(b.name)}
        disabled={changing}
        denied={denied("admin") ?? (b.networks.length ? t.bridges.stillUsed : undefined)}
        onClick={() => setOpen(true)}
      >
        {t.bridges.remove}
      </Button>
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        busy={busy || plan.isLoading}
        danger
        onConfirm={remove}
        title={t.bridges.removeTitle(b.name)}
        action={t.bridges.remove}
      >
        <p className="m-0">{t.bridges.removeBody(b.card)}</p>
        <p className="m-0 mt-3">
          {t.bridges.cut}. {t.bridges.cutBody}
        </p>
        {!!warnings.length && (
          <Notice tone="danger" announce title={t.bridges.blindBridge}>
            {t.bridges.blindRemoval(b.name, b.card)}
            {warnings.map((w) => (
              <Detail key={w} text={w} />
            ))}
          </Notice>
        )}
      </ConfirmDialog>
    </>
  );
}
