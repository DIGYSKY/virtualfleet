import { useQuery } from "@tanstack/react-query";
import type { App, Entrypoint } from "@/api/client";
import { entrypointsQuery } from "@/api/queries";
import { buttonClass } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { type Messages, useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { entrypointHref } from "./entrypoints";

/** An entrypoint, or the domain of the interface. */
type Reached = Pick<Entrypoint, "host" | "reach" | "subdomain"> & { state?: Entrypoint["state"] };

/** What keeps the Internet from an entrypoint, as far as the node can tell. */
export function reachOf(e: Reached, t: Messages) {
  const r = e.reach;
  if (!r || r.state === "confirmed" || e.state === "closed") return;
  const at = r.addresses.join(", ");
  if (r.state === "nowhere") {
    // VirtualFleet is making its record, or already says why it cannot.
    if (e.subdomain && e.subdomain.state !== "online") return;
    return { title: t.reach.nowhere, why: [t.reach.nowhereWhy(e.host ?? "")] };
  }
  if (r.state === "elsewhere") {
    return { title: t.reach.elsewhere, why: [t.reach.elsewhereWhy(e.host ?? "", at)] };
  }
  const list = r.ports.map(String);
  const { found } = r;
  const tried = found === "refused" || found === "silent" || found === "other";
  return {
    title: t.reach.unconfirmed,
    why: [
      r.forward_to ? t.reach.forward(r.forward_to, list) : t.reach.direct(list),
      ...(tried ? [`${t.reach.found[found](at)} ${t.reach.doubt}`] : []),
    ],
  };
}

export function ReachNotice({ e, name }: { e: Reached; name?: string }) {
  const { t } = useI18n();
  const problem = reachOf(e, t);
  if (!problem) return null;
  return (
    <Notice
      title={name ? `${e.host} : ${problem.title}` : problem.title}
      actions={
        name && (
          <Link href={entrypointHref(name)} className={buttonClass()}>
            {t.traffic.see}
          </Link>
        )
      }
    >
      {problem.why.map((text) => (
        <p key={text} className="m-0 mt-1 break-words first:mt-0">
          {text}
        </p>
      ))}
    </Notice>
  );
}

/** The same, for each entrypoint of an app. */
export function AppReach({ app }: { app: App }) {
  const { data } = useQuery(entrypointsQuery);
  if (!app.live || !app.instance) return null;
  return (data?.items ?? [])
    .filter((e) => e.target === app.instance)
    .map((e) => <ReachNotice key={e.name} e={e} name={e.name} />);
}
