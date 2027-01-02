import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import { api, ask } from "@/api/client";
import { instancesQuery, securityQuery } from "@/api/queries";
import { useErrorText } from "@/app/actions";
import { focusFirstError } from "@/app/passwords";
import { actorName } from "@/app/rights";
import { answering, type ExposedPort, pointText, type Security, type SecurityPoint } from "@/app/security";
import { useTitle } from "@/app/title";
import { Button, buttonClass } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { Dialog } from "@/components/Dialog";
import { CheckboxField, TextAreaField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { Tag, type Tone } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt } from "@/lib/format";
import { Link } from "@/lib/link";
import { Allowed } from "./Forbidden";
import { LoadFailure } from "./LoadFailure";
import { PageHeader, SectionTabs } from "./PageHeader";

const tones: Record<SecurityPoint["severity"], Tone> = { high: "danger", medium: "warning", low: "neutral" };

export function SecurityPage() {
  const { t } = useI18n();
  useTitle(t.security.title);
  return (
    <>
      <SectionTabs />
      <Allowed need="admin" title={t.security.title}>
        <Everything />
      </Allowed>
    </>
  );
}

function Everything() {
  const { t, locale } = useI18n();
  const query = useQuery(securityQuery);
  const s = query.data;
  return (
    <>
      <PageHeader title={t.security.title}>
        <Button onClick={() => query.refetch()} busy={query.isFetching && !query.isPending}>
          {t.security.refresh}
        </Button>
      </PageHeader>
      {query.isError && <LoadFailure error={query.error} retry={query.refetch} />}
      {query.isPending && (
        <Card title={t.security.toCorrect}>
          <Skeleton lines={5} />
        </Card>
      )}
      {s && (
        <>
          {s.problem && (
            <Notice tone="warning" title={t.security.problem}>
              <p className="m-0">{t.security.problemHint}</p>
              <p className="m-0 mt-1 break-words text-muted text-sm">{s.problem}</p>
            </Notice>
          )}
          {!!s.warnings?.length && (
            <Notice tone="warning" title={t.security.warnings}>
              {s.warnings.map((w) => (
                <p key={w} className="m-0 break-words">
                  {w}
                </p>
              ))}
            </Notice>
          )}
          {s.nameless && !s.problem && <Notice title={t.security.nameless}>{t.security.namelessHint}</Notice>}
          <Points security={s} seen={t.security.checked(formatAt(s.checked_at, locale))} />
          {!s.problem && <Ports items={s.ports} />}
          <Around s={s} />
          <p className="m-0 max-w-[80ch] text-muted text-sm">{t.security.deduced}</p>
        </>
      )}
    </>
  );
}

function Points({ security, seen }: { security: Security; seen: string }) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [target, setTarget] = useState<SecurityPoint>();
  const [busy, setBusy] = useState("");
  const open = security.points.filter((p) => !p.accepted?.current);
  const accepted = security.points.filter((p) => p.accepted?.current);

  const change = async (p: SecurityPoint, reason?: string) => {
    setBusy(p.id);
    try {
      const params = { path: { id: p.id } };
      await ask(
        reason === undefined
          ? api.DELETE("/security/points/{id}/acceptance", { params })
          : api.PUT("/security/points/{id}/acceptance", { params, body: { reason } }),
      );
      toast.success(reason === undefined ? t.security.reopened : t.security.done);
      setTarget(undefined);
      await client.invalidateQueries({ queryKey: securityQuery.queryKey });
    } catch (error) {
      toast.failure(t.security.failed, errorText(error));
    } finally {
      setBusy("");
    }
  };
  return (
    <>
      <Card title={t.security.toCorrect} note={seen} flush>
        {open.length ? (
          <ul className="m-0 list-none p-0">
            {open.map((p) => (
              <Point key={p.id} p={p} security={security}>
                <Button
                  size="sm"
                  aria-label={t.security.acceptOf(pointText(t, p).title)}
                  onClick={() => setTarget(p)}
                >
                  {t.security.accept}
                </Button>
              </Point>
            ))}
          </ul>
        ) : (
          <EmptyState title={t.security.none}>{t.security.noneHint}</EmptyState>
        )}
      </Card>
      {accepted.length > 0 && (
        <Card title={t.security.accepted} note={t.security.acceptedHint} flush>
          <ul className="m-0 list-none p-0">
            {accepted.map((p) => (
              <Point key={p.id} p={p} security={security}>
                <Button
                  size="sm"
                  busy={busy === p.id}
                  aria-label={t.security.reopenOf(pointText(t, p).title)}
                  onClick={() => change(p)}
                >
                  {t.security.reopen}
                </Button>
              </Point>
            ))}
          </ul>
        </Card>
      )}
      <Accept
        key={target?.id ?? ""}
        point={target}
        busy={!!busy}
        onClose={() => setTarget(undefined)}
        onAccept={(reason) => target && change(target, reason)}
      />
    </>
  );
}

