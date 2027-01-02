import type {
  Account,
  Actor,
  Alert,
  App,
  Approval,
  AuditEntry,
  Backup,
  BackupDestination,
  BackupFile,
  BackupSchedule,
  CatalogApp,
  Channel,
  CheckResult,
  DatabaseUser,
  DatabaseUsers,
  DnsAccess,
  Domain,
  Entrypoint,
  EntrypointChange,
  Execution,
  Forge,
  Group,
  History,
  Instance,
  InstanceCreate,
  InstanceDetail,
  Load,
  LogLine,
  Network,
  Operation,
  Pool,
  Previews,
  PreviewsChange,
  Project,
  Registry,
  Release,
  Repository,
  Role,
  Routine,
  Scaling,
  ScalingChange,
  Schemas,
  Script,
  Settings,
  SharedSecret,
  Snapshot,
  StoredImage,
  Subdomain,
  Token,
  Updates,
  Visits,
  Volume,
} from "@/api/client";
import { inputsIn } from "@/app/routines";

const at = "2026-12-22T12:00:00Z";
const GiB = 1024 ** 3;

const port = (
  over: Partial<Schemas["ExposedPort"]> & Pick<Schemas["ExposedPort"], "port">,
): Schemas["ExposedPort"] => ({
  protocol: "tcp",
  addresses: ["0.0.0.0", "::"],
  zone: "node",
  ...over,
});

export const instance = (over: Partial<InstanceDetail> & Pick<Instance, "name">): InstanceDetail => ({
  type: "ctr",
  ownership: "managed",
  state: "running",
  group: over.ownership && over.ownership !== "managed" ? "" : "default",
  image: "nginx:1.29",
  created_at: at,
  ...over,
});

export const group = (over: Partial<Group> & Pick<Group, "name">): Group => ({
  project: false,
  created_at: at,
  isolated: false,
  internet: true,
  usage: { vcpu: 0, memory: 0, disk: 0, instances: 0 },
  running: 0,
  networks: [],
  ...over,
});

const calm = { requests: 0, errors: 0, active: 0, waiting: 0, in: 0, out: 0 };

export const entrypoint = (over: Partial<Entrypoint> & Pick<Entrypoint, "name">): Entrypoint => {
  const target = over.target ?? "web";
  return {
    target,
    target_port: 80,
    protocol: "https",
    port: 443,
    host: "exemple.fr",
    certificate: { auto: true, state: "valid", expires_at: "2099-03-14T12:00:00Z" },
    check: { kind: "tcp", every: 10 },
    algorithm: "least-conn",
    origin_weight: 2,
    replica_weight: 1,
    max_active: 50,
    over: "queue",
    queue: 100,
    state: "serving",
    traffic: { ...calm, requests: 240, errors: 0.5, active: 61, latency: 0.042 },
    instances: [
      {
        name: target,
        replica: false,
        state: "receiving",
        paused: false,
        traffic: { ...calm, requests: 120, active: 30 },
      },
      {
        name: `${target}-replica-0`,
        replica: true,
        state: "receiving",
        paused: false,
        traffic: { ...calm, requests: 120, active: 31 },
      },
    ],
    created_at: at,
    ...over,
  };
};

const nobody = { visitors: 0, visits: 0, views: 0, in: 0, out: 0 };
const noVisits: Visits = {
  counting: false,
  total: nobody,
  today: nobody,
  apart: { robots: 0, errors: 0, files: 0 },
  days: [],
  countries: [],
  cities: [],
  providers: [],
  pages: [],
  pages_seen: 0,
  visitors: [],
  latest: [],
  places: { wanted: true, month: "2027-01" },
};

/** The visits of a small site over a week: 12 pages, seen by two people. */
export const visits = (over: Partial<Visits> = {}): Visits => {
  const count = (visitors: number, seen: number, views: number) => ({
    ...nobody,
    visitors,
    visits: seen,
    views,
  });
  const paris = { country: "FR", city: "Paris", provider: "Exemple Télécom" };
  const pages = Array.from({ length: 12 }, (_, n) => `/page-${n + 1}`);
  return {
    ...noVisits,
    counting: true,
    since: "2099-01-01T00:00:00+01:00",
    total: count(2, 3, 12),
    today: count(1, 1, 2),
    apart: { robots: 5, errors: 1, files: 1234 },
    days: [1, 2, 3, 4, 5, 6, 7].map((n) => ({
      date: `2099-01-0${n}`,
      count: n > 5 ? count(1, 1, n) : nobody,
      apart: { robots: 0, errors: 0, files: 0 },
    })),
    countries: [
      { place: { country: "FR" }, count: count(1, 2, 9) },
      { place: {}, count: count(1, 1, 3) },
    ],
    cities: [{ place: { country: "FR", city: "Paris" }, count: count(1, 2, 9) }],
    providers: [{ place: { provider: "Exemple Télécom" }, count: count(1, 2, 9) }],
    pages: pages.map((path) => ({ path, count: count(1, 1, 1) })),
    pages_seen: 12,
    visitors: [
      {
        id: "5f1d6c2a9b3e4870",
        place: paris,
        count: count(1, 2, 9),
        first_at: "2099-01-06T09:00:00Z",
        last_at: "2099-01-07T10:05:00Z",
      },
      {
        id: "0c77a1b2d3e4f560",
        place: {},
        count: count(1, 1, 3),
        first_at: "2099-01-06T09:00:00Z",
        last_at: "2099-01-06T09:10:00Z",
      },
    ],
    latest: [
      { time: "2099-01-07T10:00:00Z", visitor: "5f1d6c2a9b3e4870", place: paris, path: "/page-1" },
      { time: "2099-01-07T10:05:00Z", visitor: "5f1d6c2a9b3e4870", place: paris, path: "/page-2" },
    ],
    ...over,
  };
};

export const domain = (over: Partial<Domain> & Pick<Domain, "name">): Domain => ({
  access: "ovh",
  leads_to: ["ipv4", "ipv6"],
  addresses: ["192.0.2.10", "2001:db8::10"],
  subdomains: 0,
  ...over,
});

export const subdomain = (over: Partial<Subdomain> & Pick<Subdomain, "host">): Subdomain => ({
  domain: "exemple.fr",
  leads_to: ["ipv4", "ipv6"],
  inherits: true,
  asked: true,
  entrypoints: [],
  state: "online",
  records: [
    { type: "A", value: "192.0.2.10" },
    { type: "AAAA", value: "2001:db8::10" },
  ],
  ...over,
});

export const routine = (over: Partial<Routine> & Pick<Routine, "name">): Routine => ({
  inputs: [],
  image: "debian:stable-slim",
  events: [],
  about: [],
  alerts: [],
  timeout: 60,
  paused: false,
  ...over,
});

export const backup = (over: Partial<Backup> & Pick<Backup, "id">): Backup => ({
  state: false,
  instance: "web",
  type: "ctr",
  group: "default",
  exists: true,
  destination: "nas",
  reason: "manual",
  status: "succeeded",
  size: GiB / 4,
  consistency: "crash",
  created_at: at,
  finished_at: at,
  ...over,
});

export const snapshot = (over: Partial<Snapshot> & Pick<Snapshot, "name">): Snapshot => ({
  instance: "web",
  status: "ready",
  auto: false,
  frozen: true,
  off: false,
  current: false,
  needed_by: [],
  created_at: at,
  ...over,
});

export const destination = (
  over: Partial<BackupDestination> & Pick<BackupDestination, "name">,
): BackupDestination => ({
  path: `/mnt/${over.name}`,
  mount: `/mnt/${over.name}`,
  free: 300 * GiB,
  capacity: 400 * GiB,
  backups: 0,
  size: 0,
  schedules: [],
  created_at: at,
  ...over,
});

export const approval = (over: Partial<Approval> & Pick<Approval, "id">): Approval => ({
  agent: "claude",
  action: "deleteInstance",
  target: "web",
  method: "DELETE",
  path: "/instances/web",
  plan: { actions: ["delete the container web"], interrupts: ["web"] },
  status: "waiting",
  created_at: at,
  expires_at: "2099-01-01T12:00:00Z",
  ...over,
});

export const forge = (over: Partial<Forge> & Pick<Forge, "name">): Forge => ({
  type: "gitea",
  url: "https://git.exemple.fr",
  changed_at: at,
  ...over,
});

export const release = (over: Partial<Release> & Pick<Release, "number">): Release => ({
  status: "previous",
  branch: "main",
  commit: `${over.number}a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d`.slice(0, 40),
  message: "Corrige le panier",
  author: "Camille",
  image: "sha256:0123",
  actor: { kind: "account", name: "camille" },
  created_at: at,
  started_at: at,
  finished_at: "2026-12-22T12:01:30Z",
  ...over,
});

export const outline = (over: Partial<Schemas["Outline"]>): Schemas["Outline"] => ({
  compose_files: [],
  dockerfiles: ["Dockerfile"],
  images: [],
  scripts: [],
  services: [],
  variables: [],
  needs: [],
  notes: [],
  ...over,
});

export const databaseUser = (over: Partial<DatabaseUser> = {}): DatabaseUser => ({
  name: "lea",
  kind: "user",
  profile: "none",
  roles: [],
  rights: [],
  disabled: false,
  ...over,
});

/** What a Dockerfile asks for, and the example of variables next to it. */
export const image = (over: Partial<Schemas["Outline"]["images"][number]> = {}) => ({
  file: "Dockerfile",
  args: [],
  stages: [{ ports: [3000], volumes: ["/data"], env: [] }],
  variables: [],
  ...over,
});

/** An app of the catalog, like the ones that come with VirtualFleet. */
export const catalogApp = (over: Partial<CatalogApp> & Pick<CatalogApp, "name" | "title">): CatalogApp => ({
  summary: { fr: "Une application.", en: "An app." },
  category: "database",
  website: "https://exemple.fr",
  license: "MIT",
  lines: [{ line: "1", version: "1.2" }],
  domain: "none",
  questions: [],
  gives: [],
  ...over,
});

const postgresql = catalogApp({
  name: "postgresql",
  title: "PostgreSQL",
  summary: { fr: "La base de données relationnelle.", en: "The relational database." },
  lines: [
    { line: "18", version: "18.7" },
    { line: "19", version: "19.0" },
  ],
  questions: [
    {
      name: "DB_NAME",
      label: { fr: "Base de données", en: "Database" },
      default: "app",
      option: false,
      fixed: true,
    },
    {
      name: "POOL",
      label: { fr: "Partager les connexions (PgBouncer)", en: "Share the connections (PgBouncer)" },
      option: true,
    },
  ],
  gives: ["DATABASE_URL", "PGHOST"],
});

const nextcloud = catalogApp({
  name: "nextcloud",
  title: "Nextcloud",
  category: "tools",
  lines: [
    { line: "35", version: "35.0.1" },
    { line: "34", version: "34.0.4" },
  ],
  domain: "required",
  https: true,
  questions: [
    { name: "ADMIN", label: { fr: "Administrateur", en: "Administrator" }, default: "admin", option: false },
  ],
  note: { fr: "Le premier démarrage prend quelques minutes.", en: "The first start takes a few minutes." },
});

