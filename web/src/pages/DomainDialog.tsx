import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useRef, useState } from "react";
import { api, ask, type DnsAccess, type Domain } from "@/api/client";
import { domainsQuery, entrypointsQuery, openedDomainsQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { DestinationFields } from "@/app/DestinationFields";
import { checkDestination, destinationOf, domainCommand, toLeadsTo } from "@/app/domains";
import { focusFirstError } from "@/app/passwords";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { SelectField } from "@/components/Field";
import { Notice, Skeleton } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";

/** Lets VirtualFleet manage a domain, or changes where its subdomains lead. */
export function DomainDialog({
  open,
  onOpenChange,
  edited,
  access: first,
  accesses,
  known,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  edited?: Domain;
  access?: string;
  accesses: readonly DnsAccess[];
  known: readonly Domain[];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [access, setAccess] = useState(edited?.access ?? first ?? accesses[0]?.name ?? "");
  const [picked, setPicked] = useState("");
  const [to, setTo] = useState(() => destinationOf(edited?.leads_to ?? ["ipv4", "ipv6"]));
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const form = useRef<HTMLFormElement>(null);
  const id = useId();

  const opened = useQuery({ ...openedDomainsQuery(access), enabled: open && !edited && !!access });
  const left = (opened.data?.items ?? []).filter((name) => !known.some((d) => d.name === name));
  const name = edited?.name ?? (picked || (left.length === 1 ? (left[0] ?? "") : ""));
  const badTo = checkDestination(to, t);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (!name || badTo) return focusFirstError(form.current);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(
        api.PUT("/domains/{domain}", {
          params: { path: { domain: name } },
          body: { access, leads_to: toLeadsTo(to) },
        }),
      );
      await client.invalidateQueries({ queryKey: domainsQuery.queryKey });
      client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      onOpenChange(false);
      toast.success(t.domains.kept(name));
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
      title={edited ? t.domains.editOf(edited.name) : t.domains.add}
      description={t.domains.note}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {edited ? t.domains.save : t.domains.submit}
          </Button>
        </>
      }
    >
      <form id={id} ref={form} noValidate onSubmit={submit} className="flex min-w-0 flex-col gap-4">
        {(accesses.length > 1 || !!edited) && (
          <SelectField
            label={t.domains.access}
            options={accesses.map((a) => ({ value: a.name, label: a.name }))}
            value={access}
            onValueChange={(next) => {
              setAccess(next);
              setPicked("");
            }}
          />
        )}
        {!edited &&
          (opened.isError ? (
            <p className="m-0 break-words text-danger">{errorText(opened.error)}</p>
          ) : opened.isPending ? (
            <Skeleton lines={2} />
          ) : left.length ? (
            <SelectField
              label={t.domains.domain}
              error={tried && !name ? t.domains.noDomain : undefined}
              options={[
                { value: "", label: t.domains.choose, disabled: true },
                ...left.map((d) => ({ value: d, label: d })),
              ]}
              value={name}
              onValueChange={setPicked}
            />
          ) : (
            <p className="m-0 text-muted">{t.domains.noneLeft}</p>
          ))}
        <DestinationFields
          label={t.domains.whereTo}
          domain={name}
          domains={known}
          choices={["both", "ipv4", "ipv6", "other"]}
          value={to}
          onValueChange={setTo}
          error={tried ? badTo : undefined}
        />
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.domains.refused}>
            {errorText(refusal)}
          </Notice>
        )}
        <CodeBlock label={t.create.command} code={domainCommand(name, access, to, !!edited)} />
      </form>
    </Dialog>
  );
}
