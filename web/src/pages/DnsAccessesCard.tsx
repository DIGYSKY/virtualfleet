import { type UseQueryResult, useQueryClient } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { api, ask, type DnsAccess } from "@/api/client";
import { domainsQuery, openedDomainsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { type DnsKey, dnsProviderNames, dnsProviders } from "@/app/dnsProviders";
import { areDomains, splitDomains } from "@/app/domains";
import { focusFirstError } from "@/app/passwords";
import { useRemoval } from "@/app/removal";
import { Button, buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { PasswordField, SelectField, TextField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatDay } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

const path = (name: string) => ({ params: { path: { name } } });

/** The accounts at the DNS providers. Only an administrator sees them, and never their keys. */
export function DnsAccessesCard({
  list,
  onKept,
}: {
  list: UseQueryResult<{ items: DnsAccess[] }>;
  /** A new access works: its domains can be chosen. */
  onKept: (name: string) => void;
}) {
  const { t, locale } = useI18n();
  const items = list.data?.items ?? [];
  // The window keeps its content while it closes.
  const [edited, setEdited] = useState<DnsAccess>();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  const edit = (a?: DnsAccess) => {
    setEdited(a);
    setRound(round + 1);
    setOpen(true);
  };
  const removal = useRemoval<DnsAccess>({
    call: (a) => ask(api.DELETE("/dns-accesses/{name}", path(a.name))),
    done: (a) => t.dns.removed(a.name),
    failed: (a) => t.dns.removeFailed(a.name),
    refresh: [domainsQuery.queryKey],
  });
  const columns: Column<DnsAccess>[] = [
    {
      id: "name",
      header: t.dns.name,
      width: "24%",
      sortBy: (a) => a.name,
      cell: (a) => <span className="break-words font-semibold">{a.name}</span>,
    },
    {
      id: "provider",
      header: t.dns.provider,
      width: "24%",
      cell: (a) => {
        const over = !!a.expires_at && Date.parse(a.expires_at) < Date.now();
        return (
          <>
            {a.region ? t.dns.regions[a.region] : t.dns.kinds[a.type]}
            {a.expires_at && (
              <span className={`block text-sm ${over ? "text-danger" : "text-muted"}`}>
                {(over ? t.dns.expired : t.dns.expires)(formatDay(a.expires_at, locale))}
              </span>
            )}
          </>
        );
      },
    },
    {
      id: "domains",
      header: t.dns.domains,
      cell: (a) => <span className="break-all font-mono text-sm">{a.domains.join(", ")}</span>,
    },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      cell: (a) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          <Button size="sm" aria-label={t.dns.editOf(a.name)} onClick={() => edit(a)}>
            {t.dns.edit}
          </Button>
          <Button
            size="sm"
            className="text-danger!"
            aria-label={t.dns.removeOf(a.name)}
            denied={a.domains.length ? t.dns.inUse(a.domains.join(", ")) : undefined}
            onClick={() => removal.ask(a)}
          >
            {t.dns.remove}
          </Button>
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.dns.title}
        note={t.dns.note}
        actions={<Button onClick={() => edit()}>{t.dns.add}</Button>}
        flush
      >
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={2} />
          </div>
        ) : items.length ? (
          <Table label={t.dns.title} columns={columns} rows={items} rowKey={(a) => a.name} />
        ) : (
          !list.isError && <EmptyState title={t.dns.empty}>{t.dns.emptyHint}</EmptyState>
        )}
      </Card>
      <KeysDialog
        key={round}
        open={open}
        onOpenChange={setOpen}
        edited={edited}
        known={items}
        onKept={onKept}
      />
      <ConfirmDialog
        {...removal.dialog}
        title={t.dns.removeTitle(removal.target?.name ?? "")}
        action={t.dns.remove}
      >
        {t.dns.removeBody}
      </ConfirmDialog>
    </>
  );
}

