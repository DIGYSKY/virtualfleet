import type { Instance, Schemas } from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { instanceKey } from "./instances";

export type AdoptionPlan = Schemas["AdoptionPlan"];
export type AdoptionItem = Schemas["AdoptionItem"];
export type AdoptionCreate = Schemas["AdoptionCreate"];
export type Adoption = Schemas["Adoption"];
export type AdoptionStep = Schemas["AdoptionStep"];

export const adoptable = (i: Instance) => i.ownership !== "managed" && !i.parent;

/** The external instances by project, those without one last. */
export function byProject(items: readonly Instance[]) {
  const names = [...new Set(items.map((i) => i.project ?? ""))].sort((a, b) =>
    a && b ? a.localeCompare(b) : a ? -1 : 1,
  );
  return names.map((name) => ({ name, instances: items.filter((i) => (i.project ?? "") === name) }));
}

/** The containers that share the network of another one, which must be adopted together. */
export function companions(of: Instance, all: readonly Instance[]) {
  if (of.type !== "ctr") return [of];
  const holder = of.holder || of.name;
  return all.filter((i) => i.type === "ctr" && adoptable(i) && (i.name === holder || i.holder === holder));
}

const validName = /^[a-z]([a-z0-9-]*[a-z0-9])?$/;

/** The project they all come from, if it may name a group. */
export function usualGroup(chosen: readonly Instance[]) {
  const projects = new Set(chosen.map((i) => i.project ?? ""));
  const [only = ""] = projects;
  return projects.size === 1 && only.length <= 50 && validName.test(only) ? only : "default";
}

export function whyRenamed(name: string, t: Messages) {
  const { reasons } = t.adoption;
  if (name.length <= 50 && validName.test(name) && !name.includes("-replica-")) return reasons.chosen;
  if (name.includes("_")) return reasons.underscore;
  if (/[A-Z]/.test(name)) return reasons.upper;
  if (/^[^a-z]/.test(name)) return reasons.start;
  return reasons.other;
}

/** The same adoption, for the command line. */
export function adoptionCommand(body: AdoptionCreate, all: readonly Instance[]) {
  const words = body.instances.map(({ name, type, as }) => {
    const twice = all.filter((i) => i.name === name).length > 1;
    return `${twice ? `${type}/` : ""}${name}${as ? `:${as}` : ""}`;
  });
  const group = body.group && body.group !== "default" ? ` group=${body.group}` : "";
  return `vfctl adopt ${words.join(" ") || "NAME"}${group} --apply`;
}

/** What someone agrees to: a plan that changes in one of these must be read again. */
export const agreement = (plan: AdoptionPlan) =>
  JSON.stringify([
    plan.group,
    plan.items.map((i) => [i.type, i.name, i.as, i.recreated, i.pause, i.holder, i.volumes, i.lost_count]),
  ]);

export type Progress = "waiting" | "doing" | "done" | "failed";
export type Line = { key: string; label: string; progress: Progress };

/** What the server does, one line for each step. */
export function lines(a: Adoption, t: Messages): Line[] {
  const words = t.adoption.step;
  const at = (step: AdoptionStep, doing: AdoptionStep["status"], done: AdoptionStep["status"][]): Progress =>
    step.status === doing
      ? "doing"
      : done.includes(step.status)
        ? "done"
        : step.failure
          ? "failed"
          : "waiting";
  if (a.undoing) {
    return a.items.map((i) => ({
      key: instanceKey(i),
      label: words.release(i.former),
      progress: at(i, "releasing", ["released", "settled"]),
    }));
  }
  const settled = a.items.map((i) =>
    i.status === "waiting" || i.status === "adopting" ? "waiting" : at(i, "settling", ["settled"]),
  );
  const last: Progress = settled.includes("failed")
    ? "failed"
    : settled.every((s) => s === "done")
      ? "done"
      : settled.some((s) => s === "doing" || s === "done")
        ? "doing"
        : "waiting";
  return [
    ...a.items.map((i) => ({
      key: instanceKey(i),
      label: (i.recreated ? words.recreate : words.mark)(i.name),
      progress: at(i, "adopting", ["adopted", "settling", "settled"]),
    })),
    { key: "end", label: a.items.some((i) => i.recreated) ? words.clean : words.settle, progress: last },
  ];
}

/** « a », « a et b », « a, b et c ». */
export const listNames = (names: readonly string[], t: Messages) =>
  names.length < 2 ? (names[0] ?? "") : names.slice(0, -1).join(", ") + t.adoption.and + names.at(-1);