const ghost = catalogApp({
  name: "community/ghost",
  title: "Ghost",
  summary: { fr: "Publishing platform.", en: "Publishing platform." },
  category: "web",
  website: "https://ghost.org",
  license: "",
  community: true,
  logo: "ghost.png",
  source: "https://github.com/Dokploy/templates/tree/abc/blueprints/ghost",
  images: ["ghost:6-alpine", "mysql:8.0"],
  volumes: ["db", "ghost"],
  domain: "required",
  questions: [
    { name: "MAILER", label: { fr: "MAILER", en: "MAILER" }, default: "", option: false, optional: true },
  ],
});

export const app = (over: Partial<App> & Pick<App, "name">): App => ({
  project: "boutique",
  repository: `https://git.exemple.fr/moi/${over.name}`,
  branch: "main",
  trigger: "commit",
  port: 8080,
  keep: 5,
  created_at: at,
  ...over,
});

export const previews = (over: Partial<Previews> = {}): Previews => ({
  enabled: false,
  domain: "",
  max: 3,
  days: 7,
  triggers: { pulls: true, drafts: true, label: "", branches: [], tags: "", follow: true },
  variables: [],
  missing: [],
  databases: [],
  items: [],
  ...over,
});

const scalingOf = (name: string, over: Partial<Scaling> = {}): Scaling => ({
  instance: name,
  instances: [name],
  measures: [],
  local_state: [],
  ...over,
});

/** A past that grows up to its last value, with a hole in the middle. */
const history = (metric: History["series"][number]["metric"], last: number): History["series"][number] => {
  const mean = Array.from({ length: 48 }, (_, i) => (i > 20 && i < 24 ? null : (last * (i + 1)) / 48));
  return { metric, mean, peak: mean.map((v) => v && v * 1.2) };
};

/** The rules of the server that the window relies on. */
const planOf = (
  instances: readonly InstanceDetail[],
  body: Schemas["AdoptionCreate"],
): Schemas["AdoptionPlan"] => {
  const chosen = body.instances.map((c) => {
    const i = instances.find((one) => one.name === c.name && one.type === c.type);
    if (!i) throw new Error(`no ${c.name}`);
    return { i, as: c.as ?? i.name.toLowerCase().replaceAll("_", "-") };
  });
  const missing = chosen.filter(({ i }) => i.holder && !chosen.some((c) => c.i.name === i.holder));
  return {
    group: body.group ?? "default",
    pause: Math.max(0, ...chosen.map(({ i }) => (i.type === "ctr" ? 15 : 0))),
    problems: [
      ...missing.map(({ i }) => ({
        code: "needs_holder" as const,
        instance: i.name,
        other: i.holder,
        message: "together",
      })),
      ...chosen
        .filter(({ as }) => as === "web")
        .map(({ i, as }) => ({ code: "name_taken" as const, instance: i.name, other: as, message: "taken" })),
    ],
    projects: [{ name: "maison", files: ["/srv/maison/docker-compose.yml"], rest: [] }],
    items: chosen.map(({ i, as }) => ({
      name: i.name,
      as,
      type: i.type,
      recreated: i.type === "ctr",
      running: true,
      pause: i.type === "ctr" ? 15 : 0,
      holder: i.holder,
      sharers: instances.filter((o) => o.holder === i.name).map((o) => o.name),
      volumes: [{ source: `${as}-data`, target: "/data" }],
      ports: [],
      variables: 12,
      networks: ["maison_default"],
      lost: ["/etc/written"],
      lost_count: i.name === "vpn_1" ? 2 : 0,
    })),
  };
};

class FakeEventSource extends EventTarget {
  static CLOSED = 2;
  static open = new Set<FakeEventSource>();
  readyState = 1;
  onopen?: () => void;
  onerror?: () => void;
  constructor(readonly url: string) {
    super();
    FakeEventSource.open.add(this);
    queueMicrotask(() => this.onopen?.());
  }
  close() {
    this.readyState = 2;
    FakeEventSource.open.delete(this);
  }
}

/** The other end of a console, driven by the test. */
export class FakeConsole {
  static OPEN = 1;
  static all: FakeConsole[] = [];
  readyState = 0;
  binaryType = "blob";
  /** What the page has typed. */
  typed = "";
  sent: Uint8Array[] = [];
  /** The text messages of the page. */
  messages: Record<string, unknown>[] = [];
  onopen?: (() => void) | null;
  onmessage?: ((e: { data: string | ArrayBuffer }) => void) | null;
  onclose?: ((e: { code: number; reason: string }) => void) | null;
  onsend?: (data: Uint8Array) => void;
  constructor(
    readonly url: string,
    readonly protocol: string,
  ) {
    FakeConsole.all.push(this);
    queueMicrotask(() => {
      if (this.readyState !== 0) return;
      this.readyState = 1;
      this.onopen?.();
    });
  }
  send(data: string | Uint8Array) {
    if (typeof data === "string") {
      this.messages.push(JSON.parse(data));
      return;
    }
    this.sent.push(data.slice());
    this.typed += new TextDecoder().decode(data);
    this.onsend?.(data);
  }
  show(data: string | Uint8Array) {
    const bytes = typeof data === "string" ? new TextEncoder().encode(data) : data;
    this.onmessage?.({ data: bytes.slice().buffer as ArrayBuffer });
  }
  idle(seconds: number) {
    this.onmessage?.({ data: JSON.stringify({ type: "idle", seconds }) });
  }
  end(code: number, reason = "") {
    this.readyState = 3;
    this.onclose?.({ code, reason });
  }
  close() {
    this.readyState = 3;
  }
}

/** The start of the VNC protocol: a small screen, and a keyboard that takes places of keys. */
export function serveScreen(console: FakeConsole) {
  const pixelFormat = [32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0];
  const answers = [
    [1, 1], // no password
    [0, 0, 0, 0], // welcome
    [0, 64, 0, 48, ...pixelFormat, 0, 0, 0, 2, 118, 109],
  ];
  /** The keys, as `+30` and `-30` with the codes of a PC. */
  const keys: string[] = [];
  let first = true;
  // Not at once: the page is still sending.
  const answerWith = (bytes: number[]) => setTimeout(() => console.show(new Uint8Array(bytes)));
  console.onsend = (data) => {
    const answer = answers.shift();
    if (answer) {
      answerWith(answer);
      return;
    }
    if (first) {
      first = false;
      // An update that only says « extended keys » (encoding -258).
      answerWith([0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 0xfe, 0xfe]);
    }
    for (let at = 0; data[at] === 255; at += 12) keys.push(`${data[at + 3] ? "+" : "-"}${data[at + 11]}`);
  };
  console.show("RFB 003.008\n");
  return keys;
}

/** The API, as much as the screens need. Replaces fetch, EventSource and WebSocket in the page. */
// The sign of life as the server keeps it: an empty address turns it off.
function beat(before: Settings["heartbeat"], change?: Schemas["SettingsChange"]["heartbeat"]) {
  const every_minutes = change?.every_minutes ?? before.every_minutes;
  if (change?.url === "") return { host: "", every_minutes };
  if (change?.url) return { host: new URL(change.url).host, every_minutes, sent_at: at };
  return { ...before, every_minutes };
}