function KeysDialog({
  open,
  onOpenChange,
  edited,
  known,
  onKept,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: DnsAccess;
  known: readonly DnsAccess[];
  onKept: (name: string) => void;
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [provider, setProvider] = useState(edited?.type ?? "ovh");
  const [named, setNamed] = useState<string>();
  const [region, setRegion] = useState(edited?.region ?? "eu");
  const [scope, setScope] = useState(edited?.domains.join(" ") ?? "");
  const [keys, setKeys] = useState<Partial<Record<DnsKey, string>>>({});
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const { keys: needed, regions, page } = dnsProviders[provider];
  // The first access takes the name of its provider.
  const typed = named ?? (known.length ? "" : provider);
  const name = edited?.name ?? typed.trim();
  const domains = splitDomains(scope);
  const scoped = areDomains(domains);
  const badName = !/^[a-z]([a-z0-9-]*[a-z0-9])?$/.test(name)
    ? t.forges.badName
    : !edited && known.some((a) => a.name === name)
      ? t.forges.known
      : undefined;
  const typedKey = (key: DnsKey) => keys[key]?.trim() ?? "";
  const address = page.scoped ? (scoped ? page.of(region, domains) : undefined) : page.of();

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (badName || needed.some((key) => !typedKey(key))) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(
        api.PUT("/dns-accesses/{name}", {
          ...path(name),
          body: {
            type: provider,
            ...(regions && { region }),
            ...Object.fromEntries(needed.map((key) => [key, typedKey(key)])),
          },
        }),
      );
      client.invalidateQueries({ queryKey: openedDomainsQuery(name).queryKey });
      await client.invalidateQueries({ queryKey: domainsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.dns.kept(name));
      if (!edited) onKept(name);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  // The window is long: the refusal would be under what it shows.
  const notice = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (refusal !== undefined) notice.current?.scrollIntoView({ block: "nearest" });
  }, [refusal]);
  const plain = { autoComplete: "off", autoCapitalize: "off", spellCheck: false } as const;
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={edited ? t.dns.editOf(edited.name) : t.dns.add}
      description={t.dns.checked}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.dns.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
        {!edited && (
          <SelectField
            label={t.dns.provider}
            options={dnsProviderNames.map((p) => ({ value: p, label: t.dns.kinds[p] }))}
            value={provider}
            onValueChange={setProvider}
          />
        )}
        {!edited && (
          <TextField
            label={t.dns.name}
            hint={t.forges.nameHint}
            error={tried ? badName : undefined}
            mono
            {...plain}
            value={typed}
            onValueChange={setNamed}
          />
        )}
        {regions && (
          <SelectField
            label={t.dns.region}
            options={regions.map((r) => ({ value: r, label: t.dns.regions[r] }))}
            value={region}
            onValueChange={setRegion}
          />
        )}
        {page.scoped && (
          <TextField
            label={t.dns.scope}
            hint={t.dns.scopeHint}
            error={scope.trim() && !scoped ? t.dns.badScope : undefined}
            mono
            {...plain}
            value={scope}
            onValueChange={setScope}
          />
        )}
        {address && (
          <div>
            <a href={address} target="_blank" rel="noreferrer" className={buttonClass("secondary")}>
              <ExternalLink aria-hidden size={16} />
              {t.dns.create[provider]}
              <span className="sr-only"> ({t.dns.newTab})</span>
            </a>
            <p className="m-0 mt-2 text-muted text-sm">{t.dns.createHint[provider]}</p>
          </div>
        )}
        {needed.map((key) => (
          <PasswordField
            key={key}
            label={provider === "scaleway" && key === "token" ? t.dns.secretKey : t.dns.keys[key]}
            error={tried && !typedKey(key) ? (key === "token" ? t.dns.noToken : t.dns.noKey) : undefined}
            value={keys[key] ?? ""}
            onValueChange={(value) => setKeys((now) => ({ ...now, [key]: value }))}
          />
        ))}
        {refusal !== undefined && (
          <div ref={notice}>
            <Notice tone="danger" announce title={t.dns.refused}>
              {errorText(refusal)}
            </Notice>
          </div>
        )}
        <CodeBlock
          label={t.create.command}
          code={`vfctl add dns ${name || "…"} type=${provider}${regions && region !== regions[0] ? ` region=${region}` : ""} keys-file=…`}
        />
      </form>
    </Dialog>
  );
}
