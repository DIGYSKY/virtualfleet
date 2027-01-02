import { Fieldset } from "@base-ui/react/fieldset";
import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import type { Actor, Role } from "@/api/client";
import { sessionQuery, updatesQuery } from "@/api/queries";
import { Notice } from "@/components/Notice";
import { type Messages, useI18n } from "@/i18n/i18n";
import type { Action } from "./instances";

export const roles: readonly Role[] = ["viewer", "operator", "admin"];

/** The same rule as the server, which has the last word (internal/api/guard.go). */
export const roleFor = (action: Action): Role =>
  action === "start" || action === "stop" || action === "restart" ? "operator" : "admin";

/** What the person may do. `denied` says why not, for the buttons that stay visible. */
export function useRights() {
  const { t } = useI18n();
  const { data: session } = useQuery(sessionQuery);
  const role = session?.role ?? "viewer";
  const can = (need: Role) => roles.indexOf(role) >= roles.indexOf(need);
  return {
    session,
    role,
    can,
    denied: (need: Role) => (can(need) ? undefined : t.roles.denied(t.roles[role], t.roles[need])),
  };
}

/** What the administrators, who can install the new versions, know of them on every page. */
export function useUpdates() {
  const { can } = useRights();
  const query = useQuery({ ...updatesQuery, enabled: can("admin") });
  return can("admin") ? query : undefined;
}

/** Whether a new version waits for this person, who can install it. */
export const useUpdateWaiting = () => !!useUpdates()?.data?.available;

export function actorName(a: Actor, t: Messages) {
  switch (a.kind) {
    case "account":
      return a.name ?? "";
    case "token":
      return t.actors.token(a.name ?? "");
    case "agent":
      return t.actors.agent(a.name ?? "");
    case "routine":
      return t.actors.routine(a.name ?? "");
    case "local":
      return t.actors.local(a.name ?? "");
    default:
      return t.actors[a.kind];
  }
}

/** A form that the role only lets read: it says so once, above, and nothing in it reacts. */
export function ReadOnly({ need, children }: { need: Role; children: ReactNode }) {
  const { t } = useI18n();
  const { can, role } = useRights();
  if (can(need)) return children;
  return (
    <>
      <Notice title={t.roles.readOnly(t.roles[role])}>
        {t.roles.readOnlyHint(t.roles[need])} {t.roles.ask}
      </Notice>
      <Fieldset.Root
        disabled
        className="pointer-events-none m-0 min-w-0 border-0 p-0 [&_:is(input,[role=combobox],[role=checkbox])]:opacity-100!"
      >
        {children}
      </Fieldset.Root>
    </>
  );
}
