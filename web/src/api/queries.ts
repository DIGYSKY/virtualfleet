import {
  infiniteQueryOptions,
  keepPreviousData,
  QueryCache,
  QueryClient,
  queryOptions,
} from "@tanstack/react-query";
import { addressesOf } from "@/app/instances";
import {
  type Actor,
  ApiError,
  type AuditResult,
  api,
  ask,
  type EntrypointChange,
  type InstanceType,
  type Period,
  type Schemas,
  type Session,
  type Updates,
  type VisitSpan,
} from "./client";

const isUnauthorized = (error: unknown) => error instanceof ApiError && error.code === "unauthorized";

/** Who this browser is for the server, or null without a session. */
export const sessionQuery = queryOptions({
  queryKey: ["session"],
  queryFn: async (): Promise<Session | null> => {
    try {
      return await ask(api.GET("/session"));
    } catch (error) {
      if (isUnauthorized(error)) return null;
      throw error;
    }
  },
});

/** What can be known before logging in. */
export const accessQuery = queryOptions({
  queryKey: ["access"],
  queryFn: () => ask(api.GET("/access")),
  staleTime: 0,
});

export const accountsQuery = queryOptions({
  queryKey: ["accounts"],
  queryFn: () => ask(api.GET("/accounts")),
  refetchOnMount: "always",
});

export const tokensQuery = queryOptions({
  queryKey: ["tokens"],
  queryFn: () => ask(api.GET("/tokens")),
  refetchOnMount: "always",
});

/** What the AI agents ask for. Only for administrators. */
export const approvalsQuery = queryOptions({
  queryKey: ["approvals"],
  queryFn: () => ask(api.GET("/approvals")),
  refetchOnMount: "always",
});

export type AuditFilter = { q: string; actions: string[]; actor?: Actor; result?: AuditResult };

export const auditQuery = ({ q, actions, actor, result }: AuditFilter) =>
  infiniteQueryOptions({
    queryKey: ["audit", q, actions, actor, result],
    queryFn: ({ pageParam }) =>
      ask(
        api.GET("/audit", {
          params: {
            query: {
              q: q || undefined,
              action: actions.length ? actions : undefined,
              actor: actor?.name || undefined,
              actor_kind: actor?.kind,
              result,
              before: pageParam || undefined,
              limit: 50,
            },
          },
        }),
      ),
    initialPageParam: 0,
    getNextPageParam: (last) => last.next || undefined,
    placeholderData: keepPreviousData,
    refetchOnMount: "always",
  });

export const nodeQuery = queryOptions({ queryKey: ["node"], queryFn: () => ask(api.GET("/node")) });

export const instancesQuery = queryOptions({
  queryKey: ["instances"],
  queryFn: () => ask(api.GET("/instances")),
});

export const instanceQuery = (name: string, type?: InstanceType) =>
  queryOptions({
    queryKey: ["instances", name, type ?? ""],
    queryFn: () => ask(api.GET("/instances/{name}", { params: { path: { name }, query: { type } } })),
    // No event says that a VM got its address, some time after its start.
    refetchInterval: ({ state: { data: i } }) =>
      i?.type === "vm" && i.state === "running" && !addressesOf(i).length && 5000,
  });

/** What a deletion would do. */
export const deletionQuery = (name: string, type: InstanceType) =>
  queryOptions({
    queryKey: ["instances", name, type, "deletion"],
    queryFn: async () =>
      (await ask<unknown>(
        api.DELETE("/instances/{name}", { params: { path: { name }, query: { type, dry_run: true } } }),
      )) as Schemas["Plan"],
    gcTime: 0,
    retry: false,
  });

export const operationsQuery = queryOptions({
  queryKey: ["operations"],
  queryFn: () => ask(api.GET("/operations", { params: { query: { limit: 50 } } })),
});

