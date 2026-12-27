import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask, type Domain } from "@/api/client";
import { dnsAccessesQuery, domainsQuery, entrypointsQuery } from "@/api/queries";
import { addressesOf } from "@/app/domains";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { DnsAccessesCard } from "./DnsAccessesCard";
import { DomainDialog } from "./DomainDialog";
import { LoadFailure } from "./LoadFailure";
import { SubdomainsCard } from "./SubdomainsCard";

/** The managed domains, their subdomains, and the accesses that open them. */
export function DomainsView() {
  const { t } = useI18n();
  const { can } = useRights();
  const admin = can("admin");
  const list = useQuery(domainsQuery);
  const accesses = useQuery({ ...dnsAccessesQuery, enabled: admin });
  const items = list.data?.items ?? [];
  const opened = accesses.data?.items ?? [];
  // The window keeps its content while it closes.
  const [shown, setShown] = useState<{ edited?: Domain; access?: string; round: number }>({ round: 0 });
  const [open, setOpen] = useState(false);
  const show = (next: { edited?: Domain; access?: string }) => {
    setShown((now) => ({ ...next, round: now.round + 1 }));
    setOpen(true);
  };
  const removal = useRemoval<Domain>({
    call: (d) =>
      ask(
        api.DELETE("/domains/{domain}", {
          params: { path: { domain: d.name }, query: { forget: true } },
        }),
      ),
    done: (d) => t.domains.removed(d.name),
    failed: (d) => t.domains.removeFailed(d.name),
    refresh: [domainsQuery.queryKey, entrypointsQuery.queryKey],
  });
  const columns: Column<Domain>[] = [
    {
      id: "name",
      header: t.domains.domain,
      width: "30%",
      sortBy: (d) => d.name,
      cell: (d) => (
        <>
          <span className="block break-all font-mono text-sm">{d.name}</span>
          <span className="text-muted text-sm">{t.domains.count(d.subdomains)}</span>
        </>
      ),
    },
    {
      id: "access",
      header: t.domains.access,
      width: "18%",
      sortBy: (d) => d.access,
      cell: (d) => <span className="break-words">{d.access}</span>,
    },
    {
      id: "to",
      header: t.domains.leadsTo,
      cell: (d) => <span className="break-all font-mono text-sm">{addressesOf(d, t)}</span>,
    },
    ...(admin
      ? [
          {
            id: "actions",
            header: t.storage.actions,
            align: "end" as const,
            cell: (d: Domain) => (
              <div className="flex flex-wrap justify-end gap-1.5">
                <Button size="sm" aria-label={t.domains.editOf(d.name)} onClick={() => show({ edited: d })}>
                  {t.domains.edit}
                </Button>
                <Button
                  size="sm"
                  className="text-danger!"
                  aria-label={t.domains.removeOf(d.name)}
                  onClick={() => removal.ask(d)}
                >
                  {t.domains.remove}
                </Button>
              </div>
            ),
          },
        ]
      : []),
  ];
  const add = admin && opened.length > 0 && (
    <Button variant={items.length ? "secondary" : "primary"} onClick={() => show({})}>
      {t.domains.add}
    </Button>
  );
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {items
        .filter((d) => d.problem)
        .map((d) => (
          <Notice key={d.name} tone="warning" title={t.domains.addressProblem(d.name)}>
            <span className="break-words">{d.problem}</span>
          </Notice>
        ))}
      <Card title={t.domains.title} note={t.domains.note} actions={!!items.length && add} flush>
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={3} />
          </div>
        ) : items.length ? (
          <Table label={t.domains.title} columns={columns} rows={items} rowKey={(d) => d.name} />
        ) : (
          !list.isError && (
            <EmptyState title={t.domains.empty} action={add}>
              {!admin ? t.domains.emptyRead : opened.length ? t.domains.emptyHint : t.domains.emptyFirst}
            </EmptyState>
          )
        )}
      </Card>
      {items.length > 0 && <SubdomainsCard domains={items} />}
      {admin && <DnsAccessesCard list={accesses} onKept={(access) => show({ access })} />}
      <DomainDialog
        key={shown.round}
        open={open}
        onOpenChange={setOpen}
        edited={shown.edited}
        access={shown.access}
        accesses={opened}
        known={items}
      />
      <ConfirmDialog
        {...removal.dialog}
        title={t.domains.removeTitle(removal.target?.name ?? "")}
        action={t.domains.remove}
      >
        {t.domains.removeBody}{" "}
        {!!removal.target?.subdomains && t.domains.removeKept(removal.target.subdomains)}
      </ConfirmDialog>
    </>
  );
}
