import { type UseQueryOptions, useQueries, useQuery } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import {
  Archive,
  Bell,
  Bot,
  Box,
  Boxes,
  BrickWall,
  CalendarClock,
  Camera,
  ChartColumn,
  Database,
  DatabaseBackup,
  Disc3,
  FileCode,
  FileText,
  FolderGit2,
  GitPullRequest,
  Globe,
  HardDrive,
  KeyRound,
  Languages,
  Network,
  Plug,
  Plus,
  ScrollText,
  SlidersHorizontal,
  SquareTerminal,
  Store,
  SunMoon,
  UserRound,
  Vault,
  Waypoints,
} from "lucide-react";
import type { Instance, Role } from "@/api/client";
import {
  accountsQuery,
  alertsQuery,
  approvalsQuery,
  backupsQuery,
  bridgesQuery,
  catalogQuery,
  channelsQuery,
  databaseUsersQuery,
  destinationsQuery,
  dnsAccessesQuery,
  domainsQuery,
  entrypointsQuery,
  firewallQuery,
  forgesQuery,
  groupsQuery,
  instancesQuery,
  networksQuery,
  operationsQuery,
  poolsQuery,
  previewsQuery,
  projectsQuery,
  registriesQuery,
  routinesQuery,
  schedulesQuery,
  scriptsQuery,
  secretsQuery,
  snapshotsQuery,
  storedImagesQuery,
  subdomainsQuery,
  tokensQuery,
  volumesQuery,
} from "@/api/queries";
import type { PaletteItem } from "@/components/Palette";
import { StateIcon } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { formatMoment } from "@/lib/format";
import { useTheme } from "@/lib/theme";
import { settingNames } from "@/pages/InstanceConfiguration";
import { actionIcons, useAct, useBusy, useCreate, useDenied } from "./actions";
import { useAlertText } from "./alerts";
import { subjectOf } from "./backups";
import { hasUsers } from "./databaseUsers";
import { entrypointHref, listening } from "./entrypoints";
import { ruleText } from "./firewall";
import { actionsFor, instanceHref, instanceKey, viewHref } from "./instances";
import { useLocale } from "./locale";
import { openPorts } from "./networks";
import { appHref, projectHref } from "./projects";
import { useRights } from "./rights";
import { routineHref } from "./routines";
import { plain, type Searchable } from "./search";
import { secretKey } from "./secrets";
import { sectionsOf } from "./sections";
import { settingLabel } from "./settingText";
import { visitsHref } from "./visits";

export type Entry = Searchable &
  PaletteItem & {
    /** Offered before anything is typed. */
    first?: boolean;
    /** What depends on the text, or takes too long to write for what nobody sees. */
    finish?: (text: string) => Partial<PaletteItem>;
  };

const small = { "aria-hidden": true, size: 16 } as const;
const q = encodeURIComponent;
const engine = (name: string) => (name === "docker" ? "Docker" : "KVM");

type State = { isPending: boolean; isError: boolean };

/** A list, once it is there, for who may read it. What it became is added to `states`. */
function useList<D extends { items: readonly unknown[] }, K extends readonly unknown[]>(
  query: UseQueryOptions<D, Error, D, K>,
  { open, can, states }: { open: boolean; can: (role: Role) => boolean; states: State[] },
  need: Role = "viewer",
): D["items"] {
  const allowed = can(need);
  const { data, isPending, isError } = useQuery({ ...query, enabled: open && allowed });
  if (allowed) states.push({ isPending, isError });
  return (allowed && data?.items) || [];
}

/**
 * Everything that can be found. Nothing is asked of the server that the role does not
 * open, and nothing here comes from a secret, a script or a variable but its name.
 */