/** Further back than what every page shows at its bottom. */
export const pastOperationsQuery = queryOptions({
  queryKey: ["operations", "past"],
  queryFn: () => ask(api.GET("/operations", { params: { query: { limit: 200 } } })),
});

export const imagesQuery = (type: InstanceType, q: string) =>
  queryOptions({
    queryKey: ["images", type, q],
    queryFn: () => ask(api.GET("/images", { params: { query: { type, q } } })),
  });

/** Without their values. Only for administrators. */
export const secretsQuery = queryOptions({
  queryKey: ["secrets"],
  queryFn: () => ask(api.GET("/secrets")),
  refetchOnMount: "always",
});

export const groupsQuery = queryOptions({ queryKey: ["groups"], queryFn: () => ask(api.GET("/groups")) });

export const networksQuery = queryOptions({
  queryKey: ["networks"],
  queryFn: () => ask(api.GET("/networks")),
});

/** The bridges of the node. While its network changes, no event may come, and an answer may be lost. */
export const bridgesQuery = queryOptions({
  queryKey: ["bridges"],
  queryFn: ({ signal }) =>
    ask(api.GET("/bridges", { signal: AbortSignal.any([signal, AbortSignal.timeout(4000)]) })),
  refetchInterval: ({ state }) =>
    ["applying", "waiting", "undoing"].includes(state.data?.trial?.phase ?? "") ? 1000 : false,
});

export const adoptionsQuery = queryOptions({
  queryKey: ["adoptions"],
  queryFn: () => ask(api.GET("/adoptions")),
});

export const adoptionQuery = (id: string) =>
  queryOptions({
    queryKey: ["adoptions", id],
    queryFn: () => ask(api.GET("/adoptions/{id}", { params: { path: { id } } })),
  });

export const adoptionPlanQuery = (body: Schemas["AdoptionCreate"]) =>
  queryOptions({
    queryKey: ["adoption-plan", body],
    queryFn: () => ask(api.POST("/adoptions/check", { body })),
    enabled: body.instances.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 0,
    retry: false,
  });

export const volumesQuery = queryOptions({ queryKey: ["volumes"], queryFn: () => ask(api.GET("/volumes")) });

export const poolsQuery = queryOptions({ queryKey: ["pools"], queryFn: () => ask(api.GET("/pools")) });

/** The backups, newest first. One that runs says how far it is, and no event does. */
export const backupsQuery = (instance = "") =>
  queryOptions({
    queryKey: ["backups", "list", instance],
    queryFn: () => ask(api.GET("/backups", { params: { query: { ...(instance && { instance }) } } })),
    refetchInterval: ({ state }) =>
      state.data?.items.some((b) => b.status === "waiting" || b.status === "running") ? 3000 : false,
  });

/** The snapshots of a VM, or of all of them, newest first. */
export const snapshotsQuery = (instance?: string) =>
  queryOptions({
    queryKey: ["snapshots", instance ?? ""],
    queryFn: () => ask(api.GET("/snapshots", { params: { query: { instance } } })),
  });

/** What going back to a snapshot would do. */
export const revertPlanQuery = (instance: string, snapshot: string, safety: boolean) =>
  queryOptions({
    queryKey: ["snapshots", instance, "revert", snapshot, safety],
    queryFn: async () => {
      const plan = await ask(
        api.POST("/instances/{name}/snapshots/{snapshot}/revert", {
          params: { path: { name: instance, snapshot }, query: { dry_run: true } },
          body: { safety },
        }),
      );
      if (!("actions" in plan)) throw new ApiError("internal");
      return plan;
    },
    placeholderData: keepPreviousData,
    staleTime: 10_000,
    retry: false,
  });

export const destinationsQuery = queryOptions({
  queryKey: ["backups", "destinations"],
  queryFn: () => ask(api.GET("/backup-destinations")),
  // The room left changes, and a NAS goes away, without a word.
  refetchOnMount: "always",
});

