import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronDown, Eye } from "lucide-react";
import { useState } from "react";
import { api, ask, type SharedSecret } from "@/api/client";
import { secretsQuery } from "@/api/queries";
import { actionIcons, useErrorText } from "@/app/actions";
import { instanceHref } from "@/app/instances";
import { appHref } from "@/app/projects";
import { useRemoval } from "@/app/removal";
import { CreateSecret, RelaunchDialog, RevealDialog, SecretDialog } from "@/app/SecretDialog";
import { secretKey, staleIn, userOf } from "@/app/secrets";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { ConfirmDialog } from "@/components/Dialog";
import { SearchField } from "@/components/Field";
import { Menu } from "@/components/Menu";
import { EmptyState, Skeleton } from "@/components/Notice";
import { Tag } from "@/components/State";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatDay } from "@/lib/format";
import { Link } from "@/lib/link";
import { LoadFailure } from "./LoadFailure";

const path = (s: SharedSecret) => ({ params: { path: { name: s.group, secret: s.name } } });

/** The secrets of the node, or those of one project. Only for administrators. */
export function SecretsCard({ group }: { group?: string }) {
  const { t, locale } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const list = useQuery(secretsQuery);
  const [q, setQ] = useState("");
  // Each window keeps its content while it closes.
  const [open, setOpen] = useState<"edit" | "relaunch" | "reveal">();
  const [round, setRound] = useState(0);
  const [target, setTarget] = useState<SharedSecret>();
  const [value, setValue] = useState("");
  const show = (what: "edit" | "relaunch" | "reveal", s: SharedSecret) => {
    setTarget(s);
    setRound((n) => n + 1);
    setOpen(what);
  };
  const reveal = async (s: SharedSecret) => {
    try {
      const read = await ask(api.GET("/groups/{name}/secrets/{secret}/value", path(s)));
      setValue(read.value);
      show("reveal", s);
    } catch (error) {
      toast.failure(t.secrets.revealFailed, errorText(error));
    }
  };
  const removal = useRemoval<SharedSecret>({
    call: (s) => ask(api.DELETE("/groups/{name}/secrets/{secret}", path(s))),
    done: (s) => t.secrets.removed(s.name),
    failed: (s) => t.secrets.removeFailed(s.name),
    refresh: [secretsQuery.queryKey],
  });
  const items = (list.data?.items ?? []).filter((s) => !group || s.group === group);
  const wanted = q.trim().toLowerCase();
  const visible = items.filter((s) =>
    `${secretKey(s)} ${s.description ?? ""}`.toLowerCase().includes(wanted),
  );
  const columns: Column<SharedSecret>[] = [
    {
      id: "name",
      header: t.secrets.name,
      width: "30%",
      sortBy: (s) => s.name,
      cell: (s) => (
        <span className="break-words">
          <span className="font-medium font-mono text-sm">{s.name}</span>
          {s.description && <span className="block text-muted text-sm">{s.description}</span>}
        </span>
      ),
    },
    ...(group
      ? []
      : [
          {
            id: "group",
            header: t.secrets.owner,
            sortBy: (s: SharedSecret) => s.group,
            cell: (s: SharedSecret) => <span className="break-words">{s.group}</span>,
          },
        ]),
    {
      id: "uses",
      header: t.secrets.users,
      sortBy: (s) => s.uses.length,
      cell: (s) =>
        s.uses.length ? (
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {s.uses.map((u) => (
              <li key={userOf(u, t)} className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                <Link
                  href={
                    u.app
                      ? appHref(u.app)
                      : instanceHref({ name: u.instance ?? "", type: "ctr", ownership: "managed" })
                  }
                  className="break-all text-accent underline-offset-3 hover:underline"
                >
                  {userOf(u, t)}
                </Link>
                {u.stale && <Tag tone="warning">{t.secrets.late}</Tag>}
                <span className="w-full break-all font-mono text-muted text-xs">
                  {[...u.variables, ...(u.files ?? [])].join(", ")}
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <span className="text-muted">{t.secrets.unused}</span>
        ),
    },
    {
      id: "changed",
      header: t.secrets.changed,
      width: "14%",
      sortBy: (s) => s.changed_at,
      cell: (s) => formatDay(s.changed_at, locale),
    },
    {
      id: "actions",
      header: t.storage.actions,
      align: "end",
      cell: (s) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          {staleIn(s).length > 0 && (
            <Button size="sm" variant="primary" onClick={() => show("relaunch", s)}>
              {t.secrets.relaunch}
            </Button>
          )}
          <Menu
            trigger={
              <Button
                size="sm"
                aria-label={t.secrets.menuOf(secretKey(s))}
                icon={<ChevronDown aria-hidden size={14} />}
              >
                {t.secrets.menu}
              </Button>
            }
            actions={[
              { label: t.secrets.reveal, icon: <Eye aria-hidden size={16} />, onSelect: () => reveal(s) },
              { label: t.secrets.edit, icon: actionIcons.change, onSelect: () => show("edit", s) },
              {
                label: t.secrets.remove,
                icon: actionIcons.delete,
                danger: true,
                denied: s.uses.length ? t.secrets.used : undefined,
                onSelect: () => removal.ask(s),
              },
            ]}
          />
        </div>
      ),
    },
  ];
  return (
    <>
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      <Card
        title={t.secrets.title}
        note={group ? t.secrets.noteOf : t.secrets.note}
        actions={<CreateSecret group={group} />}
        flush
      >
        {items.length > 8 && (
          <SearchField
            label={t.secrets.search}
            value={q}
            onValueChange={setQ}
            className="mx-5 mb-4 max-w-96"
          />
        )}
        {list.isPending ? (
          <div className="px-5 pb-5">
            <Skeleton lines={3} />
          </div>
        ) : visible.length ? (
          <Table label={t.secrets.title} columns={columns} rows={visible} rowKey={secretKey} />
        ) : (
          !list.isError && (
            <EmptyState title={items.length ? t.secrets.noMatch : t.secrets.empty}>
              {!items.length && t.secrets.emptyHint}
            </EmptyState>
          )
        )}
      </Card>
      {target && (
        <>
          <SecretDialog
            key={`edit ${round}`}
            edited={target}
            open={open === "edit"}
            onOpenChange={(on) => setOpen(on ? "edit" : undefined)}
            onSaved={(s) => {
              if (staleIn(s).length) show("relaunch", s);
            }}
          />
          <RelaunchDialog
            key={`relaunch ${round}`}
            secret={target}
            open={open === "relaunch"}
            onOpenChange={(on) => setOpen(on ? "relaunch" : undefined)}
          />
          <RevealDialog
            secret={target}
            value={value}
            open={open === "reveal"}
            onOpenChange={(on) => {
              if (!on) {
                setValue("");
                client.invalidateQueries({ queryKey: ["audit"] });
              }
              setOpen(on ? "reveal" : undefined);
            }}
          />
        </>
      )}
      <ConfirmDialog
        {...removal.dialog}
        title={t.secrets.removeTitle(removal.target?.name ?? "")}
        action={t.secrets.remove}
      >
        {t.secrets.removeBody}
      </ConfirmDialog>
    </>
  );
}
