import type { Alert, Schemas } from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { entrypointHref } from "./entrypoints";

export type Security = Schemas["Security"];
export type SecurityPoint = Schemas["SecurityPoint"];
export type ExposedPort = Schemas["ExposedPort"];

/** What a point says, why it matters, and what corrects it. */
export function pointText(t: Messages, p: SecurityPoint, unmanaged = false) {
  const s = t.security;
  const from = s.from[p.zone ?? "node"];
  const list = (names?: readonly string[]) => (names ?? []).join(", ");
  const name = p.instance ?? p.entrypoint ?? p.account ?? p.token ?? p.program ?? "";
  const instance = { href: `/instances/${encodeURIComponent(p.instance ?? "")}`, action: s.see.instance };
  switch (p.kind) {
    case "database_exposed":
      return {
        title: (p.partly ? s.point.databasePartly : s.point.database)(p.database ?? "", name, from),
        why: s.why.ports(list(p.ports)),
        fix: p.instance ? s.fix.container : p.entrypoint ? s.fix.databaseEntrypoint : s.fix.program,
        ...(p.instance && instance),
        ...(p.entrypoint && { href: entrypointHref(p.entrypoint), action: s.see.entrypoint }),
      };
    case "docker_exposed":
      return {
        title: s.point.docker(from),
        why: `${s.why.ports(list(p.ports))} ${s.why.docker}`,
        fix: s.fix.docker,
      };
    case "vm_unguarded":
      return {
        title: s.point.vm(name),
        why: s.why.vm(list(p.networks)),
        fix: unmanaged ? s.fix.vmOutside : s.fix.vm,
        ...instance,
      };
    case "container_control":
      return {
        title: (p.power === "docker" ? s.point.socket : s.point.privileged)(name),
        why: p.zone && p.zone !== "node" ? `${s.why.control} ${s.why.reached(from)}` : s.why.control,
        fix: p.power === "docker" ? s.fix.socket : s.fix.privileged,
        ...instance,
      };
    case "entrypoint_plain":
      return {
        title: s.point.entrypoint(name),
        why: s.why.entrypoint,
        fix: s.fix.entrypoint,
        href: entrypointHref(name),
        action: s.see.entrypoint,
      };
    case "admin_without_totp":
      return {
        title: s.point.account(name),
        why: s.why.account,
        fix: s.fix.account,
        href: "/settings/accounts",
        action: s.see.accounts,
      };
    case "token_endless":
      return {
        title: s.point.token(name),
        why: s.why.token,
        fix: s.fix.token,
        href: "/settings/tokens",
        action: s.see.tokens,
      };
    case "update_available":
      return {
        title: s.point.update(p.version ?? ""),
        why: "",
        fix: s.fix.update,
        href: "/settings/updates",
        action: s.see.updates,
      };
    case "images_behind":
      return {
        title: s.point.images(p.images?.length ?? 1),
        why: list(p.images),
        fix: s.fix.images,
        href: "/storage?view=images",
        action: s.see.images,
      };
    case "node_unfiltered":
      return {
        title: s.point.node,
        why: s.why.node,
        fix: s.fix.node,
        href: "/firewall",
        action: t.firewall.see,
      };
    default: // from a newer server
      return { title: `${p.kind} ${name}`, why: "", fix: "" };
  }
}

/** The serious points of an alert, in a few words each. Only administrators have them. */
export const alertPoints = (t: Messages, a: Alert) =>
  (a.points ?? []).map((point) => {
    const [kind = "", ...what] = point.split(" ");
    return t.security.short[kind]?.(what.join(" ")) ?? point;
  });

/** What answers on a port. */
export function answering(t: Messages, p: ExposedPort) {
  const program = p.program ?? t.security.unknown;
  if (p.instance) return p.database ? `${p.instance} (${p.database})` : p.instance;
  if (p.entrypoints?.length) return t.security.entrypoints(p.entrypoints.join(", "));
  if (p.interface) return t.security.interface;
  return p.unit && p.unit !== `${p.program}.service` ? `${program} (${p.unit})` : program;
}