export function startServer() {
  const server = {
    token: "secret",
    session: true,
    /** Who has the session, and what they may do. */
    actor: { kind: "admin_token" } as Actor,
    role: "admin" as Role,
    /** The password of every account. */
    password: "correct horse battery",
    totp: false,
    /** There is no account yet: the code of the first visit. */
    setup: "",
    /** Came by an address that is open to the Internet. */
    outside: false,
    /** The secret of the invitation that waits, for « dora ». */
    invitation: "",
    accounts: [] as Account[],
    tokens: [] as Token[],
    approvals: [] as Approval[],
    audit: [] as AuditEntry[],
    auditSearches: [] as string[],
    down: false,
    instances: [
      instance({
        name: "web",
        memory: GiB / 2,
        addresses: ["172.17.0.2"],
        consoles: ["shell"],
        settings: {
          image: "nginx:1.29",
          memory: GiB / 2,
          restart: "unless-stopped",
          ports: [{ host: 8080, container: 80, protocol: "tcp" }],
          volumes: [{ source: "pages", target: "/usr/share/nginx/html" }],
          env: { TZ: "Europe/Paris" },
        },
      }),
      instance({ name: "sauvegarde", state: "failed", image: "restic/restic:0.18" }),
      instance({
        name: "domotique",
        type: "vm",
        group: "maison",
        image: "debian-13",
        vcpu: 2,
        memory: 4 * GiB,
        addresses: ["192.168.122.65"],
        user: "debian",
        password_login: true,
        guest_agent: "ready",
        consoles: ["screen", "serial"],
        settings: { image: "debian-13", vcpu: 2, memory: 4 * GiB, disk: 20 * GiB },
      }),
      instance({ name: "tableur", state: "stopped", group: "maison" }),
      instance({ name: "media", ownership: "external", image: "jellyfin" }),
    ],
    load: {
      time: at,
      node: {
        cores: 8,
        cpu: 2.8,
        memory: 11.3 * GiB,
        memory_total: 16 * GiB,
        network: { received: 4.5e6, sent: 1.5e6 },
        disk: { read: 0, written: 1e6 },
      },
      storage: [
        {
          name: "/srv/donnees",
          used: 87 * GiB,
          capacity: 100 * GiB,
          uses: [{ engine: "libvirt", name: "donnees" }],
        },
        { name: "/", used: 61 * GiB, capacity: 100 * GiB, uses: [{ engine: "docker", name: "" }] },
      ],
      instances: [
        { name: "web", type: "ctr", cpu: 0.08, memory: 0.2 * GiB, resident: 0.2 * GiB },
        { name: "domotique", type: "vm", cpu: 0.72, memory: 3 * GiB, resident: 4 * GiB },
        { name: "media", type: "ctr", cpu: 1.12, memory: 2.1 * GiB, resident: 2.1 * GiB },
      ],
    } as Load,
    alerts: [
      {
        id: "a1",
        kind: "stopped",
        since: at,
        last_at: at,
        instance: "sauvegarde",
        type: "ctr",
        reason: "out_of_memory",
        exit_code: 137,
      },
    ] as Alert[],
    settings: {
      alerts: {
        storage_percent: 85,
        memory_percent: 90,
        memory_minutes: 5,
        connections_percent: 80,
        image: true,
        security: true,
        stopped: true,
        health: true,
        drift: true,
        operation: true,
        certificate: true,
        entrypoint: true,
        backup: true,
      },
      history_days: 365,
      console_idle_minutes: 30,
      check_updates: true,
      build_cache_limit: 10 * GiB,
      visits_months: 13,
      visits_limit: 500 * 1024 ** 2,
      visits_places: true,
      interface: { host: "", source: "virtualfleet", authority: "Let's Encrypt", open: false },
      heartbeat: { host: "", every_minutes: 5 },
    } as Settings,
    security: {
      checked_at: at,
      nameless: false,
      public_addresses: ["203.0.113.7"],
      firewall: { manager: "ufw", ipv4: "closed", ipv6: "open" },
      ports: [
        port({ port: 22, program: "sshd", unit: "ssh.service", zone: "internet" }),
        port({ port: 443, program: "virtualfleet", entrypoints: ["boutique"], zone: "internet" }),
        port({
          port: 5432,
          program: "docker-proxy",
          instance: "base",
          database: "PostgreSQL",
          zone: "internet",
        }),
        port({ port: 3000, program: "node", unit: "session-4.scope", zone: "local", partly: true }),
        port({ port: 9000, program: "php-fpm", addresses: ["0.0.0.0"], filtered: true }),
        port({ port: 53, protocol: "udp", program: "systemd-resolve", addresses: ["127.0.0.53"] }),
      ],
      networks: [
        { name: "default", engine: "libvirt", kind: "nat", direct: false },
        { name: "maison", engine: "libvirt", kind: "bridge", direct: true },
      ],
      vms: [
        { name: "bureau", managed: false, guarded: false, direct: ["maison"] },
        { name: "prod", managed: true, guarded: true, open: ["22/tcp"], direct: ["maison"] },
      ],
      points: [
        {
          id: "0a1b2c3d4e5f",
          kind: "database_exposed",
          severity: "high",
          instance: "base",
          type: "ctr",
          database: "PostgreSQL",
          ports: ["5432/tcp"],
          zone: "internet",
        },
        {
          id: "1a1b2c3d4e5f",
          kind: "vm_unguarded",
          severity: "medium",
          instance: "bureau",
          type: "vm",
          networks: ["maison"],
        },
        { id: "2a1b2c3d4e5f", kind: "admin_without_totp", severity: "medium", account: "camille" },
        {
          id: "3a1b2c3d4e5f",
          kind: "container_control",
          severity: "medium",
          instance: "media",
          type: "ctr",
          power: "docker",
          accepted: {
            reason: "Il met à jour mes conteneurs",
            by: { kind: "account", name: "camille" },
            at,
            current: true,
          },
        },
      ],
    } as Schemas["Security"],
    firewall: {
      revision: "r1",
      managed: true,
      config: {
        driver: "ufw",
        enabled: true,
        logging: "low",
        defaults: { in: "deny", out: "allow", forward: "deny", published: "allow" },
        rules: [
          {
            action: "allow",
            direction: "in",
            protocol: "tcp",
            ports: "22",
            from: "192.168.1.0/24",
            comment: "Bureau de Camille",
          },
          { action: "allow", direction: "in", protocol: "tcp", ports: "80,443" },
          { action: "deny", direction: "in", from: "203.0.113.66", disabled: true },
          { action: "allow", direction: "in", foreign: "allow vrrp any 0.0.0.0/0 any 0.0.0.0/0 in" },
        ],
      },
      drivers: [
        {
          name: "ufw",
          installed: true,
          active: true,
          package: "ufw",
          protocols: ["tcp", "udp", "esp"],
          logging: ["off", "low", "medium", "high", "full"],
          redirects: false,
          log_all: true,
        },
        {
          name: "nftables",
          installed: true,
          active: false,
          package: "nftables",
          protocols: ["tcp", "udp", "icmp"],
          logging: ["off", "low", "medium"],
          redirects: true,
          log_all: false,
        },
      ],
      others: [
        {
          owner: "docker",
          table: "ip filter",
          lines: ['DOCKER: iifname != "docker0" oifname "docker0" drop'],
        },
      ],
    } as Schemas["Firewall"],
    firewallPlan: { closes: [], session: false, outgoing: false } as Schemas["FirewallPlan"],
    /** How many of the connections of the browser opened before the last change. */
    oldConnections: 0,
    updates: {
      version: "v1.0.1",
      commit: "91280a2",
      published: true,
      latest: "1.0.1",
      available: false,
      repository: true,
      automatic: true,
      installable: true,
      checked_at: at,
    } as Updates,
    /** What an update would interrupt. */
    working: "",
    /** What the next look for a new version finds. */
    found: {} as Partial<Updates>,
    sharing: {
      statistics: "undecided",
      errors: false,
      ask: false,
      published: true,
      site: "https://virtualfleet.fr",
      report: {
        format: 1,
        version: "1.2.0",
        system: "debian 13",
        architecture: "amd64",
        vms: "1-5",
        containers: "6-20",
        apps: "1-5",
        features: ["git", "backups"],
        first: true,
      },
      problem: {
        format: 1,
        version: "1.2.0",
        system: "debian 13",
        architecture: "amd64",
        kind: "nil-pointer",
        where: ["internal/core/groups.go:120"],
      },
    } as Schemas["Sharing"],
    draft: {
      version: "1.2.0",
      system: "debian 13",
      architecture: "amd64",
      details: 'level=ERROR msg="cannot reach <domain>"',
    } as Schemas["ReportDraft"],
    entrypoints: [] as Entrypoint[],
    busyPorts: [] as { port: number; holder?: string }[],
    scalings: {} as Record<string, Scaling>,
    /** By entrypoint: what its visitors did. */
    visits: {} as Record<string, Visits>,
    /** What the checks of a new entrypoint find. */
    checks: [
      { subject: "port", status: "ok", reason: "port_free", details: { port: "443" } },
      { subject: "target", status: "ok", reason: "target_answers", details: { target: "web", port: "80" } },
    ] as CheckResult[],
    /** The bodies of the changes of settings. */
    changes: [] as unknown[],
    groups: [group({ name: "default" }), group({ name: "maison", description: "Domotique" })],
    bridges: { items: [] } as Schemas["BridgeList"],
    networks: [
      {
        engine: "docker",
        name: "bridge",
        kind: "nat",
        default: true,
        ownership: "external",
        subnets: ["172.17.0.0/16"],
        members: [{ name: "web", type: "ctr", address: "172.17.0.2" }],
      },
      {
        engine: "docker",
        name: "site-net",
        kind: "nat",
        project: "site",
        ownership: "external",
        members: [],
      },
      {
        engine: "docker",
        name: "labo",
        kind: "isolated",
        ownership: "managed",
        subnets: ["10.84.0.0/24"],
        members: [],
      },
      {
        engine: "libvirt",
        name: "default",
        kind: "nat",
        default: true,
        ownership: "external",
        subnets: ["192.168.150.0/24"],
        members: [{ name: "domotique", type: "vm" }],
      },
    ] as Network[],
    volumes: [
      {
        engine: "docker",
        name: "donnees-blog",
        kind: "volume",
        ownership: "managed",
        made_for: "blog",
        used: 45 * GiB,
        used_by: [],
      },
      {
        engine: "libvirt",
        name: "domotique.qcow2",
        kind: "disk",
        pool: "nvme",
        ownership: "managed",
        capacity: 20 * GiB,
        used: 6 * GiB,
        used_by: ["domotique"],
      },
    ] as Volume[],
    pools: [
      {
        name: "noeud-1",
        ownership: "managed",
        default: true,
        path: "/var/lib/libvirt/images/virtualfleet",
        active: true,
        capacity: 100 * GiB,
        available: 39 * GiB,
        volumes: 3,
      },
      {
        name: "nvme",
        ownership: "managed",
        path: "/srv/nvme",
        active: true,
        capacity: 100 * GiB,
        available: 39 * GiB,
        volumes: 1,
      },
    ] as Pool[],
    buildCache: [
      { size: 3 * GiB, own: GiB },
      { project: "boutique", size: GiB, own: GiB },
    ] as Schemas["BuildCache"][],
    /** Whether docker is still deleting when a clearing is answered. */
    cacheGoing: false,
    images: [
      {
        type: "vm",
        id: "debian-13-abc.qcow2",
        name: "debian-13",
        title: "Debian 13",
        version: "abc",
        size: GiB / 2,
        state: "ready",
        used_by: ["domotique"],
      },
      {
        type: "ctr",
        id: "nginx:1.29",
        name: "nginx:1.29",
        version: "0123456789ab",
        size: GiB / 8,
        state: "ready",
        used_by: ["web"],
      },
      { type: "ctr", id: "site:dev", name: "site:dev", version: "ba9876543210", state: "ready", used_by: [] },
    ] as StoredImage[],
    backups: [] as Backup[],
    /** What they hold, by directory. */
    files: { state: "ready", items: {} } as {
      state: "ready" | "unread" | "reading";
      size?: number;
      read?: number;
      total?: number;
      items: Record<string, BackupFile[]>;
    },
    snapshots: [] as Snapshot[],
    channels: [] as Channel[],
    destinations: [] as BackupDestination[],
    schedules: [] as BackupSchedule[],
    keySaved: false,
    registries: [] as Registry[],
    scripts: [] as Script[],
    routines: [] as Routine[],
    /** By routine: the times that it ran, newest first. */
    executions: {} as Record<string, Execution[]>,
    secrets: [] as (SharedSecret & { value: string })[],
    /** The users of the databases of the catalog, by app. */
    databases: {} as Record<string, DatabaseUsers>,
    forges: [] as Forge[],
    dnsAccesses: [] as DnsAccess[],
    /** The domains that any access opens. */
    openedDomains: ["exemple.fr"],
    domains: [] as Domain[],
    subdomains: [] as Subdomain[],
    /** Names that lead somewhere already, without VirtualFleet. */
    foreign: {} as Record<string, string>,
    repositories: [] as Repository[],
    projects: [] as Project[],
    /** By app: how it shows its pull requests. */
    previews: {} as Record<string, Previews>,
    previewsPassword: "s3same-ouvre",
    catalog: [postgresql, nextcloud, ghost] as CatalogApp[],
    installRefusal: "",
    /** The versions of each app, newest first. */
    releases: {} as Record<string, Release[]>,
    refs: { default: "main", branches: ["main", "recette"], tags: ["v1"] } as Schemas["RepositoryRefs"],
    /** What every repository has to deploy. */
    outline: outline({}),
    operations: [] as Operation[],
    adoptions: [] as Schemas["Adoption"][],
    warnings: [] as string[],
    libvirt: true, // installed, even if it does not answer
    /** How many times the follow-up of an operation fails before it works. */
    cuts: 0,
    /** How the next operation ends. */
    failure: "",
    /** Why the next creation is refused. */
    refusal: "",
    /** What VirtualFleet made for an instance to delete. */
    owned: ["domotique-disk.qcow2"],
    created: [] as InstanceCreate[],
    /** What the change of a VM or the end of a drift was asked with. */
    asked: [] as { path: string; body: unknown }[],
    searches: [] as string[],
    searchDown: false,
    requests: [] as string[],
    emit(
      kind:
        | "instance"
        | "operation"
        | "alert"
        | "settings"
        | "entrypoint"
        | "network"
        | "group"
        | "storage"
        | "adoption"
        | "project"
        | "routine"
        | "end",
    ) {
      for (const s of FakeEventSource.open) s.dispatchEvent(new MessageEvent(kind, { data: "{}" }));
    },
    /** What the program of the container on screen writes. */
    log(...lines: { text: string; source?: LogLine["source"] }[]) {
      for (const s of FakeEventSource.open)
        for (const line of lines)
          s.dispatchEvent(
            new MessageEvent("log", { data: JSON.stringify({ time: at, source: "stdout", ...line }) }),
          );
    },
    /** The addresses of the streams that are open. */
    streams: () => [...FakeEventSource.open].map((s) => s.url),
    /** Why the logs cannot be read. */
    logsRefusal: "",
    cut(closed = false) {
      for (const s of FakeEventSource.open) {
        if (closed) s.readyState = 2;
        s.onerror?.();
      }
    },
    reconnect() {
      for (const s of FakeEventSource.open) s.onopen?.();
    },
  };

  const json = (body: unknown, status = 200) => Response.json(body, { status });
  const fail = (status: number, code: string, message = "", details = {}) =>
    json({ code, message, details }, status);

  const act = (i: InstanceDetail, action: Operation["action"]) => {
    const op: Operation = {
      id: `op${server.operations.length + 1}`,
      action,
      instance: i.name,
      type: i.type,
      status: "running",
      created_at: new Date().toISOString(),
    };
    server.operations.unshift(op);
    return json(op, 202);
  };
  const finish = (op: Operation) => {
    if (op.status !== "running") return;
    op.status = server.failure ? "failed" : "succeeded";
    op.finished_at = new Date().toISOString();
    if (server.failure) {
      op.error = server.failure;
      if (op.action === "create") server.instances = server.instances.filter((i) => i.name !== op.instance);
    } else if (op.action === "delete")
      server.instances = server.instances.filter((i) => i.name !== op.instance);
    else
      for (const i of server.instances)
        if (i.name === op.instance && op.action !== "change")
          i.state = op.action === "stop" ? "stopped" : "running";
    server.failure = "";
    server.emit("operation");
  };

  /** What needs a restart or a new container, as the server decides it. */
  const changing = (i: InstanceDetail, url: URL, body: Schemas["InstanceChange"]) => {
    if (server.refusal) return fail(400, "invalid_request", server.refusal);
    const restart = url.searchParams.get("restart") === "true";
    const live = ["description", "tags", "protected", ...(i.type === "ctr" ? ["memory", "vcpu"] : [])];
    const old = (i.settings ?? {}) as Record<string, unknown>;
    const changes = Object.entries(body)
      .filter(([setting]) => setting !== "group")
      .map(([setting, after]) => ({
        setting,
        before: old[setting],
        after: setting === "env" ? { ...(old.env as object), ...(after as object) } : (after ?? undefined),
        effect: live.includes(setting) ? "live" : i.type === "vm" ? "restart" : "recreate",
      }));
    const stops =
      i.state === "running" &&
      changes.some((c) => c.effect === "recreate" || (c.effect === "restart" && restart));
    if (url.searchParams.get("dry_run"))
      return json({ actions: [], changes, interrupts: stops ? [i.name] : [] });
    server.asked.push({ path: `/instances/${i.name}${url.search}`, body });
    i.settings = { ...i.settings, ...body } as InstanceDetail["settings"];
    if (body.memory) i.memory = body.memory;
    i.pending = !restart && changes.some((c) => c.effect === "restart");
    return act(i, "change");
  };

  /** The users and the roles of a database, each kind in its list. */
  const inDatabase = async (a: App, request: Request, url: URL) => {
    if (server.role !== "admin") return fail(403, "forbidden");
    const d = server.databases[a.name];
    if (!d) return fail(400, "invalid_request");
    if (request.method === "GET") return json(d);
    if (server.refusal) return fail(400, "invalid_request", server.refusal);
    const [of, name, renews] = decodeURIComponent(url.pathname).split("/database/")[1]?.split("/") ?? [];
    const list = of === "roles" ? d.roles : d.users;
    const u = list.find((one) => one.name === name);
    const body = request.method === "DELETE" || renews ? undefined : await request.json();
    server.asked.push({ path: url.pathname.replace("/api/v1", "") + url.search, body });
    const keep = (one: DatabaseUser) => {
      one.secret = `${a.name}.${one.name}`;
      const known = server.secrets.find((s) => s.name === one.secret);
      if (known) for (const use of known.uses) use.stale = true;
      else
        server.secrets.push({
          name: one.secret,
          group: d.project,
          uses: (one.apps ?? []).map((app) => ({ app, variables: ["DATABASE_URL"], stale: true })),
          value: `secret-de-${one.name}`,
          created_at: at,
          changed_at: at,
        });
      return one;
    };
    if (!name) {
      const kind = of === "roles" ? ("role" as const) : ("user" as const);
      const made = databaseUser({ kind, ...body });
      list.push(made);
      return json(kind === "user" ? keep(made) : made, 201);
    }
    if (!u) return fail(404, "not_found");
    if (renews) return json(keep(u));
    if (request.method === "PATCH") return json(Object.assign(u, body));
    list.splice(list.indexOf(u), 1);
    return new Response(null, { status: 204 });
  };

  const answer = async (request: Request): Promise<Response> => {
    const url = new URL(request.url);
    const path = decodeURIComponent(url.pathname.replace("/api/v1", ""));
    const asks = request.method === "DELETE" && url.searchParams.get("dry_run") === "true";
    if (request.method !== "GET" && !asks) server.requests.push(`${request.method} ${path}${url.search}`);
    if (server.down) throw new TypeError("Failed to fetch");
    const session = () => ({
      actor: server.actor,
      role: server.role,
      expires_at: at,
      ...(server.actor.kind === "account" && { totp: server.totp, recovery_codes: server.totp ? 10 : 0 }),
    });
    const enter = (actor: Actor, role: Role) => {
      Object.assign(server, { session: true, actor, role });
      return json(session(), 201);
    };
    const nothing = () => new Response(null, { status: 204 });
    if (path === "/access")
      return json({ node: server.outside ? "" : "noeud-1", setup: !!server.setup, outside: server.outside });
    if (path === "/setup") {
      const body = await request.json();
      if (!server.setup) return fail(403, "forbidden");
      if (body.code !== server.setup) return fail(401, "unauthorized");
      server.setup = "";
      return enter({ kind: "account", name: body.name }, "admin");
    }
    if (path === "/invitation") {
      const body = await request.json();
      if (!server.invitation || body.token !== server.invitation) return fail(401, "unauthorized");
      if (request.method === "POST") return json({ name: "dora", role: "operator", expires_at: at });
      server.invitation = "";
      return enter({ kind: "account", name: "dora" }, "operator");
    }
    if (path === "/session" && request.method === "POST") {
      const body = await request.json();
      if (body.token !== undefined) {
        return body.token === server.token
          ? enter({ kind: "admin_token" }, "admin")
          : fail(401, "unauthorized");
      }
      const account = server.accounts.find((a) => a.name === body.account);
      if (!account || body.password !== server.password) return fail(401, "unauthorized");
      if (server.outside && !server.totp) return fail(403, "totp_required");
      if (server.totp && !body.code) return fail(401, "code_required");
      if (server.totp && body.code !== "123456" && body.code !== "aaaa-bbbb")
        return fail(401, "unauthorized");
      return enter({ kind: "account", name: account.name }, account.role);
    }
    if (!server.session) return fail(401, "unauthorized");
    if (path === "/session") {
      if (request.method === "DELETE") {
        server.session = false;
        return nothing();
      }
      return json(session());
    }
    if (path.startsWith("/session/")) {
      const body = await request.json();
      const proof = body.current ?? body.password;
      if (proof !== undefined && proof !== server.password) return fail(403, "forbidden");
      if (path === "/session/password") {
        server.password = body.new;
        return nothing();
      }
      if (path === "/session/totp/off") {
        server.totp = false;
        return nothing();
      }
      if (request.method === "POST") {
        const key = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP";
        return json({
          key,
          uri: `otpauth://totp/VirtualFleet%20noeud-1:camille?secret=${key}&issuer=VirtualFleet`,
        });
      }
      if (body.code !== "123456") return fail(400, "invalid_request");
      server.totp = true;
      return json({ codes: Array.from({ length: 10 }, (_, i) => `abcd-efg${i}`) });
    }
    const administration = [
      "accounts",
      "tokens",
      "approvals",
      "audit",
      "images",
      "security",
      "firewall",
    ].includes(path.split("/")[1] ?? "");
    if (administration && server.role !== "admin") return fail(403, "forbidden");
    if (path === "/audit") {
      server.auditSearches.push(url.search);
      const [refused, before] = [
        url.searchParams.get("result") === "refused",
        url.searchParams.get("before"),
      ];
      const q = url.searchParams.get("q");
      const actions = url.searchParams.getAll("action");
      const who = url.searchParams.get("actor");
      const fit = server.audit
        .filter((e) => !who || e.actor.name === who)
        .filter((e) => !q || e.target?.includes(q) || actions.includes(e.action));
      const left = fit
        .filter((e) => !refused || e.result === "refused")
        .filter((e) => !before || e.id < +before);
      const actors = [...new Map(server.audit.map((e) => [JSON.stringify(e.actor), e.actor])).values()];
      return json({
        items: left.slice(0, 50),
        next: left.length > 50 ? left[49]?.id : undefined,
        total: fit.length,
        refused: fit.filter((e) => e.result === "refused").length,
        actors,
      });
    }
    if (path.startsWith("/accounts")) {
      const [, , name, invite] = path.split("/");
      const invited = (account: Account) =>
        json({ account, token: "LINK", path: "/invitation#LINK", expires_at: "2099-01-01T12:00:00Z" }, 201);
      if (!name) {
        if (request.method === "GET") return json({ items: server.accounts });
        const body = await request.json();
        if (server.accounts.some((a) => a.name === body.name)) return fail(409, "name_taken");
        const account: Account = {
          ...body,
          state: "invited",
          totp: false,
          created_at: at,
          invited_until: "2099-01-01T12:00:00Z",
        };
        server.accounts.push(account);
        return invited(account);
      }
      const account = server.accounts.find((a) => a.name === name);
      if (!account) return fail(404, "not_found");
      if (invite) return invited(account);
      if (request.method === "DELETE") {
        server.accounts = server.accounts.filter((a) => a !== account);
        return nothing();
      }
      account.role = (await request.json()).role;
      if (server.actor.name === name) server.role = account.role;
      return json(account);
    }
    if (path.startsWith("/approvals")) {
      const [, , id, answer] = path.split("/");
      if (!id) return json({ items: server.approvals });
      const found = server.approvals.find((a) => a.id === id);
      if (!found) return fail(404, "not_found");
      if (!answer) return json(found);
      if (found.status !== "waiting") return fail(409, "approval_closed");
      Object.assign(found, { decided_at: at, decided_by: server.actor });
      if (answer === "refuse") {
        found.status = "refused";
        found.reason = (await request.json()).reason;
      } else if (found.target === "changed") found.status = "outdated";
      else Object.assign(found, { status: "done", operation: "op-1" });
      return json(found);
    }
    if (path.startsWith("/tokens")) {
      const name = path.split("/")[2];
      if (name) {
        server.tokens = server.tokens.filter((x) => x.name !== name);
        return nothing();
      }
      if (request.method === "GET") return json({ items: server.tokens });
      const { days, ...body } = await request.json();
      server.changes.push({ ...body, days });
      const token: Token = {
        ...body,
        created_at: at,
        ...(days && { expires_at: new Date(Date.now() + days * 86400_000).toISOString() }),
      };
      server.tokens.push(token);
      return json({ token, secret: "virtualfleet_SECRET" }, 201);
    }
    if (path === "/node") {
      const engines = [
        { engine: "docker", available: true, installed: true, version: "29.1" },
        { engine: "libvirt", available: false, installed: server.libvirt, error: "no socket" },
      ];
      return json({ name: "noeud-1", address: "192.168.1.10", version: "v1", engines });
    }
    if (path === "/load") return json(server.load);
    if (path === "/alerts") return json({ items: server.alerts });
    if (path === "/security") return json(server.security);
    if (path.startsWith("/security/points/")) {
      if (server.refusal) return fail(409, "conflict", server.refusal);
      const point = server.security.points.find((p) => p.id === path.split("/")[3]);
      if (!point) return fail(404, "not_found");
      point.accepted =
        request.method === "DELETE"
          ? undefined
          : { reason: (await request.json()).reason, by: server.actor, at, current: true };
      return json(point);
    }
    if (path === "/firewall/translation") {
      const { rules = [], ...rest } = server.firewall.config;
      return json({
        config: {
          ...rest,
          driver: url.searchParams.get("driver"),
          rules: rules.filter((r) => !r.foreign),
        },
        lost: rules.flatMap((r) => r.foreign ?? []),
      });
    }
    if (path === "/firewall/log")
      return json({
        items: [
          {
            at,
            passed: false,
            enter: "eth0",
            from: "198.51.100.9",
            to: "203.0.113.7",
            protocol: "tcp",
            port: 3306,
          },
        ],
      });
    if (path === "/firewall/keep" || path === "/firewall/undo") {
      if (path.endsWith("keep") && server.oldConnections-- > 0) return fail(409, "old_connection");
      const trial = server.firewall.trial;
      server.firewall = {
        ...server.firewall,
        trial: path.endsWith("keep") || !trial ? undefined : { ...trial, phase: "undone", cause: "canceled" },
      };
      return json(server.firewall);
    }
    if (path === "/firewall" || path === "/firewall/check") {
      if (request.method === "GET") return json(server.firewall);
      const body: Schemas["FirewallChange"] = await request.json();
      if (server.refusal) return fail(400, "invalid_request", server.refusal);
      if (path.endsWith("check")) return json(server.firewallPlan);
      if (body.password !== server.password) return fail(403, "forbidden");
      if (server.totp && !body.code) return fail(401, "code_required");
      server.changes.push(body.config);
      server.firewall = {
        ...server.firewall,
        config: body.config,
        revision: `${body.revision}+`,
        trial: { id: "t1", phase: "waiting", remaining: 110, started: at },
      };
      return json(server.firewall, 202);
    }
    if (path === "/updates/install") {
      const body: Schemas["UpdateInstall"] = await request.json();
      if (server.working)
        return fail(409, "operation_in_progress", "wait until it ends", { busy: server.working });
      if (url.searchParams.has("dry_run")) return json({ actions: ["install"] });
      if (body.password !== server.password) return fail(403, "forbidden");
      if (server.totp && !body.code) return fail(401, "code_required");
      if (server.totp && body.code !== "123456") return fail(403, "forbidden", "", { wrong: "code" });
      const from = server.updates.version.replace("v", "");
      server.updates.attempt = { from, to: body.version, phase: "downloading", started_at: at };
      return json(server.updates, 202);
    }
    if (path === "/updates/check") server.updates = { ...server.updates, ...server.found };
    if (path.startsWith("/updates"))
      return json({ ...server.updates, automatic: server.settings.check_updates });
    if (path === "/sharing") {
      if (request.method === "PATCH") {
        const body: Schemas["SharingChange"] = await request.json();
        server.changes.push(body);
        if (server.refusal) return fail(409, server.refusal, "refused");
        const { statistics, errors } = body;
        server.sharing = {
          ...server.sharing,
          ...(statistics !== undefined && { statistics: statistics ? "on" : "off", ask: false }),
          ...(errors !== undefined && { errors }),
        };
      }
      return json(server.sharing);
    }
    if (path === "/report") {
      if (request.method === "GET") return json(server.draft);
      server.changes.push(await request.json());
      return server.refusal ? fail(502, server.refusal, "refused") : new Response(null, { status: 204 });
    }
    if (path === "/settings") {
      if (request.method === "PATCH") {
        const body = await request.json();
        server.changes.push(body);
        if (server.refusal) return fail(409, server.refusal, "refused");
        const { host, certificate: c, open } = body.interface ?? {};
        const source = c ? (c.auto ? "auto" : c.chain ? "own" : "virtualfleet") : undefined;
        const before = server.settings.interface;
        server.settings = {
          interface: {
            ...before,
            ...(host !== undefined && { host }),
            ...(open !== undefined && { open }),
            ...(source && {
              source,
              certificate: source === "virtualfleet" ? undefined : { auto: !!c.auto, state: "pending" },
            }),
          },
          history_days: body.history_days ?? server.settings.history_days,
          console_idle_minutes: body.console_idle_minutes ?? server.settings.console_idle_minutes,
          check_updates: body.check_updates ?? server.settings.check_updates,
          build_cache_limit: body.build_cache_limit ?? server.settings.build_cache_limit,
          visits_months: body.visits_months ?? server.settings.visits_months,
          visits_limit: body.visits_limit ?? server.settings.visits_limit,
          visits_places: body.visits_places ?? server.settings.visits_places,
          heartbeat: beat(server.settings.heartbeat, body.heartbeat),
          alerts: { ...server.settings.alerts, ...body.alerts },
        };
      }
      return json(server.settings);
    }
    if (path.endsWith("/history")) {
      if (path.startsWith("/entrypoints")) {
        const series = [
          history("requests", 340),
          history("errors", 3.4),
          history("active", 60),
          history("latency", 0.05),
        ];
        return json({ from: at, step: 300, series });
      }
      const memory = path.startsWith("/instances") ? GiB / 2 : 11 * GiB;
      const series = path.startsWith("/storage")
        ? [history("used", 60 * GiB)]
        : [
            history("cpu", 2),
            history("memory", memory),
            history("network_in", 4e6),
            history("network_out", 1e6),
          ];
      return json({ from: at, step: 300, series });
    }
    if (path === "/operations") return json({ items: server.operations });
    if (path.startsWith("/bridges")) {
      const [name = "", settle] = path.split("/").slice(2);
      const { trial } = server.bridges;
      if (request.method === "GET") return json(server.bridges);
      if (server.refusal) return fail(409, server.refusal, "refused");
      const waits = { phase: "waiting", remaining: 90 } as const;
      if (settle === "undo" && trial) server.bridges.trial = { ...trial, phase: "undone", cause: "canceled" };
      else if (settle && trial)
        server.bridges = {
          items:
            trial.action === "create"
              ? [{ name, card: trial.card, manager: "ifupdown", files: [], networks: [], created_at: at }]
              : [],
        };
      else if (request.method === "DELETE" && new URL(request.url).searchParams.has("dry_run"))
        return json({ actions: [], warnings: server.warnings });
      else if (request.method === "DELETE")
        server.bridges.trial = { bridge: String(name), card: "enp3s0", action: "remove", ...waits };
      else {
        const { card = "enp3s0", accept_firewall } = (await request.json()) as Schemas["BridgeCreate"];
        const { warnings } = server;
        if (new URL(request.url).searchParams.has("dry_run")) return json({ actions: [], warnings });
        if (warnings.length && !accept_firewall) return fail(400, "rules name the card", "invalid");
        server.bridges.trial = { bridge: "vfbr0", card, action: "create", ...waits };
      }
      return json(server.bridges, settle ? 200 : 202);
    }
    if (path === "/networks") {
      if (request.method === "POST") {
        const body = (await request.json()) as Schemas["NetworkCreate"];
        if (server.refusal) return fail(409, server.refusal, "refused");
        const engine = body.type === "vm" ? "libvirt" : "docker";
        const made: Network = {
          ...body,
          engine,
          ownership: "managed",
          subnets: [body.range ?? "", body.range6 ?? ""].filter(Boolean),
          members: [],
        };
        server.networks.push(made);
        return json(made, 201);
      }
      return json({
        items: server.networks,
        cards: [
          { name: "enp3s0", addresses: ["192.168.1.20/24"], gateway: "192.168.1.1" },
          { name: "wlp2s0", addresses: ["192.168.1.21/24"], wireless: true },
        ],
        free_range: "10.84.1.0/24",
        free_range6: "fd84:1:2:1::/64",
      });
    }
    if (path.startsWith("/networks/")) {
      server.networks = server.networks.filter((n) => `/networks/${n.name}` !== path);
      return nothing();
    }
    if (path === "/secrets") {
      if (server.role !== "admin") return fail(403, "forbidden");
      return json({ items: server.secrets.map(({ value, ...rest }) => rest) });
    }
    const ofGroup = /^\/groups\/([^/]+)\/secrets(?:\/([^/]+))?(?:\/(value|relaunch))?$/.exec(path);
    if (ofGroup) {
      const [, of = "", name, verb] = ofGroup;
      if (server.refusal && request.method !== "GET") return fail(409, "conflict", server.refusal);
      const shown = ({ value, ...rest }: SharedSecret & { value: string }) => rest;
      if (!name) {
        const body = (await request.json()) as Schemas["SharedSecretCreate"];
        server.asked.push({ path, body });
        const made = { ...body, group: of, created_at: at, changed_at: at, uses: [] };
        server.secrets.push(made);
        return json(shown(made), 201);
      }
      const s = server.secrets.find((one) => one.group === of && one.name === name);
      if (!s) return fail(404, "not_found");
      if (verb === "value") return json({ value: s.value });
      if (request.method === "DELETE") {
        server.secrets = server.secrets.filter((one) => one !== s);
        return nothing();
      }
      const body = await request.json();
      server.asked.push({ path, body });
      if (verb === "relaunch") {
        const { instances = [], apps = [] } = body as { instances?: string[]; apps?: string[] };
        for (const u of s.uses) {
          if (instances.includes(u.instance ?? "") || apps.includes(u.app ?? "")) u.stale = false;
        }
        return json({ operations: [], releases: [] }, 202);
      }
      if (body.value) for (const u of s.uses) u.stale = true;
      return json(shown(Object.assign(s, body)));
    }
    if (path === "/groups" || path.startsWith("/groups/")) {
      const [, , name, verb] = path.split("/");
      const members = (of?: string) =>
        server.instances.filter((i) => i.ownership === "managed" && i.group === of);
      const describe = (g: Group): Group => {
        const list = members(g.name);
        const sum = (key: "vcpu" | "memory") => list.reduce((n, i) => n + (i[key] ?? 0), 0);
        const usage = { vcpu: sum("vcpu"), memory: sum("memory"), disk: 0, instances: list.length };
        return { ...g, usage, running: list.filter((i) => i.state === "running").length };
      };
      const dry = url.searchParams.get("dry_run") === "true";
      if (request.method !== "GET" && !dry && server.refusal)
        return fail(409, "quota_exceeded", server.refusal);
      if (!name) {
        if (request.method === "GET") return json({ items: server.groups.map(describe) });
        const made = group(await request.json());
        server.groups.push(made);
        return json(made, 201);
      }
      const g = server.groups.find((one) => one.name === name);
      if (!g) return fail(404, "not_found");
      if (request.method === "DELETE") {
        server.groups = server.groups.filter((one) => one !== g);
        return nothing();
      }
      const running = members(name).filter((i) => i.state === "running");
      if (verb === "copy") {
        const body = await request.json();
        const copy = { ...g, name: body.name };
        server.asked.push({ path, body });
        server.groups.push(copy);
        return json({ group: copy, operations: [] }, 202);
      }
      if (verb) {
        if (dry) return json({ actions: [], interrupts: running.map((i) => i.name) });
        const action = verb as "start" | "stop" | "restart";
        const concerned = action === "start" ? members(name).filter((i) => i.state !== "running") : running;
        const items = await Promise.all(concerned.map((i) => act(i, action).json()));
        return json({ items }, 202);
      }
      const body = await request.json();
      const moves = body.isolated !== undefined && running.length > 0;
      if (dry) return json({ actions: [], interrupts: moves ? running.map((i) => i.name) : [] });
      if (moves && url.searchParams.get("restart") !== "true") return fail(409, "restart_needed");
      server.asked.push({ path: `${path}${url.search}`, body });
      const ruled = server.projects.find((p) => p.name === name);
      if (ruled && body.isolated !== undefined) ruled.isolated = body.isolated;
      return json({ group: Object.assign(g, body), operations: [] }, 202);
    }
    if (path === "/adoptions/check") return json(planOf(server.instances, await request.json()));
    if (path === "/adoptions") {
      if (request.method === "GET") return json({ items: server.adoptions });
      const body = (await request.json()) as Schemas["AdoptionCreate"];
      if (server.refusal) return fail(409, "operation_in_progress", server.refusal);
      const plan = planOf(server.instances, body);
      const made: Schemas["Adoption"] = {
        id: `a${server.adoptions.length + 1}`,
        group: plan.group,
        status: "running",
        undoing: false,
        can_undo: true,
        created_at: at,
        items: plan.items.map((i) => ({
          name: i.as,
          former: i.name,
          type: i.type,
          recreated: i.recreated,
          status: "waiting",
        })),
      };
      server.adoptions.unshift(made);
      return json(made, 202);
    }
    if (path.startsWith("/adoptions/")) {
      const [, , id, verb] = path.split("/");
      const a = server.adoptions.find((one) => one.id === id);
      if (!a) return fail(404, "not_found");
      if (verb) {
        a.status = "running";
        a.undoing = verb === "undo";
        for (const i of a.items) i.failure = undefined;
      }
      return json(a, verb ? 202 : 200);
    }
    if (path === "/pools") {
      if (request.method === "POST") {
        const body = await request.json();
        server.pools.push({ ...body, ownership: "managed", active: true, volumes: 0, available: GiB });
        return json(server.pools.at(-1), 201);
      }
      return json({ items: server.pools });
    }
    if (path.startsWith("/pools/")) {
      server.pools = server.pools.filter((p) => `/pools/${p.name}` !== path);
      return nothing();
    }
    if (path === "/github-apps") {
      server.asked.push({ path, body: await request.json() });
      return json({ url: "about:blank", manifest: "{}", state: "etat" });
    }
    if (path === "/github-apps/finish") {
      const body = await request.json();
      server.asked.push({ path, body });
      if (body.state !== "etat") return fail(400, "invalid_request", "begin again");
      const made = forge({
        name: "hub",
        type: "github",
        url: "https://github.com",
        app: true,
        install_url: "https://github.com/apps/virtualfleet-x/installations/new",
      });
      server.forges.push(made);
      return json(made, 201);
    }
    if (path === "/forges") return json({ items: server.forges });
    if (path.startsWith("/forges/")) {
      const [name = "", list] = path.slice("/forges/".length).split("/");
      if (list) {
        const text = url.searchParams.get("search") ?? "";
        return json({ items: server.repositories.filter((r) => r.name.includes(text)), more: false });
      }
      const others = server.forges.filter((f) => f.name !== name);
      if (request.method === "DELETE") {
        server.forges = others;
        return nothing();
      }
      const body = await request.json();
      server.asked.push({ path, body });
      if (server.refusal) return fail(400, "invalid_request", server.refusal);
      const kept = forge({ name, type: body.type, url: body.url ?? "https://github.com" });
      server.forges = [...others, kept];
      return json(kept);
    }
    if (path === "/scripts") return json({ items: server.scripts });
    if (path.startsWith("/scripts/")) {
      const name = decodeURIComponent(path.slice("/scripts/".length));
      const others = server.scripts.filter((s) => s.name !== name);
      if (request.method === "DELETE") {
        server.scripts = others;
        return nothing();
      }
      const body = (await request.json()) as Schemas["ScriptChange"];
      if (server.refusal) return fail(400, "invalid_request", server.refusal);
      const kept: Script = { name, inputs: [], changed_at: at, ...body };
      server.scripts = [...others, kept];
      return json(kept);
    }
    if (path === "/routines") {
      const last = (r: Routine) => ({ ...r, last: server.executions[r.name]?.[0] });
      return json({ items: server.routines.map(last) });
    }
    if (path.startsWith("/routines/")) {
      const [name = "", list, number, action] = path
        .slice("/routines/".length)
        .split("/")
        .map(decodeURIComponent);
      const others = server.routines.filter((r) => r.name !== name);
      const known = server.routines.find((r) => r.name === name);
      if (request.method === "PUT") {
        const body = (await request.json()) as Schemas["RoutineChange"];
        server.asked.push({ path, body });
        if (server.refusal) return fail(400, "invalid_request", server.refusal);
        // As the server does, it never gives a secret back.
        const inputs = inputsIn(body.text);
        const values = { ...body.values };
        for (const i of inputs) if (i.secret) delete values[i.name];
        const kept = routine({ ...known, ...body, name, inputs, values });
        server.routines = [...others, kept];
        return json(kept);
      }
      if (!known) return fail(404, "not_found");
      server.executions[name] ??= [];
      const executions = server.executions[name];
      if (action === "cancel") {
        const one = executions.find((e) => e.number === Number(number));
        if (one) one.status = "canceled";
        return new Response(null, { status: 202 });
      }
      if (list === "run") {
        const made: Execution = {
          number: executions.length + 1,
          cause: "demand",
          by: "lea",
          status: "running",
          created_at: at,
          started_at: at,
        };
        executions.unshift(made);
        return json(made, 202);
      }
      if (list === "executions") return json({ items: executions });
      if (request.method === "DELETE") {
        server.routines = others;
        return nothing();
      }
      return json({ ...known, last: executions[0] });
    }
    if (path === "/dns-accesses") return json({ items: server.dnsAccesses });
    if (path.startsWith("/dns-accesses/")) {
      const [name = "", list] = path.slice("/dns-accesses/".length).split("/");
      if (list) return json({ items: server.openedDomains });
      const others = server.dnsAccesses.filter((a) => a.name !== name);
      if (request.method === "DELETE") {
        server.dnsAccesses = others;
        return nothing();
      }
      const body = await request.json();
      server.asked.push({ path, body });
      if (body.consumer_key === "refusée") return fail(400, "invalid_request", "OVH refuses these keys");
      const kept: DnsAccess = { name, type: body.type, region: body.region, changed_at: at, domains: [] };
      server.dnsAccesses = [...others, kept];
      return json(kept);
    }
    if (path === "/domains") return json({ items: server.domains });
    if (path.startsWith("/domains/")) {
      const name = path.slice("/domains/".length);
      const others = server.domains.filter((d) => d.name !== name);
      if (request.method === "DELETE") {
        server.asked.push({ path: path + url.search, body: undefined });
        server.domains = others;
        return json({ actions: [] });
      }
      const body = await request.json();
      server.asked.push({ path, body });
      const kept = domain({ name, ...body });
      server.domains = [...others, kept];
      return json(kept);
    }
    if (path === "/subdomains") return json({ items: server.subdomains });
    if (path.startsWith("/subdomains/")) {
      const [host = "", repair] = path.slice("/subdomains/".length).split("/");
      const others = server.subdomains.filter((d) => d.host !== host);
      const known = server.subdomains.find((d) => d.host === host);
      if (repair && known) {
        server.asked.push({ path, body: undefined });
        known.state = "online";
        known.problem = undefined;
        return json(known);
      }
      if (request.method === "DELETE") {
        server.subdomains = others;
        return json({ actions: [] });
      }
      const body = await request.json();
      server.asked.push({ path, body });
      const addresses = server.foreign[host];
      if (addresses) return fail(409, "domain_in_use", "it is not ours", { host, addresses });
      const kept = subdomain({ host, ...known, ...body, inherits: !body.leads_to });
      server.subdomains = [...others, kept];
      return json(kept);
    }
    const [, area, one, verb] = path.split("/").map(decodeURIComponent);
    if (path === "/channels") return json({ items: server.channels });
    if (area === "channels") {
      if (request.method === "POST") {
        server.asked.push({ path, body: undefined });
        return server.refusal ? fail(400, "invalid_request", server.refusal) : nothing();
      }
      const others = server.channels.filter((c) => c.name !== one);
      if (request.method === "DELETE") {
        server.channels = others;
        return nothing();
      }
      const body = (await request.json()) as Schemas["ChannelChange"];
      if (server.refusal) return fail(400, "invalid_request", server.refusal);
      server.asked.push({ path, body });
      const { url: _, secret, mail, ...rest } = body;
      const kept: Channel = {
        name: String(one),
        target: mail?.to.join(", ") ?? rest.chat ?? "discord.com",
        signed: !!secret,
        kinds: [],
        only_new: false,
        paused: false,
        language: "en",
        sent_at: at,
        ...rest,
        ...(mail && { mail }),
      };
      server.channels = [...others, kept];
      return json(kept);
    }
    if (path === "/snapshots") {
      const of = url.searchParams.get("instance");
      return json({ items: server.snapshots.filter((s) => !of || s.instance === of) });
    }
    if (verb === "snapshots") {
      const vm = server.instances.find((i) => i.name === one) ?? instance({ name: String(one), type: "vm" });
      if (url.searchParams.get("dry_run") === "true") {
        if (server.refusal) return fail(409, "read_only", server.refusal);
        return json({ actions: ["revert"], interrupts: [one] });
      }
      const [, , , , name] = path.split("/").map(decodeURIComponent);
      if (request.method === "DELETE") {
        server.snapshots = server.snapshots.filter((s) => s.name !== name);
        return act(vm, "drop-snapshot");
      }
      const body = await request.json();
      server.asked.push({ path, body });
      if (name) return act(vm, "revert");
      server.snapshots.unshift(snapshot({ name: body.name, instance: vm.name, current: true }));
      return act(vm, "snapshot");
    }
    if (path === "/backups") {
      const of = url.searchParams.get("instance");
      return json({ items: server.backups.filter((b) => !of || b.instance === of) });
    }
    if (path === "/backup-key") {
      server.keySaved = true;
      return json({ key: "AGE-SECRET-KEY-PQ-1TEST" });
    }
    if (path === "/catalog") return json({ items: server.catalog });
    if (path === "/backup-destinations") {
      return json({ items: server.destinations, key_saved: server.keySaved });
    }
    if (path === "/backup-schedules") return json({ items: server.schedules });
    if (path === "/state" || verb === "backups") {
      const body = await request.json();
      server.asked.push({ path, body });
      const made = backup({
        id: `0000-new${server.backups.length}`,
        state: path === "/state",
        instance: path === "/state" ? "virtualfleet-state" : one,
        status: "waiting",
        size: 0,
        destination: body.destination,
      });
      server.backups.unshift(made);
      return json(made, 202);
    }
    if (area === "backups") {
      const b = server.backups.find((x) => x.id === one);
      if (!b) return fail(404, "not_found");
      if (request.method === "DELETE") {
        server.backups = server.backups.filter((x) => x !== b);
        return nothing();
      }
      if (verb === "check") return json(b, 202);
      if (verb === "files") {
        if (request.method === "POST") {
          server.asked.push({ path, body: undefined });
          server.files.state = "reading";
          return json({ ...server.files, path: "/", items: [], total: 0 }, 202);
        }
        const at = url.searchParams.get("path") || "/";
        if (server.files.state !== "ready") {
          const read = server.files.state === "reading" ? server.files.read : undefined; // nobody has asked yet
          return json({ ...server.files, read, path: at, items: [], total: 0 });
        }
        const items = server.files.items[at];
        if (!items) return fail(404, "not_found", `this backup has nothing at ${at}`);
        return json({ state: "ready", path: at, items, total: server.files.total ?? items.length });
      }
      if (verb !== "restore") return json(b);
      const body = await request.json();
      const target = body.name ?? b.instance;
      if (url.searchParams.get("dry_run") === "true") {
        if (server.refusal) return fail(409, "read_only", server.refusal);
        return json({
          actions: ["restore"],
          interrupts: body.name ? [] : [b.instance],
          warnings: body.name ? [] : ["a reminder of the server"],
        });
      }
      server.asked.push({ path, body });
      return act(
        server.instances.find((i) => i.name === target) ?? instance({ name: target }),
        body.name ? "create" : "recover",
      );
    }
    if (area === "backup-destinations") {
      if (verb === "scan") return json({ found: 2, unreadable: 1 });
      const others = server.destinations.filter((d) => d.name !== one);
      if (request.method === "DELETE") {
        server.destinations = others;
        return nothing();
      }
      const body = await request.json();
      server.asked.push({ path, body });
      const { access_key, secret_key, ...s3 } = body.s3 ?? {};
      const made = body.s3
        ? destination({
            name: one ?? "",
            path: `s3://${s3.endpoint.replace(/^https?:\/\//, "")}/${s3.bucket}`,
            s3: { region: "garage", ...s3 },
            mount: undefined,
            free: undefined,
            capacity: undefined,
          })
        : destination({ name: one ?? "", path: body.path });
      server.destinations = [...others, made];
      return json(made, 201);
    }
    if (area === "backup-schedules") {
      if (verb === "run") return new Response(null, { status: 202 });
      const others = server.schedules.filter((s) => s.name !== one);
      if (request.method === "DELETE") {
        server.schedules = others;
        return nothing();
      }
      const body = await request.json();
      server.asked.push({ path, body });
      const kept: BackupSchedule = {
        name: one ?? "",
        all: false,
        except: [],
        groups: [],
        instances: [],
        next_run_at: "2026-12-23T02:00:00Z",
        ...body,
      };
      server.schedules = [...others, kept];
      return json(kept);
    }
    if (path === "/registries") return json({ items: server.registries });
    if (path.startsWith("/registries/")) {
      const host = decodeURIComponent(path.slice("/registries/".length));
      const others = server.registries.filter((r) => r.host !== host);
      if (request.method === "DELETE") {
        server.registries = others;
        return nothing();
      }
      const { username, password } = await request.json();
      if (password !== "bon") return fail(400, "invalid_request", `${host} refuses this account`);
      const kept = { host, username, changed_at: at };
      server.registries = [...others, kept];
      return json(kept);
    }
    if (path === "/stored-images/check") {
      server.images = server.images.map((i) => ({
        ...i,
        update: i.name === "nginx:1.29" ? "available" : "current",
      }));
      return json({ items: server.images, warnings: ["no published version was found for site:dev"] });
    }
    if (path === "/build-cache") {
      if (request.method === "DELETE") {
        const project = url.searchParams.get("project") ?? undefined;
        const all = url.searchParams.get("all") === "true";
        server.buildCache = server.buildCache.map((c) =>
          c.project === project ? { ...c, size: all ? 0 : c.size - c.own, own: 0 } : c,
        );
        return server.cacheGoing ? new Response(null, { status: 202 }) : nothing();
      }
      return json({ items: server.buildCache, limit: server.settings.build_cache_limit });
    }
    if (path === "/stored-images/update") {
      const { name } = await request.json();
      const image = server.images.find((i) => i.name === name && i.outdated?.length);
      if (!image) return fail(400, "invalid_request", `no container runs an older version of ${name}`);
      if (url.searchParams.get("dry_run")) return json({ actions: [], interrupts: image.outdated });
      server.images = server.images.map((i) => (i === image ? { ...i, outdated: undefined } : i));
      return json({ items: [] }, 202);
    }
    if (path === "/stored-images/old") {
      server.images = server.images.filter((i) => i.update !== "old" || i.used_by.length);
      return nothing();
    }
    if (path === "/stored-images") {
      if (request.method === "POST") {
        const { type, name } = await request.json();
        server.images = server.images.filter((i) => i.name !== name);
        server.images.push({ type, name, id: name, version: "", state: "downloading", used_by: [] });
        return new Response(null, { status: 202 });
      }
      if (request.method === "DELETE") {
        server.images = server.images.filter((i) => i.id !== url.searchParams.get("id"));
        return nothing();
      }
      return json({ items: server.images });
    }
    if (path === "/images") {
      const q = url.searchParams.get("q") ?? "";
      server.searches.push(`${url.searchParams.get("type")} ${q}`);
      if (server.searchDown) return fail(503, "engine_unavailable", "Docker Hub does not answer");
      if (url.searchParams.get("type") === "vm") {
        const items = [
          { name: "debian-13", title: "Debian 13", user: "debian" },
          { name: "rocky-10", title: "Rocky Linux 10", user: "rocky" },
        ];
        return json({ items: items.filter((i) => i.name.includes(q)) });
      }
      const tags = ["latest", "1.31.2", "1.30.9"].map((tag) => ({ name: `nginx:${tag}` }));
      if (q.startsWith("nginx:")) return json({ items: tags.filter((i) => i.name.startsWith(q)) });
      const items = [
        { name: "nginx", description: "Official build of Nginx.", official: true },
        { name: "someone/ng" },
      ];
      return json({ items: items.filter((i) => i.name.includes(q)) });
    }
    if (path === "/volumes") {
      if (request.method === "POST") {
        const body = (await request.json()) as Schemas["VolumeCreate"];
        if (server.refusal) return fail(400, "invalid_request", server.refusal);
        server.volumes.push({
          ...body,
          engine: "docker",
          kind: "volume",
          ownership: "managed",
          used_by: [],
          ...(body.pool && { path: `/srv/${body.pool}/virtualfleet-volumes/${body.name}` }),
        });
        return json(server.volumes.at(-1), 201);
      }
      return json({ items: server.volumes });
    }
    if (path.startsWith("/volumes/")) {
      server.volumes = server.volumes.filter((v) => `/volumes/${v.name}` !== path);
      return nothing();
    }
    if (path === "/instances" && request.method === "POST") {
      const body = (await request.json()) as InstanceCreate;
      server.created.push(body);
      if (server.refusal) return fail(400, "invalid_request", server.refusal);
      const parent = body.name.includes("/") ? body.name.split("/")[0] : undefined;
      const { scripts, values, ...rest } = body;
      const created = instance({
        ...rest,
        scripts: scripts?.map((script, n) => ({ number: n + 1, script, status: "waiting" })),
        parent,
        group: body.group ?? "default",
        state: "creating",
      });
      server.instances.push(created);
      return act(created, "create");
    }
    // A name may hold a « / », written %2F.
    const [, section, name, action, other] = url.pathname
      .replace("/api/v1", "")
      .split("/")
      .map(decodeURIComponent);
    if (section === "entrypoints") {
      const body =
        ["POST", "PATCH"].includes(request.method) && action !== "certificate" ? await request.json() : {};
      if (name === "check") return json({ items: server.checks });
      if (Object.keys(body).length) server.changes.push(body);
      if (server.refusal && request.method !== "GET") return fail(409, "local_state", server.refusal);
      const merge = (e: Entrypoint, change: EntrypointChange) => {
        const { certificate, password, ...rest } = change;
        Object.assign(
          e,
          rest,
          password !== undefined && { password: !!password },
          certificate && { certificate: { auto: !!certificate.auto, state: "pending" } },
        );
        return e;
      };
      if (!name) {
        if (request.method === "GET") {
          return json({
            items: server.entrypoints,
            busy_ports: server.busyPorts,
            authority: "Let's Encrypt",
          });
        }
        const made = merge(entrypoint({ name: body.name, target: body.entrypoint.target }), body.entrypoint);
        server.entrypoints.push(made);
        return json(made, 201);
      }
      const e = server.entrypoints.find((one) => one.name === name);
      if (!e) return fail(404, "not_found");
      if (request.method === "PATCH") {
        if ("maintenance" in body) e.state = body.maintenance ? "maintenance" : "serving";
        return json(merge(e, body));
      }
      if (action === "visits") {
        const v = server.visits[e.name] ?? noVisits;
        if (request.method === "DELETE") {
          delete server.visits[e.name];
          return nothing();
        }
        if (other) {
          const visitor = v.visitors.find((w) => w.id === other);
          if (!visitor) return fail(404, "not_found");
          const steps = v.latest
            .filter((s) => s.visitor === other)
            .map((s, n) => ({ time: s.time, path: s.path, ...(!n && { begins: true }) }));
          return json({ visitor, steps });
        }
        return json({ ...v, counting: !!e.visits });
      }
      if (action === "certificate") {
        e.certificate = { auto: true, state: "pending" };
        return json(e, 202);
      }
      if (action === "instances") {
        for (const i of e.instances) {
          if (i.name !== other) continue;
          i.paused = request.method === "PUT";
          i.state = i.paused ? "draining" : "receiving";
        }
        return json(e);
      }
      if (request.method === "DELETE") {
        server.entrypoints = server.entrypoints.filter((one) => one !== e);
        return json({ actions: [] });
      }
      return json(e);
    }
    if (section === "repositories") {
      const { repository, compose } = await request.json();
      if (name === "outline") {
        const file = compose ?? server.outline.compose_files[0];
        return json({ ...server.outline, ...(file && { compose: file }) });
      }
      return repository.includes("absent")
        ? fail(400, "invalid_request", "the repository does not exist, or it is private")
        : json(server.refs);
    }
    if (section === "projects") {
      if (!name) {
        if (request.method === "GET") return json({ items: server.projects });
        const { vm, ...rest } = (await request.json()) as Schemas["ProjectCreate"];
        server.asked.push({ path, body: { ...rest, vm } });
        const made: Project = {
          ...rest,
          isolated: server.groups.find((g) => g.name === rest.name)?.isolated ?? rest.isolated ?? true,
          apps: [],
          created_at: at,
          ...(vm && { vm: { name: `${rest.name}-vm`, state: "creating", runs_vms: true } }),
        };
        server.projects.push(made);
        if (!server.groups.some((g) => g.name === made.name))
          server.groups.push(group({ name: made.name, project: true, isolated: made.isolated }));
        return json(made, 201);
      }
      const project = server.projects.find((p) => p.name === name);
      if (!project) return fail(404, "not_found");
      if (request.method === "DELETE") {
        server.projects = server.projects.filter((p) => p !== project);
        return nothing();
      }
      const body = await request.json();
      server.asked.push({ path, body });
      if (server.refusal) return fail(400, "invalid_request", server.refusal);
      if (action === "installations") {
        if (server.installRefusal) return fail(400, "invalid_request", server.installRefusal);
        const asked = body as Schemas["Installation"];
        const template = server.catalog.find((c) => c.name === asked.template);
        if (!template) return fail(400, "invalid_request", "no app of the catalog has this name");
        const first = release({
          number: 1,
          status: "building",
          commit: "",
          branch: asked.line,
          tag: template.lines.find((l) => l.line === asked.line)?.version,
          finished_at: undefined,
        });
        server.releases[asked.name] = [first];
        const made = app({
          name: asked.name,
          project: name,
          repository: "",
          branch: "",
          trigger: "manual",
          template: asked.template,
          line: asked.line,
          args: asked.answers,
          domain: asked.domain,
          latest: first,
        });
        project.apps.push(made);
        return json(made, 201);
      }
      if (action !== "apps") return json(Object.assign(project, body));
      const first = release({ number: 1, status: "building", finished_at: undefined, image: undefined });
      server.releases[body.name] = [first];
      const { settings, secrets, args, links, shared_secrets, ...rest } = body as Schemas["AppCreate"];
      const made = app({
        ...rest,
        secret_names: Object.keys(secrets ?? {}),
        shared_secrets: shared_secrets as Record<string, string> | undefined,
        project: name,
        latest: first,
      });
      project.apps.push(made);
      return json(made, 201);
    }
    if (section === "apps") {
      const child = Object.values(server.previews)
        .flatMap((p) => p.items)
        .find((i) => i.app?.name === name)?.app;
      if (child && request.method === "GET")
        return action === "releases" ? json({ items: server.releases[child.name] ?? [] }) : json(child);
      const project = server.projects.find((p) => p.apps.some((a) => a.name === name));
      const found = project?.apps.find((a) => a.name === name);
      if (!project || !found) return fail(404, "not_found");
      if (action === "database") return inDatabase(found, request, url);
      const list = server.releases[found.name] ?? [];
      const add = (over: Partial<Release>) => {
        const made = release({
          number: (list[0]?.number ?? 0) + 1,
          status: "building",
          finished_at: undefined,
          ...over,
        });
        server.releases[found.name] = [made, ...list];
        found.latest = made;
        return json(made, 202);
      };
      if (action === "previews-password") {
        if (request.method === "PUT") {
          const body = (await request.json()) as Schemas["PreviewsPassword"];
          server.asked.push({ path, body });
          server.previewsPassword = body.password || "choisi-par-virtualfleet";
        }
        return json({ password: server.previewsPassword });
      }
      if (action === "previews") {
        server.previews[found.name] ??= previews();
        const now = server.previews[found.name] as Previews;
        if (request.method === "GET") return json(now);
        if (server.refusal) return fail(400, "invalid_request", server.refusal);
        if (request.method === "PATCH") {
          const { variables, databases, triggers, ...rest } = (await request.json()) as PreviewsChange;
          server.asked.push({ path, body: { ...rest, triggers, variables, databases } });
          Object.assign(now.triggers, triggers);
          now.databases = now.databases.map((d) => ({ ...d, ...databases?.find((c) => c.name === d.name) }));
          Object.assign(now, rest);
          const given = Object.keys(variables ?? {}).filter((v) => variables?.[v] !== null);
          now.missing = now.missing.filter((v) => !given.includes(v));
          now.variables = [...now.variables.filter((v) => variables?.[v] !== null), ...given];
          found.previews = now.enabled;
          return json(now);
        }
        if (!other) {
          server.asked.push({ path, body: await request.json() });
          return json(now);
        }
        server.asked.push({ path, body: `${request.method}${new URL(request.url).search}` });
        const one = now.items.find((i) => i.key === other);
        if (!one) return fail(404, "not_found");
        if (request.method === "DELETE") {
          one.app = undefined;
          one.until = undefined;
          one.reason = "left";
          return nothing();
        }
        return json(now);
      }
      if (action === "suggestions") {
        const body = (await request.json()) as Schemas["SuggestionAnswers"];
        server.asked.push({ path, body });
        if (server.refusal) return fail(400, "invalid_request", server.refusal);
        const done = [...(body.accept ?? []), ...(body.ignore ?? [])];
        found.suggestions = found.suggestions?.filter(
          (s) => !done.some((a) => a.kind === s.kind && a.name === s.name),
        );
        if (body.accept?.length) add({});
        return json(found);
      }
      if (action === "access") {
        return json({
          url: found.domain && `https://${found.domain}`,
          values: [
            {
              name: "PASSWORD",
              label: { fr: "Mot de passe", en: "Password" },
              value: "s3cr3t-0123",
              secret: true,
            },
          ],
          gives: [
            { name: "DATABASE_URL", value: "postgresql://app:s3cr3t-0123@base:5432/app", secret: true },
          ],
        } satisfies Schemas["AppAccess"]);
      }
      if (action === "update") {
        const body = (await request.json()) as Schemas["AppUpdateStart"];
        server.asked.push({ path, body });
        if (server.refusal) return fail(409, "conflict", server.refusal);
        const to = found.updates?.find((u) => u.line === (body.line ?? found.line));
        found.line = to?.line;
        found.updates = [];
        return add({ commit: "", branch: to?.line ?? "", tag: to?.version });
      }
      if (action === "hook") return json({ path: "/api/v1/hooks/SECRET" });
      if (action === "deploy") {
        const text = await request.text();
        if (text) {
          server.asked.push({ path, body: JSON.parse(text) });
          found.offer = undefined;
        }
      }
      if (action === "deploy") return server.refusal ? fail(409, "conflict", server.refusal) : add({});
      if (action === "releases") {
        const [step] = url.pathname.split("/").slice(-1);
        const one = list.find((r) => String(r.number) === other);
        if (!other) return json({ items: list });
        if (!one) return fail(404, "not_found");
        if (step === "restore")
          return add({ restores: one.number, message: one.message, commit: one.commit });
        if (step === "cancel") {
          one.status = "canceled";
          found.latest = found.live;
          return json(one, 202);
        }
        return server.logsRefusal ? fail(400, "invalid_request", server.logsRefusal) : json({ items: [] });
      }
      if (request.method === "PATCH") {
        const body = await request.json();
        server.asked.push({ path, body });
        if (server.refusal) return fail(400, "invalid_request", server.refusal);
        const { secrets, args, links, ...rest } = body as Schemas["AppChange"];
        if (args && found.template) found.args = { ...found.args, ...(args as Record<string, string>) };
        if (links) {
          found.links = links.map((l) => ({
            ...l,
            variables: ["DATABASE_URL", "PGHOST"].map((v) => (l.prefix ?? "") + v),
          }));
        }
        return json(Object.assign(found, rest));
      }
      if (url.searchParams.get("dry_run") === "true")
        return json({ actions: [], volumes: found.instance ? [`${found.name}-data`] : [] });
      project.apps = project.apps.filter((a) => a !== found);
      const held = server.instances.find((i) => i.name === found.instance);
      return held ? act(held, "delete") : nothing();
    }
    if (section === "alerts") {
      const alert = server.alerts.find((a) => a.id === name);
      if (!alert) return fail(404, "not_found");
      alert.seen_at = request.method === "PUT" ? at : undefined;
      return json(alert);
    }
    if (section === "operations") {
      if (server.cuts-- > 0) throw new TypeError("Failed to fetch");
      const op = server.operations.find((o) => o.id === name);
      if (!op) return fail(404, "not_found");
      await new Promise((done) => setTimeout(done, 50));
      finish(op);
      return json(op);
    }
    if (section === "instances" && !name) return json({ items: server.instances, warnings: server.warnings });
    const found = server.instances.find((i) => i.name === name);
    if (section !== "instances" || !found) return fail(404, "not_found", `no instance is named "${name}"`);
    if (action === "scaling") {
      const scaling = server.scalings[found.name] ?? scalingOf(found.name);
      if (request.method === "GET") return json(scaling);
      const change = (await request.json()) as ScalingChange;
      server.changes.push(change);
      server.scalings[found.name] = {
        ...scaling,
        auto: change.auto,
        instances: change.auto
          ? scaling.instances
          : [
              found.name,
              ...Array.from({ length: change.replicas ?? 0 }, (_, n) => `${found.name}-replica-${n}`),
            ],
      };
      return json({ scaling: server.scalings[found.name], operations: [] }, 202);
    }
    if (action === "scripts") {
      if (request.method === "GET") return json({ items: [] });
      if (server.refusal) return fail(409, "busy", server.refusal);
      for (const r of found.scripts ?? []) if (r.status !== "succeeded") r.status = "waiting";
      return json({ items: found.scripts ?? [] }, 202);
    }
    if (action === "logs") {
      return server.logsRefusal ? fail(400, "invalid_request", server.logsRefusal) : json({ items: [] });
    }
    if (request.method === "GET") {
      return json({ ...found, operations: server.operations.filter((o) => o.instance === name) });
    }
    if (request.method === "PATCH")
      return changing(found, url, (await request.json()) as Schemas["InstanceChange"]);
    if (action === "clone" || action === "drift") {
      const body = await request.json();
      if (url.searchParams.get("dry_run") === "true") {
        const accepts = action === "drift" && body.choice === "accept";
        const [now, wanted] = [GiB / 4, GiB / 2];
        const changes = [
          accepts
            ? { setting: "memory", before: wanted, after: now, effect: "live" }
            : { setting: "memory", before: now, after: wanted, effect: "recreate" },
        ];
        return json({ actions: [], changes: found.state === "absent" ? [] : changes, interrupts: [] });
      }
      server.asked.push({ path, body });
      if (server.refusal) return fail(409, "local_state", server.refusal);
      if (action === "clone") {
        const copy = instance({ ...found, group: found.group, ...body, state: "creating" });
        server.instances.push(copy);
        return act(copy, "clone");
      }
      found.drift = undefined;
      return body.choice === "accept" ? nothing() : act(found, "restore");
    }
    if (url.searchParams.get("dry_run") === "true") {
      const within = server.instances.filter((i) => i.parent === found.name && i.state === "running");
      return json({
        actions: [found, ...within].map((i) => `${action} ${i.name}`),
        unlisted: found.engines?.some((e) => e.state === "failed"),
        interrupts: within.map((i) => i.name),
        volumes: request.method === "DELETE" ? server.owned : undefined,
      });
    }
    return act(found, request.method === "DELETE" ? "delete" : (action as Operation["action"]));
  };

  const real = {
    fetch: globalThis.fetch,
    EventSource: globalThis.EventSource,
    WebSocket: globalThis.WebSocket,
  };
  globalThis.fetch = (input, init) => answer(new Request(input, init));
  globalThis.EventSource = FakeEventSource as unknown as typeof EventSource;
  FakeEventSource.open.clear();
  // Vite has its own, in the same page.
  globalThis.WebSocket = new Proxy(real.WebSocket, {
    construct: (target, [url, protocol]) =>
      String(url).includes("/api/v1/") ? new FakeConsole(url, protocol) : new target(url, protocol),
  });
  FakeConsole.all = [];
  return Object.assign(server, { stop: () => Object.assign(globalThis, real) });
}
