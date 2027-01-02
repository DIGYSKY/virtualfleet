import { CSPProvider } from "@base-ui/react/csp-provider";
import { type QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createRootRoute,
  createRoute,
  createRouter,
  type RouterHistory,
  RouterProvider,
  redirect,
} from "@tanstack/react-router";
import { ToastProvider } from "@/components/Toast";
import { ThemeProvider } from "@/lib/theme";
import { AccountPage } from "@/pages/AccountPage";
import { AccountsPage } from "@/pages/AccountsPage";
import { ActivityPage, readActivitySearch } from "@/pages/ActivityPage";
import { AlertsPage } from "@/pages/AlertsPage";
import { AppPage, readAppSearch } from "@/pages/AppPage";
import { ApprovalsPage } from "@/pages/ApprovalsPage";
import { BackupsPage, readBackupsSearch } from "@/pages/BackupsPage";
import { CatalogPage } from "@/pages/CatalogPage";
import { CrashPage } from "@/pages/CrashPage";
import { DomainsPage } from "@/pages/DomainsPage";
import { EntrypointPage } from "@/pages/EntrypointPage";
import { FirewallPage } from "@/pages/FirewallPage";
import { readProjectsSearch } from "@/pages/ForgesCard";
import { GroupsPage, readGroupsSearch } from "@/pages/GroupsPage";
import { InstancePage } from "@/pages/InstancePage";
import { InstancesPage, readInstancesSearch } from "@/pages/InstancesPage";
import { MorePage } from "@/pages/MorePage";
import { NetworksPage, readNetworksSearch } from "@/pages/NetworksPage";
import { NotFoundPage } from "@/pages/NotFoundPage";
import { NotificationsPage } from "@/pages/NotificationsPage";
import { ProjectPage } from "@/pages/ProjectPage";
import { ProjectsPage } from "@/pages/ProjectsPage";
import { ReportPage } from "@/pages/ReportPage";
import { RoutinePage } from "@/pages/RoutinePage";
import { RoutinesPage } from "@/pages/RoutinesPage";
import { ScriptsPage } from "@/pages/ScriptsPage";
import { SecretsPage } from "@/pages/SecretsPage";
import { SecurityPage } from "@/pages/SecurityPage";
import { SettingsPage } from "@/pages/SettingsPage";
import { SharingPage } from "@/pages/SharingPage";
import { readStorageSearch, StoragePage } from "@/pages/StoragePage";
import { SummaryPage } from "@/pages/SummaryPage";
import { TokensPage } from "@/pages/TokensPage";
import { readTrafficSearch, TrafficPage } from "@/pages/TrafficPage";
import { UpdatesPage } from "@/pages/UpdatesPage";
import { type View, views } from "./instances";
import { LocaleProvider } from "./locale";
import { Root } from "./Shell";
import { ReportLink } from "./sharing";

const root = createRootRoute({ component: Root, notFoundComponent: NotFoundPage });

const routes = [
  createRoute({ getParentRoute: () => root, path: "/", component: SummaryPage }),
  createRoute({
    getParentRoute: () => root,
    path: "/instances",
    component: InstancesPage,
    validateSearch: readInstancesSearch,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/instances/$name",
    component: InstancePage,
    validateSearch: (search): { type?: "vm" | "ctr"; view?: View } => ({
      ...((search.type === "vm" || search.type === "ctr") && { type: search.type }),
      ...(views.includes(search.view as View) && { view: search.view as View }),
    }),
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/groups",
    component: GroupsPage,
    validateSearch: readGroupsSearch,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/traffic",
    component: TrafficPage,
    validateSearch: readTrafficSearch,
    // Where the domains used to be.
    beforeLoad: ({ location }) => {
      if (new URLSearchParams(location.searchStr).get("view") === "domains")
        throw redirect({ to: "/domains", replace: true });
    },
  }),
  createRoute({ getParentRoute: () => root, path: "/domains", component: DomainsPage }),
  createRoute({
    getParentRoute: () => root,
    path: "/traffic/$name",
    component: EntrypointPage,
    validateSearch: (search): { view?: "configuration" | "visits" } =>
      search.view === "configuration" || search.view === "visits" ? { view: search.view } : {},
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/projects",
    component: ProjectsPage,
    validateSearch: readProjectsSearch,
  }),
  createRoute({ getParentRoute: () => root, path: "/catalog", component: CatalogPage }),
  createRoute({ getParentRoute: () => root, path: "/projects/$name", component: ProjectPage }),
  createRoute({
    getParentRoute: () => root,
    path: "/apps/$name",
    component: AppPage,
    validateSearch: readAppSearch,
  }),
  createRoute({ getParentRoute: () => root, path: "/routines", component: RoutinesPage }),
  createRoute({ getParentRoute: () => root, path: "/routines/$name", component: RoutinePage }),
  createRoute({ getParentRoute: () => root, path: "/alerts", component: AlertsPage }),
  createRoute({ getParentRoute: () => root, path: "/approvals", component: ApprovalsPage }),
  createRoute({ getParentRoute: () => root, path: "/security", component: SecurityPage }),
  createRoute({ getParentRoute: () => root, path: "/firewall", component: FirewallPage }),
  createRoute({ getParentRoute: () => root, path: "/settings", component: SettingsPage }),
  createRoute({ getParentRoute: () => root, path: "/settings/accounts", component: AccountsPage }),
  createRoute({ getParentRoute: () => root, path: "/settings/tokens", component: TokensPage }),
  createRoute({ getParentRoute: () => root, path: "/settings/notifications", component: NotificationsPage }),
  createRoute({ getParentRoute: () => root, path: "/settings/secrets", component: SecretsPage }),
  createRoute({ getParentRoute: () => root, path: "/settings/scripts", component: ScriptsPage }),
  createRoute({ getParentRoute: () => root, path: "/settings/updates", component: UpdatesPage }),
  createRoute({ getParentRoute: () => root, path: "/settings/sharing", component: SharingPage }),
  createRoute({ getParentRoute: () => root, path: "/report", component: ReportPage }),
  createRoute({ getParentRoute: () => root, path: "/account", component: AccountPage }),
  createRoute({ getParentRoute: () => root, path: "/more", component: MorePage }),
  createRoute({
    getParentRoute: () => root,
    path: "/activity",
    component: ActivityPage,
    validateSearch: readActivitySearch,
  }),
  // Shown by Root, with or without a session.
  createRoute({ getParentRoute: () => root, path: "/invitation" }),
  createRoute({
    getParentRoute: () => root,
    path: "/storage",
    component: StoragePage,
    validateSearch: readStorageSearch,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/backups",
    component: BackupsPage,
    validateSearch: readBackupsSearch,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/networks",
    component: NetworksPage,
    validateSearch: readNetworksSearch,
  }),
];

export const newRouter = (history?: RouterHistory) =>
  createRouter({
    routeTree: root.addChildren(routes),
    history,
    scrollRestoration: true,
    defaultErrorComponent: CrashPage,
  });

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof newRouter>;
  }
}

export function App({ router, client }: { router: ReturnType<typeof newRouter>; client: QueryClient }) {
  return (
    // The policy of the server refuses styles written in the page.
    <CSPProvider disableStyleElements>
      <LocaleProvider>
        <ThemeProvider>
          <QueryClientProvider client={client}>
            <ToastProvider internal={<ReportLink />}>
              <RouterProvider router={router} />
            </ToastProvider>
          </QueryClientProvider>
        </ThemeProvider>
      </LocaleProvider>
    </CSPProvider>
  );
}
