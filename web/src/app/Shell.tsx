import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Outlet, useLocation, useRouter } from "@tanstack/react-router";
import clsx from "clsx";
import {
  Box,
  CircleUserRound,
  Database,
  GitBranch,
  Languages,
  LogOut,
  Network,
  PanelLeft,
  Plus,
  Server,
  Waypoints,
} from "lucide-react";
import { useEffect, useState } from "react";
import { api, ask, type Instance } from "@/api/client";
import {
  accessQuery,
  entrypointsQuery,
  instancesQuery,
  networksQuery,
  nodeQuery,
  operationsQuery,
  poolsQuery,
  projectsQuery,
  sessionQuery,
} from "@/api/queries";
import { Button, IconButton } from "@/components/Button";
import { Logo } from "@/components/Logo";
import { Menu } from "@/components/Menu";
import { Notice, Skeleton } from "@/components/Notice";
import { ResourceTree, type TreeItem } from "@/components/ResourceTree";
import { StateIcon, Tag } from "@/components/State";
import { TaskLog } from "@/components/TaskLog";
import { ThemeSwitch } from "@/components/ThemeSwitch";
import { useI18n } from "@/i18n/i18n";
import { keep, kept } from "@/lib/kept";
import { Link, LinkContext } from "@/lib/link";
import { InvitationPage } from "@/pages/InvitationPage";
import { LoginPage } from "@/pages/LoginPage";
import { SetupPage } from "@/pages/SetupPage";
import { ActionsProvider, useCreate, useErrorText, useMenuActions } from "./actions";
import { useAlerts } from "./alerts";
import { entrypointHref } from "./entrypoints";
import { GlobalSearch } from "./GlobalSearch";
import { byGroup, byName, childrenOf, instanceHref, instanceKey, shortName } from "./instances";
import { useLive } from "./live";
import { useLocale } from "./locale";
import { appHref, besideApps, projectHref } from "./projects";
import { actorName, useRights, useUpdateWaiting } from "./rights";
import { RouterLink } from "./routerLink";
import { toTask } from "./tasks";

/** The login replaces every screen, whose address stays: it opens right after. */
export function Root() {
  const { t } = useI18n();
  const session = useQuery(sessionQuery);
  const errorText = useErrorText();
  const router = useRouter();
  const invited = useLocation({ select: (l) => l.pathname === "/invitation" });
  // The first visit goes on after the account is created, and so after the session opens.
  const [installing, setInstalling] = useState(false);

  if (invited) return <InvitationPage />;
  if (session.data === undefined) {
    return (
      <main className="mx-auto max-w-xl p-8">
        {session.isError ? (
          <Notice
            tone="danger"
            announce
            title={t.loadFailed}
            actions={<Button onClick={() => session.refetch()}>{t.retry}</Button>}
          >
            {errorText(session.error)}
          </Notice>
        ) : (
          <Skeleton />
        )}
      </main>
    );
  }
  if (!session.data || installing) return <Welcome onInstalling={setInstalling} />;
  return (
    <LinkContext value={RouterLink}>
      <ActionsProvider
        onDeleted={(name) => {
          const open = router.state.location.pathname === `/instances/${encodeURIComponent(name)}`;
          if (open) router.history.push("/instances");
        }}
      >
        <Shell />
      </ActionsProvider>
    </LinkContext>
  );
}