export function useEntries(open: boolean) {
  const { t, locale } = useI18n();
  const router = useRouter();
  const { can, session } = useRights();
  const act = useAct();
  const create = useCreate();
  const denied = useDenied();
  const alertText = useAlertText();
  const theme = useTheme();
  const { choose } = useLocale();
  const admin = can("admin");

  const states: State[] = [];
  const asked = { open, can, states };
  const instances = useList(instancesQuery, asked);
  const operations = useList(operationsQuery, asked);
  const projects = useList(projectsQuery, asked);
  const groups = useList(groupsQuery, asked);
  const entrypoints = useList(entrypointsQuery, asked);
  const networks = useList(networksQuery, asked);
  const bridges = useList(bridgesQuery, asked);
  const routines = useList(routinesQuery, asked);
  const volumes = useList(volumesQuery, asked);
  const pools = useList(poolsQuery, asked);
  const images = useList(storedImagesQuery, asked);
  const backups = useList(backupsQuery(), asked);
  const snapshots = useList(snapshotsQuery(), asked);
  const schedules = useList(schedulesQuery, asked);
  const destinations = useList(destinationsQuery, asked);
  const domains = useList(domainsQuery, asked);
  const subdomains = useList(subdomainsQuery, asked);
  const alerts = useList(alertsQuery, asked);
  const catalog = useList(catalogQuery, asked);
  const accounts = useList(accountsQuery, asked, "admin");
  const tokens = useList(tokensQuery, asked, "admin");
  const approvals = useList(approvalsQuery, asked, "admin");
  const channels = useList(channelsQuery, asked, "admin");
  const forges = useList(forgesQuery, asked, "admin");
  const registries = useList(registriesQuery, asked, "admin");
  const dnsAccesses = useList(dnsAccessesQuery, asked, "admin");
  const secrets = useList(secretsQuery, asked, "admin");
  const scripts = useList(scriptsQuery, asked, "admin");
  // Its rules come when they can: a node without its service is not a failure of the search.
  const firewall = useQuery({ ...firewallQuery, enabled: open && admin }).data;
  const busy = useBusy(operations);

  const apps = projects.flatMap((p) => p.apps);
  // Each database says who its users are. One that does not is not a failure of the search.
  const databases = apps.filter((a) => admin && hasUsers(a));
  const databaseUsers = useQueries({
    queries: databases.map((a) => ({
      ...databaseUsersQuery(a.name),
      enabled: open && a.state === "running",
      staleTime: 60_000,
    })),
  });
  const shown = apps.filter((a) => a.previews);
  const previews = useQueries({
    queries: shown.map((a) => ({ ...previewsQuery(a.name), enabled: open })),
  });
  states.push(...previews);

  const state = {
    loading: open && states.some((s) => s.isPending),
    failed: open && states.some((s) => s.isError),
  };
  if (!open) return { entries: [], ...state };

  /** `spot` is what to show once the page is there. */
  const go = (href: string, spot?: string) => ({
    leaves: true,
    onSelect: () => router.history.push(href, spot ? { spot } : {}),
  });

  const doing = (i: Instance): Entry[] => {
    const id = instanceKey(i);
    const words = [t.type[i.type]];
    const exists = i.state !== "absent" && i.state !== "creating";
    return [
      // Nobody deletes something from a search.
      ...actionsFor(i)
        .filter((action) => action !== "delete" && !denied(i, action) && !busy(i))
        .map((action) => ({
          kind: "actions" as const,
          id: `${action} ${id}`,
          label: `${t.actions[action]} ${i.name}`,
          words,
          note: t.type[i.type],
          icon: actionIcons[action],
          onSelect: () => act(i, action),
        })),
      ...(exists && (i.type === "ctr" || !i.parent)
        ? [
            {
              kind: "actions" as const,
              id: `logs ${id}`,
              label: t.logs.of(i.name),
              words,
              note: t.type[i.type],
              icon: <ScrollText {...small} />,
              ...go(viewHref(i, "logs")),
            },
          ]
        : []),
      ...(exists && i.ownership === "managed" && can("operator")
        ? [
            {
              kind: "actions" as const,
              id: `console ${id}`,
              label: t.search.console(i.name),
              words,
              note: t.type[i.type],
              icon: <SquareTerminal {...small} />,
              ...go(viewHref(i, "console")),
            },
          ]
        : []),
    ];
  };

  const labels = {
    vm: settingNames("vm").map((name) => settingLabel(name, t)),
    ctr: settingNames("ctr").map((name) => settingLabel(name, t)),
  };
  /** The settings of an instance are found by their names. Only an administrator may read them. */
  const configuration = (i: Instance): Entry[] =>
    admin && i.ownership === "managed" && i.state !== "absent" && i.state !== "creating"
      ? [
          {
            kind: "settings",
            id: `configuration ${instanceKey(i)}`,
            label: t.search.configuration(i.name),
            words: labels[i.type],
            icon: <SlidersHorizontal {...small} />,
            ...go(viewHref(i, "configuration")),
            finish: (text) => {
              const label = closest(labels[i.type], text);
              return label ? { note: label, ...go(viewHref(i, "configuration"), label) } : {};
            },
          },
        ]
      : [];

  const page = (label: string, href: string, need: Role = "viewer", first = true): Entry[] =>
    can(need) ? [{ kind: "pages", id: href, label, first, icon: <FileText {...small} />, ...go(href) }] : [];

  /** A setting of VirtualFleet, with the name that its page gives it. */
  const setting = (
    label: string,
    where: string,
    href: string,
    { need = "viewer", spot = label, words }: { need?: Role; spot?: string; words?: string[] } = {},
  ): Entry[] =>
    can(need)
      ? [
          {
            kind: "settings",
            id: `setting ${href} ${label}`,
            label,
            words: [where, ...(words ?? [])],
            note: where,
            icon: <SlidersHorizontal {...small} />,
            ...go(href, spot),
          },
        ]
      : [];

  /** An account, or what opens something else than VirtualFleet. */
  const access = (what: string, name: string, href: string, words: (string | undefined)[] = []): Entry => ({
    kind: "access",
    id: `access ${what} ${name}`,
    label: name,
    words: [what, ...words],
    note: what,
    icon: what === t.accounts.title ? <UserRound {...small} /> : <KeyRound {...small} />,
    ...go(href, name),
  });

  const images3 = "/storage?view=images";
  const entries: Entry[] = [
    ...instances.map((i) => ({
      kind: "instances" as const,
      id: `instance ${instanceKey(i)}`,
      label: i.name,
      words: [
        i.image,
        i.description,
        i.group,
        i.project,
        i.id,
        t.type[i.type],
        ...(i.addresses ?? []),
        ...(i.tags ?? []),
      ],
      note: [t.type[i.type], i.parent ?? i.group ?? t.instances.external].filter(Boolean).join(", "),
      icon: <StateIcon state={i.state} health={i.health} />,
      ...go(instanceHref(i)),
    })),
    ...projects.flatMap((p) => [
      {
        kind: "projects" as const,
        id: `project ${p.name}`,
        label: p.name,
        words: [p.description],
        icon: <FolderGit2 {...small} />,
        ...go(projectHref(p.name)),
      },
      ...p.apps.map((a) => ({
        kind: "apps" as const,
        id: `app ${a.name}`,
        label: a.name,
        words: [
          p.name,
          a.repository,
          a.branch,
          a.template,
          a.domain,
          a.live?.commit,
          ...(a.services ?? []).map((s) => s.name),
        ],
        note: p.name,
        icon: a.state ? <StateIcon state={a.state} /> : <Box {...small} />,
        ...go(appHref(a.name)),
      })),
    ]),
    ...previews.flatMap(({ data }, n) => {
      const app = shown[n]?.name ?? "";
      return (data?.items ?? []).map((r) => ({
        kind: "previews" as const,
        id: `preview ${app} ${r.key}`,
        label: r.title || r.branch || r.key,
        words: [app, r.app?.name, r.branch, r.author, r.address, r.commit, r.number ? `#${r.number}` : ""],
        note: r.number ? `${app} #${r.number}` : app,
        icon: <GitPullRequest {...small} />,
        ...(r.app ? go(appHref(r.app.name)) : go(`${appHref(app)}?view=previews`, r.key)),
      }));
    }),
    ...databases.flatMap((a, n) => {
      const href = `${appHref(a.name)}?view=users`;
      const found = databaseUsers[n]?.data;
      const label = t.databases.usersOf(a.name);
      return [
        {
          kind: "settings" as const,
          id: `database ${a.name}`,
          label,
          words: [t.databases.roles, a.project],
          note: a.project,
          icon: <Database {...small} />,
          ...go(href),
        },
        ...[...(found?.users ?? []), ...(found?.roles ?? [])].map((u) => ({
          kind: "access" as const,
          id: `database ${a.name} ${u.name}`,
          label: u.name,
          words: [label, u.kind === "role" ? t.databases.role : undefined],
          note: u.kind === "role" ? `${t.databases.role}, ${a.name}` : a.name,
          icon: <UserRound {...small} />,
          ...go(href, u.name),
        })),
      ];
    }),
    ...groups.map((g) => ({
      kind: "groups" as const,
      id: `group ${g.name}`,
      label: g.name,
      words: [g.description],
      icon: <Boxes {...small} />,
      ...go(`/instances?group=${q(g.name)}`),
    })),
    ...entrypoints.map((e) => ({
      kind: "entrypoints" as const,
      id: `entrypoint ${e.name}`,
      label: e.name,
      words: [e.host, e.address, String(e.port), e.target, ...(e.maintenance ? [t.maintenance.state] : [])],
      note: listening(e),
      icon: <Waypoints {...small} />,
      ...go(entrypointHref(e.name)),
    })),
    ...entrypoints
      .filter((e) => e.visits)
      .map((e) => ({
        kind: "entrypoints" as const,
        id: `visits ${e.name}`,
        label: t.search.visits(e.name),
        words: [
          ...[t.visits.title, t.visits.visitors, t.visits.pages, t.visits.countries, t.visits.providers],
          e.host,
        ],
        icon: <ChartColumn {...small} />,
        ...go(visitsHref(e.name)),
      })),
    ...domains.map((d) => ({
      kind: "domains" as const,
      id: `domain ${d.name}`,
      label: d.name,
      words: [d.access, ...d.addresses],
      icon: <Globe {...small} />,
      ...go("/domains", d.name),
    })),
    ...subdomains.map((d) => ({
      kind: "domains" as const,
      id: `subdomain ${d.host}`,
      label: d.host,
      words: [t.subdomains.title, ...d.entrypoints, ...(d.previews ?? []), ...d.records.map((r) => r.value)],
      note: t.search.subdomainOf(d.domain),
      icon: <Globe {...small} />,
      ...go("/domains", d.host),
    })),
    ...networks.map((n) => ({
      kind: "networks" as const,
      id: `network ${n.engine} ${n.name}`,
      label: n.name,
      words: [engine(n.engine), n.interface, n.project, n.group, ...(n.subnets ?? [])],
      note: [engine(n.engine), ...(n.subnets ?? [])].join(", "),
      icon: <Network {...small} />,
      ...go(`/networks?q=${q(n.name)}`),
    })),
    ...bridges.map((b) => ({
      kind: "networks" as const,
      id: `bridge ${b.name}`,
      label: b.name,
      words: [t.bridges.title, b.card, ...b.networks],
      note: t.bridges.title,
      icon: <Network {...small} />,
      ...go("/networks", b.name),
    })),
    ...openPorts(instances, entrypoints).map((p) => ({
      kind: "ports" as const,
      id: `port ${p.key}`,
      label: `${p.port}/${p.protocol}`,
      words: [p.address, ...p.targets, ...p.entrypoints],
      note: p.targets.join(", "),
      icon: <Plug {...small} />,
      ...go("/networks", p.key),
    })),
    ...volumes.map((v) => ({
      kind: "volumes" as const,
      id: `volume ${v.engine} ${v.pool ?? ""} ${v.name}`,
      label: v.name,
      words: [v.pool, engine(v.engine), t.storage.kind[v.kind], v.project, v.made_for, ...v.used_by],
      note: v.pool ?? engine(v.engine),
      icon: <HardDrive {...small} />,
      ...go(`/storage?q=${q(v.name)}`, `${v.engine}/${v.pool ?? ""}/${v.name}`),
    })),
    ...pools.map((p) => ({
      kind: "pools" as const,
      id: `pool ${p.name}`,
      label: p.name,
      words: [p.path],
      note: p.path,
      icon: <Database {...small} />,
      ...go("/storage?view=pools", p.name),
    })),
    ...images.map((i) => ({
      kind: "images" as const,
      id: `image ${i.type} ${i.id} ${i.version}`,
      label: i.title || i.name || t.images.unnamed,
      words: [i.name, i.version, t.images[i.type], ...i.used_by],
      note: t.images[i.type],
      icon: <Disc3 {...small} />,
      ...go(images3, `${i.type}/${i.id}/${i.version}`),
    })),
    ...backups.map((b) => ({
      kind: "backups" as const,
      id: `backup ${b.id}`,
      label: subjectOf(b, t),
      words: [b.id, b.schedule, b.destination, b.group],
      icon: <DatabaseBackup {...small} />,
      ...go(`/backups?q=${q(subjectOf(b, t))}`, b.id),
      finish: () => ({ note: `${formatMoment(b.created_at, locale)}, ${b.destination}` }),
    })),
    ...schedules.map((s) => ({
      kind: "backups" as const,
      id: `schedule ${s.name}`,
      label: s.name,
      words: [t.backups.view.schedules, s.destination, s.copy_to, ...s.groups, ...s.instances],
      note: t.backups.view.schedules,
      icon: <CalendarClock {...small} />,
      ...go("/backups?view=schedules", s.name),
    })),
    ...destinations.map((d) => ({
      kind: "backups" as const,
      id: `destination ${d.name}`,
      label: d.name,
      words: [t.backups.view.destinations, d.path],
      note: t.backups.view.destinations,
      icon: <Archive {...small} />,
      ...go("/backups?view=destinations", d.name),
    })),
    ...snapshots.map((s) => ({
      kind: "snapshots" as const,
      id: `snapshot ${s.instance} ${s.name}`,
      label: s.name,
      words: [s.instance],
      note: s.instance,
      icon: <Camera {...small} />,
      ...go(viewHref({ type: "vm", name: s.instance, ownership: "managed" }, "backups"), s.name),
    })),
    ...routines.map((r) => ({
      kind: "routines" as const,
      id: `routine ${r.name}`,
      label: r.name,
      words: [r.description, r.instance],
      note: r.description,
      icon: <CalendarClock {...small} />,
      ...go(routineHref(r.name)),
    })),
    ...alerts.map((a) => {
      const { title, text } = alertText(a);
      return {
        kind: "alerts" as const,
        id: `alert ${a.id}`,
        label: title,
        words: [text, a.instance, a.app, a.entrypoint],
        note: a.seen_at && t.alerts.seen,
        icon: <Bell {...small} />,
        ...go("/alerts", a.id),
      };
    }),

    ...((admin && firewall?.config.rules) || []).map((r, i) => ({
      kind: "networks" as const,
      id: `firewall ${i}`,
      label: ruleText(t, r),
      words: [r.comment, r.from, r.to, r.ports, r.app, t.firewall.title, t.firewall.direction[r.direction]],
      note: [t.firewall.title, t.firewall.direction[r.direction], r.from, r.comment]
        .filter(Boolean)
        .join(", "),
      icon: <BrickWall {...small} />,
      ...go("/firewall", String(i + 1)),
    })),

    ...approvals.map((a) => ({
      kind: "alerts" as const,
      id: `approval ${a.id}`,
      label: t.agents.request(t.activity.actions[a.action] ?? a.action, a.target ?? ""),
      words: [a.id, a.agent, a.action, t.agents.title, t.agents.status[a.status]],
      note: `${a.agent}, ${t.agents.status[a.status].toLocaleLowerCase(locale)}`,
      icon: <Bot {...small} />,
      ...go("/approvals", a.id),
    })),

    ...setting(t.settings.storage, t.settings.alerts, "/settings"),
    ...setting(t.settings.memory, t.settings.alerts, "/settings"),
    ...setting(t.settings.minutes, t.settings.alerts, "/settings"),
    ...setting(t.databases.setting, t.settings.alerts, "/settings"),
    ...setting(t.settings.stopped, t.settings.alerts, "/settings"),
    ...setting(t.settings.health, t.settings.alerts, "/settings"),
    ...setting(t.settings.drift, t.settings.alerts, "/settings"),
    ...setting(t.settings.operation, t.settings.alerts, "/settings"),
    ...setting(t.settings.certificate, t.settings.alerts, "/settings"),
    ...setting(t.settings.entrypoint, t.settings.alerts, "/settings"),
    ...setting(t.backups.alertSetting, t.settings.alerts, "/settings"),
    ...setting(t.settings.image, t.settings.alerts, "/settings"),
    ...setting(t.security.alertSetting, t.settings.alerts, "/settings"),
    ...setting(t.settings.keep, t.settings.measures, "/settings"),
    ...setting(t.settings.consoleIdle, t.console.title, "/settings"),
    ...setting(t.visits.keep, t.visits.title, "/settings"),
    ...setting(t.visits.room, t.visits.title, "/settings"),
    ...setting(t.visits.places, t.visits.title, "/settings"),
    ...setting(t.access.title, t.settings.title, "/settings", {
      words: [t.traffic.host, t.traffic.source, t.access.open],
    }),
    ...setting(t.heartbeat.title, t.channels.title, "/settings/notifications", {
      need: "admin",
      words: [t.heartbeat.url, t.heartbeat.every],
    }),
    ...setting(t.sharing.statisticsLabel, t.sharing.title, "/settings/sharing", {
      need: "admin",
      words: [t.sharing.statistics],
    }),
    ...setting(t.sharing.errorsLabel, t.sharing.title, "/settings/sharing", {
      need: "admin",
      words: [t.sharing.errors],
    }),
    ...setting(t.updates.automatic, t.updates.title, "/settings/updates"),
    ...setting(t.updates.installed, t.updates.title, "/settings/updates"),
    ...setting(t.updates.about, t.updates.title, "/settings/updates", {
      words: [t.updates.license, t.updates.links, t.updates.docs, t.updates.notes, t.updates.source],
    }),
    ...setting(t.buildCache.limit, t.buildCache.title, images3),
    ...setting(t.registries.title, t.storage.view.images, images3, { need: "admin" }),
    ...setting(t.backupKey.title, t.backups.title, "/backups?view=destinations", { need: "admin" }),
    ...setting(t.backupKey.stateTitle, t.backups.title, "/backups?view=destinations", { need: "admin" }),
    ...setting(t.forges.title, t.projects.title, "/projects", { need: "admin" }),
    ...setting(t.dns.title, t.domains.title, "/domains", { need: "admin" }),
    // A token has neither.
    ...(session?.actor.kind === "account"
      ? [
          ...setting(t.account.changePassword, t.account.title, "/account"),
          ...setting(t.account.totp, t.account.title, "/account"),
        ]
      : []),
    ...instances.flatMap(configuration),

    ...secrets.map((s) => ({
      kind: "secrets" as const,
      id: `secret ${secretKey(s)}`,
      label: s.name,
      words: [s.group, s.description, ...s.uses.flatMap((u) => [u.instance, u.app])],
      note: s.group,
      icon: <Vault {...small} />,
      ...go("/settings/secrets", secretKey(s)),
    })),
    ...scripts.map((s) => ({
      kind: "scripts" as const,
      id: `script ${s.name}`,
      label: s.name,
      words: [s.description],
      note: s.description,
      icon: <FileCode {...small} />,
      ...go("/settings/scripts", s.name),
    })),
    ...accounts.map((a) => access(t.accounts.title, a.name, "/settings/accounts", [t.roles[a.role]])),
    ...tokens.map((x) =>
      access(t.tokens.title, x.name, "/settings/tokens", [
        t.roles[x.role],
        x.agent ? t.tokens.agentTag : undefined,
      ]),
    ),
    ...channels.map((c) =>
      access(t.channels.title, c.name, "/settings/notifications", [t.channels.types[c.type]]),
    ),
    ...forges.map((f) =>
      access(t.forges.title, f.name, "/projects", [t.forges.kinds[f.type], f.url, f.account]),
    ),
    ...registries.map((r) => access(t.registries.title, r.host, images3, [r.username])),
    ...dnsAccesses.map((a) => access(t.dns.title, a.name, "/domains", [t.dns.kinds[a.type], ...a.domains])),

    ...catalog.map((a) => ({
      kind: "catalog" as const,
      id: `catalog ${a.name}`,
      label: a.title,
      words: [a.name, a.summary[locale], t.catalog.category[a.category]],
      note: t.catalog.category[a.category],
      icon: <Store {...small} />,
      ...go("/catalog", a.name),
    })),

    ...(admin
      ? (["vm", "ctr"] as const).map((type) => ({
          kind: "actions" as const,
          id: `create ${type}`,
          label: t.create[type],
          first: true,
          icon: <Plus {...small} />,
          onSelect: () => create(type),
        }))
      : []),
    ...instances.flatMap(doing),
    ...(["light", "dark", "system"] as const)
      .filter((value) => value !== theme.choice)
      .map((value) => ({
        kind: "actions" as const,
        id: `theme ${value}`,
        label: t.theme[value],
        icon: <SunMoon {...small} />,
        onSelect: () => theme.choose(value),
      })),
    ...(["fr", "en"] as const)
      .filter((value) => value !== locale)
      .map((value) => ({
        kind: "actions" as const,
        id: `language ${value}`,
        label: t.language[value],
        words: ["langue", "language"],
        icon: <Languages {...small} />,
        onSelect: () => choose(value),
      })),

    ...sectionsOf(t)
      .filter((s) => s.id !== "settings")
      .flatMap((s) => s.pages.flatMap((p) => page(p.label, p.href, p.need))),
    ...page(t.storage.view.images, images3, "viewer", false),
    ...page(t.storage.view.pools, "/storage?view=pools", "viewer", false),
    ...page(t.backups.view.schedules, "/backups?view=schedules", "viewer", false),
    ...page(t.backups.view.destinations, "/backups?view=destinations", "viewer", false),
    ...page(t.activity.audit, "/activity?view=audit", "admin", false),
    ...page(t.settings.title, "/settings"),
    ...page(t.channels.title, "/settings/notifications", "admin", false),
    ...page(t.accounts.title, "/settings/accounts", "admin", false),
    ...page(t.tokens.title, "/settings/tokens", "admin", false),
    ...page(t.secrets.title, "/settings/secrets", "admin", false),
    ...page(t.library.title, "/settings/scripts", "admin", false),
    ...page(t.sharing.title, "/settings/sharing", "admin", false),
    ...page(t.updates.title, "/settings/updates", "viewer", false),
    ...page(t.report.title, "/report", "admin", false),
    ...page(t.account.title, "/account", "viewer", false),
  ];
  return { entries, ...state };
}

/** The name that has the most of the words that were typed, and little else. */
function closest(labels: readonly string[], text: string) {
  const words = plain(text).split(/\s+/).filter(Boolean);
  let best: { label: string; count: number } | undefined;
  for (const label of labels) {
    const count = words.filter((word) => plain(label).includes(word)).length;
    if (!count || (best && count < best.count)) continue;
    if (!best || count > best.count || label.length < best.label.length) best = { label, count };
  }
  return best?.label;
}