function Point({
  p,
  security,
  children,
}: {
  p: SecurityPoint;
  security: Security;
  children: React.ReactNode;
}) {
  const { t, locale } = useI18n();
  const { data } = useQuery(instancesQuery);
  const unmanaged = security.vms.some((vm) => vm.name === p.instance && !vm.managed);
  const text = pointText(t, p, unmanaged);
  // An instance that VirtualFleet does not manage has another address.
  const known = data?.items.find((i) => i.name === p.instance && i.type === p.type);
  const href =
    known && known.ownership !== "managed" && text.href ? `${text.href}?type=${known.type}` : text.href;
  const a = p.accepted;
  return (
    <li className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 border-line border-t px-5 py-4 first:border-t-0">
      <div className="min-w-0 flex-1 basis-96">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <Tag tone={tones[p.severity]}>{t.security.severity[p.severity]}</Tag>
          <span className="min-w-0 break-words font-medium">{text.title}</span>
        </div>
        {text.why && <p className="m-0 mt-1 break-words text-muted">{text.why}</p>}
        {a?.current ? (
          <p className="m-0 mt-1 break-words">
            <span>{a.reason}</span>
            <span className="block text-muted text-sm">
              {t.security.by(actorName(a.by, t), formatAt(a.at, locale))}
            </span>
          </p>
        ) : (
          <>
            {text.fix && <p className="m-0 mt-1 break-words">{text.fix}</p>}
            {a && <p className="m-0 mt-1 break-words text-warning">{t.security.changed(a.reason)}</p>}
          </>
        )}
      </div>
      <div className="flex flex-wrap gap-2">
        {href && (
          <Link href={href} className={buttonClass("secondary", "sm")}>
            {text.action}
          </Link>
        )}
        {children}
      </div>
    </li>
  );
}

function Accept({
  point,
  busy,
  onClose,
  onAccept,
}: {
  point?: SecurityPoint;
  busy: boolean;
  onClose: () => void;
  onAccept: (reason: string) => void;
}) {
  const { t } = useI18n();
  const form = useRef<HTMLFormElement>(null);
  const [reason, setReason] = useState("");
  const [tried, setTried] = useState(false);
  const missing = tried && !reason.trim() ? t.security.reasonMissing : undefined;
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setTried(true);
    if (reason.trim()) onAccept(reason.trim());
    else focusFirstError(form.current);
  };
  return (
    <Dialog
      open={!!point}
      onOpenChange={onClose}
      busy={busy}
      title={t.security.acceptTitle}
      description={point && pointText(t, point).title}
      footer={
        <>
          <Button onClick={onClose} disabled={busy}>
            {t.cancel}
          </Button>
          <Button variant="primary" type="submit" form="accept-risk" busy={busy}>
            {t.security.accept}
          </Button>
        </>
      }
    >
      <form id="accept-risk" ref={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <p className="m-0">{t.security.acceptHint}</p>
        <TextAreaField
          label={t.security.reason}
          hint={t.security.reasonHint}
          error={missing}
          value={reason}
          rows={3}
          onValueChange={setReason}
        />
      </form>
    </Dialog>
  );
}

