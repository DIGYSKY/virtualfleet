import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Outlet, useLocation, useRouter } from "@tanstack/react-router";
import clsx from "clsx";
import {
  Bell,
  ChevronLeft,
  CircleUserRound,
  Ellipsis,
  House,
  Languages,
  LogOut,
  type LucideIcon,
  PanelLeft,
  Server,
} from "lucide-react";
import { useEffect, useState } from "react";
import { api, ask } from "@/api/client";
import { accessQuery, nodeQuery, operationsQuery, sessionQuery } from "@/api/queries";
import { Button, IconButton } from "@/components/Button";
import { Logo } from "@/components/Logo";
import { Menu } from "@/components/Menu";
import { Notice, Skeleton } from "@/components/Notice";
import { Tag, ToneIcon } from "@/components/State";
import { TaskLog } from "@/components/TaskLog";
import { ThemeMenu } from "@/components/ThemeSwitch";
import { useI18n } from "@/i18n/i18n";
import { keep, kept } from "@/lib/kept";
import { Link, LinkContext } from "@/lib/link";
import { InvitationPage } from "@/pages/InvitationPage";
import { LoginPage } from "@/pages/LoginPage";
import { SetupPage } from "@/pages/SetupPage";
import { ActionsProvider, useErrorText } from "./actions";
import { useAlertCounts, useAlerts } from "./alerts";
import { CreateMenu, CreationsProvider } from "./Creations";
import { GlobalSearch } from "./GlobalSearch";
import { UpdateProgress } from "./InstallUpdate";
import { useLive } from "./live";
import { useLocale } from "./locale";
import { actorName, useRights, useUpdateWaiting } from "./rights";
import { RouterLink } from "./routerLink";
import { SectionTree } from "./SectionTree";
import { type Section, sectionAt, sectionsOf } from "./sections";
import { useSpotlight } from "./spot";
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
        <CreationsProvider>
          <Shell />
        </CreationsProvider>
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
  useSpotlight();
  const address = useLocation({ select: (l) => l.href });
  const pathname = useLocation({ select: (l) => l.pathname });
  const sections = sectionsOf(t);
  const section = sectionAt(sections, pathname);
  // The home page has nothing to list.
  const listed = section && section.id !== "home" ? section : undefined;
  // On small screens, the tree opens above the page and closes once a page is chosen.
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
      <Header tree={tree} onTree={listed && (() => setTreeAt(tree ? "" : address))} />
      <div className="flex min-h-0 flex-1">
        <Rail sections={sections} current={section?.id} pathname={pathname} />
        <div className="flex min-h-0 min-w-0 flex-1 flex-col xl:flex-row">
          {listed && (
            <div
              className={clsx(
                "relative flex-none overflow-y-auto border-line bg-surface p-2 max-xl:max-h-[60dvh] max-xl:border-b xl:block xl:w-60 xl:border-r",
                !tree && "hidden",
              )}
            >
              <SectionTree section={listed} />
            </div>
          )}
          {/* Each part that scrolls is "relative": a hidden text for screen readers, which is
              absolute, would otherwise make the whole document longer. */}
          <main
            id="content"
            tabIndex={-1}
            className="relative flex min-w-0 flex-1 flex-col gap-4 p-4 *:flex-none outline-none sm:px-6 lg:overflow-y-auto"
          >
            <UpdateProgress>
              {lost && (
                <Notice announce title={t.lost.title}>
                  {t.lost.body}
                </Notice>
              )}
            </UpdateProgress>
            <Outlet />
          </main>
        </div>
      </div>
      <Tasks />
      <BottomNav />
    </div>
  );
}

/** The sections of the node, on the side of every page. A phone has its bar at the bottom. */
function Rail({
  sections,
  current,
  pathname,
}: {
  sections: readonly Section[];
  current: Section["id"] | undefined;
  pathname: string;
}) {
  const { t } = useI18n();
  const waiting = useUpdateWaiting();
  const counts = useAlertCounts();
  return (
    <nav
      aria-label={t.nav.label}
      className="flex w-20 flex-none flex-col gap-0.5 border-line border-r bg-surface p-1.5 max-sm:hidden sm:max-lg:sticky sm:max-lg:top-0 sm:max-lg:max-h-dvh lg:relative lg:overflow-y-auto"
    >
      {sections.map(({ id, label, icon: Icon, pages }) => {
        const here = id === current;
        const href = pages[0]?.href ?? "/";
        return (
          <Link
            key={id}
            href={href}
            aria-current={here ? (href === pathname ? "page" : "true") : undefined}
            className={clsx(
              "relative flex min-h-13 flex-none flex-col items-center justify-center gap-0.5 rounded-md text-xs no-underline hover:bg-hover focus-visible:-outline-offset-3",
              here ? "bg-accent-soft! font-semibold text-accent" : "text-ink",
              id === "settings" && "lg:mt-auto",
            )}
          >
            <Icon aria-hidden size={20} />
            {label}
            {!!counts.get(id) && (
              <>
                <span
                  aria-hidden
                  className="absolute top-1 right-3 min-w-4.5 rounded-full bg-danger-action px-1 text-center font-semibold text-on-action text-xs"
                >
                  {counts.get(id)}
                </span>
                <span className="sr-only">({t.nav.alerts(counts.get(id) ?? 0)})</span>
              </>
            )}
            {id === "settings" && waiting && !counts.get(id) && (
              <>
                <span
                  aria-hidden
                  title={t.updates.waiting}
                  className="absolute top-1.5 right-5 size-2 rounded-full bg-accent"
                />
                <span className="sr-only">({t.updates.waiting})</span>
              </>
            )}
          </Link>
        );
      })}
    </nav>
  );
}