/** Without a session: the login, or the first account if there is none. */
function Welcome({ onInstalling }: { onInstalling: (installing: boolean) => void }) {
  const client = useQueryClient();
  const access = useQuery(accessQuery);
  const [token, setToken] = useState(false);
  // The first visit goes on once its account exists, but not once someone else's does.
  const [created, setCreated] = useState(false);
  // What the last session has read is not for the next one, however it ended.
  useEffect(() => {
    const kept: unknown[] = [sessionQuery.queryKey[0], accessQuery.queryKey[0]];
    client.removeQueries({ predicate: (q) => !kept.includes(q.queryKey[0]) });
  }, [client]);
  if (access.isPending) {
    return (
      <main className="mx-auto max-w-xl p-8">
        <Skeleton />
      </main>
    );
  }
  if ((access.data?.setup || created) && !token) {
    return (
      <SetupPage
        onCreated={() => {
          setCreated(true);
          onInstalling(true);
        }}
        onToken={() => setToken(true)}
        onDone={() => onInstalling(false)}
      />
    );
  }
  return token ? <LoginPage first="token" onBack={() => setToken(false)} /> : <LoginPage />;
}

function Shell() {
  const { t } = useI18n();
  const { lost } = useLive();
  // On small screens, the tree opens above the page and closes once a page is chosen.
  const address = useLocation({ select: (l) => l.href });
  const [treeAt, setTreeAt] = useState("");
  const tree = treeAt === address;
  return (
    <div className="flex min-h-dvh flex-col lg:h-dvh">
      <a
        href="#content"
        className="sr-only rounded-md bg-surface px-4 py-2 text-accent focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50"
      >
        {t.skip}
      </a>
      <Header tree={tree} onTree={() => setTreeAt(tree ? "" : address)} />
      <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
        <div
          className={clsx(
            "flex-none overflow-y-auto border-line bg-surface p-2 pt-3 max-lg:border-b lg:block lg:w-68 lg:border-r",
            !tree && "hidden",
          )}
        >
          <Tree />
        </div>
        <main
          id="content"
          tabIndex={-1}
          className="flex min-w-0 flex-1 flex-col gap-4.5 p-4 *:flex-none outline-none sm:p-7 sm:pt-5 lg:overflow-y-auto"
        >
          {lost && (
            <Notice announce title={t.lost.title}>
              {t.lost.body}
            </Notice>
          )}
          <Outlet />
        </main>
      </div>
      <Tasks />
      <BottomNav />
    </div>
  );
}

/** On a phone, the main pages stay under the thumb. */
function BottomNav() {
  const { t } = useI18n();
  const router = useRouter();
  const pathname = useLocation({ select: (l) => l.pathname });
  const alerts = useAlerts().fresh.length;
  const waiting = useUpdateWaiting();
  const more = [
    "/groups",
    "/projects",
    "/catalog",
    "/apps",
    "/traffic",
    "/domains",
    "/storage",
    "/backups",
    "/routines",
    "/networks",
    "/activity",
    "/settings",
    "/account",
  ];
  const look = (current: boolean) =>
    clsx(
      "flex min-h-13 w-full items-center justify-center text-ink text-sm no-underline focus-visible:-outline-offset-3",
      current && "font-semibold shadow-[inset_0_3px_0_var(--accent)]",
    );
  const link = (label: string, href: string, current = pathname === href) => (
    <Link href={href} aria-current={current ? "page" : undefined} className={look(current)}>
      {label}
    </Link>
  );
  const go = (label: string, href: string) => ({ label, onSelect: () => router.history.push(href) });
  return (
    <nav
      aria-label={t.nav.main}
      className="sticky bottom-0 z-20 grid flex-none grid-cols-4 border-line border-t bg-surface pb-[env(safe-area-inset-bottom)] sm:hidden"
    >
      {link(t.nav.home, "/")}
      {link(t.nav.instances, "/instances", pathname.startsWith("/instances"))}
      {link(alerts ? t.nav.alertCount(alerts) : t.alerts.title, "/alerts")}
      <Menu
        trigger={
          <button type="button" className={look(more.some((page) => pathname.startsWith(page)))}>
            {t.nav.more}
          </button>
        }
        actions={[
          go(t.groups.title, "/groups"),
          go(t.projects.title, "/projects"),
          go(t.catalog.title, "/catalog"),
          go(t.traffic.tab, "/traffic"),
          go(t.domains.title, "/domains"),
          go(t.nav.storage, "/storage"),
          go(t.backups.title, "/backups"),
          go(t.routines.title, "/routines"),
          go(t.nav.networks, "/networks"),
          go(t.activity.tab, "/activity"),
          waiting ? go(t.updates.menu, "/settings/updates") : go(t.settings.title, "/settings"),
        ]}
      />
    </nav>
  );
}