const everywhere = (p: ExposedPort) => p.addresses.every((a) => a === "0.0.0.0" || a === "::");

function Ports({ items }: { items: readonly ExposedPort[] }) {
  const { t } = useI18n();
  const [all, setAll] = useState(false);
  const shown = items.filter((p) => all || p.zone !== "node" || p.filtered);
  const columns: Column<ExposedPort>[] = [
    {
      id: "port",
      header: t.security.port,
      width: "8rem",
      sortBy: (p) => p.port,
      cell: (p) => <span className="font-mono text-sm">{`${p.port}/${p.protocol}`}</span>,
    },
    {
      id: "answers",
      header: t.security.answers,
      sortBy: (p) => answering(t, p),
      cell: (p) => <span className="break-words">{answering(t, p)}</span>,
    },
    {
      id: "reached",
      header: t.security.reached,
      width: "15rem",
      sortBy: (p) => ["internet", "local", "node"].indexOf(p.zone),
      cell: (p) => {
        const zone = t.security.zone[p.zone];
        if (p.filtered && p.zone === "node") return t.security.filtered;
        const text = p.partly ? t.security.partly(zone) : zone;
        return p.zone === "internet" ? <span className="font-medium">{text}</span> : text;
      },
    },
    {
      id: "addresses",
      header: t.security.addresses,
      width: "15rem",
      cell: (p) => (
        <span className="break-all">
          {p.link ? t.security.only(p.link) : everywhere(p) ? t.security.everywhere : p.addresses.join(", ")}
        </span>
      ),
    },
  ];
  return (
    <Card title={t.security.ports} note={t.security.portsNote} flush>
      {shown.length ? (
        <Table
          label={t.security.ports}
          columns={columns}
          rows={shown}
          rowKey={(p) => [p.protocol, p.port, p.link, p.addresses, p.program, p.instance, p.unit].join(" ")}
        />
      ) : (
        <p className="m-0 px-5 pb-2 text-muted">{t.security.noPorts}</p>
      )}
      <div className="border-line border-t px-5 py-3">
        <CheckboxField label={t.security.allPorts} checked={all} onCheckedChange={setAll} />
      </div>
    </Card>
  );
}

function Around({ s }: { s: Security }) {
  const { t } = useI18n();
  const say = t.security;
  const { manager, ipv4, ipv6, problem } = s.firewall;
  const families = [
    ipv4 && say.family("IPv4", say.verdict[ipv4]),
    ipv6 && say.family("IPv6", say.verdict[ipv6]),
  ].filter(Boolean);
  const lines = (list: readonly string[], none: string) =>
    list.length ? (
      <ul className="m-0 list-none p-0">
        {list.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
    ) : (
      none
    );
  const direct = s.vms.filter((vm) => vm.direct.length);
  return (
    <Card title={say.around}>
      <Facts
        wide
        items={[
          ...(s.problem
            ? []
            : [
                {
                  label: say.firewall,
                  value: problem ? (
                    <>
                      <span className="text-warning">{say.firewallProblem}</span>
                      <span className="block text-muted text-sm">{problem}</span>
                    </>
                  ) : (
                    lines([manager ?? say.noFirewall, ...(families as string[])], "")
                  ),
                },
                { label: say.publicAddresses, value: lines(s.public_addresses, say.noPublic) },
              ]),
          {
            label: say.vmFirewall,
            value: s.vm_firewall_problem ? (
              <span className="text-danger">{s.vm_firewall_problem}</span>
            ) : (
              say.vmFirewallWorks
            ),
          },
          {
            label: say.vms,
            value: lines(
              direct.map((vm) =>
                vm.guarded ? say.guarded(vm.name, (vm.open ?? []).join(", ")) : say.unguarded(vm.name),
              ),
              say.noneOfVms,
            ),
          },
          {
            label: say.direct,
            value: lines(
              s.networks.filter((n) => n.direct).map((n) => n.name),
              say.noneOf,
            ),
          },
        ]}
      />
    </Card>
  );
}
