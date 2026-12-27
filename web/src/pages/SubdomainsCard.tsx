import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type Domain, type Subdomain } from "@/api/client";
import { domainsQuery, entrypointsQuery, subdomainsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { DestinationFields } from "@/app/DestinationFields";
import {
  checkDestination,
  choicesFor,
  destinationOf,
  hostIn,
  lookOf,
  nameIn,
  needsRepair,
  subdomainCommand,
  toLeadsTo,
} from "@/app/domains";
import { entrypointHref, isDomain } from "@/app/entrypoints";
import { focusFirstError } from "@/app/passwords";
import { appHref } from "@/app/projects";
import { useRemoval } from "@/app/removal";
import { useRepair } from "@/app/repair";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { StateBadge } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";

const path = (host: string) => ({ params: { path: { host } } });
/** The interface is not an entrypoint that one can open: see internal/core/interface.go. */
const itself = "VirtualFleet";

export function SubdomainsCard({ domains }: { domains: readonly Domain[] }) {
  const { t } = useI18n();
  const { can } = useRights();
  const list = useQuery(subdomainsQuery);
  const items = list.data?.items ?? [];
  const { repair, repairing } = useRepair();
  // The window keeps its content while it closes.
  const [edited, setEdited] = useState<Subdomain>();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const edit = (d?: Subdomain) => {
    setEdited(d);
    setRound(round + 1);
    setOpen(true);
  };
  const removal = useRemoval<Subdomain>({
    call: (d) => ask(api.DELETE("/subdomains/{host}", path(d.host))),
    done: (d) => t.subdomains.removed(d.host),
    failed: (d) => t.subdomains.removeFailed(d.host),
    refresh: [domainsQuery.queryKey, entrypointsQuery.queryKey],
  });
  const link = "text-accent underline-offset-3 hover:underline";
  const columns: Column<Subdomain>[] = [
    {
      id: "host",
      header: t.subdomains.name,
      width: "22%",
      sortBy: (d) => d.host,
      cell: (d) => <span className="break-all font-mono text-sm">{d.host}</span>,
    },
    {
      id: "state",
      header: t.subdomains.state,
      width: "20%",
      sortBy: (d) => Number(!needsRepair(d)),
      cell: (d) => {
        const { look, text, why } = lookOf(d, t);
        return (
          <>
            <StateBadge state={look}>{text}</StateBadge>
            {why && <span className="block break-words text-muted text-sm">{why}</span>}
          </>
        );
      },
    },
    {
      id: "records",
      header: t.subdomains.records,
      width: "26%",
      cell: (d) => (
        <span className="flex flex-col break-all font-mono text-sm">
          {d.records.map((r) => (
            <span key={`${r.type} ${r.value}`}>
              {r.type} {r.value}
            </span>
          ))}
        </span>
      ),
    },
    {
      id: "used",
      header: t.subdomains.used,
      cell: (d) => (
        <span className="flex flex-col items-start break-words">
          {d.entrypoints.map((name) =>
            name === itself ? (
              <Link key={name} href="/settings" className={link}>
                {t.subdomains.itself}
              </Link>
            ) : (
              <Link key={name} href={entrypointHref(name)} className={link}>
                {name}
              </Link>
            ),
          )}
          {d.previews?.map((name) => (
            <Link key={`previews ${name}`} href={appHref(name)} className={link}>
              {t.previews.dialog(name)}
            </Link>
          ))}
          {d.asked && <span className="text-muted">{t.subdomains.byHand}</span>}
        </span>
      ),
    },
    ...(can("admin")
      ? [
          {
            id: "actions",
            header: t.storage.actions,
            align: "end" as const,
            cell: (d: Subdomain) => (
              <div className="flex flex-wrap justify-end gap-1.5">
                {needsRepair(d) && (
                  <Button
                    size="sm"
                    busy={repairing === d.host}
                    aria-label={(d.state === "failed" ? t.subdomains.retryOf : t.subdomains.repairOf)(d.host)}
                    onClick={() => repair(d.host)}
                  >
                    {d.state === "failed" ? t.subdomains.retry : t.subdomains.repair}
                  </Button>
                )}
                {!d.removing && (
                  <Button size="sm" aria-label={t.subdomains.editOf(d.host)} onClick={() => edit(d)}>
                    {t.domains.edit}
                  </Button>
                )}
                {(d.asked || d.removing) && (
                  <Button
                    size="sm"
                    className="text-danger!"
                    aria-label={t.subdomains.removeOf(d.host)}
                    onClick={() => removal.ask(d)}
                  >
                    {t.subdomains.remove}
                  </Button>
                )}
              </div>
            ),
          },
        ]
      : []),
  ];
  const gone = removal.target;
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.subdomains.title}
        actions={can("admin") && <Button onClick={() => edit()}>{t.subdomains.add}</Button>}
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={4} />
          </div>
        ) : items.length ? (
          <Table
            label={t.subdomains.title}
            columns={columns}
            rows={items}
            rowKey={(d) => d.host}
            minWidth={860}
          />
        ) : (
          !list.isError && <EmptyState title={t.subdomains.empty}>{t.subdomains.emptyHint}</EmptyState>
        )}
      </Card>
      <SubdomainDialog
        key={round}
        open={open}
        onOpenChange={setOpen}
        edited={edited}
        domains={domains}
        known={items}
      />
      <ConfirmDialog
        {...removal.dialog}
        title={t.subdomains.removeTitle(gone?.host ?? "")}
        action={t.subdomains.remove}
      >
        {gone?.entrypoints.length
          ? t.subdomains.removeShared(
              gone.entrypoints.map((n) => (n === itself ? t.subdomains.itself : n)).join(", "),
            )
          : gone?.state === "foreign"
            ? t.subdomains.foreignHint
            : t.subdomains.removeBody}
      </ConfirmDialog>
    </>
  );
}