export const schedulesQuery = queryOptions({
  queryKey: ["backups", "schedules"],
  queryFn: () => ask(api.GET("/backup-schedules")),
});

/** A directory of a backup. An old one is read to its end first, once someone has asked. */
export const backupFilesQuery = (id: string, path: string) =>
  queryOptions({
    queryKey: ["backups", "files", id, path],
    queryFn: () => ask(api.GET("/backups/{id}/files", { params: { path: { id }, query: { path } } })),
    staleTime: 60_000,
    retry: false,
    refetchInterval: (query) => (query.state.data?.state === "reading" ? 1500 : false),
  });

/** What a restore would do. Without a name, the data go back to where they come from. */
export const restorePlanQuery = (id: string, body: Schemas["BackupRestore"]) =>
  queryOptions({
    queryKey: ["backups", "restore", id, body],
    queryFn: async () => {
      const plan = await ask(
        api.POST("/backups/{id}/restore", { params: { path: { id }, query: { dry_run: true } }, body }),
      );
      if (!("actions" in plan)) throw new ApiError("internal");
      return plan;
    },
    placeholderData: keepPreviousData,
    staleTime: 10_000,
    retry: false,
  });

/** The images that the node keeps. */
export const storedImagesQuery = queryOptions({
  queryKey: ["stored-images"],
  queryFn: () => ask(api.GET("/stored-images")),
});

/** What the builds left on the node, and in the VMs of the projects. */
export const buildCacheQuery = queryOptions({
  queryKey: ["build-cache"],
  queryFn: () => ask(api.GET("/build-cache")),
});

/** The accounts of the registries of images, for the administrators only. */
export const registriesQuery = queryOptions({
  queryKey: ["registries"],
  queryFn: () => ask(api.GET("/registries")),
});

/** The scripts that a new VM can run, for the administrators only. */
export const scriptsQuery = queryOptions({
  queryKey: ["scripts"],
  queryFn: () => ask(api.GET("/scripts")),
});

/** The scripts that run at fixed times or when something happens. */
export const routinesQuery = queryOptions({
  queryKey: ["routines"],
  queryFn: () => ask(api.GET("/routines")),
});

export const routineQuery = (name: string) =>
  queryOptions({
    queryKey: ["routines", name],
    queryFn: () => ask(api.GET("/routines/{name}", { params: { path: { name } } })),
  });

/** The last times that a routine ran, newest first. */
export const executionsQuery = (name: string) =>
  queryOptions({
    queryKey: ["routines", name, "executions"],
    queryFn: () => ask(api.GET("/routines/{name}/executions", { params: { path: { name } } })),
  });

/** The accesses to the DNS providers, for the administrators only. */
export const dnsAccessesQuery = queryOptions({
  queryKey: ["domains", "accesses"],
  queryFn: () => ask(api.GET("/dns-accesses")),
});

/** The domains that an access opens. They are out of the node: no event tells that they change. */
export const openedDomainsQuery = (access: string) =>
  queryOptions({
    queryKey: ["opened-domains", access],
    queryFn: () => ask(api.GET("/dns-accesses/{name}/domains", { params: { path: { name: access } } })),
    staleTime: 30_000,
    retry: false,
  });

/** The domains that VirtualFleet manages. */
export const domainsQuery = queryOptions({
  queryKey: ["domains"],
  queryFn: () => ask(api.GET("/domains")),
});

export const subdomainsQuery = queryOptions({
  queryKey: ["domains", "subdomains"],
  queryFn: () => ask(api.GET("/subdomains")),
});

export const projectsQuery = queryOptions({
  queryKey: ["projects"],
  queryFn: () => ask(api.GET("/projects")),
});

/** It only changes with the version of VirtualFleet. */
export const catalogQuery = queryOptions({
  queryKey: ["catalog"],
  queryFn: () => ask(api.GET("/catalog")),
  staleTime: Number.POSITIVE_INFINITY,
});

