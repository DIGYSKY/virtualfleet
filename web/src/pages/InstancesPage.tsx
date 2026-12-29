import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import clsx from "clsx";
import { useState } from "react";
import type { Instance } from "@/api/client";
import { groupsQuery, instancesQuery } from "@/api/queries";
import { useActOnAll, useAdopt } from "@/app/actions";
import { useAlerts, useAttention } from "@/app/alerts";
import { GroupMenu } from "@/app/GroupMenu";
import { groupHref } from "@/app/groups";
import { actionsFor, byGroup } from "@/app/instances";
import { useRights } from "@/app/rights";
import { useTitle } from "@/app/title";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { CheckboxField, SearchField } from "@/components/Field";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import type { Section } from "@/components/Table";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { AdoptionNotice } from "./AdoptionNotice";
import { InstanceTable } from "./InstanceTable";
import { LoadFailure } from "./LoadFailure";
import { SectionTabs } from "./PageHeader";

const shows = ["all", "running", "stopped", "attention", "external"] as const;
type Show = (typeof shows)[number];

/** In the address, so that a view can be shared and the back button works. */
export type InstancesSearch = { show?: Show; q?: string; group?: string };

export function readInstancesSearch(search: Record<string, unknown>): InstancesSearch {
  const show = shows.find((s) => s === search.show && s !== "all");
  return {
    ...(show && { show }),
    ...(!!search.q && { q: String(search.q) }),
    ...(!!search.group && { group: String(search.group) }),
  };
}

export function InstancesPage() {
  const { t } = useI18n();
  const search = useSearch({ from: "/instances" });
  const navigate = useNavigate({ from: "/instances" });
  const list = useQuery(instancesQuery);
  const { data: groups } = useQuery(groupsQuery);
  const [grouped, setGrouped] = useState(true);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const actOnAll = useActOnAll();
  const adopt = useAdopt();
  const { denied } = useRights();
  useTitle(search.group ? t.instances.group(search.group) : t.instances.title);

  const { show = "all", q = "", group } = search;
  const change = (next: InstancesSearch, replace = false) =>
    navigate({ search: readInstancesSearch({ ...search, ...next }), replace });

  const items = (list.data?.items ?? []).filter((i) => !group || i.group === group);
  const words = q.trim().toLowerCase();
  const tests: Record<Show, (i: Instance) => boolean> = {
    all: () => true,
    running: (i) => i.state === "running",
    stopped: (i) => i.state === "stopped",
    attention: useAttention(),
    external: (i) => i.ownership !== "managed",
  };
  const visible = items
    .filter(tests[show])
    .filter((i) =>
      [i.name, i.image, i.group, i.project, i.description, ...(i.tags ?? [])]
        .join(" ")
        .toLowerCase()
        .includes(words),
    );
  // A number that is not known yet is left out: 0 would say that everything is gone.
  const { loaded } = useAlerts();
  const countOf = (s: Show) =>
    list.data && (s !== "attention" || loaded) ? items.filter(tests[s]).length : undefined;
  // A hidden or deleted instance is never acted upon.
  const selected = visible.filter((i) => chosen.has(i.name) && i.ownership === "managed");
  const concerned = (action: "start" | "stop" | "restart") =>
    selected.filter((i) => actionsFor(i).includes(action));

  const waiting = visible.filter(tests.attention);
  const rest = (list: readonly Instance[]) => list.filter((i) => !waiting.includes(i));
  // What needs attention comes first, with its cause. Then the groups, each under its line.
  const sections: Section<Instance>[] = [
    { key: "attention", rows: waiting },
    ...(grouped ? byGroup(visible) : [{ name: undefined, instances: visible }]).map(({ name, instances }) => {
      const rows = rest(instances);
      const known = name ? groups?.items.find((g) => g.name === name) : undefined;
      const above = instances.length - rows.length;
      return {
        key: `group ${name}`,
        title: name === undefined ? undefined : name || t.instances.external,
        note: !name
          ? t.instances.externalNote
          : above
            ? t.instances.countAbove(instances.length, above)
            : t.instances.count(rows.length),
        actions: name ? (
          known && <GroupMenu compact group={known} />
        ) : (
          <Button
            size="xs"
            variant="quiet"
            className="-mr-3"
            denied={denied("admin")}
            onClick={() => adopt([])}
          >
            {t.adoption.open}
          </Button>
        ),
        rows,
      };
    }),
  ].filter((s) => s.rows.length > 0);
  return (
    <>
      <div className="max-sm:hidden">
        <SectionTabs />
      </div>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <h1 className="heading m-0 mr-2 text-2xl">{t.instances.title}</h1>
        <SearchField
          className={clsx("flex-1 basis-40", !q && "max-sm:hidden")}
          label={t.instances.search}
          value={q}
          onValueChange={(next) => change({ q: next }, true)}
        />
        <SegmentedControl
          look="separate"
          size="sm"
          className="max-sm:w-screen"
          label={t.instances.filters}
          value={show}
          onValueChange={(next) => change({ show: next })}
          segments={shows.map((s) => ({
            value: s,
            label: t.instances[s],
            count: countOf(s),
          }))}
        />
        <CheckboxField
          className="px-1.5 max-sm:hidden"
          label={t.instances.grouped}
          checked={grouped}
          onCheckedChange={setGrouped}
        />
      </div>
      <AdoptionNotice />
      {list.isError && <LoadFailure error={list.error} retry={list.refetch} />}
      {!!list.data?.warnings?.length && (
        <Notice tone="warning" title={t.incomplete}>
          {list.data.warnings.join(" ")}
        </Notice>
      )}
      {group && (
        <div className="flex flex-wrap items-center gap-x-3 text-muted">
          <span>{t.instances.onlyGroup(group)}</span>
          <Link href={groupHref(group)} className="text-accent underline-offset-3 hover:underline">
            {t.groups.open}
          </Link>
          <Button size="sm" variant="quiet" onClick={() => change({ group: undefined })}>
            {t.instances.showAll}
          </Button>
        </div>
      )}
      <div role="status" className={selected.length ? undefined : "sr-only"}>
        {selected.length > 0 && (
          <div className="flex flex-wrap items-center gap-2.5 rounded-lg bg-accent-soft px-3.5 py-2.5">
            <span className="flex-1 basis-60 font-semibold">{t.instances.selected(selected.length)}</span>
            {(["start", "stop", "restart"] as const).map((action) => (
              <Button
                key={action}
                denied={
                  denied("operator") ??
                  (concerned(action).length
                    ? undefined
                    : action === "start"
                      ? t.instances.noneStopped
                      : t.instances.noneRunning)
                }
                onClick={() => actOnAll(concerned(action), action, () => setChosen(new Set()))}
              >
                {t.actions[action]}
              </Button>
            ))}
            <Button variant="quiet" onClick={() => setChosen(new Set())}>
              {t.cancel}
            </Button>
          </div>
        )}
      </div>
      {list.isPending ? (
        <Card>
          <Skeleton lines={6} />
        </Card>
      ) : visible.length === 0 ? (
        !list.isError && (
          <Card>
            {items.length ? (
              <EmptyState
                title={t.instances.noMatch}
                action={<Button onClick={() => change({ q: "", show: "all" })}>{t.instances.clear}</Button>}
              >
                {t.instances.noMatchHint}
              </EmptyState>
            ) : (
              <EmptyState title={t.instances.empty}>{t.instances.emptyHint}</EmptyState>
            )}
          </Card>
        )
      ) : (
        <Card flush>
          <InstanceTable label={t.instances.title} sections={sections} chosen={chosen} onChoose={setChosen} />
        </Card>
      )}
    </>
  );
}
