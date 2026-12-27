import type { SharedSecret } from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";

type Use = SharedSecret["uses"][number];

export const secretKey = (s: Pick<SharedSecret, "group" | "name">) => `${s.group}/${s.name}`;

/** Who uses it, as « web » or « application shop ». */
export const userOf = (u: Use, t: Messages) => (u.app ? t.secrets.app(u.app) : (u.instance ?? ""));

/** Those that still have an earlier value. */
export const staleIn = (s: SharedSecret) => s.uses.filter((u) => u.stale);

/** As the server says it (internal/core/secrets.go). It has the last word. */
export function secretMistake(name: string, group: string, known: readonly SharedSecret[], t: Messages) {
  if (!/^[a-z0-9][\w.-]{0,62}$/i.test(name)) return t.secrets.badName;
  if (known.some((s) => s.group === group && s.name === name)) return t.secrets.taken(name);
}

const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789";

/** Letters and digits only: some programs put a password in an address. */
export function randomValue(length = 32) {
  let out = "";
  while (out.length < length) {
    // The bytes above would make the first letters more likely.
    for (const byte of crypto.getRandomValues(new Uint8Array(length)))
      if (byte < 248 && out.length < length) out += letters[byte % letters.length];
  }
  return out;
}

/** Never the value itself: a command stays in the history of the terminal. */
export const secretCommand = (
  verb: "add" | "set",
  s: { group: string; name: string; about?: string; value?: boolean },
) =>
  [
    "vfctl",
    verb,
    "secret",
    `${s.group}/${s.name || "NAME"}`,
    ...(s.value ? ["file=SECRET_FILE"] : []),
    ...(s.about === undefined ? [] : [`desc=${s.about}`]),
  ]
    .map(quote)
    .join(" ");

export const relaunchCommand = (s: SharedSecret, chosen: readonly Use[]) =>
  [
    "vfctl",
    "relaunch",
    secretKey(s),
    ...(chosen.length === staleIn(s).length
      ? []
      : chosen.map((u) => (u.app ? `app/${u.app}` : (u.instance ?? "")))),
  ]
    .map(quote)
    .join(" ");