export const releasesQuery = (app: string) =>
  queryOptions({
    queryKey: ["projects", "releases", app],
    queryFn: () => ask(api.GET("/apps/{name}/releases", { params: { path: { name: app } } })),
  });

/** An app that is not in its project: the preview of a pull request. */
export const appQuery = (name: string) =>
  queryOptions({
    queryKey: ["projects", "app", name],
    queryFn: () => ask(api.GET("/apps/{name}", { params: { path: { name } } })),
  });

/** Read in the database itself, which must be running. Only for administrators. */
export const databaseUsersQuery = (app: string) =>
  queryOptions({
    queryKey: ["projects", "database", app],
    queryFn: () => ask(api.GET("/apps/{name}/database/users", { params: { path: { name: app } } })),
    retry: false,
  });

export const previewsQuery = (app: string) =>
  queryOptions({
    queryKey: ["projects", "previews", app],
    queryFn: () => ask(api.GET("/apps/{name}/previews", { params: { path: { name: app } } })),
  });

/** The accesses to the forges, for the administrators only. */
/** Where the alerts are told. */
export const channelsQuery = queryOptions({
  queryKey: ["settings", "channels"],
  queryFn: () => ask(api.GET("/channels")),
});

export const forgesQuery = queryOptions({
  queryKey: ["projects", "forges"],
  queryFn: () => ask(api.GET("/forges")),
});

/** The repositories that an access opens. */
export const repositoriesQuery = (forge: string, search = "") =>
  queryOptions({
    queryKey: ["repositories", forge, search],
    queryFn: () =>
      ask(
        api.GET("/forges/{name}/repositories", {
          params: { path: { name: forge }, query: { ...(search && { search }) } },
        }),
      ),
    staleTime: 30_000,
    // The user may come back from the page of GitHub that gives them.
    refetchOnWindowFocus: "always",
    retry: false,
  });

/** What a repository offers. It is out of the node: no event tells that it changes. */
export const repositoryQuery = (repository: string, forge = "") =>
  queryOptions({
    queryKey: ["repository", forge, repository],
    queryFn: () => ask(api.POST("/repositories/check", { body: { repository, ...(forge && { forge }) } })),
    staleTime: 60_000,
    refetchOnWindowFocus: (query) => (query.state.status === "error" ? "always" : false),
    retry: false,
  });

/** What a branch has to deploy. The node clones it: this one takes its time. */
export const outlineQuery = (body: Schemas["OutlineRequest"]) =>
  queryOptions({
    queryKey: ["repository", "outline", body.repository, body.forge, body.branch, body.compose],
    queryFn: () => ask(api.POST("/repositories/outline", { body })),
    staleTime: 5 * 60_000,
    retry: false,
  });

/** What the deletion of an app would do. */
export const appDeletionQuery = (name: string) =>
  queryOptions({
    queryKey: ["projects", "deletion", name],
    queryFn: async () =>
      (await ask<unknown>(
        api.DELETE("/apps/{name}", { params: { path: { name }, query: { dry_run: true } } }),
      )) as Schemas["Plan"],
    gcTime: 0,
    retry: false,
  });

export const alertsQuery = queryOptions({ queryKey: ["alerts"], queryFn: () => ask(api.GET("/alerts")) });

export const settingsQuery = queryOptions({
  queryKey: ["settings"],
  queryFn: () => ask(api.GET("/settings")),
});

/** What the node is exposed to. Looking again costs it a moment: no event tells what changed. */
export const securityQuery = queryOptions({
  queryKey: ["security"],
  queryFn: () => ask(api.GET("/security")),
  refetchOnMount: "always",
  refetchInterval: 60_000,
});

