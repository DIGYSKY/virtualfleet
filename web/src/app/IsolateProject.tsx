import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api, ask, type Project, type Schemas } from "@/api/client";
import { groupsQuery, projectsQuery } from "@/api/queries";
import { ConfirmDialog } from "@/components/Dialog";
import type { MenuAction } from "@/components/Menu";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText, useFollow } from "./actions";
import { useRights } from "./rights";

/** Gives a project that exists a network of its own, once the reader knows what stops. */
export function useIsolation(p: Project): { action: MenuAction; window: ReactNode } {
  const { t } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const follow = useFollow();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [stops, setStops] = useState<string[]>([]);

  const send = (query: { dry_run?: boolean; restart: boolean }) =>
    ask<unknown>(
      api.PATCH("/groups/{name}", { params: { path: { name: p.name }, query }, body: { isolated: true } }),
    );
  const attempt = async (work: () => Promise<void>) => {
    setBusy(true);
    try {
      await work();
    } catch (error) {
      setOpen(false);
      toast.failure(t.projects.isolateFailed(p.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return {
    action: {
      label: t.projects.isolate,
      disabled: busy,
      denied: denied("admin"),
      onSelect: () =>
        attempt(async () => {
          const plan = (await send({ dry_run: true, restart: true })) as Schemas["Plan"];
          setStops(plan.interrupts ?? []);
          setOpen(true);
        }),
    },
    window: (
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        busy={busy}
        title={t.projects.isolateTitle(p.name)}
        action={stops.length ? t.projects.isolateAndStop : t.projects.isolate}
        onConfirm={() =>
          attempt(async () => {
            const done = (await send({ restart: true })) as Schemas["GroupChanged"];
            for (const operation of done.operations) follow(operation);
            await Promise.all(
              [groupsQuery, projectsQuery].map(({ queryKey }) => client.invalidateQueries({ queryKey })),
            );
            setOpen(false);
            toast.success(t.projects.isolatedNow(p.name));
          })
        }
      >
        <div className="flex flex-col gap-2">
          <p className="m-0">{t.projects.isolateBody}</p>
          {stops.length > 0 && (
            <>
              <p className="m-0">
                <strong>{t.groups.moves(stops.length)}.</strong> {t.groups.movesHint}
              </p>
              <ul className="m-0 flex list-none flex-col gap-1 p-0">
                {stops.map((name) => (
                  <li key={name} className="break-all font-mono text-sm">
                    {name}
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      </ConfirmDialog>
    ),
  };
}