function Header({ tree, onTree }: { tree: boolean; onTree: () => void }) {
  const { t } = useI18n();
  const { locale, choose } = useLocale();
  const client = useQueryClient();
  const alerts = useAlerts().fresh.length;
  const router = useRouter();
  const { session, role } = useRights();
  const other = locale === "fr" ? "en" : "fr";

  const logout = async () => {
    await ask(api.DELETE("/session")).catch(() => undefined);
    client.setQueryData(sessionQuery.queryKey, null);
  };
  return (
    <header className="flex flex-none flex-wrap items-center gap-x-3 gap-y-2 border-line border-b bg-surface px-4 py-2">
      <IconButton
        className="lg:hidden"
        label={tree ? t.nav.hideTree : t.nav.showTree}
        aria-expanded={tree}
        onClick={onTree}
      >
        <PanelLeft aria-hidden size={20} />
      </IconButton>
      <Link href="/" className="rounded-sm text-ink no-underline">
        <Logo />
      </Link>
      {/* On a phone, it stays beside the name, and the rest goes below. */}
      <div className="ml-auto">
        <GlobalSearch />
      </div>
      <div className="flex flex-wrap items-center gap-2 max-sm:ml-auto">
        {alerts > 0 && (
          <Link
            href="/alerts"
            className="max-sm:hidden flex min-h-10 items-center rounded-md px-2.5 font-semibold text-danger no-underline hover:bg-hover"
          >
            {t.nav.alerts(alerts)}
          </Link>
        )}
        <Create />
        <ThemeSwitch />
        <Menu
          trigger={
            <Button
              variant="quiet"
              className="max-w-64 px-2.5! text-ink!"
              icon={<CircleUserRound aria-hidden size={20} className="flex-none" />}
            >
              <span className="max-sm:sr-only truncate">{session && actorName(session.actor, t)}</span>
              {role !== "admin" && (
                <span className="max-sm:sr-only">
                  <Tag>{t.roles[role]}</Tag>
                </span>
              )}
            </Button>
          }
          actions={[
            {
              label: t.account.title,
              icon: <CircleUserRound aria-hidden size={16} />,
              onSelect: () => router.history.push("/account"),
            },
            {
              label: t.language[other],
              icon: <Languages aria-hidden size={16} />,
              onSelect: () => choose(other),
            },
            { label: t.login.logout, icon: <LogOut aria-hidden size={16} />, onSelect: logout },
          ]}
        />
      </div>
    </header>
  );
}

function Create() {
  const { t } = useI18n();
  const denied = useRights().denied("admin");
  const start = useCreate();
  return (
    <>
      <Button variant="primary" denied={denied} className="max-xl:hidden" onClick={() => start("vm")}>
        {t.create.vm}
      </Button>
      <Button variant="primary" denied={denied} className="max-xl:hidden" onClick={() => start("ctr")}>
        {t.create.ctr}
      </Button>
      <Menu
        trigger={
          <Button variant="primary" className="xl:hidden" icon={<Plus aria-hidden size={16} />}>
            {t.create.open}
          </Button>
        }
        actions={[
          { label: t.create.vm, denied, onSelect: () => start("vm") },
          { label: t.create.ctr, denied, onSelect: () => start("ctr") },
        ]}
      />
    </>
  );
}

