import type { Domain, Previews, PreviewsChange } from "@/api/client";
import type { Messages } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { domainOf } from "./domains";
import { isDomain } from "./entrypoints";

export type VariableDraft = {
  name: string;
  value: string;
  /** The previews have a value, which never comes out. */
  kept: boolean;
  /** Added in the window: its name can change. */
  own: boolean;
};

export type PreviewsDraft = {
  host: string;
  most: string;
  days: string;
  variables: VariableDraft[];
  removed: string[];
};

export const draftOf = (p: Previews, domains: readonly Domain[], word: string): PreviewsDraft => ({
  host: p.domain || (domains[0] ? `${word}.${domains[0].name}` : ""),
  most: String(p.max),
  days: String(p.days),
  variables: [
    ...p.missing.map((name) => ({ name, value: "", kept: false, own: false })),
    ...p.variables.map((name) => ({ name, value: "", kept: true, own: false })),
  ],
  removed: [],
});

const between = (text: string, most: number) =>
  /^\d{1,2}$/.test(text) && Number(text) >= 1 && Number(text) <= most;

/** What is wrong, by field. A variable has its place in the list. */
export function checkPreviews(d: PreviewsDraft, domains: readonly Domain[], t: Messages) {
  const wrong: Record<string, string> = {};
  const zone = domainOf(d.host, domains);
  if (!isDomain(d.host, true) || !zone || zone === d.host) wrong.host = t.previews.badHost;
  if (!between(d.most, 20)) wrong.most = t.previews.badMost;
  if (!between(d.days, 90)) wrong.days = t.previews.badDays;
  d.variables.forEach((v, i) => {
    if (!v.own) return;
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(v.name)) wrong[`variable ${i}`] = t.previews.badName;
    else if (d.variables.some((o, j) => j < i && o.name === v.name))
      wrong[`variable ${i}`] = t.previews.twice;
  });
  return wrong;
}

/** Only what changes. */
export function toPreviewsChange(p: Previews, d: PreviewsDraft): PreviewsChange {
  const variables: Record<string, string | null> = {};
  for (const name of d.removed) variables[name] = null;
  for (const v of d.variables) if (!v.kept || v.value) variables[v.name] = v.value;
  return {
    ...(!p.enabled && { enabled: true }),
    ...(d.host !== p.domain && { domain: d.host }),
    ...(Number(d.most) !== p.max && { max: Number(d.most) }),
    ...(Number(d.days) !== p.days && { days: Number(d.days) }),
    ...(Object.keys(variables).length && { variables }),
  };
}

/** The same with the command line. The values stay out of it: they would stay in its history. */
export function previewsCommand(app: string, c: PreviewsChange) {
  const words = [
    c.domain && `domain=${c.domain}`,
    c.max && `max=${c.max}`,
    c.days && `days=${c.days}`,
    ...Object.entries(c.variables ?? {}).map(([name, value]) =>
      value === null
        ? `var.${name}-=`
        : value
          ? `secret-file.${name}=${name.split("/").at(-1)}.txt`
          : `var.${name}=`,
    ),
  ].filter((w) => !!w) as string[];
  return ["vfctl", "previews", app, c.enabled ? "on" : "set", ...words].map(quote).join(" ");
}
