import { ApiError } from "@/api/client";
import type { Messages } from "@/i18n/i18n";

const minPassword = 12;

/** As the server counts them (internal/accounts/password.go). It has the last word. */
export function checkNewPassword(password: string, name: string, t: Messages) {
  const letters = [...password];
  if (letters.length < minPassword) return t.newPassword.missing(minPassword - letters.length);
  if (new Set(letters).size < 5 || (name && !password.toLowerCase().replaceAll(name.toLowerCase(), "")))
    return t.newPassword.weak;
}

export const checkName = (name: string, t: Messages) =>
  /^[a-z][a-z0-9-]{0,30}$/.test(name) ? undefined : t.newPassword.badName;

export const isRefusal = (error: unknown, ...codes: ApiError["code"][]) =>
  error instanceof ApiError && codes.includes(error.code);

/** The first field that is wrong takes the focus, once it says why. */
export const focusFirstError = (form: HTMLElement | null) =>
  setTimeout(() => form?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus());
