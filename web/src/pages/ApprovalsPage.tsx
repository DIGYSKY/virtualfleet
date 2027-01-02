import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { type Approval, api, ask } from "@/api/client";
import { approvalsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { actorName } from "@/app/rights";
import { changedNames, isSetting, settingLabel, settingText } from "@/app/settingText";
import { useTitle } from "@/app/title";
import { Button, buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { TextField } from "@/components/Field";
import { EmptyState, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { type Locale, type Messages, useI18n } from "@/i18n/i18n";
import { formatAt, formatMoment } from "@/lib/format";
import { Link } from "@/lib/link";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

export function ApprovalsPage() {
  const { t } = useI18n();
  useTitle(t.agents.title);
  return (
    <>
      <SectionTabs />
      <PageHeader title={t.agents.title} />
      <Allowed need="admin" title={t.agents.title}>
        <Approvals />
      </Allowed>
    </>
  );
}

const whatOf = (a: Approval, t: Messages) =>
  t.agents.request(t.activity.actions[a.action] ?? a.action, a.target ?? "");

function Approvals() {
  const { t } = useI18n();
  const list = useQuery(approvalsQuery);
  const items = list.data?.items ?? [];
  const waiting = items.filter((a) => a.status === "waiting" || a.status === "running");
  const past = items.filter((a) => !waiting.includes(a));
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {list.isPending ? (
        <Card title={t.agents.waiting}>
          <Skeleton lines={4} />
        </Card>
      ) : waiting.length ? (
        <section aria-label={t.agents.waiting} className="flex flex-col gap-4">
          {waiting.map((a) => (
            <Waiting key={a.id} a={a} />
          ))}
        </section>
      ) : (
        list.data && (
          <Card>
            <EmptyState
              title={t.agents.none}
              action={
                <Link href="/settings/tokens" className={buttonClass()}>
                  {t.agents.makeToken}
                </Link>
              }
            >
              {t.agents.noneHint}
            </EmptyState>
          </Card>
        )
      )}
      {past.length > 0 && (
        <Card title={t.agents.past} note={t.agents.pastNote} flush>
          <Past items={past} />
        </Card>
      )}
    </>
  );
}

/** All that an agent asks for. The server plans in English, and the exact request hides nothing. */
function Waiting({ a }: { a: Approval }) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [busy, setBusy] = useState<"accept" | "refuse">();
  const [open, setOpen] = useState<"accept" | "refuse">();
  const [reason, setReason] = useState("");
  const what = whatOf(a, t);
  const { interrupts = [], warnings = [], changes = [], actions } = a.plan;
  const running = a.status === "running";
  const params = { path: { id: a.id } };
  /** Deleting, or stopping something, is asked twice, as everywhere else. */
  const heavy = a.method === "DELETE" || interrupts.length > 0;
  const answer = async (choice: "accept" | "refuse") => {
    setBusy(choice);
    try {
      if (choice === "refuse") {
        await ask(api.POST("/approvals/{id}/refuse", { params, body: { reason: reason.trim() } }));
        toast.success(t.agents.refused);
      } else {
        const done = await ask(api.POST("/approvals/{id}/accept", { params }));
        if (done.status === "outdated") toast.failure(t.agents.outdated, t.agents.outdatedBody);
        else if (done.status === "failed") toast.failure(t.agents.failed, done.error);
        else toast.success(t.agents.accepted, done.operation && t.agents.started);
      }
      setOpen(undefined);
    } catch (error) {
      toast.failure(choice === "accept" ? t.agents.acceptFailed : t.agents.refuseFailed, errorText(error));
    } finally {
      setBusy(undefined);
      client.invalidateQueries({ queryKey: approvalsQuery.queryKey });
    }
  };
  const common = { disabled: !!busy || running, focusableWhenDisabled: true };
  return (
    <Card title={what} note={t.agents.by(a.agent, formatAt(a.created_at, locale))}>
      <div data-spot={a.id} className="flex flex-col gap-4 pt-1.5">
        {changes.length > 0 && <Changes changes={changes} />}
        {interrupts.length > 0 && <p className="m-0 text-warning">{t.change.interrupts(interrupts)}</p>}
        <div>
          <div className="font-semibold">{t.agents.does}</div>
          <ul className="my-1 list-disc pl-5" lang="en">
            {[...actions, ...warnings].map((line) => (
              <li key={line} className="break-words">
                {line}
              </li>
            ))}
          </ul>
        </div>
        <CodeBlock
          label={t.agents.exact}
          code={[`${a.method} ${a.path}`, a.body && JSON.stringify(a.body, null, 2)]
            .filter(Boolean)
            .join("\n")}
        />
        <div className="flex flex-wrap items-center gap-2">
          <span className="mr-auto text-muted text-sm">
            {running ? t.agents.status.running : t.agents.until(formatAt(a.expires_at, locale))}
          </span>
          <div className="ml-auto flex gap-2">
            <Button {...common} aria-label={t.agents.refuseOf(what)} onClick={() => setOpen("refuse")}>
              {t.agents.refuse}
            </Button>
            <Button
              {...common}
              variant="primary"
              busy={busy === "accept" || running}
              aria-label={t.agents.acceptOf(what)}
              onClick={() => (heavy ? setOpen("accept") : answer("accept"))}
            >
              {t.agents.accept}
            </Button>
          </div>
        </div>
      </div>
      <ConfirmDialog
        open={open === "accept"}
        onOpenChange={() => setOpen(undefined)}
        title={t.agents.acceptTitle}
        action={t.agents.accept}
        danger
        busy={busy === "accept"}
        onConfirm={() => answer("accept")}
      >
        <p className="m-0">{t.agents.acceptBody(what)}</p>
        {interrupts.length > 0 && <p className="mt-2 mb-0">{t.change.interrupts(interrupts)}</p>}
      </ConfirmDialog>
      <Dialog
        open={open === "refuse"}
        onOpenChange={() => !busy && setOpen(undefined)}
        title={t.agents.refuseTitle}
        footer={
          <Button variant="primary" busy={busy === "refuse"} onClick={() => answer("refuse")}>
            {t.agents.refuse}
          </Button>
        }
      >
        <div className="flex flex-col gap-4">
          <p className="m-0">{what}</p>
          <TextField
            label={t.agents.reason}
            hint={t.agents.reasonHint}
            value={reason}
            maxLength={500}
            onValueChange={setReason}
          />
        </div>
      </Dialog>
    </Card>
  );
}

type Change = NonNullable<Approval["plan"]["changes"]>[number];

function Changes({ changes }: { changes: readonly Change[] }) {
  const { t, locale } = useI18n();
  return (
    <table className="w-full border-collapse text-left">
      <thead>
        <tr className="text-muted text-sm">
          <th className="py-1 pr-3 font-normal">{t.agents.setting}</th>
          <th className="py-1 pr-3 font-normal">{t.agents.now}</th>
          <th className="py-1 font-normal">{t.agents.after}</th>
        </tr>
      </thead>
      <tbody>
        {changes.map((c) => (
          <tr key={c.setting} className="border-line border-t align-top">
            <th scope="row" className="py-1.5 pr-3 font-medium">
              {settingLabel(c.setting, t)}
            </th>
            {c.setting === "env" ? (
              <td colSpan={2} className="break-words py-1.5">
                {t.agents.variables(changedNames(c.before, c.after).join(", "))}
              </td>
            ) : (
              <>
                <td className="break-words py-1.5 pr-3">{valueText(c.setting, c.before, t, locale)}</td>
                <td className="break-words py-1.5">{valueText(c.setting, c.after, t, locale)}</td>
              </>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

const valueText = (name: string, value: unknown, t: Messages, locale: Locale) =>
  isSetting(name, t) || typeof value !== "object" || value === null
    ? settingText(name, value, t, locale)
    : JSON.stringify(value);

const tones: Partial<Record<Approval["status"], string>> = {
  done: "text-success",
  failed: "text-danger",
};

function Past({ items }: { items: readonly Approval[] }) {
  const { t, locale } = useI18n();
  const columns: Column<Approval>[] = [
    {
      id: "what",
      header: t.agents.what,
      cell: (a) => (
        <span data-spot={a.id} className="break-words">
          {whatOf(a, t)}
        </span>
      ),
    },
    { id: "agent", header: t.agents.agent, width: "10rem", sortBy: (a) => a.agent, cell: (a) => a.agent },
    {
      id: "asked",
      header: t.agents.asked,
      width: "11rem",
      sortBy: (a) => a.created_at,
      cell: (a) => formatMoment(a.created_at, locale),
    },
    {
      id: "answer",
      header: t.agents.answer,
      width: "20rem",
      cell: (a) => (
        <>
          <span className={tones[a.status] ?? "text-muted"}>{t.agents.status[a.status]}</span>
          {a.decided_by && a.decided_at && (
            <span className="block text-muted text-sm">
              {t.agents.answeredBy(actorName(a.decided_by, t), formatAt(a.decided_at, locale))}
            </span>
          )}
          {(a.reason || a.error) && (
            <span className="block break-words text-muted text-sm">{a.reason || a.error}</span>
          )}
        </>
      ),
    },
  ];
  return (
    <Table label={t.agents.past} fixed minWidth={800} columns={columns} rows={items} rowKey={(a) => a.id} />
  );
}