/** On a phone, the main pages stay under the thumb. */
function BottomNav() {
  const { t } = useI18n();
  const pathname = useLocation({ select: (l) => l.pathname });
  const alerts = useAlerts().fresh.length;
  const waiting = useUpdateWaiting();
  const own = pathname === "/" || pathname === "/alerts" || pathname.startsWith("/instances");
  const link = (label: string, href: string, Icon: LucideIcon, current: boolean, dot?: string) => (
    <Link
      href={href}
      aria-current={current ? (pathname === href ? "page" : "true") : undefined}
      className={clsx(
        "relative flex min-h-14 flex-col items-center justify-center gap-0.5 text-xs no-underline focus-visible:-outline-offset-3",
        current ? "font-semibold text-accent" : "text-ink",
      )}
    >
      <Icon aria-hidden size={21} />
      {label}
      {dot && (
        <>
          <span
            aria-hidden
            className="absolute top-2 right-[calc(50%-1.25rem)] size-2 rounded-full bg-accent"
          />
          <span className="sr-only">({dot})</span>
        </>
      )}
    </Link>
  );
  return (
    <nav
      aria-label={t.nav.main}
      className="sticky bottom-0 z-20 grid flex-none grid-cols-4 border-line border-t bg-surface pb-[env(safe-area-inset-bottom)] sm:hidden"
    >
      {link(t.nav.home, "/", House, pathname === "/")}
      {link(t.nav.instances, "/instances", Server, pathname.startsWith("/instances"))}
      {link(alerts ? t.nav.alertCount(alerts) : t.alerts.title, "/alerts", Bell, pathname === "/alerts")}
      {link(t.nav.more, "/more", Ellipsis, !own, waiting ? t.updates.waiting : undefined)}
    </nav>
  );
}

function Header({ tree, onTree }: { tree: boolean; onTree?: () => void }) {
  const { t } = useI18n();
  const { locale, choose } = useLocale();
  const client = useQueryClient();
  const alerts = useAlerts().fresh.length;
  const router = useRouter();
  const pathname = useLocation({ select: (l) => l.pathname });
  // What is open belongs to a page: on a phone, the way back takes the place of the name of the node.
  const above = sectionAt(sectionsOf(t), pathname)?.pages.find(
    (p) => pathname !== p.href && [p.href, p.under].some((from) => from && pathname.startsWith(`${from}/`)),
  );
  const { data: node } = useQuery(nodeQuery);
  const { session, role } = useRights();
  const other = locale === "fr" ? "en" : "fr";

  const logout = async () => {
    await ask(api.DELETE("/session")).catch(() => undefined);
    client.setQueryData(sessionQuery.queryKey, null);
  };
  return (
    <header className="flex h-14 flex-none items-center gap-2 border-line border-b bg-surface px-3 sm:gap-3 sm:px-4">
      {onTree && (
        <IconButton
          className="max-sm:hidden xl:hidden"
          label={tree ? t.nav.hideTree : t.nav.showTree}
          aria-expanded={tree}
          onClick={onTree}
        >
          <PanelLeft aria-hidden size={20} />
        </IconButton>
      )}
      {above && (
        <Link
          href={above.href}
          className="flex min-h-11 min-w-0 items-center gap-1 font-semibold text-accent no-underline sm:hidden"
        >
          <ChevronLeft aria-hidden size={20} className="flex-none" />
          <span className="truncate">{above.label}</span>
        </Link>
      )}
      <Link
        href="/"
        className={clsx(
          "flex min-w-0 items-center gap-3 rounded-sm text-ink no-underline max-sm:min-h-11",
          above && "max-sm:hidden",
        )}
      >
        <span className="max-sm:hidden">
          <Logo />
        </span>
        {node && (
          <span className="min-w-0 truncate border-line text-muted max-sm:heading max-sm:text-ink max-sm:text-lg sm:border-l sm:pl-3">
            {node.name}
          </span>
        )}
      </Link>
      <div className="ml-auto flex items-center gap-1 sm:gap-2">
        <GlobalSearch />
        {alerts > 0 && (
          <Link
            href="/alerts"
            className="flex min-h-10 items-center gap-2 rounded-md border border-field px-3 font-semibold text-danger no-underline hover:bg-hover max-sm:hidden"
          >
            <ToneIcon tone="danger" />
            {t.nav.alerts(alerts)}
          </Link>
        )}
        <CreateMenu />
        {/* On a phone, the theme and the account are on the page « More ». */}
        <div className="flex items-center gap-2 max-sm:hidden">
          <ThemeMenu />
          <Menu
            trigger={
              <Button
                variant="quiet"
                className="max-w-64 px-2.5! text-ink!"
                icon={<CircleUserRound aria-hidden size={20} className="flex-none" />}
              >
                <span className="max-xl:sr-only truncate">{session && actorName(session.actor, t)}</span>
                {role !== "admin" && (
                  <span className="max-xl:sr-only">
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
      </div>
    </header>
  );
}

function Tasks() {
  const { t, locale } = useI18n();
  const { data, isError } = useQuery(operationsQuery);
  // As it was left. On one line at first.
  const [open] = useState(() => kept("tasks") === "open");
  return (
    // On a phone, the last tasks are on the home page: the bar at the bottom takes this place.
    <div className="flex-none max-sm:hidden">
      <TaskLog
        defaultOpen={open}
        onOpenChange={(now) => keep("tasks", now ? "open" : "closed")}
        tasks={data?.items.map((o) => toTask(o, t, locale))}
        failed={isError}
      />
    </div>
  );
}