function SubdomainDialog({
  open,
  onOpenChange,
  edited,
  domains,
  known,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: Subdomain;
  domains: readonly Domain[];
  known: readonly Subdomain[];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [domain, setDomain] = useState(edited?.domain ?? domains[0]?.name ?? "");
  const [typed, setTyped] = useState("");
  const [to, setTo] = useState(() => destinationOf(edited?.leads_to ?? [], edited?.inherits ?? true));
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const host = edited?.host ?? hostIn(typed, domain);
  const badName = edited
    ? undefined
    : !isDomain(host, true)
      ? t.subdomains.badName
      : known.some((d) => d.host === host && !d.removing)
        ? t.subdomains.known
        : undefined;
  const badTo = checkDestination(to, t);
  const of = (name: string) =>
    choicesFor(
      domains.find((d) => d.name === name),
      edited && !edited.inherits ? destinationOf(edited.leads_to).where : undefined,
    );
  const { choices, same } = of(domain);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (badName || badTo) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      const leads_to = toLeadsTo(to);
      const kept = (await ask<unknown>(
        api.PUT("/subdomains/{host}", { ...path(host), body: leads_to.length ? { leads_to } : {} }),
      )) as Subdomain;
      await client.invalidateQueries({ queryKey: domainsQuery.queryKey });
      onOpenChange(false);
      if (kept.state === "online") toast.success(t.subdomains.kept(host), t.subdomains.keptHint);
      else if (kept.state === "pending") toast.success(t.subdomains.onItsWay(host));
      else toast.failure(t.subdomains.repairFailed(host), kept.problem ?? t.subdomains.states[kept.state]);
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
      title={edited ? t.subdomains.editOf(edited.host) : t.subdomains.add}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {edited ? t.subdomains.save : t.subdomains.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
        {!edited && (
          <>
            <SelectField
              label={t.subdomains.domain}
              options={domains.map((d) => ({ value: d.name, label: d.name }))}
              value={domain}
              onValueChange={(name) => {
                setDomain(name);
                if (!of(name).choices.includes(to.where)) setTo({ ...to, where: "domain" });
              }}
            />
            <TextField
              label={t.subdomains.name}
              hint={host && nameIn(host, domain) ? host : t.subdomains.nameHint}
              // Once it is created, it is known: the window that closes does not say so.
              error={tried && open && !busy ? badName : undefined}
              mono
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              value={typed}
              onValueChange={setTyped}
            />
          </>
        )}
        <DestinationFields
          label={t.subdomains.whereTo}
          domain={domain}
          domains={domains}
          choices={choices}
          same={same}
          value={to}
          onValueChange={setTo}
          error={tried ? badTo : undefined}
        />
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.subdomains.refused}>
            {errorText(refusal)}
          </Notice>
        )}
        <CodeBlock label={t.create.command} code={subdomainCommand(host, to, !!edited)} />
      </form>
    </Dialog>
  );
}
