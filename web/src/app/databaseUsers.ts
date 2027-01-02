import type { App, DatabaseProfile, DatabaseUser, DatabaseUsers, Schemas } from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";

/** The databases of the catalog whose users VirtualFleet manages. */
const engines = ["postgresql", "mariadb"];

export const hasUsers = (a: Pick<App, "template">) => !!a.template && engines.includes(a.template);

export const profiles = ["none", "read", "write", "owner"] as const satisfies readonly DatabaseProfile[];

/** Those that can be changed: a database needs its main user, and its own. */
export const isOurs = (u: DatabaseUser) => u.kind === "user" || u.kind === "role";

/** As the server says it (internal/core/databaseusers.go). It has the last word. */
export function userMistake(name: string, known: DatabaseUsers | undefined, t: Messages) {
  if (!/^[a-z_][a-z0-9_]{0,62}$/.test(name)) return t.databases.badName;
  if ([...(known?.users ?? []), ...(known?.roles ?? [])].some((u) => u.name === name))
    return t.databases.taken(name);
}

/** A right that was given by hand, as « SELECT, INSERT: app.orders ». */
export function rightText(r: Schemas["DatabaseRight"], t: Messages) {
  const what = r.privileges.join(", ");
  if (r.kind === "member") return t.databases.member(r.on ?? "");
  return r.on ? `${what} : ${t.databases.right[r.kind]} ${r.on}` : `${what} : ${t.databases.right[r.kind]}`;
}

export type UserDraft = { profile: DatabaseProfile; roles: readonly string[] };

export const sameRights = (a: UserDraft, b: UserDraft) =>
  a.profile === b.profile && [...a.roles].sort().join() === [...b.roles].sort().join();

export const userCommand = (
  verb: "add" | "set",
  kind: "user" | "role",
  app: string,
  name: string,
  d: UserDraft,
  before?: UserDraft,
) =>
  [
    "vfctl",
    "database",
    `${verb}-${kind}`,
    app,
    name || "NAME",
    ...(before?.profile === d.profile || (kind === "user" && !before && d.profile === "none")
      ? []
      : [`profile=${d.profile}`]),
    ...(kind === "role" || [...(before?.roles ?? [])].sort().join() === [...d.roles].sort().join()
      ? []
      : [`roles=${d.roles.join(",") || "none"}`]),
  ]
    .map(quote)
    .join(" ");
