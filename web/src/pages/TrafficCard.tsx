import { useQuery } from "@tanstack/react-query";
import type { InstanceDetail } from "@/api/client";
import { entrypointsQuery, scalingQuery } from "@/api/queries";
import { CreateEntrypoint } from "@/app/CreateEntrypoint";
import { entrypointHref, healthOf, listening } from "@/app/entrypoints";
import { Card, Facts } from "@/components/Card";
import { StateBadge } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";

const linked = "break-all font-mono text-sm text-accent underline-offset-3 hover:underline";

/** What leads to an instance, and how many copies a container has. */
export function TrafficCard({ i }: { i: InstanceDetail }) {
  const { t, locale } = useI18n();
  const origin = i.origin || i.name;
  const { data: entrypoints } = useQuery(entrypointsQuery);
  const vm = i.type === "vm";
  const { data: scaling } = useQuery({ ...scalingQuery(origin), enabled: !vm });
  const mine = entrypoints?.items.filter((e) => e.target === origin) ?? [];
  const count = scaling?.instances.length ?? 1;
  const others = scaling?.instances.filter((n) => n !== i.name) ?? [];
  return (
    <Card title={t.traffic.ofInstance}>
      <Facts
        items={[
          ...(i.origin
            ? [
                {
                  label: t.traffic.replicaOf,
                  value: (
                    <>
                      <Link href={`/instances/${encodeURIComponent(i.origin)}`} className={linked}>
                        {i.origin}
                      </Link>
                      <div className="text-muted text-sm">{t.traffic.replicaHint}</div>
                    </>
                  ),
                },
              ]
            : []),
          {
            label: t.traffic.entrypoints,
            value: mine.length ? (
              <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
                {mine.map((e) => {
                  const health = healthOf(e, t, locale);
                  return (
                    <li key={e.name} className="flex flex-wrap items-baseline gap-x-3">
                      <Link href={entrypointHref(e.name)} className={linked}>
                        {e.name}
                      </Link>
                      <span className="break-all font-mono text-sm">{listening(e)}</span>
                      <StateBadge state={health.look}>{health.text}</StateBadge>
                    </li>
                  );
                })}
              </ul>
            ) : (
              t.traffic.none
            ),
          },
          ...(vm
            ? []
            : [
                {
                  label: t.traffic.instances,
                  value: (
                    <>
                      <span>
                        {scaling?.auto
                          ? t.traffic.instancesAuto(count, scaling.auto.min, scaling.auto.max)
                          : count}
                      </span>
                      {!i.origin && others.length > 0 && (
                        <ul className="m-0 mt-1 flex list-none flex-wrap gap-x-3 p-0">
                          {others.map((n) => (
                            <li key={n}>
                              <Link href={`/instances/${encodeURIComponent(n)}`} className={linked}>
                                {n}
                              </Link>
                            </li>
                          ))}
                        </ul>
                      )}
                    </>
                  ),
                },
              ]),
        ]}
      />
      {!i.origin && (
        <div className="mt-3">
          <CreateEntrypoint target={i.name} variant="secondary" />
        </div>
      )}
    </Card>
  );
}