function Tree() {
  const { t } = useI18n();
  const { data: node } = useQuery(nodeQuery);
  const { data } = useQuery(instancesQuery);
  const { data: pools } = useQuery(poolsQuery);
  const { data: networks } = useQuery(networksQuery);
  const menu = useMenuActions();
  // The logs and the measures belong to the same instance.
  const current = useLocation({ select: (l) => l.href.replace(/[?&](view|version)=\w+$/, "") });

  /** An instance may be in two branches: `where` tells its lines apart. */
  const leaf = (i: Instance, where = ""): TreeItem => ({
    id: where + instanceKey(i),
    name: shortName(i),
    href: instanceHref(i),
    icon: <StateIcon state={i.state} />,
    kind: i.parent && t.type[i.type],
    actions: menu(i),
    children: childrenOf(i, data?.items).map((c) => leaf(c, where)),
  });
  const groups = byGroup(data?.items ?? []).map(({ name, instances }) => ({
    id: `group:${name}`,
    name: name || t.instances.external,
    href: name ? `/instances?group=${encodeURIComponent(name)}` : "/instances?show=external",
    count: instances.length,
    items: instances.filter((i) => !byName(instances, i.parent)).map((i) => leaf(i)),
  }));
  const { data: entrypoints } = useQuery(entrypointsQuery);
  const { data: projects } = useQuery(projectsQuery);
  const resources = [
    {
      id: "projects",
      name: t.projects.title,
      href: "/projects",
      items: (projects?.items ?? []).map((p) => {
        const beside = besideApps(p, data?.items);
        return {
          id: `project:${p.name}`,
          name: p.name,
          href: projectHref(p.name),
          icon: <GitBranch aria-hidden size={14} />,
          children: [
            ...p.apps.map((a) => ({
              id: `app:${a.name}`,
              name: a.name,
              href: appHref(a.name),
              icon: a.state ? <StateIcon state={a.state} /> : <Box aria-hidden size={14} />,
            })),
            ...beside.filter((i) => !byName(beside, i.parent)).map((i) => leaf(i, "project:")),
          ],
        };
      }),
    },
    {
      id: "traffic",
      name: t.traffic.title,
      href: "/traffic",
      items: (entrypoints?.items ?? []).map((e) => ({
        id: `entrypoint:${e.name}`,
        name: e.name,
        href: entrypointHref(e.name),
        icon: <Waypoints aria-hidden size={14} />,
      })),
    },
    {
      id: "storage",
      name: t.nav.storage,
      href: "/storage",
      items: (pools?.items ?? []).map(({ name }) => ({
        id: name,
        name,
        href: `/storage?q=${encodeURIComponent(name)}`,
        icon: <Database aria-hidden size={14} />,
      })),
    },
    {
      id: "networks",
      name: t.nav.networks,
      href: "/networks",
      items: (networks?.items ?? []).map((n) => ({
        id: `${n.engine}/${n.name}`,
        name: n.name,
        href: `/networks?q=${encodeURIComponent(n.name)}`,
        icon: <Network aria-hidden size={14} />,
        kind: n.engine === "docker" ? "Docker" : "KVM",
      })),
    },
  ].filter((b) => b.items.length);
  return (
    <ResourceTree
      root={{ name: node?.name ?? t.nav.node, href: "/", icon: <Server aria-hidden size={14} /> }}
      branches={[...groups, ...resources]}
      current={current}
      defaultFolded={kept("folded")?.split("\n").filter(Boolean)}
      onFold={(ids) => keep("folded", ids.join("\n"))}
    />
  );
}

function Tasks() {
  const { t, locale } = useI18n();
  const { data } = useQuery(operationsQuery);
  // Open at first where there is room, then as it was left.
  const [open] = useState(() => {
    const was = kept("tasks");
    return was ? was === "open" : matchMedia("(min-width: 64rem) and (min-height: 40rem)").matches;
  });
  return (
    <div className="flex-none">
      <TaskLog
        defaultOpen={open}
        onOpenChange={(now) => keep("tasks", now ? "open" : "closed")}
        tasks={(data?.items ?? []).map((o) => toTask(o, t, locale))}
      />
    </div>
  );
}
