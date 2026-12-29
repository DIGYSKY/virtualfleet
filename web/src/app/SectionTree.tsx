import { useQuery } from "@tanstack/react-query";
import { useLocation } from "@tanstack/react-router";
import type { Instance } from "@/api/client";
import {
  domainsQuery,
  entrypointsQuery,
  groupsQuery,
  instancesQuery,
  networksQuery,
  poolsQuery,
  projectsQuery,
  routinesQuery,
} from "@/api/queries";
import { ResourceTree, type TreeBranch, type TreeItem } from "@/components/ResourceTree";
import { StateIcon } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { keep, kept } from "@/lib/kept";
import { useMenuActions } from "./actions";
import { useAlerts, useAttention } from "./alerts";
import { entrypointHref } from "./entrypoints";
import { byGroup, byName, childrenOf, instanceHref, instanceKey, shortName } from "./instances";
import { appHref, besideApps, projectHref } from "./projects";
import { useUpdateWaiting } from "./rights";
import { routineHref } from "./routines";
import { itemIcons, type Section } from "./sections";

const small = { "aria-hidden": true, size: 14 } as const;

/** What the open section holds: its pages, and what each of them lists. */
export function SectionTree({ section }: { section: Section }) {
  const { t } = useI18n();
  const items = useItems(section);
  // The logs and the measures belong to the same instance.
  const address = useLocation({ select: (l) => l.href.replace(/[?&](view|version)=\w+$/, "") });
  const pathname = useLocation({ select: (l) => l.pathname });
  const waiting = useUpdateWaiting() ? t.updates.waiting : undefined;

  const pages = section.pages.map(
    ({ href, label, icon: Icon }): TreeBranch => ({
      id: href,
      // The section already has the name of its first page.
      name: href === "/instances" ? t.nav.allInstances : label,
      href,
      icon: <Icon {...small} size={16} className="text-muted" />,
      waiting: href === "/settings/updates" ? waiting : undefined,
      ...items.under[href],
    }),
  );
  const branches = [...pages, ...items.after];
  // A list that is filtered in a way the tree does not show is still that list.
  const known = (list: readonly (TreeBranch | TreeItem)[]): boolean =>
    list.some((x) => x.href === address || known(("items" in x ? x.items : (x as TreeItem).children) ?? []));
  return (
    <ResourceTree
      key={section.id}
      label={t.tree.label(section.label)}
      branches={branches}
      current={known(branches) ? address : pathname}
      defaultFolded={kept("folded")?.split("\n").filter(Boolean)}
      onFold={(ids) => {
        // The other sections keep theirs.
        const mine = (id: string) => branches.some((b) => id === b.id || id.startsWith(`${b.id}/`));
        const others = (kept("folded") ?? "").split("\n").filter((id) => id && !mine(id));
        keep("folded", [...others, ...ids.filter(mine)].join("\n"));
      }}
    />
  );
}

type Items = {
  /** What a page lists, under it. */
  under: Record<string, Pick<TreeBranch, "items" | "count">>;
  /** What comes after the pages. */
  after: TreeBranch[];
};

/** A number that is not known yet is left out. */
function useItems({ id }: Section): Items {
  const { t } = useI18n();
  const menu = useMenuActions();
  const attention = useAttention();
  const alerts = useAlerts();
  const on = (...sections: Section["id"][]) => ({ enabled: sections.includes(id) });
  const { data: instances } = useQuery({ ...instancesQuery, ...on("instances", "apps") });
  const { data: groups } = useQuery({ ...groupsQuery, ...on("instances") });
  const { data: projects } = useQuery({ ...projectsQuery, ...on("apps") });
  const { data: entrypoints } = useQuery({ ...entrypointsQuery, ...on("network") });
  const { data: domains } = useQuery({ ...domainsQuery, ...on("network") });
  const { data: networks } = useQuery({ ...networksQuery, ...on("network") });
  const { data: pools } = useQuery({ ...poolsQuery, ...on("data") });
  const { data: routines } = useQuery({ ...routinesQuery, ...on("watch") });
  const Icon = itemIcons;

  /** An instance may be in two branches: `where` tells its lines apart. */
  const leaf = (i: Instance, where = ""): TreeItem => ({
    id: where + instanceKey(i),
    name: shortName(i),
    href: instanceHref(i),
    icon: <StateIcon state={i.state} health={i.health} />,
    kind: i.parent && t.type[i.type],
    actions: menu(i),
    children: childrenOf(i, instances?.items).map((c) => leaf(c, where)),
  });

  switch (id) {
    case "instances": {
      const all = instances?.items ?? [];
      const waiting = all.filter(attention);
      return {
        under: {
          "/instances": { count: instances && all.length },
          "/groups": { count: groups?.items.length },
        },
        after: [
          ...(waiting.length
            ? [
                {
                  id: "attention",
                  name: t.instances.attention,
                  href: "/instances?show=attention",
                  count: waiting.length,
                  items: waiting.map((i) => ({ ...leaf(i, "attention:"), name: i.name, children: [] })),
                },
              ]
            : []),
          ...byGroup(all).map(({ name, instances }) => ({
            id: `group:${name}`,
            name: name || t.instances.external,
            href: name ? `/instances?group=${encodeURIComponent(name)}` : "/instances?show=external",
            count: instances.length,
            items: instances.filter((i) => !byName(instances, i.parent)).map((i) => leaf(i)),
          })),
        ],
      };
    }
    case "apps":
      return {
        under: { "/projects": { count: projects?.items.length } },
        after: (projects?.items ?? []).map((p) => {
          const beside = besideApps(p, instances?.items);
          const items = [
            ...p.apps.map((a) => ({
              id: `app:${a.name}`,
              name: a.name,
              href: appHref(a.name),
              icon: a.state ? <StateIcon state={a.state} /> : <Icon.app {...small} />,
            })),
            ...beside.filter((i) => !byName(beside, i.parent)).map((i) => leaf(i, "project:")),
          ];
          return {
            id: `project:${p.name}`,
            name: p.name,
            href: projectHref(p.name),
            count: items.length,
            items,
          };
        }),
      };
    case "network":
      return {
        under: {
          "/traffic": {
            count: entrypoints?.items.length,
            items: entrypoints?.items.map((e) => ({
              id: `entrypoint:${e.name}`,
              name: e.name,
              href: entrypointHref(e.name),
              icon: <Icon.entrypoint {...small} />,
            })),
          },
          "/domains": { count: domains?.items.length },
          "/networks": {
            count: networks?.items.length,
            items: networks?.items.map((n) => ({
              id: `${n.engine}:${n.name}`,
              name: n.name,
              href: `/networks?q=${encodeURIComponent(n.name)}`,
              icon: <Icon.network {...small} />,
              kind: n.engine === "docker" ? "Docker" : "KVM",
            })),
          },
        },
        after: [],
      };
    case "data":
      return {
        under: {
          "/storage": {
            items: pools?.items.map(({ name }) => ({
              id: name,
              name,
              href: `/storage?q=${encodeURIComponent(name)}`,
              icon: <Icon.pool {...small} />,
            })),
          },
        },
        after: [],
      };
    case "watch":
      return {
        under: {
          "/alerts": { count: alerts.loaded ? alerts.fresh.length : undefined },
          "/routines": {
            count: routines?.items.length,
            items: routines?.items.map((r) => ({
              id: `routine:${r.name}`,
              name: r.name,
              href: routineHref(r.name),
              icon: <Icon.routine {...small} />,
            })),
          },
        },
        after: [],
      };
    default:
      return { under: {}, after: [] };
  }
}