/** The firewall of the node. A change is followed from close by, while it may still be undone. */
export const firewallQuery = queryOptions({
  queryKey: ["firewall"],
  // A trial may cut the connection: asking again finds when the server is back.
  queryFn: ({ signal }) =>
    ask(api.GET("/firewall", { signal: AbortSignal.any([signal, AbortSignal.timeout(8000)]) })),
  refetchOnMount: "always",
  refetchInterval: ({ state }) => {
    const phase = state.data?.trial?.phase;
    return phase === "applying" || phase === "undoing" ? 1000 : phase === "waiting" ? 5000 : false;
  },
});

/** Whether an update goes on. The server is away for a part of it. */
export const isUpdating = (u?: Updates) =>
  ["downloading", "installing", "returning"].includes(u?.attempt?.phase ?? "");

/** The server looks for a new version once a day: no event tells what it found. */
export const updatesQuery = queryOptions({
  queryKey: ["settings", "updates"],
  queryFn: ({ signal }) =>
    ask(api.GET("/updates", { signal: AbortSignal.any([signal, AbortSignal.timeout(4000)]) })),
  staleTime: 60_000,
  refetchInterval: ({ state }) => (isUpdating(state.data) ? 2000 : 3600_000),
});

/** Says what would keep an update from beginning now, and again until nothing does. */
export const updatePlanQuery = (version: string) =>
  queryOptions({
    queryKey: ["update-plan", version],
    queryFn: () =>
      ask(api.POST("/updates/install", { params: { query: { dry_run: true } }, body: { version } })),
    staleTime: 0,
    gcTime: 0,
    retry: false,
    refetchInterval: ({ state }) => (state.error ? 5000 : false),
  });

/** The settings of the sharing are for administrators. */
export const sharingQuery = queryOptions({
  queryKey: ["settings", "sharing"],
  queryFn: () => ask(api.GET("/sharing")),
  staleTime: 60_000,
});

/** Read once: the person then changes it. */
export const reportQuery = queryOptions({
  queryKey: ["report"],
  queryFn: () => ask(api.GET("/report")),
  staleTime: Number.POSITIVE_INFINITY,
  gcTime: 0,
});

/** The server measures every 15 seconds: no event tells it. A hidden page asks for nothing. */
const measured = 15_000;

export const loadQuery = queryOptions({
  queryKey: ["load"],
  queryFn: () => ask(api.GET("/load")),
  refetchInterval: measured,
  refetchOnWindowFocus: "always",
});

/** The traffic moves all the time, and no event tells it. */
const moving = { refetchInterval: 3000, refetchOnWindowFocus: "always" } as const;

export const entrypointsQuery = queryOptions({
  queryKey: ["entrypoints"],
  queryFn: () => ask(api.GET("/entrypoints")),
  ...moving,
});

export const entrypointQuery = (name: string) =>
  queryOptions({
    queryKey: ["entrypoints", name],
    queryFn: () => ask(api.GET("/entrypoints/{name}", { params: { path: { name } } })),
    ...moving,
  });

/** The replicas of a container, and what makes their number change. */
export const scalingQuery = (name: string) =>
  queryOptions({
    queryKey: ["scaling", name],
    queryFn: () => ask(api.GET("/instances/{name}/scaling", { params: { path: { name } } })),
    ...moving,
  });

/** Whether an entrypoint would work, before it is asked for. */
export const checkQuery = (change: EntrypointChange, entrypoint?: string) =>
  queryOptions({
    queryKey: ["check", entrypoint ?? "", change],
    queryFn: () => ask(api.POST("/entrypoints/check", { params: { query: { entrypoint } }, body: change })),
    placeholderData: keepPreviousData,
    // What is outside may change: the domain, another program on the port.
    staleTime: 10_000,
    retry: false,
  });

/** What a change would do to an instance, before it is asked for. */
export const planQuery = (name: string, change: Record<string, unknown>, restart: boolean) =>
  queryOptions({
    queryKey: ["plan", name, change, restart],
    queryFn: async () => {
      const plan = await ask(
        api.PATCH("/instances/{name}", {
          params: { path: { name }, query: { dry_run: true, restart } },
          body: change as Schemas["InstanceChange"],
        }),
      );
      if (!("actions" in plan)) throw new ApiError("internal");
      return plan;
    },
    staleTime: 10_000,
    retry: false,
  });

const historyOptions = (period: Period, until?: string) =>
  ({
    // A new point comes more or less often, and the past does not change.
    refetchInterval: () => {
      if (until && Date.parse(until) < Date.now()) return false;
      return period === "1h" ? measured : 5 * 60_000;
    },
    refetchOnWindowFocus: until ? false : "always",
    placeholderData: keepPreviousData,
  }) as const;

export const nodeHistoryQuery = (period: Period) =>
  queryOptions({
    queryKey: ["history", "node", period],
    queryFn: () => ask(api.GET("/node/history", { params: { query: { period } } })),
    ...historyOptions(period),
  });

export const storageHistoryQuery = (name: string, period: Period) =>
  queryOptions({
    queryKey: ["history", "storage", name, period],
    queryFn: () => ask(api.GET("/storage/history", { params: { query: { name, period } } })),
    ...historyOptions(period),
  });

export const instanceHistoryQuery = (name: string, type: InstanceType, period: Period, until?: string) =>
  queryOptions({
    queryKey: ["history", "instances", type, name, period, until ?? ""],
    queryFn: () =>
      ask(
        api.GET("/instances/{name}/history", {
          params: { path: { name }, query: { type, period, until } },
        }),
      ),
    ...historyOptions(period, until),
  });

export const entrypointHistoryQuery = (name: string, period: Period) =>
  queryOptions({
    queryKey: ["history", "entrypoints", name, period],
    queryFn: () =>
      ask(api.GET("/entrypoints/{name}/history", { params: { path: { name }, query: { period } } })),
    ...historyOptions(period),
  });

/** What the visitors of an entrypoint did. A long period takes a while to read. */
export const entrypointVisitsQuery = (name: string, period: VisitSpan) =>
  queryOptions({
    queryKey: ["visits", name, period],
    queryFn: () =>
      ask(api.GET("/entrypoints/{name}/visits", { params: { path: { name }, query: { period } } })),
    placeholderData: keepPreviousData,
    refetchInterval: period === "12mo" || period === "all" ? 300_000 : 30_000,
  });

export const visitTrailQuery = (name: string, visitor: string, period: VisitSpan) =>
  queryOptions({
    queryKey: ["visits", name, period, visitor],
    queryFn: () =>
      ask(
        api.GET("/entrypoints/{name}/visits/{visitor}", {
          params: { path: { name, visitor }, query: { period } },
        }),
      ),
  });

/** Waits for the end of an operation, however long it takes. Survives a cut of about a minute. */
export async function followOperation(id: string, pause = 3000) {
  for (let cuts = 0; ; ) {
    try {
      const operation = await ask(
        api.GET("/operations/{id}", { params: { path: { id }, query: { wait: 60 } } }),
      );
      if (operation.status === "succeeded" || operation.status === "failed") return operation;
      cuts = 0;
    } catch (error) {
      const cut = error instanceof ApiError && error.code === "unreachable";
      if (!cut || ++cuts > 20) throw error;
      await new Promise((done) => setTimeout(done, pause));
    }
  }
}

export function newQueryClient() {
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({
      // The session has expired, or the server has restarted.
      // A bad invitation says nothing of the session.
      onError: (error, { queryKey }) => {
        if (isUnauthorized(error) && queryKey[0] !== "invitation") {
          client.setQueryData(sessionQuery.queryKey, null);
        }
      },
    }),
    defaultOptions: {
      queries: {
        // The event stream says when to read again: see useLive.
        staleTime: Number.POSITIVE_INFINITY,
        refetchOnWindowFocus: false,
        retry: (count, error) => error instanceof ApiError && error.code === "unreachable" && count < 2,
      },
    },
  });
  return client;
}
