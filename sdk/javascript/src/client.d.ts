// Written by "make generate" from api/openapi.yaml. Do not edit.
import { Core, type OrNull, type RequestOptions } from "./core.js";

export type Role = "viewer" | "operator" | "admin";

/**
 * `account`: a person. `token`: an API token. `admin_token`: the
 * administration token of the node. `local`: the socket of the node, with
 * the name of the system account. `routine`: a script, with the name of its
 * routine. `virtualfleet`: VirtualFleet itself. `anonymous`: someone who has not
 * logged in. `agent`: an AI agent, with the name of its token.
 */
export type ActorKind = "account" | "token" | "agent" | "admin_token" | "local" | "routine" | "virtualfleet" | "anonymous";

/**
 * `waiting`: nobody has answered. `running`: accepted, and being done. `done`:
 * the server took it, and `operation` goes on by itself. `failed`: the server
 * refused it, as `error` says. `expired`: nobody answered in 24 hours.
 * `outdated`: things changed since, so nothing was done.
 */
export type ApprovalStatus = "waiting" | "running" | "done" | "failed" | "refused" | "expired" | "outdated";

/**
 * `running`: the operation has not ended. `refused`: the role does not allow
 * it, or the login is wrong. `failed`: it could not be done.
 */
export type AuditResult = "done" | "running" | "refused" | "failed";

export type InstanceType = "vm" | "ctr";

/**
 * `managed`: created by VirtualFleet. `external`: read-only. `orphan`: carries
 * VirtualFleet's marker but is unknown to its state, so it is read-only too.
 */
export type Ownership = "managed" | "external" | "orphan";

/**
 * `absent`: known to VirtualFleet but missing from the engine. `unknown`: the
 * engine does not answer.
 */
export type InstanceState = "creating" | "running" | "paused" | "restarting" | "stopping" | "stopped" | "failed" | "absent" | "unknown";

export type Engine = "docker" | "libvirt";

/** Engines that did not answer. The list is then incomplete. One that is not installed is only there when an instance needs it. */
export type Warnings = Array<string>;

/**
 * `screen` is what a VM displays, `serial` the text console of a VM and
 * `shell` a new terminal in a container.
 */
export type ConsoleMode = "screen" | "serial" | "shell";

/**
 * What happens to what comes in to a port that no rule names. `partly`: it
 * depends on who comes, or cannot be told. Absent when the node has no such
 * address.
 */
export type FirewallVerdict = "open" | "closed" | "partly";

/**
 * From where something can be reached. `node`: only from the node and its
 * instances. `local`: from the local network or a VPN. `internet`: from everywhere.
 */
export type SecurityZone = "node" | "local" | "internet";

/**
 * `stopped`: an instance stopped without having been asked to, `health`: its
 * health check fails, `drift`: it is no longer as asked, `storage`: a storage
 * is almost full, `memory`: the node lacks memory, `operation`: the last one of
 * an instance failed, `certificate`: it is refused, or expires soon,
 * `entrypoint`: no instance answers behind it, or it cannot listen,
 * `deployment`: the last version of an app did not go online,
 * `repository`: the one of an app cannot be read, `version`: a new one waits
 * for someone, `script`: one failed in a new VM, `routine`: its last execution
 * failed, `subdomain`: its
 * records cannot be changed, or were changed at the provider,
 * `firewall`: it does not protect the VMs that ask for it, `backup`: the
 * last one failed, one is damaged, or a schedule cannot run, `channel`:
 * the notifications no longer go through it, `suggestion`: the
 * Dockerfile of an app asks for settings that it does not have,
 * `connections`: a PostgreSQL of the catalog has almost all those that it
 * accepts, `image`: containers do not run the latest version of their
 * images. There is one for all of them. `security`: something serious exposes
 * the node. There is one too. `approval`: an AI agent asks for
 * something, and waits for a person.
 */
export type AlertKind = "stopped" | "health" | "drift" | "storage" | "memory" | "operation" | "certificate" | "entrypoint" | "deployment" | "repository" | "version" | "script" | "routine" | "subdomain" | "firewall" | "backup" | "channel" | "suggestion" | "connections" | "image" | "approval" | "security";

/** Cores in use. Absent until there are two measures to compare. */
export type CpuLoad = number;

export type HistoryPeriod = "1h" | "24h" | "30d" | "1y" | "all";

/**
 * `conn` counts the requests in progress or waiting, `cpu` and `mem` are in
 * percent of the limit of the instance, or of the node without one. `out`
 * and `in` are what is sent to the clients and received from them, in
 * Mbit/s. `lat` is what 95 % of the requests do not exceed, in ms.
 */
export type Measure = "conn" | "cpu" | "mem" | "out" | "in" | "lat";

export type EntrypointProtocol = "https" | "http" | "tcp" | "udp";

/**
 * `sticky` keeps a client on the same instance, thanks to a cookie, or to
 * its address in TCP and UDP. It is the default in UDP, and `least-conn` elsewhere.
 */
export type BalancingAlgorithm = "least-conn" | "round-robin" | "weighted" | "sticky";

/** What happens to the requests when every instance is full. */
export type Overflow = "queue" | "reject";

export type VisitSpan = "7d" | "30d" | "90d" | "12mo" | "all";

export type OperationAction = "create" | "start" | "stop" | "restart" | "delete" | "change" | "clone" | "restore" | "adopt" | "settle" | "release" | "backup" | "recover" | "snapshot" | "revert" | "drop-snapshot";

/**
 * `nat` reaches the Internet through the node. `isolated` does not: its
 * instances only reach each other. On a `bridge`, each instance has an
 * address of the local network.
 */
export type NetworkKind = "nat" | "isolated" | "bridge";

/** `deny` stops without an answer, `reject` with one. `limit` allows, unless an address comes back more than 6 times in 30 seconds. */
export type FirewallAction = "allow" | "deny" | "reject" | "limit";

/** `in`: to the node, or to the port that a container publishes. `out`: from the node. `forward`: through the node, to another machine. */
export type FirewallDirection = "in" | "out" | "forward";

export type FirewallFamily = "ipv4" | "ipv6";

export type VolumeKind = "volume" | "disk" | "iso" | "image";

/**
 * How a running instance is copied. `pause`: frozen for the time of a copy for a
 * container, for an instant for a VM. `stop`: stopped, for the cleanest copy. `live`:
 * nothing stops, and a file that changes meanwhile may be damaged in the copy.
 */
export type BackupMode = "pause" | "stop" | "live";

/** `mariadb` stands for MySQL too. */
export type DatabaseEngine = "postgresql" | "mariadb";

/** `lost`: libvirt no longer has it. `unknown`: libvirt does not answer. */
export type SnapshotStatus = "ready" | "busy" | "lost" | "unknown";

export type Weekday = "monday" | "tuesday" | "wednesday" | "thursday" | "friday" | "saturday" | "sunday";

/**
 * What the script may do with `vfctl`, which it finds in its own container. `viewer`:
 * read. `operator`: also start, stop, save and deploy, but neither create, nor
 * delete, nor read a secret. Nothing at all when absent.
 */
export type RoutineRole = "viewer" | "operator";

export type RoutineEvent = "alert_opened" | "alert_ended" | "deployment_succeeded" | "deployment_failed" | "backup_succeeded" | "backup_failed";

export type DnsProvider = "ovh" | "cloudflare" | "godaddy" | "hostinger" | "ionos" | "hetzner" | "gandi" | "infomaniak" | "scaleway" | "route53" | "google" | "azure" | "digitalocean";

/** The part of OVH that has the account. The other providers have none. */
export type DnsRegion = "eu" | "ca";

/** Addresses, or `ipv4` and `ipv6` for those of the node on the Internet, which VirtualFleet follows. */
export type LeadsTo = Array<string>;

export type ForgeKind = "github" | "gitea" | "gitlab";

export type ChannelType = "webhook" | "discord" | "email" | "ntfy" | "telegram" | "slack";

export type Language = "en" | "fr";

/**
 * What makes a new version: a `commit` on the branch, a new `tag`, a `release`
 * published on the forge, or only a person with `manual`.
 */
export type Trigger = "commit" | "tag" | "release" | "manual";

/**
 * `port`: the one that the program listens on, `argument`: of the build,
 * `variable`: of the container, `volume`: that it keeps data in.
 */
export type SuggestionKind = "port" | "argument" | "variable" | "volume";

/**
 * What reaches out of a container: every power on the node, its paths, the socket
 * of Docker, its network, its devices, capabilities of Linux, or the ports of the
 * node. Without `node_ports` a version is deployed all the same, and its ports
 * stay inside.
 */
export type Right = "privileged" | "host_paths" | "docker_socket" | "host_network" | "devices" | "capabilities" | "node_ports";

/**
 * What the files of Compose of a project may ask for. A version that asks for
 * more fails, with what it lacks in `missing`.
 */
export type Rights = Array<Right>;

export type AppHealth = "starting" | "healthy" | "unhealthy";

export type PreviewKind = "pull" | "branch" | "tag" | "commit";

/**
 * What the database of a preview begins with. `empty`: nothing. `production`: a copy
 * of the data of the app, that whoever pushes a branch can then read. `staging`: all the
 * previews share the data of another app, which stay. `staging-copy`: each one has a
 * copy of them. `script`: what an SQL script of the repository puts there.
 */
export type PreviewDatabaseMode = "empty" | "production" | "staging" | "staging-copy" | "script";

/**
 * What someone may do with the whole database, the tables to come included: read,
 * also write, or also change the tables themselves.
 */
export type DatabaseProfile = "none" | "read" | "write" | "owner";

/** `previous` was online, `skipped` waited until a later one took its place. */
export type ReleaseStatus = "waiting" | "building" | "deploying" | "live" | "previous" | "failed" | "skipped" | "canceled";

export interface Actor {
  kind: ActorKind;
  /** Of the account, the token or the system account. */
  name?: string;
}

export interface Access {
  /** The name of the node. */
  node: string;
  /** There is no account yet: `setUp` creates the first one. */
  setup: boolean;
  /**
   * This address is open to the Internet: an account needs the double
   * authentication, and neither the administration token nor an invitation
   * works. The name of the node is empty.
   */
  outside?: boolean;
}

export interface Setup {
  code: string;
  name: string;
  password: string;
}

export interface SetupCode {
  code: string;
}

/** Either an account with its password, or the administration token. */
export interface SessionOpen {
  account?: string;
  password?: string;
  /** From the authenticator app, or a recovery code. */
  code?: string;
  token?: string;
}

export interface Session {
  actor: Actor;
  role: Role;
  /** Absent when the caller has no session but a token, or uses the local socket. */
  expires_at?: string;
  /** The double authentication of the account is on. */
  totp?: boolean;
  /** The recovery codes that are left. */
  recovery_codes?: number;
  agent?: AgentLimits;
}

/**
 * Only for an AI agent. What it also needs the approval of a person for, besides
 * creating, changing and deleting.
 */
export interface AgentLimits {
  /** To deploy, to go back to a version and to start a preview. */
  ask_to_deploy: boolean;
  /** To start, stop and restart, to take an instance out of the traffic or put it back, and to cancel. */
  ask_to_operate: boolean;
}

export interface PasswordChange {
  current: string;
  new: string;
}

export interface PasswordProof {
  password: string;
}

export interface TotpKey {
  /** To type in the app. */
  key: string;
  /** The same key as an otpauth:// address, for a QR code. */
  uri: string;
}

export interface TotpCode {
  code: string;
}

export interface RecoveryCodes {
  /** Each one replaces a code of the app once. */
  codes: Array<string>;
}

export interface Account {
  name: string;
  role: Role;
  /** `invited`: no password yet. `expired`: the invitation was not accepted in time. */
  state: "active" | "invited" | "expired";
  /** The double authentication is on. */
  totp: boolean;
  created_at: string;
  last_login_at?: string;
  /** The end of the invitation that waits for an answer. */
  invited_until?: string;
}

export interface AccountList {
  items: Array<Account>;
}

export interface AccountCreate {
  /** Lowercase letters, digits and hyphens, 31 at most. Starts with a letter. */
  name: string;
  role: Role;
}

export interface AccountChange {
  role: Role;
}

export interface Invitation {
  account: Account;
  token: string;
  /** The page of the web interface where it is accepted. */
  path: string;
  expires_at: string;
}

export interface InvitationToken {
  token: string;
}

export interface Invited {
  name: string;
  role: Role;
  expires_at: string;
}

export interface InvitationAccept {
  token: string;
  password: string;
}

export interface Token {
  name: string;
  role: Role;
  /** It is for an AI agent, which needs the approval of a person for most changes. */
  agent?: boolean;
  /** This agent also needs one to deploy. */
  ask_to_deploy?: boolean;
  /** This agent also needs one to start, stop and restart. */
  ask_to_operate?: boolean;
  /** The account that created it. Absent when it was created on the node itself. */
  owner?: string;
  created_at: string;
  /** Absent when it never expires. */
  expires_at?: string;
  /** To the minute. */
  last_used_at?: string;
}

export interface TokenList {
  items: Array<Token>;
}

export interface TokenCreate {
  /** As for an account. */
  name: string;
  role: Role;
  /** How long it works. 90 by default, 0 for a token that never expires. */
  days?: number;
  /**
   * For an AI agent. Whatever its role, it only reads, starts, stops, restarts
   * and deploys by itself. As an administrator, it may also ask for the rest.
   */
  agent?: boolean;
  /** With `agent`: it also asks before it deploys. */
  ask_to_deploy?: boolean;
  /**
   * With `agent`: it also asks before it starts, stops or restarts, takes an
   * instance out of the traffic or puts it back, and cancels a deployment or a
   * routine.
   */
  ask_to_operate?: boolean;
}

export interface TokenCreated {
  token: Token;
  secret: string;
}

/** Something that an AI agent asks for, and that a person accepts or refuses. */
export interface Approval {
  id: string;
  /** The name of its token. */
  agent: string;
  /** The operationId of the request. */
  action: string;
  /** What it is about, as in the audit log. */
  target?: string;
  method: string;
  /** With its parameters, from the root of the API. */
  path: string;
  /** What the request holds, all of it. An agent cannot give a password, nor another secret. */
  body?: Record<string, unknown>;
  plan: Plan;
  status: ApprovalStatus;
  created_at: string;
  expires_at: string;
  decided_at?: string;
  decided_by?: Actor;
  /** Why it was refused. */
  reason?: string;
  /** The operation that it started. */
  operation?: string;
  /** Why it failed. */
  error?: string;
}

export interface ApprovalList {
  items: Array<Approval>;
}

export interface ApprovalRefusal {
  /** The agent reads it. */
  reason?: string;
}

export interface AuditEntry {
  id: number;
  time: string;
  actor: Actor;
  role?: Role;
  /** The operationId of the request, or `closeConsole`. `askApproval` when an AI agent had to ask for it. */
  action: string;
  /** What it was about: an instance, an entrypoint, an account... */
  target?: string;
  result: AuditResult;
  /** Why it was refused or failed, as the code of an Error. */
  code?: string;
  message?: string;
  /** The operation that it started. */
  operation?: string;
  via: "web" | "cli" | "api" | "socket";
  /** The IP address of the caller. */
  address?: string;
  /** The parameters that matter. Never a secret. */
  details?: Record<string, string>;
}

export interface AuditList {
  items: Array<AuditEntry>;
  /** What to give as `before` for the next page. Absent on the last one. */
  next?: number;
  /** How many entries fit the filters, `result` aside. */
  total: number;
  /** How many of them were refused. */
  refused: number;
  /** Everyone that the log knows. */
  actors: Array<Actor>;
}

export interface Node {
  name: string;
  /** Its private address, in IPv4, on its way to the Internet. Absent when it has none. */
  address?: string;
  version: string;
  engines: Array<EngineStatus>;
}

export interface EngineStatus {
  engine: Engine;
  available: boolean;
  /** False on a node that has no such engine: nothing is wrong, unless it has instances for it. */
  installed: boolean;
  version?: string;
  error?: string;
}

export interface Instance {
  name: string;
  type: InstanceType;
  ownership: Ownership;
  state: InstanceState;
  /** Empty for an external instance. */
  group: string;
  /** VirtualFleet's identifier. */
  id?: string;
  engine_id?: string;
  /** Docker Compose project. */
  project?: string;
  image?: string;
  /** 0 means no limit. */
  vcpu?: number;
  /** 0 means no limit. */
  memory?: number;
  addresses?: Array<string>;
  ports?: Array<Port>;
  /**
   * How the real state and settings differ from the wanted ones. Never corrected on
   * its own. It only counts the environment variables, which may be secret.
   */
  drift?: string;
  /** Absent without a health check. */
  health?: "starting" | "healthy" | "unhealthy";
  created_at?: string;
  /** The instance that this one is a replica of, if any. */
  origin?: string;
  /** The container whose network this one uses, if any. */
  holder?: string;
  /** The instance that this one runs in, if any. Its name then starts with the one of its parent, such as home/mqtt. */
  parent?: string;
  /** The types of the instances that VirtualFleet can create inside it. */
  inside?: Array<InstanceType>;
  description?: string;
  tags?: Array<string>;
  /** It cannot be deleted. */
  protected?: boolean;
  /** Some of its settings wait for its next start. */
  pending?: boolean;
  /**
   * The database of this container, that nothing exports before its backups yet.
   * Give it to `backup_export`, or `none` to refuse.
   */
  exportable?: DatabaseEngine;
}

export interface InstanceList {
  items: Array<Instance>;
  warnings?: Warnings;
}

export interface InstanceDetail {
  name: string;
  type: InstanceType;
  ownership: Ownership;
  state: InstanceState;
  /** Empty for an external instance. */
  group: string;
  /** VirtualFleet's identifier. */
  id?: string;
  engine_id?: string;
  /** Docker Compose project. */
  project?: string;
  image?: string;
  /** 0 means no limit. */
  vcpu?: number;
  /** 0 means no limit. */
  memory?: number;
  addresses?: Array<string>;
  ports?: Array<Port>;
  /**
   * How the real state and settings differ from the wanted ones. Never corrected on
   * its own. It only counts the environment variables, which may be secret.
   */
  drift?: string;
  /** Absent without a health check. */
  health?: "starting" | "healthy" | "unhealthy";
  created_at?: string;
  /** The instance that this one is a replica of, if any. */
  origin?: string;
  /** The container whose network this one uses, if any. */
  holder?: string;
  /** The instance that this one runs in, if any. Its name then starts with the one of its parent, such as home/mqtt. */
  parent?: string;
  /** The types of the instances that VirtualFleet can create inside it. */
  inside?: Array<InstanceType>;
  description?: string;
  tags?: Array<string>;
  /** It cannot be deleted. */
  protected?: boolean;
  /** Some of its settings wait for its next start. */
  pending?: boolean;
  /**
   * The database of this container, that nothing exports before its backups yet.
   * Give it to `backup_export`, or `none` to refuse.
   */
  exportable?: DatabaseEngine;
  wanted_state?: InstanceState;
  /** What VirtualFleet was asked for. Only for an administrator, since it may hold secrets. */
  settings?: InstanceSettings;
  started_at?: string;
  restart?: string;
  /** How many times the restart policy has started the container again. */
  restarts?: number;
  last_exit?: Exit;
  networks?: Array<Attachment>;
  volumes?: Array<Mount>;
  usage?: Usage;
  /**
   * The account of a VM, or the one that runs the program of a
   * container. Absent when it is not known, or root in a container.
   */
  user?: string;
  /** The engines that it runs, for VirtualFleet to manage the instances inside it. */
  engines?: Array<InnerEngine>;
  /**
   * Whether the account of a VM has a password: without one, its consoles let nobody in. Absent when VirtualFleet
   * did not make this account, as in a VM that was adopted or that started from an ISO.
   */
  password_login?: boolean;
  /**
   * Whether the QEMU guest agent answers in a VM that runs. `none`: the
   * VM has no channel for it. Without it, the access cannot change.
   */
  guest_agent?: "ready" | "silent" | "none";
  /**
   * The consoles that the caller can open when it runs. An instance
   * that VirtualFleet does not manage has none.
   */
  consoles?: Array<ConsoleMode>;
  /** The scripts that it was created with, in order. */
  scripts?: Array<ScriptRun>;
  /** Latest operations, most recent first. */
  operations?: Array<Operation>;
  /** Latest engine events since the server started, most recent first. */
  events?: Array<Event>;
}

export interface InnerEngine {
  type: InstanceType;
  engine: Engine;
  /**
   * `off` when the instance is stopped, `failed` when its engine does not
   * answer. A VM that did not get what it needs when it was created must
   * run the script of `GET /instances/{name}/setup` once.
   */
  state: "ready" | "off" | "failed";
  error?: string;
}

export interface Image {
  /** What `image` takes at the creation. */
  name: string;
  /** VM only: the name of the system. */
  title?: string;
  /** Written by the author of the image. */
  description?: string;
  /** Containers only: an official image of Docker Hub. */
  official?: boolean;
  /** VM only: the account that the image creates by itself. */
  user?: string;
}

export interface ImageList {
  items: Array<Image>;
}

/** How the program of a container ended. Absent while it runs, and for a VM. */
export interface Exit {
  /** 0 when the program ended without an error. */
  code: number;
  out_of_memory?: boolean;
  at: string;
}

export interface LogLine {
  /** Absent for a VM. */
  time?: string;
  source: "stdout" | "stderr";
  /** May hold terminal escape sequences. Cut after 16 KiB. */
  text: string;
}

export interface LogList {
  items: Array<LogLine>;
}

export interface Attachment {
  name: string;
  address?: string;
  mac?: string;
  /** VM only. The address that the network keeps for this card. It may only take it at its next start. */
  reserved?: string;
  /** VM only. The address that its system was given when it was created. */
  fixed?: string;
}

export interface Usage {
  /** CPU time used since the start. */
  cpu_seconds?: number;
  memory?: number;
  /** Space taken by the disks of a VM. */
  disk?: number;
}

export interface Security {
  /** When the ports and the firewalls were read. */
  checked_at: string;
  /** The programs are not known: the service that looks as root is not installed. */
  nameless: boolean;
  /** Why the node could not be looked at. Its ports are then missing. */
  problem?: string;
  /** Those of the node that the whole Internet may reach. */
  public_addresses: Array<string>;
  firewall: NodeFirewall;
  /** Why the firewall of the VMs does not work. Absent when it does. */
  vm_firewall_problem?: string;
  /** What answers on the node, from the most exposed. */
  ports: Array<ExposedPort>;
  networks: Array<ExposedNetwork>;
  vms: Array<GuardedVM>;
  /** What should be corrected, from the worst. Those that are accepted come last. */
  points: Array<SecurityPoint>;
  warnings?: Array<string>;
}

export interface NodeFirewall {
  /** The program that holds the rules, such as `ufw`, `firewalld`, `nftables` or `iptables`. Absent when there is none. */
  manager?: string;
  ipv4?: FirewallVerdict;
  ipv6?: FirewallVerdict;
  /** Why its rules cannot be read. */
  problem?: string;
}

export interface ExposedPort {
  protocol: "tcp" | "udp";
  port: number;
  /** Where it answers. `0.0.0.0` and `::` are all the addresses of the node. */
  addresses: Array<string>;
  /** The only interface where it answers, when there is one. */
  link?: string;
  /** Absent when it is not known. */
  program?: string;
  /** The service of systemd that runs it. */
  unit?: string;
  /** The container that answers. */
  instance?: string;
  /** The one that answers, such as `PostgreSQL`. */
  database?: string;
  /** Those on this port. */
  entrypoints?: Array<string>;
  /** The web interface of VirtualFleet answers on it. */
  interface?: boolean;
  zone: SecurityZone;
  /** Not everybody of the zone may reach it, or it is not sure. */
  partly?: boolean;
  /** A firewall closes it to others, who could reach it otherwise. */
  filtered?: boolean;
}

export interface ExposedNetwork {
  name: string;
  engine: Engine;
  kind?: NetworkKind;
  /** Its instances may be reached without going through the node. */
  direct: boolean;
}

export interface GuardedVM {
  name: string;
  managed: boolean;
  /** The firewall of VirtualFleet refuses what comes in. */
  guarded: boolean;
  /** The ports that it lets in. */
  open?: Array<string>;
  /** The networks where others reach it without going through the node. */
  direct: Array<string>;
}

/** Something to correct. Only what suits its kind is present. */
export interface SecurityPoint {
  /** It stays the same as long as the point is about the same thing. */
  id: string;
  /**
   * `database_exposed`: others than the node reach it. `docker_exposed`: others
   * may give orders to Docker. `vm_unguarded`: every port of a VM can be
   * reached. `container_control`: it has as much power as the root of the
   * node. `entrypoint_plain`: it is public, without HTTPS.
   * `admin_without_totp`: an administrator has no double authentication.
   * `token_endless`: a token of an administrator never ends.
   * `update_available`: of VirtualFleet. `images_behind`: containers do not run
   * the latest version of their images. `node_unfiltered`: the node has a
   * public address and no firewall.
   */
  kind: "database_exposed" | "docker_exposed" | "vm_unguarded" | "container_control" | "entrypoint_plain" | "admin_without_totp" | "token_endless" | "update_available" | "images_behind" | "node_unfiltered";
  severity: "high" | "medium" | "low";
  instance?: string;
  type?: InstanceType;
  entrypoint?: string;
  account?: string;
  token?: string;
  /** That answers, when it is not in an instance. */
  program?: string;
  database?: string;
  /** Such as `5432/tcp`. */
  ports?: Array<string>;
  zone?: SecurityZone;
  /** Not everybody of the zone, or it is not sure. */
  partly?: boolean;
  networks?: Array<string>;
  /** `docker`: it has the socket of Docker. */
  power?: "privileged" | "docker";
  /** The one that can be installed. */
  version?: string;
  images?: Array<string>;
  accepted?: RiskAcceptance;
}

export interface RiskAcceptance {
  reason: string;
  by: Actor;
  at: string;
  /** False once the situation changed: the point is to correct again. */
  current: boolean;
}

/** Something that deserves a look. Only what suits its kind is present. */
export interface Alert {
  id: string;
  kind: AlertKind;
  since: string;
  seen_at?: string;
  instance?: string;
  type?: InstanceType;
  storage?: string;
  /** Why the instance stopped. Absent when nothing tells. */
  reason?: "out_of_memory" | "error" | "crash";
  exit_code?: number;
  /** The instance came back by itself. */
  restarted?: boolean;
  /** Time of the last stop. */
  last_at?: string;
  drift?: string;
  /** Of notifications. */
  channel?: string;
  /** Absent from an alert of kind `certificate` or `entrypoint` when it is about the web interface. */
  entrypoint?: string;
  action?: OperationAction;
  /** What went wrong. */
  error?: string;
  /** Of a certificate. Absent when there is none. */
  expires_at?: string;
  percent?: number;
  threshold?: number;
  app?: string;
  script?: string;
  routine?: string;
  /** The number of the one that failed. */
  execution?: number;
  /** Of the backups. Alone, it is the schedule that cannot run. */
  schedule?: string;
  /** Where the backup was going. */
  destination?: string;
  /** The version that failed. */
  release?: number;
  /** Of a subdomain. */
  host?: string;
  /**
   * The serious ones of the security, each with its kind, a space, then what it is
   * about. Only administrators have them.
   */
  points?: Array<string>;
  /** The storage is about to be full, there is no valid certificate, or a database is about to refuse connections. */
  critical?: boolean;
  /** Connections of the database. */
  used?: number;
  /** Connections that the database accepts. */
  limit?: number;
  /** Of a backup that ended well: only the export before it failed. */
  export?: boolean;
  /** Of a backup that ended well: a copy restored from it does not start. */
  trial?: boolean;
  /** PgBouncer already shares the connections of the database. */
  pooled?: boolean;
  /** The images that have a newer version. */
  images?: Array<string>;
  /** The containers that do not run it. */
  containers?: Array<string>;
  /** The AI agent that asks for something. */
  agent?: string;
  /** The ID of what it asks for. */
  approval?: string;
  /** The operationId of what it asks for. */
  request?: string;
  /** What this is about. */
  target?: string;
}

export interface AlertList {
  items: Array<Alert>;
}

export interface Settings {
  alerts: AlertSettings;
  /** How long the load is remembered. */
  history_days: number;
  /** How long a console stays open when nobody uses it. */
  console_idle_minutes: number;
  /** Look for a new version of VirtualFleet every day. */
  check_updates: boolean;
  /**
   * In bytes, the room that what the builds of VirtualFleet left may take on the
   * node and in the VM of each project: 0 for no limit. After a build, the oldest
   * steps beyond it are deleted.
   */
  build_cache_limit: number;
  /** How long the visits of the entrypoints are kept. */
  visits_months: number;
  /** In bytes, the room that the visits may take: the oldest days then go first. */
  visits_limit: number;
  /**
   * Tell the country, the city and the Internet provider of the visitors. The node
   * downloads the base of DB-IP each month, as soon as an entrypoint counts its
   * visits. No address leaves the node.
   */
  visits_places: boolean;
  interface: InterfaceAccess;
  heartbeat: Heartbeat;
}

export interface AlertSettings {
  storage_percent: number;
  /** Of the node. */
  memory_percent: number;
  /** How long the memory must stay above. */
  memory_minutes: number;
  /** Of those that a PostgreSQL of the catalog accepts. */
  connections_percent: number;
  /** Tell when an instance stops unexpectedly. */
  stopped: boolean;
  /** Tell when a health check fails. */
  health: boolean;
  /** Tell when an instance is no longer as asked. */
  drift: boolean;
  /** Tell when an operation fails. */
  operation: boolean;
  /** Tell when a certificate is refused or expires soon. */
  certificate: boolean;
  /** Tell when no instance answers behind an entrypoint. */
  entrypoint: boolean;
  /** Tell when a backup fails or is damaged. */
  backup: boolean;
  /**
   * Tell when a container does not run the latest version of its
   * image. While it is on, the registries are asked once a day.
   */
  image: boolean;
  /** Tell when something serious exposes the node. */
  security: boolean;
}

/**
 * The sign of life that the node sends to a monitor outside of it, which tells when it
 * stops. Nothing about the node goes with it.
 */
export interface Heartbeat {
  /** Of the address that is called: empty when there is none. The address itself is a secret, and never comes out. */
  host: string;
  every_minutes: number;
  /** Of the last call that went through. */
  sent_at?: string;
  /** Why the last call did not go through. */
  error?: string;
  failing_since?: string;
}

export interface Updates {
  /** The one that runs, such as v1.0.1. */
  version: string;
  commit: string;
  /** False for a version built by hand. It has the name of its commit, and cannot be compared with those that are published. */
  published: boolean;
  /** The last one that was published, such as 1.0.1. Absent until a look succeeds. */
  latest?: string;
  /** Whether the last one that was published is newer than the one that runs. */
  available: boolean;
  /** Whether apt follows the repository of VirtualFleet on this node. */
  repository: boolean;
  /** Whether the node looks for a new version every day. */
  automatic: boolean;
  /** When the last version was read. */
  checked_at?: string;
  /** Why the last look failed. */
  error?: string;
  /** Whether this node can install a new version by itself. It takes the package and systemd. */
  installable: boolean;
  attempt?: UpdateAttempt;
}

/** The update that goes on, or the last one as long as it is news. */
export interface UpdateAttempt {
  from: string;
  to: string;
  /**
   * `installing` lasts until the new version answers, and the server is away for a
   * part of it. `failed` means that nothing has changed, `returned` that the old
   * version is back, and `broken` that someone has to look at the node.
   */
  phase: "downloading" | "installing" | "returning" | "done" | "failed" | "returned" | "broken";
  /** Why it did not succeed. `silent`: the new version did not answer in time. `replaced`: someone installed another version meanwhile. */
  cause?: "download" | "prepare" | "install" | "silent" | "interrupted" | "replaced";
  /** What the node says about it, for the administrators only. */
  message?: string;
  started_at: string;
  ended_at?: string;
}

export interface UpdateInstall {
  /** The last one that was published, such as 1.3.1: it must still be the last one. */
  version: string;
  /** The one of the account. A dry run does not need it. */
  password?: string;
  /** Of the authenticator app, or a recovery code. Only with the double authentication. */
  code?: string;
}

export interface Sharing {
  /** Undecided until an administrator answers, and again if more is sent than what was agreed to. */
  statistics: "undecided" | "on" | "off";
  /** Whether the errors of VirtualFleet itself are sent without asking. */
  errors: boolean;
  /** Whether it is time to ask about the statistics: nobody answered, and the node has been in use for a week. */
  ask: boolean;
  /** False for a version built by hand. It sends nothing. */
  published: boolean;
  /** Who receives them. */
  site: string;
  report: StatisticsReport;
  problem: ProblemReport;
  /** When the last statistics left. */
  sent_at?: string;
  /** Why the last statistics did not leave. */
  error?: string;
  /** How many nodes sent theirs in the last full week. Absent when they are too few to tell, or not known yet. */
  installations?: number;
}

export interface SharingChange {
  statistics?: boolean;
  errors?: boolean;
}

/** All that the weekly statistics hold. No identifier, no name, no address. */
export interface StatisticsReport {
  format: number;
  version: string;
  /** Such as debian 13, or other for a rare one. */
  system: string;
  architecture: string;
  /** A range: 0, 1-5, 6-20 or 20+. */
  vms: string;
  containers: string;
  apps: string;
  /** Those in use, among git, catalog, backups, groups, routines and internet. */
  features: Array<string>;
  /** Whether this node never sent any. */
  first: boolean;
}

/** All that an error holds when it is sent without anyone reading it. No message, no line of the log. */
export interface ProblemReport {
  format: number;
  version: string;
  system: string;
  architecture: string;
  /** One of a fixed list, such as nil-pointer. */
  kind: string;
  /** Places in the code of VirtualFleet, or the operation that failed. */
  where: Array<string>;
}

export interface ReportDraft {
  version: string;
  system: string;
  architecture: string;
  details: string;
}

export interface Report {
  /** What happened. */
  message: string;
  /** Those of the draft, as you changed them. */
  details?: string;
  /** To get an answer. The project uses it for nothing else. */
  email?: string;
  language?: "fr" | "en";
}

/**
 * The domain of the web interface and of this API, on port 443, next to the
 * entrypoints. The address given to `vfctl serve` always works as well, with
 * the certificate that VirtualFleet signed.
 */
export interface InterfaceAccess {
  /** Empty when there is none. */
  host: string;
  /** `auto`: from an authority, `own`: given by the user, `virtualfleet`: signed by VirtualFleet, so that browsers warn. */
  source: "auto" | "own" | "virtualfleet";
  /** Why the interface does not answer on its domain. */
  problem?: string;
  certificate?: EntrypointCertificate;
  /** Who issues the automatic certificates. */
  authority?: string;
  /**
   * Whether the Internet may use this domain. It then asks everyone for the
   * double authentication, and refuses the administration token, the
   * invitations and the creation of the first account. Else, it only
   * answers the local network.
   */
  open: boolean;
  reach?: EntrypointReach;
}

/** What is absent does not change. */
export interface SettingsChange {
  alerts?: AlertSettingsChange;
  history_days?: number;
  console_idle_minutes?: number;
  check_updates?: boolean;
  build_cache_limit?: number;
  visits_months?: number;
  visits_limit?: number;
  visits_places?: boolean;
  /** The sign of life. A new address is kept once a first call went through. */
  heartbeat?: HeartbeatChange;
  /** An automatic certificate means accepting the terms of the authority. */
  interface?: InterfaceChange;
}

export interface AlertSettingsChange {
  storage_percent?: number;
  memory_percent?: number;
  memory_minutes?: number;
  connections_percent?: number;
  stopped?: boolean;
  health?: boolean;
  drift?: boolean;
  operation?: boolean;
  certificate?: boolean;
  entrypoint?: boolean;
  backup?: boolean;
  image?: boolean;
  security?: boolean;
}

/** The sign of life. A new address is kept once a first call went through. */
export interface HeartbeatChange {
  /** The address to call, with a GET. It is a secret. Empty to stop. */
  url?: string;
  every_minutes?: number;
}

/** An automatic certificate means accepting the terms of the authority. */
export interface InterfaceChange {
  /** Empty to have no domain. */
  host?: string;
  /** Lets the Internet in. It takes a certificate that the browsers know, and an administrator with the double authentication. */
  open?: boolean;
  /** Automatic at first. An empty object chooses the one that VirtualFleet signs. */
  certificate?: CertificateSource;
}

export interface Load {
  time: string;
  /** Absent when the system of the node cannot be measured. */
  node?: NodeLoad;
  storage: Array<StorageLoad>;
  /** Only those that run. */
  instances: Array<InstanceLoad>;
  warnings?: Warnings;
}

export interface NodeLoad {
  cores: number;
  cpu?: CpuLoad;
  /** Bytes in use, without the cache. */
  memory: number;
  memory_total: number;
  network?: NetworkLoad;
  disk?: DiskLoad;
}

/** A space that fills up as a whole, whatever is kept there. */
export interface StorageLoad {
  /** Mount point, or name of a libvirt pool. */
  name: string;
  uses: Array<StorageUse>;
  used: number;
  capacity: number;
  /** When it will be full at the pace of the last 30 days. Absent when nothing can be foreseen, or not within a year. */
  full_at?: string;
}

export interface StorageUse {
  engine: Engine;
  /** Name of the libvirt pool. */
  name: string;
}

export interface InstanceLoad {
  name: string;
  type: InstanceType;
  cpu?: CpuLoad;
  /** In cores. Absent without a limit. */
  cpu_limit?: number;
  /** Bytes in use, without the cache. */
  memory: number;
  /** Absent without a limit. */
  memory_limit?: number;
  /** Memory that the node cannot use for anything else. */
  resident: number;
  network?: NetworkLoad;
  disk?: DiskLoad;
}

/** Bytes per second. Absent when unknown, as for a container on the network of the host. */
export interface NetworkLoad {
  received: number;
  sent: number;
}

/** Bytes per second. */
export interface DiskLoad {
  read: number;
  written: number;
}

export interface History {
  /** Time of the first point. */
  from: string;
  /** Seconds between two points. */
  step: number;
  /** Only the metrics that have at least one point. */
  series: Array<Series>;
}

export interface Series {
  /**
   * `cpu` is in cores, `memory` and `used` in bytes, the network and the
   * disk in bytes per second. For an entrypoint, `requests` and `errors`
   * are per second, `active` counts the requests in progress and
   * `latency` is what 95 % of the requests do not exceed, in seconds.
   */
  metric: "cpu" | "memory" | "network_in" | "network_out" | "disk_read" | "disk_write" | "used" | "requests" | "errors" | "active" | "latency";
  /** One value per point. Null where nothing was measured. */
  mean: Array<number | null>;
  /** The highest measure of each point. */
  peak: Array<number | null>;
}

export interface Port {
  /** Every address when empty. */
  host_ip?: string;
  /** 0 lets the engine choose. */
  host?: number;
  container: number;
  protocol?: "tcp" | "udp";
}

export interface Mount {
  /** A volume name, or an absolute host path. */
  source?: string;
  target: string;
  read_only?: boolean;
  /** Only this file or directory of the volume. */
  subpath?: string;
}

/**
 * Everything that can be chosen about an instance. What is missing has its
 * default value. Some settings only apply to a VM, or to a container: they
 * are refused elsewhere.
 */
export interface InstanceSettings {
  /**
   * A container image. For a VM, what its source tells: a name of the
   * catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
   * the address of a qcow2 image with cloud-init, https://host/file.qcow2,
   * and #sha256=HEX to check it; the address of an ISO, or its name in a
   * pool; the name of an existing disk, as POOL/NAME.
   */
  image?: string;
  description?: string;
  tags?: Array<string>;
  /** A limit for a container, 0 for none. */
  vcpu?: number;
  /** In bytes. A limit for a container, 0 for none. */
  memory?: number;
  /** The cores it may use, such as 2-3 or 0,2. */
  cpuset?: string;
  /** Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names. */
  network?: string;
  /** A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot. */
  ip?: string;
  /** A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not. */
  ip6?: string;
  dns?: Array<string>;
  /** The name of the instance when empty. */
  hostname?: string;
  /** Ports of the node that lead to the instance. For a VM, in TCP only. */
  ports?: Array<Port>;
  /** The account created on the first boot of a VM, or the one that runs the program of a container. */
  user?: string;
  /** Refuse to delete it. */
  protected?: boolean;
  /** The instances that start before this one, when several start: those of a group, or the VMs with the node. */
  after?: Array<string>;
  /** Seconds to wait before its start then, once those have started. 3600 at most. */
  delay?: number;
  /** Seconds to wait for a clean stop before forcing it, 30 by default. */
  stop_timeout?: number;
  /** Container only. */
  env?: Record<string, string>;
  /**
   * Container only. More variables, whose values are those of secrets of its
   * group: it gives the name of the secret of each one. A variable is here or in
   * `env`: the last choice counts.
   */
  env_secrets?: Record<string, string>;
  /**
   * Container only. The secrets of its group that it reads in files, which the
   * variables of the container do not show. It gives the name of the secret of
   * each path, such as `/run/secrets/db-password`. The files are read-only, and
   * any account of the container can read them.
   */
  file_secrets?: Record<string, string>;
  /** Container only. */
  volumes?: Array<Mount>;
  /** Container only. */
  command?: Array<string>;
  /** Container only. */
  entrypoint?: Array<string>;
  /** Container only. */
  restart?: "no" | "always" | "on-failure" | "unless-stopped";
  /** Container only. When to download the image. */
  pull?: "missing" | "always" | "never";
  /** Container only. The container whose network it uses, a VPN for instance. */
  share_network?: string;
  /** Container only. Where its program starts. */
  directory?: string;
  /** Container only. A first process that cleans up after the others. */
  init?: boolean;
  /** Container only. Its files cannot change outside its volumes. */
  read_only?: boolean;
  /** Container only. In bytes, as much as the memory by default. */
  swap?: number;
  /** Container only. How many processes at most. */
  pids?: number;
  /** Container only. Size of /dev/shm, 64 MiB by default. */
  shared_memory?: number;
  /** Container only. Size of each log file, 10 MiB by default. */
  log_size?: number;
  /** Container only. How many log files are kept, 3 by default. */
  log_files?: number;
  health_check?: ContainerCheck;
  /** Container only. Such as NET_ADMIN. */
  capabilities?: Array<string>;
  /** Container only. Such as /dev/ttyUSB0. */
  devices?: Array<string>;
  /** Container only. dri for an integrated or AMD one. */
  gpu?: "dri" | "nvidia";
  /** Container only. Its programs cannot gain rights, with sudo for instance. */
  no_new_privileges?: boolean;
  /** Container only. Full access to the node: whoever controls the container controls the node. */
  privileged?: boolean;
  /** Container only. Its other names on its network. */
  aliases?: Array<string>;
  /** Container only. Names to add to /etc/hosts, such as printer:192.168.1.20. */
  hosts?: Array<string>;
  /** Container only. Directories in memory, such as /tmp or /tmp:size=64m. */
  tmpfs?: Array<string>;
  /** Container only. Rights that it does without, or ALL. */
  drop_capabilities?: Array<string>;
  /** Container only. Such as nofile=1024:4096. */
  ulimits?: Array<string>;
  /** Container only. Settings of the kernel, for itself. */
  sysctls?: Record<string, string>;
  /** Container only. Such as SIGINT. */
  stop_signal?: string;
  /**
   * Container only. What it runs just before each backup, which keeps what the
   * command writes to its standard output, with the copy of the volumes.
   * `postgresql` and `mariadb` export the database that the variables of the
   * official image name, and VirtualFleet knows how to load them again. Anything
   * else is a command for the shell of the container. `none` says that no export
   * is wanted.
   */
  backup_export?: string;
  /** Container only. Seconds before the export is given up, 3600 by default. */
  backup_export_timeout?: number;
  /** VM only. What it starts from. */
  source?: "image" | "iso" | "disk" | "network";
  /** VM only. */
  os?: "linux" | "windows" | "other";
  /** VM only. */
  cpu_model?: "host" | "x86-64-v3" | "x86-64-v2";
  /** VM only. One socket per vcpu, one socket, or two threads per core. */
  cpu_topology?: "sockets" | "cores" | "threads";
  /** VM only. Percentage of its vcpu that it may use. */
  cpu_limit?: number;
  /** VM only. */
  cpu_priority?: "low" | "normal" | "high";
  /** VM only. Its memory can shrink down to this while it runs. */
  memory_min?: number;
  /** VM only. The node gets back the memory that the VM does not use. */
  balloon?: boolean;
  /** VM only. The node must have set some aside. */
  huge_pages?: boolean;
  /** VM only. It can run VMs itself. */
  nested?: boolean;
  /**
   * What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
   * turns `nested` on, or containers in a container, which makes it
   * privileged and gives it a volume for its images. Only for a Linux
   * system, and not for an instance that runs in another one.
   */
  inside?: Array<InstanceType>;
  /** VM only. It can only grow. */
  disk?: number;
  /** VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node. */
  pool?: string;
  /** VM only. */
  disk_format?: "qcow2" | "raw";
  /** VM only. */
  disk_bus?: "virtio" | "scsi" | "sata";
  /** VM only. */
  disk_cache?: "none" | "writeback" | "writethrough";
  /** VM only. Operations per second at most, on each disk. */
  disk_iops?: number;
  /** VM only. The space freed in the VM goes back to the pool. */
  discard?: boolean;
  /** VM only. More disks. */
  disks?: Array<ExtraDisk>;
  /** VM only, with a fixed address. */
  gateway?: string;
  /** VM only, with a fixed IPv6 address. The network usually tells it. */
  gateway6?: string;
  /**
   * VM only. The IPv4 address that its network always gives it, such as
   * 192.168.122.20, without changing anything in the VM. For a VM that runs,
   * `current` is the one that it has. Not on a bridge, where the router of the
   * local network gives the addresses. Another address than the present one
   * comes at its next start.
   */
  reserved_ip?: string;
  /**
   * VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
   * node and to the ports of `open`. For a new VM, on by default when others
   * than the node can reach it: on a bridge, or on a network with a public
   * IPv6 range.
   */
  firewall?: boolean;
  /** VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010. */
  open?: Array<string>;
  /** VM only. */
  mac?: string;
  /** VM only. */
  nic_model?: "virtio" | "e1000e";
  /** VM only. */
  mtu?: number;
  /** VM only. In Mbit/s at most, each way. */
  rate?: number;
  /** The networks that it is also on: those of the other network cards of a VM. */
  nics?: Array<string>;
  /** VM only. Public keys accepted for its account. Those added in another way are not here. */
  ssh_keys?: Array<string>;
  /** VM only. Read on its first boot. */
  timezone?: string;
  /** VM only. Installed on its first boot. */
  packages?: Array<string>;
  /** VM only. Whether SSH accepts the password. On by default when there is one. */
  ssh_password?: boolean;
  /** VM only. Update its system on the first boot. */
  upgrade?: boolean;
  /** VM only. More #cloud-config for its first boot. */
  cloud_config?: string;
  /** VM only. */
  firmware?: "uefi" | "bios";
  /** VM only. What it starts from first. */
  boot?: "disk" | "cdrom" | "network";
  /** VM only. */
  machine?: "q35" | "i440fx";
  /** VM only. Start with the node. */
  autostart?: boolean;
  /** VM only. Needs UEFI. */
  secure_boot?: boolean;
  /** VM only. A TPM 2.0. */
  tpm?: boolean;
  /** VM only. */
  video?: "virtio" | "std" | "none";
  /** VM only. PCI devices of the node, such as 0000:01:00.0. */
  pci?: Array<string>;
  /** VM only. USB devices of the node, such as 1a86:55d4. */
  usb?: Array<string>;
  /** VM only. Its remote screen. */
  vnc?: boolean;
  /** VM only. Its serial console. */
  serial?: boolean;
  /** VM only. The guest agent of QEMU, for a clean stop and to know its addresses. */
  agent?: boolean;
  /** VM only. */
  on_crash?: "restart" | "stop" | "dump";
  /** VM only. Restart it when its system no longer answers. */
  watchdog?: boolean;
  /** VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image. */
  runner?: boolean;
}

export interface ExtraDisk {
  /** Chosen by VirtualFleet when empty. */
  name?: string;
  size: number;
  pool?: string;
  /** The ID of the app whose data it holds. It goes from one VM of the app to the next. */
  owner?: string;
}

/** Container only. A command that says whether it works. The one of the image by default. */
export interface ContainerCheck {
  /** For the shell of the container. */
  command: string;
  /** A program to run without any shell, when there is no command. */
  exec?: Array<string>;
  /** In seconds, 30 by default. */
  interval?: number;
  /** In seconds, 30 by default. */
  timeout?: number;
  /** Seconds during which a failure does not count, none by default. */
  start_period?: number;
  /** Failures before it is unhealthy, 3 by default. */
  retries?: number;
}

export interface InstanceCreate {
  /**
   * A container image. For a VM, what its source tells: a name of the
   * catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
   * the address of a qcow2 image with cloud-init, https://host/file.qcow2,
   * and #sha256=HEX to check it; the address of an ISO, or its name in a
   * pool; the name of an existing disk, as POOL/NAME.
   */
  image?: string;
  description?: string;
  tags?: Array<string>;
  /** A limit for a container, 0 for none. */
  vcpu?: number;
  /** In bytes. A limit for a container, 0 for none. */
  memory?: number;
  /** The cores it may use, such as 2-3 or 0,2. */
  cpuset?: string;
  /** Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names. */
  network?: string;
  /** A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot. */
  ip?: string;
  /** A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not. */
  ip6?: string;
  dns?: Array<string>;
  /** The name of the instance when empty. */
  hostname?: string;
  /** Ports of the node that lead to the instance. For a VM, in TCP only. */
  ports?: Array<Port>;
  /** The account created on the first boot of a VM, or the one that runs the program of a container. */
  user?: string;
  /** Refuse to delete it. */
  protected?: boolean;
  /** The instances that start before this one, when several start: those of a group, or the VMs with the node. */
  after?: Array<string>;
  /** Seconds to wait before its start then, once those have started. 3600 at most. */
  delay?: number;
  /** Seconds to wait for a clean stop before forcing it, 30 by default. */
  stop_timeout?: number;
  /** Container only. */
  env?: Record<string, string>;
  /**
   * Container only. More variables, whose values are those of secrets of its
   * group: it gives the name of the secret of each one. A variable is here or in
   * `env`: the last choice counts.
   */
  env_secrets?: Record<string, string>;
  /**
   * Container only. The secrets of its group that it reads in files, which the
   * variables of the container do not show. It gives the name of the secret of
   * each path, such as `/run/secrets/db-password`. The files are read-only, and
   * any account of the container can read them.
   */
  file_secrets?: Record<string, string>;
  /** Container only. */
  volumes?: Array<Mount>;
  /** Container only. */
  command?: Array<string>;
  /** Container only. */
  entrypoint?: Array<string>;
  /** Container only. */
  restart?: "no" | "always" | "on-failure" | "unless-stopped";
  /** Container only. When to download the image. */
  pull?: "missing" | "always" | "never";
  /** Container only. The container whose network it uses, a VPN for instance. */
  share_network?: string;
  /** Container only. Where its program starts. */
  directory?: string;
  /** Container only. A first process that cleans up after the others. */
  init?: boolean;
  /** Container only. Its files cannot change outside its volumes. */
  read_only?: boolean;
  /** Container only. In bytes, as much as the memory by default. */
  swap?: number;
  /** Container only. How many processes at most. */
  pids?: number;
  /** Container only. Size of /dev/shm, 64 MiB by default. */
  shared_memory?: number;
  /** Container only. Size of each log file, 10 MiB by default. */
  log_size?: number;
  /** Container only. How many log files are kept, 3 by default. */
  log_files?: number;
  health_check?: ContainerCheck;
  /** Container only. Such as NET_ADMIN. */
  capabilities?: Array<string>;
  /** Container only. Such as /dev/ttyUSB0. */
  devices?: Array<string>;
  /** Container only. dri for an integrated or AMD one. */
  gpu?: "dri" | "nvidia";
  /** Container only. Its programs cannot gain rights, with sudo for instance. */
  no_new_privileges?: boolean;
  /** Container only. Full access to the node: whoever controls the container controls the node. */
  privileged?: boolean;
  /** Container only. Its other names on its network. */
  aliases?: Array<string>;
  /** Container only. Names to add to /etc/hosts, such as printer:192.168.1.20. */
  hosts?: Array<string>;
  /** Container only. Directories in memory, such as /tmp or /tmp:size=64m. */
  tmpfs?: Array<string>;
  /** Container only. Rights that it does without, or ALL. */
  drop_capabilities?: Array<string>;
  /** Container only. Such as nofile=1024:4096. */
  ulimits?: Array<string>;
  /** Container only. Settings of the kernel, for itself. */
  sysctls?: Record<string, string>;
  /** Container only. Such as SIGINT. */
  stop_signal?: string;
  /**
   * Container only. What it runs just before each backup, which keeps what the
   * command writes to its standard output, with the copy of the volumes.
   * `postgresql` and `mariadb` export the database that the variables of the
   * official image name, and VirtualFleet knows how to load them again. Anything
   * else is a command for the shell of the container. `none` says that no export
   * is wanted.
   */
  backup_export?: string;
  /** Container only. Seconds before the export is given up, 3600 by default. */
  backup_export_timeout?: number;
  /** VM only. What it starts from. */
  source?: "image" | "iso" | "disk" | "network";
  /** VM only. */
  os?: "linux" | "windows" | "other";
  /** VM only. */
  cpu_model?: "host" | "x86-64-v3" | "x86-64-v2";
  /** VM only. One socket per vcpu, one socket, or two threads per core. */
  cpu_topology?: "sockets" | "cores" | "threads";
  /** VM only. Percentage of its vcpu that it may use. */
  cpu_limit?: number;
  /** VM only. */
  cpu_priority?: "low" | "normal" | "high";
  /** VM only. Its memory can shrink down to this while it runs. */
  memory_min?: number;
  /** VM only. The node gets back the memory that the VM does not use. */
  balloon?: boolean;
  /** VM only. The node must have set some aside. */
  huge_pages?: boolean;
  /** VM only. It can run VMs itself. */
  nested?: boolean;
  /**
   * What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
   * turns `nested` on, or containers in a container, which makes it
   * privileged and gives it a volume for its images. Only for a Linux
   * system, and not for an instance that runs in another one.
   */
  inside?: Array<InstanceType>;
  /** VM only. It can only grow. */
  disk?: number;
  /** VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node. */
  pool?: string;
  /** VM only. */
  disk_format?: "qcow2" | "raw";
  /** VM only. */
  disk_bus?: "virtio" | "scsi" | "sata";
  /** VM only. */
  disk_cache?: "none" | "writeback" | "writethrough";
  /** VM only. Operations per second at most, on each disk. */
  disk_iops?: number;
  /** VM only. The space freed in the VM goes back to the pool. */
  discard?: boolean;
  /** VM only. More disks. */
  disks?: Array<ExtraDisk>;
  /** VM only, with a fixed address. */
  gateway?: string;
  /** VM only, with a fixed IPv6 address. The network usually tells it. */
  gateway6?: string;
  /**
   * VM only. The IPv4 address that its network always gives it, such as
   * 192.168.122.20, without changing anything in the VM. For a VM that runs,
   * `current` is the one that it has. Not on a bridge, where the router of the
   * local network gives the addresses. Another address than the present one
   * comes at its next start.
   */
  reserved_ip?: string;
  /**
   * VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
   * node and to the ports of `open`. For a new VM, on by default when others
   * than the node can reach it: on a bridge, or on a network with a public
   * IPv6 range.
   */
  firewall?: boolean;
  /** VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010. */
  open?: Array<string>;
  /** VM only. */
  mac?: string;
  /** VM only. */
  nic_model?: "virtio" | "e1000e";
  /** VM only. */
  mtu?: number;
  /** VM only. In Mbit/s at most, each way. */
  rate?: number;
  /** The networks that it is also on: those of the other network cards of a VM. */
  nics?: Array<string>;
  /** VM only. Public keys accepted for its account. Those added in another way are not here. */
  ssh_keys?: Array<string>;
  /** VM only. Read on its first boot. */
  timezone?: string;
  /** VM only. Installed on its first boot. */
  packages?: Array<string>;
  /** VM only. Whether SSH accepts the password. On by default when there is one. */
  ssh_password?: boolean;
  /** VM only. Update its system on the first boot. */
  upgrade?: boolean;
  /** VM only. More #cloud-config for its first boot. */
  cloud_config?: string;
  /** VM only. */
  firmware?: "uefi" | "bios";
  /** VM only. What it starts from first. */
  boot?: "disk" | "cdrom" | "network";
  /** VM only. */
  machine?: "q35" | "i440fx";
  /** VM only. Start with the node. */
  autostart?: boolean;
  /** VM only. Needs UEFI. */
  secure_boot?: boolean;
  /** VM only. A TPM 2.0. */
  tpm?: boolean;
  /** VM only. */
  video?: "virtio" | "std" | "none";
  /** VM only. PCI devices of the node, such as 0000:01:00.0. */
  pci?: Array<string>;
  /** VM only. USB devices of the node, such as 1a86:55d4. */
  usb?: Array<string>;
  /** VM only. Its remote screen. */
  vnc?: boolean;
  /** VM only. Its serial console. */
  serial?: boolean;
  /** VM only. The guest agent of QEMU, for a clean stop and to know its addresses. */
  agent?: boolean;
  /** VM only. */
  on_crash?: "restart" | "stop" | "dump";
  /** VM only. Restart it when its system no longer answers. */
  watchdog?: boolean;
  /** VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image. */
  runner?: boolean;
  /**
   * Lowercase letters, digits and dashes. To create it inside another
   * instance, start with the name of that one: home/mqtt.
   */
  name: string;
  type: InstanceType;
  /** default, or the one of its parent, when empty. */
  group?: string;
  /**
   * VM only. Password of its account, for the console and for SSH.
   * 8 to 72 bytes. The server only keeps a hash of it.
   */
  password?: string;
  /**
   * VM only, from a ready-made image. The scripts that it runs once it has
   * started, in this order. When one fails, the next ones do not run.
   */
  scripts?: Array<string>;
  /** What the scripts ask for. Two that ask for the same name share its value. */
  values?: Record<string, string>;
}

/**
 * Only what changes. A setting given as null goes back to its default value,
 * and so does an environment variable that goes away. The SSH keys and the
 * password of a VM change at once, through its guest agent: it must run.
 */
export interface InstanceChange {
  /**
   * A container image. For a VM, what its source tells: a name of the
   * catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
   * the address of a qcow2 image with cloud-init, https://host/file.qcow2,
   * and #sha256=HEX to check it; the address of an ISO, or its name in a
   * pool; the name of an existing disk, as POOL/NAME.
   */
  image?: string;
  description?: string;
  tags?: Array<string>;
  /** A limit for a container, 0 for none. */
  vcpu?: number;
  /** In bytes. A limit for a container, 0 for none. */
  memory?: number;
  /** The cores it may use, such as 2-3 or 0,2. */
  cpuset?: string;
  /** Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names. */
  network?: string;
  /** A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot. */
  ip?: string;
  /** A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not. */
  ip6?: string;
  dns?: Array<string>;
  /** The name of the instance when empty. */
  hostname?: string;
  /** Ports of the node that lead to the instance. For a VM, in TCP only. */
  ports?: Array<Port>;
  /** The account created on the first boot of a VM, or the one that runs the program of a container. */
  user?: string;
  /** Refuse to delete it. */
  protected?: boolean;
  /** The instances that start before this one, when several start: those of a group, or the VMs with the node. */
  after?: Array<string>;
  /** Seconds to wait before its start then, once those have started. 3600 at most. */
  delay?: number;
  /** Seconds to wait for a clean stop before forcing it, 30 by default. */
  stop_timeout?: number;
  /** Container only. */
  env?: Record<string, string>;
  /**
   * Container only. More variables, whose values are those of secrets of its
   * group: it gives the name of the secret of each one. A variable is here or in
   * `env`: the last choice counts.
   */
  env_secrets?: Record<string, string>;
  /**
   * Container only. The secrets of its group that it reads in files, which the
   * variables of the container do not show. It gives the name of the secret of
   * each path, such as `/run/secrets/db-password`. The files are read-only, and
   * any account of the container can read them.
   */
  file_secrets?: Record<string, string>;
  /** Container only. */
  volumes?: Array<Mount>;
  /** Container only. */
  command?: Array<string>;
  /** Container only. */
  entrypoint?: Array<string>;
  /** Container only. */
  restart?: "no" | "always" | "on-failure" | "unless-stopped";
  /** Container only. When to download the image. */
  pull?: "missing" | "always" | "never";
  /** Container only. The container whose network it uses, a VPN for instance. */
  share_network?: string;
  /** Container only. Where its program starts. */
  directory?: string;
  /** Container only. A first process that cleans up after the others. */
  init?: boolean;
  /** Container only. Its files cannot change outside its volumes. */
  read_only?: boolean;
  /** Container only. In bytes, as much as the memory by default. */
  swap?: number;
  /** Container only. How many processes at most. */
  pids?: number;
  /** Container only. Size of /dev/shm, 64 MiB by default. */
  shared_memory?: number;
  /** Container only. Size of each log file, 10 MiB by default. */
  log_size?: number;
  /** Container only. How many log files are kept, 3 by default. */
  log_files?: number;
  health_check?: ContainerCheck;
  /** Container only. Such as NET_ADMIN. */
  capabilities?: Array<string>;
  /** Container only. Such as /dev/ttyUSB0. */
  devices?: Array<string>;
  /** Container only. dri for an integrated or AMD one. */
  gpu?: "dri" | "nvidia";
  /** Container only. Its programs cannot gain rights, with sudo for instance. */
  no_new_privileges?: boolean;
  /** Container only. Full access to the node: whoever controls the container controls the node. */
  privileged?: boolean;
  /** Container only. Its other names on its network. */
  aliases?: Array<string>;
  /** Container only. Names to add to /etc/hosts, such as printer:192.168.1.20. */
  hosts?: Array<string>;
  /** Container only. Directories in memory, such as /tmp or /tmp:size=64m. */
  tmpfs?: Array<string>;
  /** Container only. Rights that it does without, or ALL. */
  drop_capabilities?: Array<string>;
  /** Container only. Such as nofile=1024:4096. */
  ulimits?: Array<string>;
  /** Container only. Settings of the kernel, for itself. */
  sysctls?: Record<string, string>;
  /** Container only. Such as SIGINT. */
  stop_signal?: string;
  /**
   * Container only. What it runs just before each backup, which keeps what the
   * command writes to its standard output, with the copy of the volumes.
   * `postgresql` and `mariadb` export the database that the variables of the
   * official image name, and VirtualFleet knows how to load them again. Anything
   * else is a command for the shell of the container. `none` says that no export
   * is wanted.
   */
  backup_export?: string;
  /** Container only. Seconds before the export is given up, 3600 by default. */
  backup_export_timeout?: number;
  /** VM only. What it starts from. */
  source?: "image" | "iso" | "disk" | "network";
  /** VM only. */
  os?: "linux" | "windows" | "other";
  /** VM only. */
  cpu_model?: "host" | "x86-64-v3" | "x86-64-v2";
  /** VM only. One socket per vcpu, one socket, or two threads per core. */
  cpu_topology?: "sockets" | "cores" | "threads";
  /** VM only. Percentage of its vcpu that it may use. */
  cpu_limit?: number;
  /** VM only. */
  cpu_priority?: "low" | "normal" | "high";
  /** VM only. Its memory can shrink down to this while it runs. */
  memory_min?: number;
  /** VM only. The node gets back the memory that the VM does not use. */
  balloon?: boolean;
  /** VM only. The node must have set some aside. */
  huge_pages?: boolean;
  /** VM only. It can run VMs itself. */
  nested?: boolean;
  /**
   * What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
   * turns `nested` on, or containers in a container, which makes it
   * privileged and gives it a volume for its images. Only for a Linux
   * system, and not for an instance that runs in another one.
   */
  inside?: Array<InstanceType>;
  /** VM only. It can only grow. */
  disk?: number;
  /** VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node. */
  pool?: string;
  /** VM only. */
  disk_format?: "qcow2" | "raw";
  /** VM only. */
  disk_bus?: "virtio" | "scsi" | "sata";
  /** VM only. */
  disk_cache?: "none" | "writeback" | "writethrough";
  /** VM only. Operations per second at most, on each disk. */
  disk_iops?: number;
  /** VM only. The space freed in the VM goes back to the pool. */
  discard?: boolean;
  /** VM only. More disks. */
  disks?: Array<ExtraDisk>;
  /** VM only, with a fixed address. */
  gateway?: string;
  /** VM only, with a fixed IPv6 address. The network usually tells it. */
  gateway6?: string;
  /**
   * VM only. The IPv4 address that its network always gives it, such as
   * 192.168.122.20, without changing anything in the VM. For a VM that runs,
   * `current` is the one that it has. Not on a bridge, where the router of the
   * local network gives the addresses. Another address than the present one
   * comes at its next start.
   */
  reserved_ip?: string;
  /**
   * VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
   * node and to the ports of `open`. For a new VM, on by default when others
   * than the node can reach it: on a bridge, or on a network with a public
   * IPv6 range.
   */
  firewall?: boolean;
  /** VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010. */
  open?: Array<string>;
  /** VM only. */
  mac?: string;
  /** VM only. */
  nic_model?: "virtio" | "e1000e";
  /** VM only. */
  mtu?: number;
  /** VM only. In Mbit/s at most, each way. */
  rate?: number;
  /** The networks that it is also on: those of the other network cards of a VM. */
  nics?: Array<string>;
  /** VM only. Public keys accepted for its account. Those added in another way are not here. */
  ssh_keys?: Array<string>;
  /** VM only. Read on its first boot. */
  timezone?: string;
  /** VM only. Installed on its first boot. */
  packages?: Array<string>;
  /** VM only. Whether SSH accepts the password. On by default when there is one. */
  ssh_password?: boolean;
  /** VM only. Update its system on the first boot. */
  upgrade?: boolean;
  /** VM only. More #cloud-config for its first boot. */
  cloud_config?: string;
  /** VM only. */
  firmware?: "uefi" | "bios";
  /** VM only. What it starts from first. */
  boot?: "disk" | "cdrom" | "network";
  /** VM only. */
  machine?: "q35" | "i440fx";
  /** VM only. Start with the node. */
  autostart?: boolean;
  /** VM only. Needs UEFI. */
  secure_boot?: boolean;
  /** VM only. A TPM 2.0. */
  tpm?: boolean;
  /** VM only. */
  video?: "virtio" | "std" | "none";
  /** VM only. PCI devices of the node, such as 0000:01:00.0. */
  pci?: Array<string>;
  /** VM only. USB devices of the node, such as 1a86:55d4. */
  usb?: Array<string>;
  /** VM only. Its remote screen. */
  vnc?: boolean;
  /** VM only. Its serial console. */
  serial?: boolean;
  /** VM only. The guest agent of QEMU, for a clean stop and to know its addresses. */
  agent?: boolean;
  /** VM only. */
  on_crash?: "restart" | "stop" | "dump";
  /** VM only. Restart it when its system no longer answers. */
  watchdog?: boolean;
  /** VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image. */
  runner?: boolean;
  group?: string;
  /** VM only. Another password for its account, 8 to 72 bytes. */
  password?: string;
}

export interface InstanceClone {
  name: string;
  /** The one of the original when empty. */
  group?: string;
}

export interface DriftChoice {
  /**
   * `accept` keeps the instance as it is now. `restore` gives it back what
   * VirtualFleet knows.
   */
  choice: "accept" | "restore";
}

/**
 * Adds a replica when a measure stays over its threshold, and removes one
 * when they all stay low. Each measure is an average over the instances.
 */
export interface ScalingRule {
  /** Instances, the origin included. */
  min: number;
  /** Instances, the origin included. */
  max: number;
  when: Array<Threshold>;
  /** Every threshold must be crossed to add a replica, not just one. */
  all?: boolean;
  /** Seconds over a threshold before adding a replica. */
  for?: number;
  /** Part of the thresholds, in percent, under which a replica is too many. */
  down?: number;
  /** Seconds under this part before removing a replica. */
  down_for?: number;
}

export interface Threshold {
  measure: Measure;
  value: number;
}

export interface Scaling {
  /** The origin. */
  instance: string;
  /** The origin, then its replicas. */
  instances: Array<string>;
  auto?: ScalingRule;
  /** Only what can be measured now. */
  measures: Array<Threshold>;
  /** Volumes that the replicas would write to together. */
  local_state: Array<string>;
  /** Each PostgreSQL of the catalog that these instances are connected to, without its PgBouncer. */
  databases?: Array<ScalingDatabase>;
  /** Why the automatic scaling does not work. */
  problem?: string;
  last_change?: ScalingEvent;
}

export interface ScalingDatabase {
  app: string;
  /** Its connections, counted every minute. */
  used: number;
  /** Those that it accepts. */
  limit: number;
  /** Those of these instances, together. */
  own: number;
  /** Its PgBouncer is on. */
  pooled: boolean;
}

export interface ScalingEvent {
  time: string;
  /** How many there are since. */
  instances: number;
  added: boolean;
  cause: "overload" | "refusals" | "quiet" | "bounds";
  measure?: Measure;
  value?: number;
  threshold?: number;
}

/** Either a number of replicas or some rules. */
export interface ScalingChange {
  /** Without the origin. */
  replicas?: number;
  auto?: ScalingRule;
  /** Accept that the replicas write to the volumes of the origin. */
  force?: boolean;
}

export interface ScalingStarted {
  scaling: Scaling;
  operations: Array<Operation>;
}

export interface HealthCheck {
  /** `tcp` opens the port, `http` also expects an answer under 400. `udp`, for an entrypoint in UDP and its default, only makes sure that the port does not refuse: in UDP, silence is no failure. */
  kind: "tcp" | "http" | "udp";
  path?: string;
  /** Seconds between two checks. */
  every?: number;
}

/** Automatic, or a certificate with its key. */
export interface CertificateSource {
  auto?: boolean;
  /** In PEM: the certificate, then the intermediate ones. */
  chain?: string;
  /** In PEM. */
  key?: string;
}

/** What is absent does not change, or has its default value for a new entrypoint. */
export interface EntrypointChange {
  /** A managed container or VM. The replicas of a container receive traffic too. */
  target?: string;
  /** Known already if the instance only publishes one. */
  target_port?: number;
  protocol?: EntrypointProtocol;
  /** Address of the node to listen on, every one when empty. */
  address?: string;
  /** 443 for HTTPS and 80 for HTTP by default. */
  port?: number;
  /** Domain to answer to, every one when empty. */
  host?: string;
  /** Makes the domain lead to this node. By default, when VirtualFleet manages it and nothing is there yet. */
  dns?: boolean;
  certificate?: CertificateSource;
  /** The isolated groups whose instances may use it, and nobody else. Everybody may when it is empty. */
  from?: Array<string>;
  /**
   * The IP addresses that may use it, such as `203.0.113.7`, or whole networks,
   * such as `2001:db8:1::/48`, and nobody else. Others get the answer of a domain
   * that does not exist. Everybody may when it is empty. With `from`, both the
   * addresses and the groups may.
   */
  allow?: Array<string>;
  /**
   * Visitors must give it before anything else, over HTTPS only. Nothing gives it
   * back later. To change it closes what it had opened. Empty to ask for none.
   */
  password?: string;
  /** Counts the visitors and the pages that they see. Off by default. */
  visits?: boolean;
  /** The IP addresses and the networks whose visits do not count, such as yours. */
  uncounted?: Array<string>;
  /**
   * In HTTP and HTTPS, the addresses and networks of the relays that stand before this
   * entrypoint, or `cloudflare` for all of its own. They are believed when they
   * say, in `X-Forwarded-For`, for whom they speak: this address is then the one that
   * `allow` checks, that the visits count and that the program gets. From anyone
   * else, this header is ignored.
   */
  relays?: Array<string>;
  /**
   * In HTTP and HTTPS, shows a page that says so instead of the site, with the status
   * 503. The instances keep running, and get nothing.
   */
  maintenance?: boolean;
  /** What the page of the maintenance says, as plain text. Empty for the usual words. */
  message?: string;
  /**
   * In HTTP and HTTPS, the requests that one address may send in a minute, 10 at least,
   * or 0 for no limit, as by default. Beyond, it gets the status 429. Behind a relay
   * that `relays` does not name, all the visitors share one address, and so this limit.
   */
  visitor_limit?: number;
  /** Sends port 80, in HTTP, to this HTTPS entrypoint. By default, only for a new one on port 443. */
  redirect?: boolean;
  check?: HealthCheck;
  algorithm?: BalancingAlgorithm;
  origin_weight?: number;
  replica_weight?: number;
  /** Requests at once for each instance, 0 for no limit. */
  max_active?: number;
  over?: Overflow;
  /** Requests that may wait. */
  queue?: number;
}

export interface EntrypointCreate {
  name: string;
  entrypoint: EntrypointChange;
  scaling?: ScalingChange;
}

export interface Entrypoint {
  name: string;
  target: string;
  target_port: number;
  protocol: EntrypointProtocol;
  address?: string;
  port: number;
  host?: string;
  /** VirtualFleet makes the domain lead to this node. */
  dns?: boolean;
  subdomain?: Subdomain;
  certificate?: EntrypointCertificate;
  /** The only groups whose instances may use it. Absent for everybody. */
  from?: Array<string>;
  /** The only addresses and networks that may use it. Absent for everybody. */
  allow?: Array<string>;
  /** Visitors must give a password. */
  password?: boolean;
  /** Its visitors are counted. */
  visits?: boolean;
  /** The addresses and networks whose visits do not count. Absent for none. */
  uncounted?: Array<string>;
  /** The relays that are believed about the address of the visitors. Absent for none. */
  relays?: Array<string>;
  /** A page says that the site is in maintenance. */
  maintenance?: boolean;
  /** What this page says, even when it is off. Absent for the usual words. */
  message?: string;
  /** The requests that one address may send in a minute. Absent for no limit. */
  visitor_limit?: number;
  /** It leads to a preview: its password is the one of all the previews of the project. */
  preview?: boolean;
  /** Port 80, in HTTP, leads to it. */
  redirect?: boolean;
  /** Why the redirect does not work. */
  redirect_problem?: string;
  reach?: EntrypointReach;
  check: HealthCheck;
  algorithm: BalancingAlgorithm;
  origin_weight: number;
  replica_weight: number;
  max_active: number;
  over: Overflow;
  queue: number;
  /**
   * `unavailable` when no instance can answer, `closed` when the port
   * cannot be opened, `maintenance` when a page says so instead of the site.
   */
  state: "serving" | "unavailable" | "closed" | "maintenance";
  /** Why it is closed. */
  problem?: string;
  traffic: Traffic;
  /** The origin, then its replicas. */
  instances: Array<EntrypointInstance>;
  created_at: string;
}

export interface VisitCount {
  /** Each fingerprint counts once. A home, or an office, often has a single address. */
  visitors: number;
  /** How many times they came. A new visit begins after 30 minutes without a page. */
  visits: number;
  /** Pages seen, in HTTP and HTTPS only. */
  views: number;
  /** Bytes received from them, in TCP and UDP only. */
  in: number;
  /** Bytes sent to them, in TCP and UDP only. */
  out: number;
}

/** The requests that are no page seen by somebody. */
export interface VisitApart {
  /** Requests of the robots that say so and of the programs. */
  robots: number;
  /** Requests that got an error. */
  errors: number;
  /** What the pages load, and what programs ask for. */
  files: number;
}

/** Where an address probably is. What is not known is absent. */
export interface VisitPlace {
  /** Two letters, such as `FR`, or `local` for a private address. */
  country?: string;
  city?: string;
  /** Who gives access to the Internet. */
  provider?: string;
}

export interface VisitDay {
  /** In the time zone of the node, such as 2027-01-31. */
  date: string;
  count: VisitCount;
  apart: VisitApart;
}

export interface VisitGroup {
  place: VisitPlace;
  count: VisitCount;
}

export interface VisitedPage {
  /** Without what follows `?`. What looks like a token is replaced by `…`. */
  path: string;
  count: VisitCount;
}

export interface Visitor {
  /** The fingerprint, which comes from the address and from a key of this entrypoint. */
  id: string;
  place: VisitPlace;
  count: VisitCount;
  /** It may come before the period. */
  first_at: string;
  last_at: string;
}

export interface VisitedView {
  time: string;
  visitor: string;
  place: VisitPlace;
  path: string;
}

/** The base that tells the places: DB-IP Lite, under the CC BY 4.0 licence. Who shows them must link to https://db-ip.com. */
export interface VisitPlaces {
  /** False when the settings say not to. */
  wanted: boolean;
  /** Of the base in use, such as 2027-01. Absent until there is one. */
  month?: string;
  loading?: boolean;
  /** Why there is none, or no newer one. */
  failure?: string;
}

export interface Visits {
  /** False when nobody counts the visitors now. What was counted stays. */
  counting: boolean;
  /** The visits of today alone take all the room that the settings give: no more are counted. */
  full?: boolean;
  /** The first day that is kept. */
  since?: string;
  total: VisitCount;
  today: VisitCount;
  apart: VisitApart;
  /** Every day of the period, the last one being today. */
  days: Array<VisitDay>;
  /** The 50 first ones. */
  countries: Array<VisitGroup>;
  /** The 50 first ones. */
  cities: Array<VisitGroup>;
  /** The 50 first ones. */
  providers: Array<VisitGroup>;
  /** The 1000 most seen. */
  pages: Array<VisitedPage>;
  /** How many different pages were seen. */
  pages_seen: number;
  /** The last 100 who came. */
  visitors: Array<Visitor>;
  /** The last 50 pages seen. */
  latest: Array<VisitedView>;
  places: VisitPlaces;
}

export interface VisitTrail {
  visitor: Visitor;
  /** The pages, the first one first: the last 200 at most. */
  steps: Array<VisitStep>;
  /** There are older ones. */
  more?: boolean;
}

export interface VisitStep {
  time: string;
  path: string;
  /** Another visit begins. */
  begins?: boolean;
}

/**
 * Whether the Internet reaches it by its domain. Absent without a domain,
 * when the domain only leads to private addresses, and before the first look.
 */
export interface EntrypointReach {
  /**
   * `confirmed`: someone came from the Internet in the last day, or the node
   * finds itself at its public address. `unconfirmed`: neither, which is not
   * always a problem, since some routers do not let the node come back to
   * itself. `elsewhere`: the domain leads to another address than the one of
   * the node, as it does behind a relay. `nowhere`: it has no address.
   */
  state: "confirmed" | "unconfirmed" | "elsewhere" | "nowhere";
  /** Where the domain leads. */
  addresses: Array<string>;
  /**
   * What the node meets at the public address: itself, another program,
   * something that nothing identifies, a refusal, or no answer.
   */
  found?: "self" | "other" | "open" | "refused" | "silent";
  /** The private address of the node, when what links it to the Internet must send the ports there. */
  forward_to?: string;
  /** Those that must be open from the Internet, the one of the redirect included. */
  ports: Array<number>;
  /** When someone last came from the Internet, since the server started. */
  visited_at?: string;
  checked_at: string;
}

export interface EntrypointCertificate {
  auto: boolean;
  /** `failed` when there is none, or when it is old and cannot be renewed. */
  state: "pending" | "valid" | "failed" | "expired";
  issuer?: string;
  expires_at?: string;
  /**
   * Why the last request failed: the authority did not find this node
   * behind the domain, refused because there were too many requests, or
   * did not answer. `provider`: the DNS provider did not take the proof.
   */
  reason?: "domain" | "rate_limit" | "unreachable" | "provider" | "other";
  /** What the authority said. */
  failure?: string;
  next_try?: string;
}

export interface EntrypointInstance {
  name: string;
  replica: boolean;
  state: "receiving" | "starting" | "failing" | "draining" | "paused" | "down";
  /** What its health check found. */
  failure?: string;
  /** The user took it out. */
  paused: boolean;
  traffic: Traffic;
}

/**
 * An average over the last seconds. In TCP, a request is a connection. In UDP,
 * it is a session: what an address and a port of a client exchange with an
 * instance, until a silence.
 */
export interface Traffic {
  /** Per second. */
  requests: number;
  /** Per second. */
  errors: number;
  /** Seconds before the answer that 95 % of the requests do not exceed. Absent without a request. */
  latency?: number;
  /** Requests in progress. */
  active: number;
  /** Requests that wait for room. */
  waiting: number;
  /** Bytes per second from the clients. */
  in: number;
  /** Bytes per second to the clients. */
  out: number;
}

export interface EntrypointList {
  items: Array<Entrypoint>;
  /** Among 80 and 443, those that another program has. */
  busy_ports: Array<BusyPort>;
  /** Who issues the automatic certificates. */
  authority: string;
  warnings?: Warnings;
}

export interface BusyPort {
  port: number;
  /** The program or the container that has it, if it is known. */
  holder?: string;
}

export interface CheckList {
  items: Array<CheckResult>;
}

export interface CheckResult {
  subject: "port" | "redirect" | "domain" | "target" | "state";
  status: "ok" | "warning" | "failed";
  reason: "port_free" | "port_shared" | "port_taken" | "port_denied" | "redirect_ready" | "redirect_taken" | "redirect_denied" | "redirect_answered" | "domain_here" | "domain_elsewhere" | "domain_unknown" | "domain_taken" | "domain_managed" | "target_answers" | "target_silent" | "target_unhealthy" | "target_stopped" | "local_state";
  details: Record<string, string>;
}

export interface Plan {
  actions: Array<string>;
  /** The settings that would change. */
  changes?: Array<SettingChange>;
  /** The running instances that would stop for a while. */
  interrupts?: Array<string>;
  /** Others may be touched too, but an engine inside does not answer. */
  unlisted?: boolean;
  /**
   * For a deletion: the disks or volumes that VirtualFleet made for the
   * instance. They are deleted with it, unless `keep_volumes`. The others
   * always stay.
   */
  volumes?: Array<string>;
  /** What it is better to know first, such as a lack of memory. */
  warnings?: Array<string>;
}

export interface SettingChange {
  setting: string;
  /** Absent for the default value. */
  before?: unknown;
  /** Absent for the default value. */
  after?: unknown;
  /**
   * `live`: at once. `restart`: when the instance starts again.
   * `recreate`: in a new container, which keeps the volumes.
   */
  effect: "live" | "restart" | "recreate";
}

export interface Operation {
  id: string;
  action: OperationAction;
  instance: string;
  type: InstanceType;
  status: "pending" | "running" | "succeeded" | "failed";
  error?: string;
  /** Who asked for it. Absent for the operations of older versions. */
  actor?: Actor;
  created_at: string;
  finished_at?: string;
  /**
   * What it is better to know, such as a lack of memory. Only in the
   * answer to the request for the operation.
   */
  warnings?: Array<string>;
}

export interface OperationList {
  items: Array<Operation>;
}

export interface Network {
  name: string;
  engine: Engine;
  ownership: Ownership;
  /** Absent for a network that VirtualFleet cannot make. */
  kind?: NetworkKind;
  /** It holds the instances that name no network. */
  default?: boolean;
  driver?: string;
  subnets?: Array<string>;
  /** The network card of the node that a bridge uses. */
  interface?: string;
  project?: string;
  /** The only group that may use it. */
  group?: string;
  members: Array<NetworkMember>;
}

export interface NetworkMember {
  name: string;
  type: InstanceType;
  /** Absent when the instance is stopped, or when only the router of the local network knows it. */
  address?: string;
}

export interface NetworkList {
  items: Array<Network>;
  /** The network cards of the node, for a bridge. */
  cards: Array<NetworkCard>;
  /** A range of addresses that nothing uses. */
  free_range?: string;
  /** A private IPv6 range that nothing uses. */
  free_range6?: string;
  warnings?: Warnings;
}

export interface NetworkCard {
  name: string;
  addresses?: Array<string>;
  gateway?: string;
  /** It is a bridge of the node: the VMs on it reach the node too. */
  bridge?: boolean;
  /** A Wi-Fi card cannot carry a bridge. */
  wireless?: boolean;
}

export interface NetworkCreate {
  name: string;
  /** The instances that the network is for. */
  type: InstanceType;
  kind: NetworkKind;
  /**
   * Such as 10.84.1.0/24, a free one by default. For the containers of a
   * bridge, the part of the local network that they may take, outside the
   * addresses that its router gives.
   */
  range?: string;
  /**
   * IPv6 addresses too, for a network that is not a bridge: `auto`, or a
   * range from /48 to /112. The node hides a private one, inside fd00::/8,
   * behind its own address. It passes a public one on: a router must send it
   * to the node, and its instances are then reached directly, on the ports
   * that a VM opens or that a container publishes.
   */
  range6?: string;
  /** The network card of the node, for a bridge. The only one by default. */
  interface?: string;
}

export interface BridgeCreate {
  /** The network card of the node. The only one by default. */
  card?: string;
  /**
   * Go on although rules of the firewall of the node name the card, or cannot be
   * read. With a bridge, they no longer see what comes in. The dry run gives them
   * in `warnings`.
   */
  accept_firewall?: boolean;
}

export interface BridgeList {
  items: Array<Bridge>;
  trial?: BridgeTrial;
}

export interface Bridge {
  name: string;
  /** The network card that it holds. */
  card: string;
  /** What sets the network of the node, such as `systemd-networkd`. */
  manager: string;
  /** What VirtualFleet wrote for it. */
  files: Array<string>;
  /** The networks that use it. */
  networks: Array<string>;
  created_at: string;
}

/** The first rule that matches decides. What is absent matches everything. */
export interface FirewallRule {
  action: FirewallAction;
  direction: FirewallDirection;
  /** One of the `protocols` of the driver, such as tcp. */
  protocol?: string;
  /** Of the destination: 22, 8000:8010, or several with commas. */
  ports?: string;
  source_ports?: string;
  /** An address or a network, such as 192.168.1.0/24. */
  from?: string;
  to?: string;
  /** The interface of the node that it comes through. */
  enter?: string;
  /** The interface of the node that it goes out by. */
  leave?: string;
  family?: FirewallFamily;
  comment?: string;
  /** What goes to the journal: the connections that begin, or every packet. */
  log?: "new" | "all";
  /** It is kept, and does nothing. */
  disabled?: boolean;
  /** The profile of UFW that the ports come from. */
  app?: string;
  /** A rule of the driver that the other fields cannot tell. It can be moved or deleted, not changed. */
  foreign?: string;
}

export interface FirewallRedirect {
  protocol: "tcp" | "udp";
  /** The one of the node. */
  port: number;
  /** Another port of the node, or an address and a port such as 192.168.1.20:80. */
  to: string;
  /** Only for this address or network. */
  from?: string;
  enter?: string;
  comment?: string;
  disabled?: boolean;
}

/** What happens to what no rule matches. */
export interface FirewallDefaults {
  in: FirewallAction;
  out: FirewallAction;
  forward: FirewallAction;
  /** For the ports that containers publish and that no rule names: `allow` or `deny`. Once a rule lets someone in to such a port, `in` applies to the others. */
  published: FirewallAction;
}

export interface FirewallConfig {
  /** `ufw` or `nftables`. Only one applies at a time. */
  driver: string;
  enabled: boolean;
  defaults: FirewallDefaults;
  /** One of the `logging` of the driver, from `off`. */
  logging: string;
  rules?: Array<FirewallRule>;
  redirects?: Array<FirewallRedirect>;
}

export interface FirewallChange {
  config: FirewallConfig;
  /** The one of the firewall that was read. */
  revision: string;
  /** The one of the account. Neither a check nor the socket of the node needs it. */
  password?: string;
  /** Of the authenticator app, or a recovery code. Only with the double authentication. */
  code?: string;
}

export interface FirewallDriver {
  name: string;
  installed: boolean;
  active: boolean;
  /** The one to install to have it. */
  package: string;
  protocols: Array<string>;
  logging: Array<string>;
  /** It can redirect ports. */
  redirects: boolean;
  /** A rule can log every packet. */
  log_all: boolean;
}

export interface FirewallOthers {
  /** The program that made them, when their names tell: docker, libvirt, fail2ban or virtualfleet. */
  owner?: string;
  table: string;
  lines: Array<string>;
}

/** The last change, unless it was kept. */
export interface FirewallTrial {
  id: string;
  /**
   * `applying`, then `waiting` for someone to keep it. Else `undoing`, then
   * `undone`, or `broken` when the node could not go back.
   */
  phase: "applying" | "waiting" | "undoing" | "undone" | "broken";
  /** Seconds left to keep it, while it waits. */
  remaining?: number;
  /** Why it was undone: nobody kept it in time, someone canceled it, or it could not be applied. */
  cause?: "expired" | "canceled" | "failed";
  /** The same in words. */
  reason?: string;
  started: string;
}

export interface Firewall {
  config: FirewallConfig;
  /** It changes with the rules, whoever changes them. */
  revision: string;
  drivers: Array<FirewallDriver>;
  /** VirtualFleet changed it already. */
  managed: boolean;
  others: Array<FirewallOthers>;
  /** A firewall that VirtualFleet does not know how to change, such as firewalld. Nothing can be changed while it runs. */
  blocker?: string;
  trial?: FirewallTrial;
}

export interface FirewallClosure {
  protocol: string;
  port: number;
  families: Array<FirewallFamily>;
  /** What answers there: the SSH of the node, the interface of VirtualFleet, an entrypoint, an instance or another program. */
  role: "ssh" | "interface" | "entrypoint" | "instance" | "program";
  name?: string;
  /** Only for some of those who can come. */
  partly: boolean;
}

export interface FirewallPlan {
  /** The ports in use that it closes, those of the node that matter most first. */
  closes: Array<FirewallClosure>;
  /** You could not come back from where you are. */
  session: boolean;
  /** The node would no longer reach the Internet by itself: no name, no update. */
  outgoing: boolean;
}

export interface FirewallAnswer {
  /** The `id` of the change that is tried. */
  trial: string;
}

export interface FirewallEntry {
  at: string;
  /** It was let in. */
  passed: boolean;
  enter?: string;
  leave?: string;
  from?: string;
  to?: string;
  protocol?: string;
  port?: number;
}

/** The last change of the network, unless it was kept. */
export interface BridgeTrial {
  bridge: string;
  card: string;
  action: "create" | "remove";
  /**
   * `applying`, then `waiting` for someone to keep it. Else `undoing`, then
   * `undone`, or `broken` when the node only has its address back until it
   * starts again.
   */
  phase: "applying" | "waiting" | "undoing" | "undone" | "broken";
  /** Seconds left to keep it, while it waits. */
  remaining?: number;
  /** Why it was undone: nobody kept it in time, someone canceled it, or the network did not answer. */
  cause?: "expired" | "canceled" | "failed";
  /** The same in words. */
  reason?: string;
}

export interface Volume {
  name: string;
  engine: Engine;
  kind: VolumeKind;
  ownership: Ownership;
  /** libvirt storage pool. */
  pool?: string;
  /** For a container volume in a pool, the directory of the node with its files. They stay when the volume is deleted. */
  path?: string;
  /** The most it can hold. Absent without a limit. */
  capacity?: number;
  /** What it takes. Absent while it is not known. */
  used?: number;
  project?: string;
  /** The instance that it was made for, which may be gone. */
  made_for?: string;
  /** The instances that have it, running or not. */
  used_by: Array<string>;
  /** Other disks only hold their differences with it. */
  base?: boolean;
}

export interface VolumeCreate {
  name: string;
  /** A storage pool of the node. By default, the volume is where Docker keeps its own. */
  pool?: string;
}

export interface VolumeList {
  items: Array<Volume>;
  warnings?: Warnings;
}

export interface Pool {
  name: string;
  ownership: Ownership;
  /** Absent unless it is a directory of the node. */
  path?: string;
  active: boolean;
  /** It holds the images, and the disks that name no pool. */
  default?: boolean;
  capacity?: number;
  available?: number;
  volumes: number;
}

export interface PoolList {
  items: Array<Pool>;
}

export interface PoolCreate {
  name: string;
  /** A directory of the node. It is made if it is missing. */
  path: string;
}

export interface StoredImage {
  type: InstanceType;
  id: string;
  /** Absent when another version has taken it, or when it came from an address. */
  name?: string;
  title?: string;
  /** The start of its checksum, empty until it is there. */
  version: string;
  /** Its checksum is the one that its publisher gives. */
  verified?: boolean;
  size?: number;
  created_at?: string;
  used_by: Array<string>;
  state: "ready" | "downloading" | "failed";
  /**
   * `available` when the node does not have the latest version, `old` when
   * it also has a newer one. Without a check, only `old` can be there.
   */
  update?: "current" | "available" | "old";
  /** Why the last download failed. */
  error?: string;
  /**
   * For a container image: those that do not run the latest version of
   * this name. `updateImage` replaces them.
   */
  outdated?: Array<string>;
}

export interface ImageRenewal {
  /** The image of the containers, such as postgres:18. */
  name: string;
}

export interface StoredImageList {
  items: Array<StoredImage>;
  warnings?: Warnings;
}

export interface BuildCache {
  /** The one whose VM it is in. Nothing for the node. */
  project?: string;
  /** In bytes. What an image holds too does not count. */
  size: number;
  /** What clearing the builds of VirtualFleet alone would free. */
  own: number;
  /**
   * The disk of the cache is mounted with "discard": deleting a lot at once may
   * slow it for hours. Only known on the node.
   */
  discard?: boolean;
}

export interface BuildCacheList {
  /**
   * In bytes, the room that what the builds of VirtualFleet left may take on each
   * engine: 0 for no limit. It is a setting.
   */
  limit: number;
  items: Array<BuildCache>;
  warnings?: Warnings;
}

export interface Registry {
  host: string;
  username: string;
  changed_at: string;
}

export interface RegistryList {
  items: Array<Registry>;
}

export interface RegistryChange {
  username: string;
  /** A password, or better, a token that can only read. */
  password: string;
}

/** A value that a script asks for. */
export interface ScriptInput {
  name: string;
  description?: string;
  default?: string;
  required: boolean;
  /** Neither the state nor the log shows it. */
  secret: boolean;
}

export interface Script {
  name: string;
  description?: string;
  text: string;
  inputs: Array<ScriptInput>;
  changed_at: string;
}

export interface Backup {
  id: string;
  /** It is the state of VirtualFleet, and has no instance. */
  state: boolean;
  instance: string;
  type?: InstanceType;
  group?: string;
  /** The instance still exists. */
  exists: boolean;
  destination: string;
  /** The one that asked for it. */
  schedule?: string;
  /** `safety`: made before a restore, to be able to go back. `update`: made before an update. */
  reason: "manual" | "schedule" | "safety" | "update";
  status: "waiting" | "running" | "succeeded" | "failed";
  /** Why it failed. On one that succeeded, what the last check found. */
  error?: string;
  /** In the destination, in bytes. */
  size: number;
  /** While it runs, what was read so far. */
  read?: number;
  /**
   * What the copy is worth. `clean`: the instance was stopped, `frozen`: its files
   * were settled first, `crash`: as after a power cut, which databases and file
   * systems recover from, `live`: files changed during the copy.
   */
  consistency?: "clean" | "frozen" | "crash" | "live";
  /** What the backup does not have. */
  warnings?: Array<string>;
  export?: BackupExport;
  trial?: BackupTrial;
  created_at: string;
  finished_at?: string;
  /** When VirtualFleet deletes it. Absent when only its schedule decides. */
  expires_at?: string;
  checked_at?: string;
}

export interface BackupFiles {
  /** `unread` means that the backup must be read to its end first, and `reading` that it goes on. */
  state: "ready" | "unread" | "reading";
  /** What there is to read, in bytes. */
  size?: number;
  /** What was read so far. */
  read?: number;
  /** The directory, as the container has it. */
  path: string;
  /** What it has, the directories first. At most 2000. */
  items: Array<BackupFile>;
  /** How many there are. */
  total: number;
}

export interface BackupFile {
  path: string;
  /** A `hardlink` is the same file as its target. `other` is a socket, a pipe or a device. */
  kind: "file" | "directory" | "link" | "hardlink" | "other";
  size?: number;
  modified_at?: string;
  /** Of a link. */
  target?: string;
}

/** What the instance exported just before the backup. Absent when nothing was asked for. */
export interface BackupExport {
  /** The one that VirtualFleet knows how to load again. Absent when a command of the user made the export. */
  database?: DatabaseEngine;
  /** In bytes, before the compression. */
  size: number;
  /** Why there is none. The rest of the backup is good. */
  error?: string;
}

/**
 * What became of a copy restored from this backup, which had no network and nothing of
 * the node, and was deleted at once. Absent when it was not the last one to be tried.
 */
export interface BackupTrial {
  /** `skipped`: the copy could not be made, which says nothing of the backup. */
  status: "running" | "succeeded" | "failed" | "skipped";
  /** Why the copy does not start, or was not made. */
  error?: string;
  /** What to know about it, such as what the copy did without. */
  notes?: Array<string>;
  started_at: string;
  finished_at?: string;
}

export interface BackupList {
  items: Array<Backup>;
}

export interface BackupCreate {
  /** Not needed when there is only one. */
  destination?: string;
  mode?: BackupMode;
}

export interface StateBackupCreate {
  /** Not needed when there is only one. */
  destination?: string;
}

export interface Snapshot {
  name: string;
  instance: string;
  status: SnapshotStatus;
  /** Made before going back to another one, and deleted at `expires_at`. */
  auto: boolean;
  /** The guest had written everything on its disks. */
  frozen: boolean;
  /** The VM did not run. Without this nor `frozen`, its disks are as after a power cut. */
  off: boolean;
  /** The name of the one before it. */
  parent?: string;
  /** The VM goes on from this one. */
  current: boolean;
  /** Those that must be deleted before this one can be. */
  needed_by: Array<string>;
  created_at: string;
  expires_at?: string;
}

export interface SnapshotList {
  items: Array<Snapshot>;
}

export interface SnapshotCreate {
  /** Lowercase letters, digits and dashes. */
  name: string;
}

export interface SnapshotRevert {
  /** Keep first what the VM holds. Without it nothing brings it back. */
  safety?: boolean;
  /** Accept that what runs stops for a while. */
  restart?: boolean;
}

export interface BackupRestore {
  /** Of a new instance. Without it, the data go back to where they come from. */
  name?: string;
  /** Of the new instance. */
  group?: string;
  /** Save first what the instance holds. Without it nothing brings it back. */
  safety?: boolean;
  /** Accept that what runs stops for a while. */
  restart?: boolean;
  /** Only load the export of the backup, in a database that runs. */
  export?: boolean;
  /** Only put this file, or this directory, back in the container that was saved. Such as /data/notes.txt. */
  file?: string;
  /** With `export`, another instance that exists and runs the same kind of database. By default, the one that was saved. */
  into?: string;
}

export interface BackupDestination {
  name: string;
  /** The directory, or the address of the bucket: `s3://host/bucket/directory`. */
  path: string;
  s3?: S3Storage;
  /** Why nothing can go there now. */
  problem?: string;
  /** Where its disk is mounted. `/` is the disk of the system. */
  mount?: string;
  /** An S3 storage does not tell it. */
  free?: number;
  capacity?: number;
  backups: number;
  /** Of all its backups. */
  size: number;
  /** Those that save there. */
  schedules: Array<string>;
  /** What is good to know, when it was just added. */
  notes?: Array<string>;
  created_at: string;
}

export interface BackupDestinationList {
  items: Array<BackupDestination>;
  /** Someone took a copy of the key. Until then, losing the node means losing the backups. */
  key_saved: boolean;
}

/** Either `path` or `s3`. */
export interface BackupDestinationCreate {
  /** The whole path of a directory of the node, such as /mnt/backups. */
  path?: string;
  s3?: S3StorageChange;
}

/** How to reach a bucket. Its keys are never given back. */
export interface S3Storage {
  endpoint: string;
  region: string;
  bucket: string;
  prefix?: string;
  upload_limit?: number;
}

export interface S3StorageChange {
  /** The address of the storage, such as https://s3.example.org. Without http:// it uses TLS. */
  endpoint: string;
  /** VirtualFleet asks the storage for it when it is absent. */
  region?: string;
  bucket: string;
  /** A directory in the bucket, which it may share with other programs or other nodes. */
  prefix?: string;
  /** The ID of the key. Absent together with `secret_key`, a storage that is already known keeps its own. */
  access_key?: string;
  secret_key?: string;
  /** In megabits per second. There is none when it is absent or zero. */
  upload_limit?: number;
}

export interface BackupScan {
  /** The backups that came back in the list. */
  found: number;
  /** Those that are damaged, or that another key encrypted. */
  unreadable: number;
}

export interface BackupScheduleChange {
  /** Not needed when there is only one. */
  destination?: string;
  /** A second destination, which receives the same backups. Each one keeps as many, and one that fails does not stop the other. */
  copy_to?: string;
  /** Save every instance, even those to come. */
  all?: boolean;
  /** Instances to leave out of `all`. */
  except?: Array<string>;
  groups?: Array<string>;
  instances?: Array<string>;
  /** Save the state of VirtualFleet too. */
  state?: boolean;
  /** In the time of the node, such as 02:00. */
  time: string;
  /** Every day when empty. */
  days?: Array<Weekday>;
  /** How many backups of each instance to keep. */
  keep?: number;
  /** How long to keep them. One goes away when neither `keep` nor `keep_days` holds it, and all of them stay without both. */
  keep_days?: number;
  mode?: BackupMode;
  paused?: boolean;
  /** Restore a backup of each instance in a copy about once a month, to see whether it starts. The copy has no network and nothing of the node, and is deleted at once. */
  trial?: boolean;
}

export interface BackupSchedule {
  name: string;
  destination: string;
  /** The second destination, if any. */
  copy_to?: string;
  all: boolean;
  except: Array<string>;
  groups: Array<string>;
  instances: Array<string>;
  state: boolean;
  time: string;
  days: Array<Weekday>;
  keep: number;
  keep_days: number;
  mode?: BackupMode;
  paused: boolean;
  /** Backups are restored in a copy from time to time. */
  trial: boolean;
  /** Why it could not run the last time. */
  problem?: string;
  last_run_at?: string;
  next_run_at?: string;
}

export interface BackupScheduleList {
  items: Array<BackupSchedule>;
}

export interface BackupKey {
  key: string;
}

export interface ScriptList {
  items: Array<Script>;
}

export interface ScriptChange {
  description?: string;
  /** Without a first line that begins with `#!`, sh runs it. */
  text: string;
}

/** A script that a VM runs once, when it is new. */
export interface ScriptRun {
  /** From 1, in the order in which they run. */
  number: number;
  script: string;
  /** `skipped`: one before it failed. */
  status: "waiting" | "running" | "succeeded" | "failed" | "skipped";
  error?: string;
  started_at?: string;
  finished_at?: string;
}

export interface ScriptRunList {
  items: Array<ScriptRun>;
}

/** Fixed times, in the time of the node. */
export interface RoutineSchedule {
  /** Such as 02:00. With `every`, the first time of the day. */
  time: string;
  /** In minutes, at least 5, to run several times a day. */
  every?: number;
  /** Every day when empty. */
  days?: Array<Weekday>;
}

export interface RoutineChange {
  description?: string;
  /** Without a first line that begins with `#!`, sh runs it. */
  text: string;
  /** What the script asks for. */
  values?: Record<string, string>;
  /** The one that runs the script, a VM as root. Without it, the script has a container of its own. */
  instance?: string;
  /** Of its own container, debian:stable-slim by default. */
  image?: string;
  role?: RoutineRole;
  schedule?: RoutineSchedule;
  /** What starts it. After 12 times in an hour, the next ones are skipped: it may start itself. */
  events?: Array<RoutineEvent>;
  /** Only the events of these instances, apps or entrypoints. */
  about?: Array<string>;
  /** Only the alerts of these kinds. */
  alerts?: Array<AlertKind>;
  /** In minutes, 60 by default. The script is then stopped. */
  timeout?: number;
  /** Neither the time nor an event starts it. */
  paused?: boolean;
}

export interface Routine {
  name: string;
  description?: string;
  /** Only for an administrator. */
  text?: string;
  /** Only for an administrator, and without the secrets. */
  values?: Record<string, string>;
  inputs: Array<ScriptInput>;
  instance?: string;
  /** The instance that ran it no longer exists. */
  gone?: boolean;
  image?: string;
  role?: RoutineRole;
  schedule?: RoutineSchedule;
  events: Array<RoutineEvent>;
  about: Array<string>;
  alerts: Array<AlertKind>;
  timeout: number;
  paused: boolean;
  next_run_at?: string;
  last?: Execution;
}

export interface RoutineList {
  items: Array<Routine>;
}

export interface Execution {
  /** From 1 for each routine. */
  number: number;
  cause: "demand" | "schedule" | "event";
  /** Who asked for it. */
  by?: string;
  event?: RoutineEvent;
  /** The instance, the app or the entrypoint of the event. */
  about?: string;
  /** `missed`: the server was off at that time. `skipped`: another one was running, or events started too many. */
  status: "waiting" | "running" | "succeeded" | "failed" | "canceled" | "missed" | "skipped";
  error?: string;
  created_at: string;
  started_at?: string;
  finished_at?: string;
}

export interface ExecutionList {
  items: Array<Execution>;
}

/** What opens domains at a DNS provider. */
export interface DnsAccess {
  name: string;
  type: DnsProvider;
  region?: DnsRegion;
  /** Of its keys, when it is known. */
  expires_at?: string;
  changed_at: string;
  /** Those that VirtualFleet manages with it. */
  domains: Array<string>;
}

export interface DnsAccessList {
  items: Array<DnsAccess>;
}

/**
 * OVH needs the three keys of an application, IONOS `key_prefix` and
 * `key_secret`, Route 53 `access_key_id` and `secret_access_key`, Google Cloud
 * `service_account`, which is the JSON file of a key, and Azure `tenant_id`,
 * `client_id` and `client_secret`. The others need `token`, which is the secret
 * key at Scaleway.
 */
export interface DnsAccessChange {
  type: DnsProvider;
  region?: DnsRegion;
  application_key?: string;
  application_secret?: string;
  consumer_key?: string;
  token?: string;
  key_prefix?: string;
  key_secret?: string;
  access_key_id?: string;
  secret_access_key?: string;
  service_account?: string;
  tenant_id?: string;
  client_id?: string;
  client_secret?: string;
}

export interface OpenedDomainList {
  items: Array<string>;
}

export interface Domain {
  name: string;
  access: string;
  leads_to: LeadsTo;
  /** What it stands for now, as far as it is known. */
  addresses: Array<string>;
  /** Why an address of the node is not known. */
  problem?: string;
  subdomains: number;
}

export interface DomainList {
  items: Array<Domain>;
}

/** What is absent does not change. */
export interface DomainChange {
  /** Needed for a new one. */
  access?: string;
  leads_to?: LeadsTo;
}

export interface DnsRecord {
  type: string;
  value: string;
}

export interface Subdomain {
  host: string;
  domain: string;
  leads_to: LeadsTo;
  /** It leads where its domain does. */
  inherits: boolean;
  /** By someone, and not only by an entrypoint. */
  asked: boolean;
  /** Those that need it. */
  entrypoints: Array<string>;
  /** The apps that show their pull requests under it. */
  previews?: Array<string>;
  /** Nobody needs it any more. */
  removing?: boolean;
  /**
   * `changed`: someone changed its records at the provider, and VirtualFleet leaves
   * them so. `foreign`: VirtualFleet did not make its records, and does not touch them.
   */
  state: "pending" | "online" | "failed" | "changed" | "foreign";
  problem?: string;
  /** What the provider has, as far as it is known. */
  records: Array<DnsRecord>;
}

export interface SubdomainList {
  items: Array<Subdomain>;
}

export interface SubdomainChange {
  leads_to?: LeadsTo;
}

/** An access to the repositories of a forge. */
export interface Forge {
  name: string;
  type: ForgeKind;
  url: string;
  /** Its owner, when the access may read it. */
  account?: string;
  /** A GitHub App, and not a token. */
  app?: boolean;
  /** Where to choose the repositories of a GitHub App. */
  install_url?: string;
  /** When it is known. */
  expires_at?: string;
  changed_at: string;
  /** The apps that use it. */
  apps?: Array<string>;
}

export interface ForgeList {
  items: Array<Forge>;
}

export interface MailServer {
  host: string;
  port: number;
  /** `tls` protects the connection from the start, usually on port 465, and `starttls` right after, usually on port 587. */
  security: "tls" | "starttls" | "none";
  username?: string;
  /** It never comes out. Give it again when the server or the user name changes. */
  password?: string;
  from: string;
  to: Array<string>;
}

export interface ChannelChange {
  type: ChannelType;
  /** Of the webhook of Discord, of Slack or of your own, or of the topic of ntfy. It is a secret: who knows it can write there. */
  url?: string;
  /** For a webhook, signs what it receives: the header `X-VirtualFleet-Signature` is `sha256=` with the HMAC-SHA256 of the body. For ntfy, the access token, if the topic asks for one. For Telegram, the token of the bot. */
  secret?: string;
  /** Of Telegram: the number of the discussion, or the @name of a public channel. */
  chat?: string;
  mail?: MailServer;
  /** All of them when empty. */
  kinds?: Array<AlertKind>;
  /** Do not tell when an alert ends. */
  only_new?: boolean;
  paused?: boolean;
  language?: Language;
}

export interface Channel {
  name: string;
  type: ChannelType;
  /** The host that receives the messages, the discussion of Telegram, or who receives the e-mails. */
  target: string;
  /** A secret or a token is kept. */
  signed: boolean;
  /** Of Telegram. */
  chat?: string;
  mail?: MailServer;
  /** All of them when empty. */
  kinds: Array<AlertKind>;
  only_new: boolean;
  paused: boolean;
  language: Language;
  /** Of the last message that went through. */
  sent_at?: string;
  /** Why the last one did not go through. VirtualFleet tries again for a day. */
  error?: string;
  failing_since?: string;
}

export interface ChannelList {
  items: Array<Channel>;
}

export interface ForgeChange {
  type: ForgeKind;
  /** Of its home page. github.com or gitlab.com when absent. */
  url?: string;
  token: string;
}

export interface Repository {
  address: string;
  /** With its owner. */
  name: string;
  description?: string;
  /** The main one. */
  branch: string;
  private: boolean;
  changed_at?: string;
}

export interface RepositoryList {
  items: Array<Repository>;
  /** There are others, that a search finds. */
  more: boolean;
}

export interface GithubAppCreate {
  /** Of the access in VirtualFleet. */
  name: string;
  /** The one that will own the App. The account of the user when absent. */
  organization?: string;
  /** The page of this interface where GitHub sends the browser back. */
  page: string;
}

export interface GithubAppManifest {
  /** Where to send the manifest, in the field `manifest` of a form. */
  url: string;
  manifest: string;
  state: string;
}

export interface GithubAppFinish {
  state: string;
  code: string;
}

export interface Hook {
  /** To add to the address of this server. It is a secret. */
  path: string;
}

/** A new version that waits for someone to accept it. */
export interface Offer {
  branch?: string;
  tag?: string;
  /** To give to `deploy`. */
  commit: string;
}

export interface Suggestion {
  kind: SuggestionKind;
  /** Of the argument or of the variable, or the path of the volume. Absent for a port. */
  name?: string;
  /** What the repository gives, or the name that the volume would have. Absent when it gives none, and for a secret. */
  value?: string;
  /** The port that the app has. */
  before?: string;
  /** Its value must not be shown, and has to be given. */
  secret?: boolean;
  /** The one that asks for it. */
  file: string;
}

export interface SuggestionAnswer {
  kind: SuggestionKind;
  name?: string;
  /** Instead of the one of the suggestion. */
  value?: string;
  /** A secret of the group of the project, instead of a value. */
  secret?: string;
}

export interface SuggestionAnswers {
  accept?: Array<SuggestionAnswer>;
  ignore?: Array<SuggestionAnswer>;
}

export interface Group {
  name: string;
  /** It is the one of a project. */
  project: boolean;
  created_at: string;
  description?: string;
  /** The network of the new containers that name none. Empty for the one of everybody. */
  container_network?: string;
  /** The same for the VMs. */
  vm_network?: string;
  /** The storage pool of the disks of the new VMs that name none. */
  pool?: string;
  /** What the instances may ask for together, whether they run or not. 0 for no limit. */
  max_vcpu?: number;
  /** In bytes. 0 for no limit. */
  max_memory?: number;
  /** For the disks of the VMs, in bytes. 0 for no limit. */
  max_disk?: number;
  /** Replicas included. 0 for no limit. */
  max_instances?: number;
  /** It is for the previews of a project: it stays isolated, and goes away with them. */
  previews?: boolean;
  /** The instances are on a network that no other group reaches. */
  isolated: boolean;
  /** Whether the network of an isolated group leads to the Internet. */
  internet: boolean;
  usage: GroupUsage;
  /** How many of its instances run. */
  running: number;
  /** The containers without a limit of vCPU or of memory, which the usage does not show. */
  unlimited?: Array<string>;
  /** Those that only this group has. They are made with its first instance. */
  networks: Array<GroupNetwork>;
  /** The instances that are not on the network of the group, though it is isolated. */
  outside?: Array<string>;
}

export interface GroupNetwork {
  name: string;
  type: InstanceType;
}

/**
 * What the instances of a group ask for, whether they run or not. One that is
 * inside another only counts as one: it lives on what the other has.
 */
export interface GroupUsage {
  vcpu: number;
  memory: number;
  disk: number;
  instances: number;
}

/** A value that the containers and the apps of a group use by its name. */
export interface SharedSecret {
  group: string;
  name: string;
  description?: string;
  created_at: string;
  /** The last change of its value. */
  changed_at: string;
  uses: Array<SharedSecretUse>;
}

/** A container, or an app, some of whose variables or files are the secret. */
export interface SharedSecretUse {
  instance?: string;
  app?: string;
  variables: Array<string>;
  /** Their paths in the container. */
  files?: Array<string>;
  /** It still has an earlier value: relaunch it. */
  stale: boolean;
}

export interface SharedSecretList {
  items: Array<SharedSecret>;
}

export interface SharedSecretCreate {
  /** Letters, digits, dots, dashes and underscores. It never changes. */
  name: string;
  value: string;
  description?: string;
}

/** Only what changes. */
export interface SharedSecretChange {
  value?: string;
  description?: string;
}

export interface SharedSecretValue {
  value: string;
}

/** Everything that is stale, when both are absent. */
export interface SecretRelaunch {
  instances?: Array<string>;
  apps?: Array<string>;
}

export interface SecretRelaunched {
  operations: Array<Operation>;
  releases: Array<SecretRelease>;
}

export interface SecretRelease {
  app: string;
  release: Release;
}

export interface GroupList {
  items: Array<Group>;
}

export interface GroupCreate {
  /** Lowercase letters, digits and dashes. It never changes. */
  name: string;
  description?: string;
  /** The network of the new containers that name none. Empty for the one of everybody. */
  container_network?: string;
  /** The same for the VMs. */
  vm_network?: string;
  /** The storage pool of the disks of the new VMs that name none. */
  pool?: string;
  /** What the instances may ask for together, whether they run or not. 0 for no limit. */
  max_vcpu?: number;
  /** In bytes. 0 for no limit. */
  max_memory?: number;
  /** For the disks of the VMs, in bytes. 0 for no limit. */
  max_disk?: number;
  /** Replicas included. 0 for no limit. */
  max_instances?: number;
  /** The instances are on a network that no other group reaches. */
  isolated?: boolean;
  /** Whether the network of an isolated group leads to the Internet. */
  internet?: boolean;
}

/** Only what changes. */
export interface GroupChange {
  description?: string;
  /** The network of the new containers that name none. Empty for the one of everybody. */
  container_network?: string;
  /** The same for the VMs. */
  vm_network?: string;
  /** The storage pool of the disks of the new VMs that name none. */
  pool?: string;
  /** What the instances may ask for together, whether they run or not. 0 for no limit. */
  max_vcpu?: number;
  /** In bytes. 0 for no limit. */
  max_memory?: number;
  /** For the disks of the VMs, in bytes. 0 for no limit. */
  max_disk?: number;
  /** Replicas included. 0 for no limit. */
  max_instances?: number;
  /** The instances are on a network that no other group reaches. */
  isolated?: boolean;
  /** Whether the network of an isolated group leads to the Internet. */
  internet?: boolean;
}

export interface GroupCopy {
  /** The name of the new group. */
  name: string;
}

export interface GroupChanged {
  group: Group;
  operations: Array<Operation>;
}

export interface Project {
  name: string;
  description?: string;
  /**
   * Whether its instances have a network of their own, which no other project
   * reaches. It is a rule of the group of the project, and changes with it.
   */
  isolated: boolean;
  rights?: Rights;
  vm?: ProjectVm;
  created_at: string;
  apps: Array<App>;
}

export interface ProjectList {
  items: Array<Project>;
}

export interface ProjectCreate {
  /** Lowercase letters, digits and dashes. */
  name: string;
  description?: string;
  /**
   * Gives its instances a network of their own. A group that already has the
   * name of the project keeps its rules, whatever is asked here.
   */
  isolated?: boolean;
  vm?: ProjectVmCreate;
}

/**
 * The VM where the project builds and runs everything. Absent when its apps run
 * on the node itself, or when the VM is gone.
 */
export interface ProjectVm {
  name: string;
  state: InstanceState;
  /** Whether an app with a script can have its VMs in it, which takes nested virtualization. */
  runs_vms: boolean;
}

/**
 * Gives the project a VM of its own, whatever it is: `{}` has the usual size.
 * Everything that the project deploys is built and runs in it. This cannot
 * change afterwards, but the settings of the VM can.
 */
export interface ProjectVmCreate {
  /** 2 when it is absent. */
  vcpu?: number;
  /** In bytes, 4 GiB when it is absent. */
  memory?: number;
  /** In bytes, 40 GiB when it is absent. */
  disk?: number;
  ssh_keys?: Array<string>;
}

/** Only what changes. */
export interface ProjectChange {
  description?: string;
  rights?: Rights;
}

/** A service of a file of Compose. */
export interface AppService {
  name: string;
  /** The name of its container. Absent when there is none. */
  instance?: string;
  state?: InstanceState;
  health?: AppHealth;
}

/**
 * What the VM of each version has, whatever its script asks for. What is absent
 * is up to the script, up to what was accepted the first time.
 */
export interface AppMachine {
  image?: string;
  vcpu?: number;
  memory?: number;
  disk?: number;
  /** The size of the disk that goes from one version to the next, in /data. */
  data?: number;
  network?: string;
  ssh_keys?: Array<string>;
}

/** Only what changes, from the next version. 0 or an empty value leaves it to the script again. */
export interface AppMachineChange {
  image?: string;
  vcpu?: number;
  memory?: number;
  disk?: number;
  data?: number;
  network?: string;
  ssh_keys?: Array<string>;
}

/** What VirtualFleet deploys from one repository, or an app of the catalog. */
export interface App {
  name: string;
  project: string;
  /** Empty for an app of the catalog. */
  repository: string;
  branch: string;
  /** The app of the catalog that it is. `args` are then its settings. */
  template?: string;
  /** The major version that it stays on, with a template. */
  line?: string;
  /** The versions that `updateApp` can go to. */
  updates?: Array<CatalogLine>;
  /** The apps of the catalog that it uses. It receives their addresses and their passwords. */
  links?: Array<AppLink>;
  /** The apps that are linked to it. */
  used_by?: Array<string>;
  /** The access that opens the repository. Absent when it is public. */
  forge?: string;
  trigger: Trigger;
  /** Of the tags to follow, such as `v*`. */
  pattern?: string;
  /** A new version waits for someone, in `offer`. */
  approve?: boolean;
  /** Nothing is deployed by itself, since an earlier version was put back. */
  paused?: boolean;
  offer?: Offer;
  /**
   * What the Dockerfile of the last version asks for, and that the app does not
   * have. Nothing changes until someone answers.
   */
  suggestions?: Array<Suggestion>;
  /** The last time that VirtualFleet read the repository, since it started. */
  looked_at?: string;
  /** Why the repository cannot be read. */
  repository_error?: string;
  /** The file of Compose, from the root of the repository. Absent with a Dockerfile. */
  compose?: string;
  /** The service of the file to publish. The one that needs the others when absent. */
  service?: string;
  /** Those of the file, in the order in which they start. */
  services?: Array<AppService>;
  /** The script that sets up a VM for each version. Absent with a Dockerfile or a file of Compose. */
  script?: string;
  vm?: AppMachine;
  /** From the root of the repository. Dockerfile, in the context, when absent. */
  dockerfile?: string;
  /** The directory that the build sees. All of the repository when absent. */
  context?: string;
  /** The stage of the Dockerfile to stop at. */
  target?: string;
  args?: Record<string, string>;
  /** The secrets of the build. Their values never come out. */
  secret_names?: Array<string>;
  /** More of them, with the name of the secret of its group that each one is. */
  shared_secrets?: Record<string, string>;
  /** The port that the program listens on. It must answer before a version goes online. */
  port?: number;
  /** How many earlier versions keep their image, or their VM. */
  keep: number;
  /** Where the first version will be published. Absent once it is: see the entrypoints. */
  domain?: string;
  https?: boolean;
  /** It shows its pull requests: see `getPreviews`. */
  previews?: boolean;
  preview?: PreviewOf;
  created_at: string;
  /** The name of its container or of its VM. Absent when there is none. */
  instance?: string;
  state?: InstanceState;
  health?: AppHealth;
  /** The version online. */
  live?: Release;
  /** The last version, unless it was skipped or canceled. */
  latest?: Release;
  /** The one that waits while another is on its way. */
  next?: Release;
}

/** What this app is the preview of. VirtualFleet looks after it. */
export interface PreviewOf {
  /** The name of the app that has previews. */
  app: string;
  /** What names it among the previews of the app. */
  key: string;
  kind: PreviewKind;
  /** Of the pull request, or 0. */
  number: number;
  /** Of the pull request, or the name of the branch or of the tag, or the start of the commit. */
  title: string;
  author?: string;
  /** Of its page at the forge. */
  url?: string;
  /** Where the preview is, once a version is online. */
  address: string;
}

export interface Previews {
  enabled: boolean;
  /** Their addresses are right under it: `app-12.preview.example.org`. */
  domain: string;
  /** How many previews the app has at the same time, at most. */
  max: number;
  /** How long a preview stays without a commit. */
  days: number;
  triggers: PreviewTriggers;
  /** The names of those of the previews. Their values never come out. */
  variables: Array<string>;
  /** The variables that the app has and the previews do not. A preview fails until each has a value, even an empty one. */
  missing: Array<string>;
  /** The one of their instances, isolated. Absent in the VM of a project. */
  group?: string;
  /** Why the pull requests cannot be read. Nothing is deleted meanwhile. */
  error?: string;
  /** The last time that VirtualFleet read the pull requests, since it started. */
  looked_at?: string;
  /** The databases of the app that VirtualFleet can fill for the previews. The rest of what it is linked to is new and empty in each. */
  databases: Array<PreviewDatabase>;
  subdomain?: Subdomain;
  /** The one of all the addresses. Absent until the first preview is online. */
  certificate?: EntrypointCertificate;
  /** The open pull requests, and what else has a preview or is about to, the last changed first. */
  items: Array<PullRequest>;
}

/** An open pull request, or the branch, the tag or the commit of a preview. */
export interface PullRequest {
  /** What names it among the previews of the app: the number of a pull request, or such as `b-develop`. */
  key: string;
  kind: PreviewKind;
  /** Of the pull request, or 0. */
  number: number;
  /** Of the pull request, or the name of the branch or of the tag, or the start of the commit. */
  title: string;
  author?: string;
  /** Of its page at the forge. */
  url?: string;
  /** Empty for a tag and for a commit. */
  branch: string;
  commit: string;
  /** It comes from another repository. */
  fork: boolean;
  /** Someone asked for this preview, which no trigger would make. */
  manual: boolean;
  /** The preview has an older commit: this one waits for someone to deploy it. */
  waiting: boolean;
  updated_at: string;
  /** Its preview. */
  app?: App;
  address?: string;
  /** When the preview goes away, without another commit. */
  until?: string;
  /**
   * Why there is no preview. `soon`: it is about to come. `fork`: anyone could run
   * something on this node. `limit`: there are enough of them. `idle`: no commit for
   * a while. `left`: it was deleted, or too old, until the next commit. `draft` and
   * `label`: the triggers do not want it. `manual`: only by hand.
   */
  reason?: "soon" | "fork" | "limit" | "idle" | "left" | "draft" | "label" | "manual";
  /** Why the preview could not be made or changed. */
  problem?: string;
}

/** Only what changes. */
export interface PreviewsChange {
  enabled?: boolean;
  /** Under a domain that VirtualFleet manages, and only for the previews. */
  domain?: string;
  max?: number;
  days?: number;
  triggers?: PreviewTriggersChange;
  /**
   * For the program and for the build. A null value takes the variable away. The
   * others stay.
   */
  variables?: Record<string, string | null>;
  /** Those that change. The others stay as they are. */
  databases?: Array<PreviewDatabaseChange>;
}

/** What gets a preview by itself. */
export interface PreviewTriggers {
  /** Each open pull request. */
  pulls: boolean;
  /** Even those that are drafts. */
  drafts: boolean;
  /** The one that a pull request must have, if any. */
  label: string;
  /** Patterns such as `develop` or `feat/*`, where a star does not go over a `/`. A branch that has an open pull request only has the preview of it, and the branch that the app follows has none. */
  branches: Array<string>;
  /** A pattern such as `v*-rc*`. Only the newest version has a preview. */
  tags: string;
  /** Each new commit is deployed. If not, it waits for someone. */
  follow: boolean;
}

/** Only what changes. */
export interface PreviewTriggersChange {
  pulls?: boolean;
  drafts?: boolean;
  /** Empty for any pull request. */
  label?: string;
  /** Replaces the whole list. */
  branches?: Array<string>;
  /** Empty for none. */
  tags?: string;
  follow?: boolean;
}

/** One of the three. */
export interface PreviewStart {
  branch?: string;
  tag?: string;
  /** Its 40 characters. */
  commit?: string;
}

export interface PreviewDatabase {
  /** The app of the catalog that it is, or `compose/` and the name of a service. */
  name: string;
  /** `postgresql` or `mariadb`, which also stands for MySQL. */
  engine: string;
  mode: PreviewDatabaseMode;
  /** The app of the catalog that holds the staging data. */
  from?: string;
  /** It begins again with each version, instead of staying from one commit to the next. */
  renew: boolean;
  /** Where the SQL script is in the repository. */
  script?: string;
  /** The SQL that a copy goes through before the preview can read it. */
  clean?: string;
  /** The largest database that is copied, in bytes. */
  limit: number;
}

/** Only what changes. Another mode also gives `renew` the value that is usual for it. */
export interface PreviewDatabaseChange {
  name: string;
  mode?: PreviewDatabaseMode;
  /** An app of the same project and of the same kind, that no other app uses. */
  from?: string;
  renew?: boolean;
  script?: string;
  clean?: string;
  /** 5 GiB when it is 0. */
  limit?: number;
}

export interface PreviewsPassword {
  /** A new one is made when it is empty. */
  password?: string;
}

/** Only what changes. An empty value goes back to the default one. */
export interface AppChange {
  repository?: string;
  branch?: string;
  /**
   * A file of Compose, instead of a Dockerfile. `args` and `secrets` are then its
   * variables. An app keeps its kind.
   */
  compose?: string;
  /** The service of the file to publish. `port` is its own. */
  service?: string;
  /**
   * A script such as deploy-vm.sh, instead of a Dockerfile. Each version gets a new
   * VM, where it runs once, as root. `args` and `secrets` are its variables. An app
   * keeps its kind.
   */
  script?: string;
  vm?: AppMachineChange;
  dockerfile?: string;
  context?: string;
  target?: string;
  /** A null value takes the argument away. The others stay. */
  args?: Record<string, string | null>;
  /**
   * For `RUN --mount=type=secret,id=NAME`. They never are in the image. A null
   * value takes the secret away. The others stay.
   */
  secrets?: Record<string, string | null>;
  /**
   * More of `secrets`, whose values are those of secrets of the group of the
   * project: it gives the name of the secret of each one. A variable has one
   * origin: the last choice counts. A null value takes it away. The others stay.
   */
  shared_secrets?: Record<string, string | null>;
  port?: number;
  keep?: number;
  /** The name of an access. Empty for a public repository. */
  forge?: string;
  /** `commit` for a new app, when absent. */
  trigger?: Trigger;
  /**
   * Of the tags to follow, such as `v*`. The previews, such as `v2.0-rc1`, only
   * count when it has a dash.
   */
  pattern?: string;
  approve?: boolean;
  /** Stop to deploy by itself for a while, or go on. */
  paused?: boolean;
  /**
   * All the apps of the catalog that it uses, in its project. The app receives
   * their variables, and reaches them by name.
   */
  links?: Array<AppLinkCreate>;
}

export interface AppCreate {
  repository: string;
  branch?: string;
  /**
   * A file of Compose, instead of a Dockerfile. `args` and `secrets` are then its
   * variables. An app keeps its kind.
   */
  compose?: string;
  /** The service of the file to publish. `port` is its own. */
  service?: string;
  /**
   * A script such as deploy-vm.sh, instead of a Dockerfile. Each version gets a new
   * VM, where it runs once, as root. `args` and `secrets` are its variables. An app
   * keeps its kind.
   */
  script?: string;
  vm?: AppMachineChange;
  dockerfile?: string;
  context?: string;
  target?: string;
  /** A null value takes the argument away. The others stay. */
  args?: Record<string, string | null>;
  /**
   * For `RUN --mount=type=secret,id=NAME`. They never are in the image. A null
   * value takes the secret away. The others stay.
   */
  secrets?: Record<string, string | null>;
  /**
   * More of `secrets`, whose values are those of secrets of the group of the
   * project: it gives the name of the secret of each one. A variable has one
   * origin: the last choice counts. A null value takes it away. The others stay.
   */
  shared_secrets?: Record<string, string | null>;
  port?: number;
  keep?: number;
  /** The name of an access. Empty for a public repository. */
  forge?: string;
  /** `commit` for a new app, when absent. */
  trigger?: Trigger;
  /**
   * Of the tags to follow, such as `v*`. The previews, such as `v2.0-rc1`, only
   * count when it has a dash.
   */
  pattern?: string;
  approve?: boolean;
  /** Stop to deploy by itself for a while, or go on. */
  paused?: boolean;
  /**
   * All the apps of the catalog that it uses, in its project. The app receives
   * their variables, and reaches them by name.
   */
  links?: Array<AppLinkCreate>;
  /** Also the name of its container. */
  name: string;
  /** Where to publish the app once its first version is online. It takes a port, which a script may tell. */
  domain?: string;
  /** With an automatic certificate. */
  https?: boolean;
  settings?: InstanceSettings;
}

export interface DatabaseUsers {
  app: string;
  project: string;
  engine: "postgresql" | "mariadb";
  /** Its name in the server. */
  database: string;
  users: Array<DatabaseUser>;
  roles: Array<DatabaseUser>;
}

export interface DatabaseUser {
  /** With its host when MariaDB restricts it, as in `lea@localhost`. */
  name: string;
  /** `main` is the user that the database was made with, and `system` one that the database needs. Neither can change. */
  kind: "main" | "system" | "user" | "role";
  disabled: boolean;
  profile: DatabaseProfile;
  /** Those that it has, and that give it more. */
  roles: Array<string>;
  /** What someone gave it by hand. */
  rights: Array<DatabaseRight>;
  /** How many others it has. */
  more_rights?: number;
  /** The tables and the other objects that are its own in PostgreSQL. In MariaDB, the views and the routines that run with its rights. */
  owns?: number;
  /** It owns something in another database of the same server. */
  owns_elsewhere?: boolean;
  /** The secret of the project that has its password, when VirtualFleet gave it. */
  secret?: string;
  /** The apps that are linked to the database with this user. */
  apps?: Array<string>;
}

export interface DatabaseRight {
  kind: "server" | "database" | "schema" | "table" | "routine" | "member";
  /** As in SQL. For `member`, a role that VirtualFleet does not manage. */
  on?: string;
  privileges: Array<string>;
}

export interface DatabaseUserCreate {
  /** Lowercase letters, digits and underscores. */
  name: string;
  profile?: DatabaseProfile;
  /** One at most in MariaDB. */
  roles?: Array<string>;
}

export interface DatabaseUserChange {
  profile?: DatabaseProfile;
  /** All of them: one that is missing is taken away. */
  roles?: Array<string>;
  disabled?: boolean;
}

export interface DatabaseRoleCreate {
  /** Lowercase letters, digits and underscores. */
  name: string;
  profile: DatabaseProfile;
}

export interface DatabaseRoleChange {
  profile: DatabaseProfile;
}

export interface AppLinkCreate {
  app: string;
  /** Of the names of the variables, such as `STATS_`, when two apps give the same ones. */
  prefix?: string;
  /** The user of this database that the app connects with, whose password VirtualFleet gave. The main one when absent. */
  user?: string;
}

export interface AppLink {
  app: string;
  prefix?: string;
  /** Of the database. The main one when absent. */
  user?: string;
  /** Their names. */
  variables: Array<string>;
}

export interface AppUpdateStart {
  /** A major version of `updates`. Its own when absent. */
  line?: string;
  /** Of the backup. The only one when absent. */
  destination?: string;
  /** Do not save the data first. */
  without_backup?: boolean;
}

export interface AppAccess {
  url?: string;
  /** To log in for the first time. */
  values: Array<AccessValue>;
  /** The variables of the apps that are linked to it. */
  gives: Array<AccessValue>;
}

export interface AccessValue {
  name: string;
  label?: Text;
  value: string;
  secret: boolean;
}

/** The same text in each language. */
export interface Text {
  en: string;
  fr: string;
}

export interface Catalog {
  items: Array<CatalogApp>;
}

export interface CatalogLine {
  /** The major version. For the community, a number that changes when the data may not open anymore. */
  line: string;
  version: string;
}

export interface CatalogApp {
  name: string;
  title: string;
  summary: Text;
  category: "database" | "storage" | "tools" | "security" | "ai" | "analytics" | "automation" | "business" | "communication" | "development" | "media" | "monitoring" | "web";
  website: string;
  /** Empty when it is not known. */
  license: string;
  /**
   * It comes from a public collection, and nobody has tried it with VirtualFleet.
   * It asks for no right.
   */
  community?: boolean;
  /** For the community, the template that it was made from. */
  source?: string;
  /** The name of its file, under `/logos/` of the web interface. */
  logo?: string;
  /** For the community, all that it downloads. */
  images?: Array<string>;
  /** For the community, what keeps its data. */
  volumes?: Array<string>;
  /** The major versions. The first one is the one to choose. */
  lines: Array<CatalogLine>;
  domain: "none" | "optional" | "required";
  /** It does not work without. */
  https?: boolean;
  questions: Array<CatalogQuestion>;
  /** The variables for the apps that are linked to it. */
  gives: Array<string>;
  /** What to know before and after. */
  note?: Text;
}

export interface CatalogQuestion {
  name: string;
  label: Text;
  hint?: Text;
  /** Without one, the answer is required, unless it is optional. */
  default?: string;
  /** The answer may be empty. */
  optional?: boolean;
  /** The answer is `true` or `false`. */
  option: boolean;
  /** It cannot change after the installation. */
  fixed?: boolean;
}

export interface Installation {
  /** Also its address for the apps that are linked to it. */
  name: string;
  template: string;
  /** The first one when absent. */
  line?: string;
  answers?: Record<string, string>;
  domain?: string;
  /** With an automatic certificate. */
  https?: boolean;
}

export interface Deployment {
  /** Its 40 characters. The last one of what the app follows when absent. Who is not an administrator may only give one of the last 1000 of its branch, or one of the tags that it follows. */
  commit?: string;
  /** Accept all that the script asks for its VM, now and later. */
  accept?: boolean;
}

/** One version of an app. */
export interface Release {
  number: number;
  status: ReleaseStatus;
  branch?: string;
  tag?: string;
  commit?: string;
  /** The first line of the commit. */
  message?: string;
  author?: string;
  committed_at?: string;
  /** The earlier version that it puts back. */
  restores?: number;
  /** Absent once it is deleted. */
  image?: string;
  error?: string;
  missing?: Rights;
  /** It failed because its script asks for a larger VM than what was accepted. */
  asks_more?: boolean;
  actor: Actor;
  created_at: string;
  started_at?: string;
  finished_at?: string;
}

export interface ReleaseList {
  items: Array<Release>;
}

export interface RepositoryCheck {
  repository: string;
  /** The name of an access. Absent for a public repository. */
  forge?: string;
}

export interface RepositoryRefs {
  /** The main branch. */
  default?: string;
  branches: Array<string>;
  tags: Array<string>;
}

export interface OutlineRequest {
  repository: string;
  /** The name of an access. Absent for a public repository. */
  forge?: string;
  /** The main one when absent. */
  branch?: string;
  /** Instead of the branch. */
  tag?: string;
  /** The file of Compose to read. The most likely one when absent. */
  compose?: string;
}

export interface Outline {
  /** The most likely one first. */
  compose_files: Array<string>;
  dockerfiles: Array<string>;
  /** What each Dockerfile asks for, in the same order. */
  images: Array<OutlineImage>;
  /** Those that set up a VM. The most likely one first. */
  scripts: Array<OutlineScript>;
  /** The file that was read, if any. */
  compose?: string;
  /** Why VirtualFleet cannot deploy this file as it is. */
  problem?: string;
  /** In the order in which they start. */
  services: Array<OutlineService>;
  variables: Array<OutlineVariable>;
  /** What an administrator has to grant to the project. */
  needs: Array<OutlineNeed>;
  /** What VirtualFleet does in its own way. */
  notes: Array<OutlineNote>;
}

export interface OutlineImage {
  file: string;
  /** Why it cannot be read. */
  problem?: string;
  /** The arguments of the build. */
  args: Array<OutlineArg>;
  /** The build stops at the last one, unless `target` names another. */
  stages: Array<OutlineStage>;
  /** The file that gives `variables`, such as .env.example. */
  example?: string;
  /** The ones that the program expects. */
  variables: Array<OutlineExample>;
}

export interface OutlineArg {
  name: string;
  default?: string;
  /** It has a default, which may be empty. */
  optional: boolean;
}

export interface OutlineStage {
  name?: string;
  /** In TCP. The first one is the most likely. */
  ports: Array<number>;
  /** The paths that it keeps data in. */
  volumes: Array<string>;
  /** The names of the variables that it sets. */
  env: Array<string>;
}

export interface OutlineExample {
  name: string;
  /** Absent for a secret. */
  default?: string;
  secret: boolean;
}

export interface OutlineScript {
  file: string;
  image?: string;
  vcpu?: number;
  memory?: number;
  disk?: number;
  data?: number;
  port?: number;
  /** Why it cannot be used as it is. */
  problem?: string;
}

export interface OutlineService {
  name: string;
  /** Absent when it is built from the repository. */
  image?: string;
  builds: boolean;
  /** The ones that it listens on, as far as the file tells. */
  ports: Array<number>;
}

export interface OutlineVariable {
  name: string;
  /** The value that the repository gives. */
  default?: string;
  /** Nothing gives it a value: the app must. */
  required: boolean;
}

export interface OutlineNeed {
  right: Right;
  service: string;
  /** Such as /dev/ttyUSB0. */
  what: string;
}

export interface OutlineNote {
  code: "ignored" | "read_only" | "volume" | "one_network" | "unpublished" | "skipped" | "volume_named";
  service?: string;
  what?: string;
}

export interface ImageFetch {
  type: InstanceType;
  name: string;
}

export interface AdoptionCreate {
  instances: Array<AdoptionChoice>;
  /** `default` when absent. */
  group?: string;
  /** Accept that they stop for a while. */
  restart?: boolean;
}

export interface AdoptionChoice {
  name: string;
  type?: InstanceType;
  /** Its new name. When absent, the one it has if it follows the rules, or one close to it. */
  as?: string;
}

export interface AdoptionPlan {
  group: string;
  /** In the order of the work. */
  items: Array<AdoptionItem>;
  /** What keeps the adoption from starting. */
  problems: Array<AdoptionProblem>;
  /** The longest pause of an instance, estimated, in seconds. */
  pause: number;
  /** The Docker Compose projects that the instances leave. */
  projects: Array<ComposeProject>;
}

export interface AdoptionItem {
  name: string;
  /** The name that it takes. */
  as: string;
  type: InstanceType;
  /** Docker Compose project. */
  project?: string;
  /** A copy takes its place, with the same volumes. */
  recreated: boolean;
  running: boolean;
  /** How long it should be unreachable, in seconds. 0 when it does not stop. */
  pause: number;
  /** The container whose network it uses, by its new name. */
  holder?: string;
  /** The containers that use its network, by their new names. */
  sharers: Array<string>;
  volumes: Array<Mount>;
  /** The volumes that VirtualFleet made for it, before it lost its state: deleting it deletes them. The others always stay. */
  owned?: Array<string>;
  ports: Array<Port>;
  /** How many environment variables it has. */
  variables: number;
  networks: Array<string>;
  image?: string;
  /** The name of its image now leads to another version. It keeps the one it has. */
  image_moved?: boolean;
  /** Some of the files written outside of the volumes, which the copy will not have. */
  lost?: Array<string>;
  /** How many such files there are. */
  lost_count?: number;
  /** A setting that VirtualFleet would refuse in a new instance. It stays. */
  warning?: string;
}

export interface AdoptionProblem {
  /**
   * `needs_holder`: it uses the network of `other`, which must be adopted
   * too. `needs_sharer`: `other` uses its network. `used_by_virtualfleet`: so
   * does `other`, which VirtualFleet manages. `group`: the group does not let it in.
   */
  code: "needs_holder" | "needs_sharer" | "used_by_virtualfleet" | "name" | "name_taken" | "group" | "swarm" | "auto_remove" | "shares_more" | "paused" | "transient";
  instance: string;
  other?: string;
  message: string;
}

export interface ComposeProject {
  name: string;
  /** Its files, which would create the containers a second time. */
  files: Array<string>;
  /** Its containers that are not adopted. */
  rest: Array<string>;
}

export interface AdoptionList {
  items: Array<Adoption>;
}

export interface Adoption {
  id: string;
  group: string;
  /** `paused`: a step failed, and someone must decide. */
  status: "running" | "paused" | "done" | "undone";
  /** The instances go back to what they were. */
  undoing: boolean;
  can_undo: boolean;
  actor?: Actor;
  created_at: string;
  finished_at?: string;
  /** In the order of the work. */
  items: Array<AdoptionStep>;
}

export interface AdoptionStep {
  name: string;
  /** The name it had. */
  former: string;
  type: InstanceType;
  recreated: boolean;
  /**
   * `adopted`: it works, and what it was is still there. `settled`: what
   * it was is gone. `released`: it is back as it was.
   */
  status: "waiting" | "adopting" | "adopted" | "settling" | "settled" | "releasing" | "released";
  /** Why the last attempt failed. */
  failure?: string;
}

export interface Event {
  time: string;
  kind: "instance" | "operation" | "alert" | "settings" | "entrypoint" | "network" | "storage" | "adoption" | "project" | "group" | "domain" | "backup" | "routine" | "approval";
  /** What happened: start, die, succeeded... */
  action: string;
  instance?: string;
  type?: InstanceType;
  entrypoint?: string;
  app?: string;
  group?: string;
  routine?: string;
}

export interface Error {
  code: "invalid_request" | "unauthorized" | "forbidden" | "code_required" | "too_many_attempts" | "weak_password" | "last_admin" | "totp_required" | "local_only" | "approval_required" | "approval_closed" | "cross_origin" | "read_only" | "not_found" | "name_taken" | "ambiguous_name" | "operation_in_progress" | "engine_unavailable" | "port_in_use" | "domain_in_use" | "local_state" | "restart_needed" | "protected" | "in_use" | "range_in_use" | "outdated" | "old_connection" | "no_space" | "quota_exceeded" | "guest_agent" | "internal";
  message: string;
  details?: Record<string, string>;
}

export interface TranslateFirewallResult {
  config: FirewallConfig;
  /** The rules that it cannot have. */
  lost: Array<string>;
}

export interface GetFirewallLogResult {
  items: Array<FirewallEntry>;
}

export interface AcceptRiskBody {
  /** Why it is accepted. */
  reason: string;
}

export class Client extends Core {
  /** Tell what the login page needs. */
  getAccess(options?: RequestOptions): Promise<Access>;

  /** Tell who the caller is, and what they may do. */
  getSession(options?: RequestOptions): Promise<Session>;

  /** List the accounts. */
  listAccounts(options?: RequestOptions): Promise<AccountList>;

  /**
   * Invite someone.
   *
   * The person chooses their password themselves, with the invitation.
   */
  createAccount(body: AccountCreate, options?: RequestOptions): Promise<Invitation>;

  /** Tell what createAccount would do, changing nothing. */
  planCreateAccount(body: AccountCreate, options?: RequestOptions): Promise<Plan>;

  /**
   * Change the role of an account.
   *
   * It applies at once, even to the consoles that are open.
   */
  changeAccount(name: string, body: AccountChange, options?: RequestOptions): Promise<Account>;

  /** Tell what changeAccount would do, changing nothing. */
  planChangeAccount(name: string, body: AccountChange, options?: RequestOptions): Promise<Plan>;

  /** Remove an account, its sessions and its API tokens. */
  deleteAccount(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteAccount would do, changing nothing. */
  planDeleteAccount(name: string, options?: RequestOptions): Promise<Plan>;

  /**
   * Give an account a new invitation.
   *
   * For an invitation that expired, a forgotten password or a lost phone.
   * The account works as before until the invitation is accepted.
   */
  inviteAgain(name: string, options?: RequestOptions): Promise<Invitation>;

  /** Tell what inviteAgain would do, changing nothing. */
  planInviteAgain(name: string, options?: RequestOptions): Promise<Plan>;

  /** List the API tokens. */
  listTokens(options?: RequestOptions): Promise<TokenList>;

  /**
   * Create an API token.
   *
   * It belongs to the account that creates it: it never has more rights than
   * this account, and goes away with it.
   */
  createToken(body: TokenCreate, options?: RequestOptions): Promise<TokenCreated>;

  /** Tell what createToken would do, changing nothing. */
  planCreateToken(body: TokenCreate, options?: RequestOptions): Promise<Plan>;

  /**
   * Revoke an API token.
   *
   * It stops working at once, even for the streams that are open.
   */
  deleteToken(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteToken would do, changing nothing. */
  planDeleteToken(name: string, options?: RequestOptions): Promise<Plan>;

  /**
   * List what the AI agents ask for.
   *
   * An agent only sees what it asked for itself, and needs no role for it. Who
   * is not an agent must be an administrator. What ended is kept for 30 days.
   */
  listApprovals(options?: RequestOptions & { status?: ApprovalStatus }): Promise<ApprovalList>;

  /** Show what an AI agent asks for. */
  getApproval(id: string, options?: RequestOptions & { wait?: number }): Promise<Approval>;

  /**
   * Let an AI agent do what it asks for.
   *
   * It is done at once, one time, in the name of the agent. `status` says how it
   * went: `outdated` when the plan is no longer the one that was shown, and then
   * nothing was done. Only for a person: no token can do it.
   */
  acceptApproval(id: string, options?: RequestOptions): Promise<Approval>;

  /** Refuse what an AI agent asks for. */
  refuseApproval(id: string, body?: ApprovalRefusal, options?: RequestOptions): Promise<Approval>;

  /**
   * Tell who did what.
   *
   * Every request that changes something, every console, every login, and
   * every request that a role does not allow. Entries are never modified, and
   * are kept for a year.
   */
  listAudit(options?: RequestOptions & { q?: string; action?: Array<string>; actor?: string; actor_kind?: ActorKind; result?: AuditResult; before?: number; limit?: number }): Promise<AuditList>;

  /** Describe the node and its engines. */
  getNode(options?: RequestOptions): Promise<Node>;

  /**
   * Tell what the node and its instances use now.
   *
   * The load is measured every 15 seconds. This gives the latest measure.
   */
  getLoad(options?: RequestOptions): Promise<Load>;

  /** Tell what the node used. */
  getNodeHistory(options?: RequestOptions & { period?: HistoryPeriod; until?: string }): Promise<History>;

  /** Tell how a storage filled up. */
  getStorageHistory(options: RequestOptions & { name: string; period?: HistoryPeriod; until?: string }): Promise<History>;

  /** List instances, managed or not. */
  listInstances(options?: RequestOptions & { type?: InstanceType; group?: string; ownership?: Ownership }): Promise<InstanceList>;

  /** Create an instance and start it. */
  createInstance(body: InstanceCreate, options?: RequestOptions): Promise<Operation>;

  /** Tell what createInstance would do, changing nothing. */
  planCreateInstance(body: InstanceCreate, options?: RequestOptions): Promise<Plan>;

  /** Describe one instance. */
  getInstance(name: string, options?: RequestOptions & { type?: InstanceType }): Promise<InstanceDetail>;

  /** Delete a managed instance. */
  deleteInstance(name: string, options?: RequestOptions & { type?: InstanceType; keep_volumes?: boolean; forget?: boolean }): Promise<Operation>;

  /** Tell what deleteInstance would do, changing nothing. */
  planDeleteInstance(name: string, options?: RequestOptions & { type?: InstanceType; keep_volumes?: boolean; forget?: boolean }): Promise<Plan>;

  /** Change the settings of a managed instance. */
  changeInstance(name: string, body: OrNull<InstanceChange>, options?: RequestOptions & { type?: InstanceType; restart?: boolean; timeout?: number }): Promise<Operation>;

  /** Tell what changeInstance would do, changing nothing. */
  planChangeInstance(name: string, body: OrNull<InstanceChange>, options?: RequestOptions & { type?: InstanceType; restart?: boolean; timeout?: number }): Promise<Plan>;

  /** Create an independent copy of a stopped instance, and start it. */
  cloneInstance(name: string, body: InstanceClone, options?: RequestOptions & { type?: InstanceType }): Promise<Operation>;

  /** Tell what cloneInstance would do, changing nothing. */
  planCloneInstance(name: string, body: InstanceClone, options?: RequestOptions & { type?: InstanceType }): Promise<Plan>;

  /** Accept what changed outside VirtualFleet, or restore what was asked. */
  resolveDrift(name: string, body: DriftChoice, options?: RequestOptions & { type?: InstanceType }): Promise<Operation | undefined>;

  /** Tell what resolveDrift would do, changing nothing. */
  planResolveDrift(name: string, body: DriftChoice, options?: RequestOptions & { type?: InstanceType }): Promise<Plan>;

  /** Start a managed instance. */
  startInstance(name: string, options?: RequestOptions & { type?: InstanceType }): Promise<Operation>;

  /** Tell what startInstance would do, changing nothing. */
  planStartInstance(name: string, options?: RequestOptions & { type?: InstanceType }): Promise<Plan>;

  /** Stop a managed instance, by force after a delay. */
  stopInstance(name: string, options?: RequestOptions & { type?: InstanceType; timeout?: number }): Promise<Operation>;

  /** Tell what stopInstance would do, changing nothing. */
  planStopInstance(name: string, options?: RequestOptions & { type?: InstanceType; timeout?: number }): Promise<Plan>;

  /** Stop then start a managed instance. */
  restartInstance(name: string, options?: RequestOptions & { type?: InstanceType; timeout?: number }): Promise<Operation>;

  /** Tell what restartInstance would do, changing nothing. */
  planRestartInstance(name: string, options?: RequestOptions & { type?: InstanceType; timeout?: number }): Promise<Plan>;

  /**
   * Give the script that prepares a VM to run instances.
   *
   * A VM created with `inside` does this by itself on its first boot. One that
   * got it later must run the script once, as root. It installs the engines
   * that are missing, and gives this node alone access to them, without the
   * network.
   */
  getSetupScript(name: string, options?: RequestOptions): Promise<string>;

  /** Tell what an instance used. */
  getInstanceHistory(name: string, options?: RequestOptions & { type?: InstanceType; period?: HistoryPeriod; until?: string }): Promise<History>;

  /**
   * Read what a container wrote, or what the serial console of a VM showed.
   *
   * The serial console of a VM is recorded from the first time VirtualFleet starts
   * it. Its lines have no time.
   *
   * Answers with the latest lines. With `follow`, answers with a server-sent
   * event stream instead: each `log` event holds a LogLine, and the stream
   * goes on through the restarts, until the instance is deleted. A client
   * that connects again with the `Last-Event-ID` it got last receives the
   * lines it has missed.
   */
  getLogs(name: string, options?: RequestOptions & { type?: InstanceType; tail?: number }): Promise<LogList>;

  /** Read the same lines as getLogs, then the next ones as they come. */
  followLogs(name: string, options?: RequestOptions & { type?: InstanceType; tail?: number }): AsyncGenerator<LogLine, void, undefined>;

  /** Tell how many replicas a container has, and why. */
  getScaling(name: string, options?: RequestOptions): Promise<Scaling>;

  /**
   * Choose a number of replicas, or the rules that decide of it.
   *
   * A replica has the image, the settings and the volumes of its origin, but
   * no published port: its traffic comes through an entrypoint. A container
   * that writes on a volume is refused with `local_state`, unless `force`.
   */
  scale(name: string, body: ScalingChange, options?: RequestOptions): Promise<ScalingStarted>;

  /** Tell what scale would do, changing nothing. */
  planScale(name: string, body: ScalingChange, options?: RequestOptions): Promise<Plan>;

  /** List the entrypoints with their traffic. */
  listEntrypoints(options?: RequestOptions): Promise<EntrypointList>;

  /**
   * Open an entrypoint.
   *
   * Several HTTP or HTTPS entrypoints may share a port, each for its own
   * domain. An automatic certificate means accepting the terms of the
   * authority.
   */
  createEntrypoint(body: EntrypointCreate, options?: RequestOptions): Promise<Entrypoint>;

  /** Tell what createEntrypoint would do, changing nothing. */
  planCreateEntrypoint(body: EntrypointCreate, options?: RequestOptions): Promise<Plan>;

  /** Try what an entrypoint needs, changing nothing. */
  checkEntrypoint(body: EntrypointChange, options?: RequestOptions & { entrypoint?: string }): Promise<CheckList>;

  /** Describe one entrypoint. */
  getEntrypoint(name: string, options?: RequestOptions): Promise<Entrypoint>;

  /**
   * Change some of an entrypoint.
   *
   * The requests in progress go on.
   */
  changeEntrypoint(name: string, body: EntrypointChange, options?: RequestOptions): Promise<Entrypoint>;

  /** Tell what changeEntrypoint would do, changing nothing. */
  planChangeEntrypoint(name: string, body: EntrypointChange, options?: RequestOptions): Promise<Plan>;

  /**
   * Close an entrypoint.
   *
   * The instances stay.
   */
  deleteEntrypoint(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteEntrypoint would do, changing nothing. */
  planDeleteEntrypoint(name: string, options?: RequestOptions): Promise<Plan>;

  /**
   * Ask at once for a new automatic certificate.
   *
   * VirtualFleet does it alone when a third of the validity is left, and tries again after a failure.
   */
  renewCertificate(name: string, options?: RequestOptions): Promise<Entrypoint>;

  /** Tell what traffic an entrypoint had. */
  getEntrypointHistory(name: string, options?: RequestOptions & { period?: HistoryPeriod; until?: string }): Promise<History>;

  /**
   * Tell who visited an entrypoint.
   *
   * Only what was counted while `visits` was on. The address of a visitor is never
   * kept: a fingerprint stands for it, which means nothing on another entrypoint.
   */
  getEntrypointVisits(name: string, options?: RequestOptions & { period?: VisitSpan }): Promise<Visits>;

  /**
   * Forget every visitor of an entrypoint.
   *
   * Nothing gives them back. The fingerprints then change.
   */
  eraseEntrypointVisits(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what eraseEntrypointVisits would do, changing nothing. */
  planEraseEntrypointVisits(name: string, options?: RequestOptions): Promise<Plan>;

  /** Tell which pages a visitor saw, in order. */
  getEntrypointVisitor(name: string, visitor: string, options?: RequestOptions & { period?: VisitSpan }): Promise<VisitTrail>;

  /**
   * Send nothing more to an instance.
   *
   * It finishes the requests it has. The instance goes on running.
   */
  pauseInstance(name: string, instance: string, options?: RequestOptions): Promise<Entrypoint>;

  /** Send requests to an instance again. */
  resumeInstance(name: string, instance: string, options?: RequestOptions): Promise<Entrypoint>;

  /** List the latest operations on every instance. */
  listOperations(options?: RequestOptions & { limit?: number }): Promise<OperationList>;

  /** Follow an operation. */
  getOperation(id: string, options?: RequestOptions & { wait?: number }): Promise<Operation>;

  /** Tell what adopting instances would do, changing nothing. */
  checkAdoption(body: AdoptionCreate, options?: RequestOptions): Promise<AdoptionPlan>;

  /** List the latest adoptions. */
  listAdoptions(options?: RequestOptions): Promise<AdoptionList>;

  /**
   * Take over instances that VirtualFleet did not create.
   *
   * Docker cannot mark a container that exists: an identical one takes its
   * place, with the same volumes. The old ones stay on the node, stopped,
   * until every new one works. A VM is marked while it runs.
   */
  adoptInstances(body: AdoptionCreate, options?: RequestOptions): Promise<Adoption>;

  /** Follow an adoption. */
  getAdoption(id: string, options?: RequestOptions): Promise<Adoption>;

  /** Try again the step that failed. */
  retryAdoption(id: string, options?: RequestOptions): Promise<Adoption>;

  /**
   * Put every instance back as it was.
   *
   * Possible until the old containers are deleted, once everything works.
   */
  undoAdoption(id: string, options?: RequestOptions): Promise<Adoption>;

  /** List the networks of every engine. */
  listNetworks(options?: RequestOptions): Promise<NetworkList>;

  /**
   * Create a network for VMs or for containers.
   *
   * The configuration of the node itself does not change: a bridge on the
   * local network shares a card of the node, or uses a bridge it already has.
   */
  createNetwork(body: NetworkCreate, options?: RequestOptions): Promise<Network>;

  /** Tell what createNetwork would do, changing nothing. */
  planCreateNetwork(body: NetworkCreate, options?: RequestOptions): Promise<Plan>;

  /** Delete a network that no instance uses. */
  deleteNetwork(name: string, options?: RequestOptions & { type?: InstanceType }): Promise<void>;

  /** Tell what deleteNetwork would do, changing nothing. */
  planDeleteNetwork(name: string, options?: RequestOptions & { type?: InstanceType }): Promise<Plan>;

  /**
   * Read the firewall of the node.
   *
   * It is the one that protects the node itself and the ports that containers publish,
   * held by UFW or by nftables. `others` are the rules of other programs, such as
   * Docker, libvirt or fail2ban: they still apply, and VirtualFleet never changes
   * them. Neither an API token nor the script of a routine can read it.
   */
  getFirewall(options?: RequestOptions): Promise<Firewall>;

  /**
   * Try another firewall.
   *
   * For an administrator who is logged in with their account, who gives their password
   * again, and a code if their account has the double authentication, or for the socket
   * of the node. The whole configuration replaces the one of `revision`: `outdated`
   * means that the rules changed in the meantime.
   *
   * The change applies at once, for 2 minutes only. Without `POST /firewall/keep`
   * through a new connection, the node undoes it, even if VirtualFleet or the node
   * itself stops.
   */
  changeFirewall(body: FirewallChange, options?: RequestOptions): Promise<Firewall>;

  /**
   * Tell what another firewall would close.
   *
   * It changes nothing, and refuses what `PUT /firewall` would refuse. It needs no password.
   */
  checkFirewall(body: FirewallChange, options?: RequestOptions): Promise<FirewallPlan>;

  /**
   * Keep the change that is tried.
   *
   * Only through a connection that opened after the change: what was open before shows
   * nothing, since a firewall does not stop it. Else the answer is `old_connection`, and
   * the server closes this one: ask again. Through the socket of the node, it takes a
   * session that opened after the change.
   */
  keepFirewall(body: FirewallAnswer, options?: RequestOptions): Promise<Firewall>;

  /** Undo the change that is tried. */
  undoFirewall(body: FirewallAnswer, options?: RequestOptions): Promise<Firewall>;

  /**
   * Tell what another program would take of the firewall.
   *
   * It changes nothing. Send `config` to `PUT /firewall` to go on.
   */
  translateFirewall(options: RequestOptions & { driver: string }): Promise<TranslateFirewallResult>;

  /** Read what the firewall wrote in the journal of the node. */
  getFirewallLog(options?: RequestOptions): Promise<GetFirewallLogResult>;

  /** List the bridges that VirtualFleet made on the node. */
  listBridges(options?: RequestOptions): Promise<BridgeList>;

  /**
   * Put a network card of the node in a bridge.
   *
   * The bridge takes the addresses of the card, so that the node and the VMs of the
   * local network reach each other. The network of the node stops for a few
   * seconds. The change is then a trial: it is undone after two minutes unless
   * someone keeps it, and if the node starts again.
   */
  createBridge(body: BridgeCreate, options?: RequestOptions): Promise<BridgeList>;

  /** Tell what createBridge would do, changing nothing. */
  planCreateBridge(body: BridgeCreate, options?: RequestOptions): Promise<Plan>;

  /**
   * Give the addresses of a bridge back to its card.
   *
   * It is a trial too, as for `createBridge`.
   */
  deleteBridge(name: string, options?: RequestOptions): Promise<BridgeList>;

  /** Tell what deleteBridge would do, changing nothing. */
  planDeleteBridge(name: string, options?: RequestOptions): Promise<Plan>;

  /**
   * Keep a change of the network.
   *
   * The request proves that the node still answers. It must come from the network that has to reach it.
   */
  keepBridge(name: string, options?: RequestOptions): Promise<BridgeList>;

  /** Undo a change of the network without waiting. */
  undoBridge(name: string, options?: RequestOptions): Promise<BridgeList>;

  /** List container volumes and VM disks. */
  listVolumes(options?: RequestOptions): Promise<VolumeList>;

  /** Make a container volume that several instances can use, and that stays after them. */
  createVolume(body: VolumeCreate, options?: RequestOptions): Promise<Volume>;

  /** Tell what createVolume would do, changing nothing. */
  planCreateVolume(body: VolumeCreate, options?: RequestOptions): Promise<Plan>;

  /** Delete a volume that no instance uses, with what it holds unless its files are in a pool of containers. */
  deleteVolume(name: string, options?: RequestOptions & { pool?: string }): Promise<void>;

  /** Tell what deleteVolume would do, changing nothing. */
  planDeleteVolume(name: string, options?: RequestOptions & { pool?: string }): Promise<Plan>;

  /** List the storage pools for VM disks. */
  listPools(options?: RequestOptions): Promise<PoolList>;

  /** Keep VM disks in another directory of the node. */
  createPool(body: PoolCreate, options?: RequestOptions): Promise<Pool>;

  /** Tell what createPool would do, changing nothing. */
  planCreatePool(body: PoolCreate, options?: RequestOptions): Promise<Plan>;

  /**
   * Forget an empty storage pool.
   *
   * Its directory stays.
   */
  deletePool(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deletePool would do, changing nothing. */
  planDeletePool(name: string, options?: RequestOptions): Promise<Plan>;

  /** List the images that the node keeps. */
  listStoredImages(options?: RequestOptions): Promise<StoredImageList>;

  /**
   * Download the latest version of an image.
   *
   * The download goes on in the background: the list of images shows it. The
   * instances that exist keep the version they have.
   */
  fetchImage(body: ImageFetch, options?: RequestOptions): Promise<void>;

  /** Delete an image that no instance uses. */
  deleteImage(options: RequestOptions & { type: InstanceType; id: string }): Promise<void>;

  /** Tell what deleteImage would do, changing nothing. */
  planDeleteImage(options: RequestOptions & { type: InstanceType; id: string }): Promise<Plan>;

  /**
   * Replace the containers that do not run the latest version of an image.
   *
   * Downloads the latest version, then replaces each of these containers by
   * another one, made from it, with the same settings and volumes. The files
   * outside its volumes are lost. The old container comes back if the new one
   * does not start. Containers that are told never to download their image
   * are left alone. Only the containers of the node are concerned.
   */
  updateImage(body: ImageRenewal, options?: RequestOptions): Promise<OperationList>;

  /** Tell what updateImage would do, changing nothing. */
  planUpdateImage(body: ImageRenewal, options?: RequestOptions): Promise<Plan>;

  /**
   * Delete the old versions of images that no instance uses.
   *
   * Those whose `update` is `old`. An image that was built here is one of them
   * once another build took its name.
   */
  deleteOldImages(options?: RequestOptions): Promise<void>;

  /** Tell what deleteOldImages would do, changing nothing. */
  planDeleteOldImages(options?: RequestOptions): Promise<Plan>;

  /**
   * Tell the room that the cache of the builds takes.
   *
   * Docker keeps the result of each step of a build, for the next ones to go
   * faster. The node comes first, then the VM of each project that has one.
   */
  listBuildCache(options?: RequestOptions): Promise<BuildCacheList>;

  /**
   * Clear the cache of the builds.
   *
   * Only what the builds of VirtualFleet left, unless `all` is true. The next
   * builds take longer. The images and the versions online stay. It is refused
   * while a version is being built.
   */
  clearBuildCache(options?: RequestOptions & { project?: string; all?: boolean }): Promise<void>;

  /** Tell what clearBuildCache would do, changing nothing. */
  planClearBuildCache(options?: RequestOptions & { project?: string; all?: boolean }): Promise<Plan>;

  /**
   * List the accounts of the registries of images.
   *
   * Their passwords never come out.
   */
  listRegistries(options?: RequestOptions): Promise<RegistryList>;

  /**
   * Give the account that opens a registry.
   *
   * The name is the address of the registry, such as `ghcr.io`, or `docker.io`
   * for Docker Hub. VirtualFleet logs in first, and keeps nothing if that fails. The
   * account replaces the one that was there. Every image of this registry is
   * then downloaded with it.
   */
  setRegistry(name: string, body: RegistryChange, options?: RequestOptions): Promise<Registry>;

  /**
   * Forget the account of a registry.
   *
   * The images that the node has stay, and so do the instances.
   */
  deleteRegistry(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteRegistry would do, changing nothing. */
  planDeleteRegistry(name: string, options?: RequestOptions): Promise<Plan>;

  /** List the groups, with what their instances ask for. */
  listGroups(options?: RequestOptions): Promise<GroupList>;

  /**
   * Create a group.
   *
   * A group gives its instances a usual network and pool, quotas, and maybe a
   * network of their own. A project makes the group of its name by itself.
   */
  createGroup(body: GroupCreate, options?: RequestOptions): Promise<Group>;

  /** Describe one group. */
  getGroup(name: string, options?: RequestOptions): Promise<Group>;

  /**
   * Change the rules of a group.
   *
   * The usual network and pool only count for the next instances. With another
   * isolation, those that exist change of network, which stops them for a while.
   */
  changeGroup(name: string, body: GroupChange, options?: RequestOptions & { restart?: boolean; timeout?: number }): Promise<GroupChanged>;

  /** Tell what changeGroup would do, changing nothing. */
  planChangeGroup(name: string, body: GroupChange, options?: RequestOptions & { restart?: boolean; timeout?: number }): Promise<Plan>;

  /** Delete a group that has no instance. */
  deleteGroup(name: string, options?: RequestOptions): Promise<void>;

  /**
   * Make a group like another one, with a copy of its instances.
   *
   * The originals must be stopped. `lab-web` becomes `essai-web` in the group
   * `essai`, and so does `web`. On an isolated network, each copy also answers to
   * the name of its original. The entrypoints and the replicas are not copied.
   */
  copyGroup(name: string, body: GroupCopy, options?: RequestOptions): Promise<GroupChanged>;

  /** Tell what copyGroup would do, changing nothing. */
  planCopyGroup(name: string, body: GroupCopy, options?: RequestOptions): Promise<Plan>;

  /**
   * Start the instances of a group, in order.
   *
   * Each one waits for those that its settings name in `after`, until they are
   * ready, then for its `delay`. When one fails, those that wait for it do not
   * start.
   */
  startGroup(name: string, options?: RequestOptions): Promise<OperationList>;

  /** Tell what startGroup would do, changing nothing. */
  planStartGroup(name: string, options?: RequestOptions): Promise<Plan>;

  /**
   * Stop the instances of a group, in the opposite order.
   *
   * A failure does not keep the others from stopping.
   */
  stopGroup(name: string, options?: RequestOptions & { timeout?: number }): Promise<OperationList>;

  /** Tell what stopGroup would do, changing nothing. */
  planStopGroup(name: string, options?: RequestOptions & { timeout?: number }): Promise<Plan>;

  /**
   * Restart the running instances of a group, one at a time.
   *
   * In the same order as a start, without the delays.
   */
  restartGroup(name: string, options?: RequestOptions & { timeout?: number }): Promise<OperationList>;

  /** Tell what restartGroup would do, changing nothing. */
  planRestartGroup(name: string, options?: RequestOptions & { timeout?: number }): Promise<Plan>;

  /**
   * List the secrets that the groups share, with what uses them.
   *
   * For the administrators. Their values never are in it.
   */
  listSecrets(options?: RequestOptions & { group?: string }): Promise<SharedSecretList>;

  /**
   * Give a secret to a group.
   *
   * Its containers use it with `env_secrets` or `file_secrets`, and the apps of its project with
   * `shared_secrets`: they name the secret, instead of a value. The project `shop`
   * has the secrets of the group `shop`.
   */
  createSecret(name: string, body: SharedSecretCreate, options?: RequestOptions): Promise<SharedSecret>;

  /** Describe a secret, with what uses it. */
  getSecret(name: string, secret: string, options?: RequestOptions): Promise<SharedSecret>;

  /**
   * Change the value of a secret, or its description.
   *
   * What uses the secret keeps the earlier value, and is `stale`, until it is
   * relaunched.
   */
  changeSecret(name: string, secret: string, body: SharedSecretChange, options?: RequestOptions): Promise<SharedSecret>;

  /** Delete a secret that nothing uses. */
  deleteSecret(name: string, secret: string, options?: RequestOptions): Promise<void>;

  /**
   * Read the value of a secret.
   *
   * For the administrators, and written in the audit log.
   */
  readSecret(name: string, secret: string, options?: RequestOptions): Promise<SharedSecretValue>;

  /**
   * Give the value of a secret to what has an earlier one.
   *
   * The containers are made again, with the same volumes. The apps get a new
   * version, of the commit that is online.
   */
  relaunchSecret(name: string, secret: string, body?: SecretRelaunch, options?: RequestOptions & { restart?: boolean; timeout?: number }): Promise<SecretRelaunched>;

  /** Tell what relaunchSecret would do, changing nothing. */
  planRelaunchSecret(name: string, secret: string, body?: SecretRelaunch, options?: RequestOptions & { restart?: boolean; timeout?: number }): Promise<Plan>;

  /** List the scripts that a new VM can run. */
  listScripts(options?: RequestOptions): Promise<ScriptList>;

  /**
   * Add a script, or replace the one of this name.
   *
   * Lowercase letters, digits and dashes. A VM runs it as root. Comments at its top
   * say which values it asks for, and gets as variables of its environment:
   *
   * # vf-input DOMAIN: the domain of the site
   * # vf-input PORT=8080: the port that it listens on
   * # vf-secret TOKEN: opens the account
   *
   * A value is required, unless `=` follows its name, with a default or nothing.
   * The VMs that already have the script do not change.
   */
  setScript(name: string, body: ScriptChange, options?: RequestOptions): Promise<Script>;

  /**
   * Delete a script.
   *
   * The VMs that ran it do not change.
   */
  deleteScript(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteScript would do, changing nothing. */
  planDeleteScript(name: string, options?: RequestOptions): Promise<Plan>;

  /**
   * Run the script that failed again, then those that follow it.
   *
   * With the text and the values that the VM was created with.
   */
  retryScripts(name: string, options?: RequestOptions): Promise<ScriptRunList>;

  /**
   * Read what a script printed in a new VM.
   *
   * The secrets that it was given are hidden. `follow` works as it does for the log
   * of a version.
   */
  getScriptLog(name: string, number: number, options?: RequestOptions): Promise<LogList>;

  /** Read the same lines as getScriptLog, then the next ones as they come. */
  followScriptLog(name: string, number: number, options?: RequestOptions): AsyncGenerator<LogLine, void, undefined>;

  /**
   * List the scripts that run by themselves.
   *
   * Only an administrator sees their text and their values.
   */
  listRoutines(options?: RequestOptions): Promise<RoutineList>;

  /**
   * Show a routine.
   *
   * Only an administrator sees its text and its values.
   */
  getRoutine(name: string, options?: RequestOptions): Promise<Routine>;

  /**
   * Add a routine, or replace the one of this name.
   *
   * A routine is a script that runs at fixed times, when something happens or when
   * someone asks. It never runs on the node itself: it has a container of its own, which
   * goes away with it, or it runs in an instance. Its text asks for values as the
   * scripts of the VMs do. A secret that is absent keeps its value.
   *
   * Its environment also has `VF_ROUTINE`, `VF_CAUSE` and, for an event, `VF_EVENT`
   * with what suits it: `VF_MESSAGE`, `VF_ALERT`, `VF_INSTANCE`, `VF_APP`,
   * `VF_PROJECT`, `VF_VERSION`, `VF_COMMIT`, `VF_ENTRYPOINT`, `VF_BACKUP` and
   * `VF_ERROR`.
   */
  setRoutine(name: string, body: RoutineChange, options?: RequestOptions): Promise<Routine>;

  /** Delete a routine, with the logs of its executions. */
  deleteRoutine(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteRoutine would do, changing nothing. */
  planDeleteRoutine(name: string, options?: RequestOptions): Promise<Plan>;

  /** Run a routine now, even a paused one. */
  runRoutine(name: string, options?: RequestOptions): Promise<Execution>;

  /** List the last 100 executions of a routine. */
  listExecutions(name: string, options?: RequestOptions): Promise<ExecutionList>;

  /** Stop an execution, or take it out of the queue. */
  cancelExecution(name: string, number: number, options?: RequestOptions): Promise<void>;

  /**
   * Read what a routine printed.
   *
   * The secrets that it was given are hidden. `follow` works as it does for the log
   * of a version.
   */
  getExecutionLog(name: string, number: number, options?: RequestOptions): Promise<LogList>;

  /** Read the same lines as getExecutionLog, then the next ones as they come. */
  followExecutionLog(name: string, number: number, options?: RequestOptions): AsyncGenerator<LogLine, void, undefined>;

  /**
   * Save an instance and its data.
   *
   * The backup waits for its turn: VirtualFleet makes one at a time. Nothing else changes
   * the instance meanwhile.
   */
  backUpInstance(name: string, body: BackupCreate, options?: RequestOptions): Promise<Backup>;

  /** List the snapshots of the VMs, newest first. */
  listSnapshots(options?: RequestOptions & { instance?: string }): Promise<SnapshotList>;

  /**
   * Keep the disks of a VM as they are now, to go back to them.
   *
   * The VM goes on, and its memory is not kept. The snapshot is on the same disk as the
   * VM: only a backup protects from its loss.
   */
  addSnapshot(name: string, body: SnapshotCreate, options?: RequestOptions): Promise<Operation>;

  /**
   * Delete a snapshot.
   *
   * What the VM holds now does not change.
   */
  deleteSnapshot(name: string, snapshot: string, options?: RequestOptions): Promise<Operation>;

  /** Tell what deleteSnapshot would do, changing nothing. */
  planDeleteSnapshot(name: string, snapshot: string, options?: RequestOptions): Promise<Plan>;

  /**
   * Give a VM the disks and the settings that it had.
   *
   * The VM stops. What it holds now is first kept in another snapshot, for a week.
   */
  revertSnapshot(name: string, snapshot: string, body: SnapshotRevert, options?: RequestOptions): Promise<Operation>;

  /** Tell what revertSnapshot would do, changing nothing. */
  planRevertSnapshot(name: string, snapshot: string, body: SnapshotRevert, options?: RequestOptions): Promise<Plan>;

  /** List the backups, newest first. */
  listBackups(options?: RequestOptions & { instance?: string; destination?: string; schedule?: string }): Promise<BackupList>;

  /** Get a backup. */
  getBackup(id: string, options?: RequestOptions): Promise<Backup>;

  /** Delete a backup for good, or cancel the one that has not ended. */
  deleteBackup(id: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteBackup would do, changing nothing. */
  planDeleteBackup(id: string, options?: RequestOptions): Promise<Plan>;

  /**
   * Give the data of a backup back.
   *
   * Without a name, they replace what the instance holds, and so do its settings. The
   * instance stops, its present data are saved for a week, and the backup is read to
   * its end before anything goes. When the instance is gone, or when a name says so,
   * the backup makes a new instance.
   *
   * With `export`, only the database of the instance is replaced, by the export of the
   * backup. It keeps its settings and goes on, perhaps in a newer version than the one
   * that was saved.
   *
   * With `file`, only this file or this directory goes back where it was. The instance
   * does not stop, and what it made since stays.
   */
  restoreBackup(id: string, body: BackupRestore, options?: RequestOptions): Promise<Operation>;

  /** Tell what restoreBackup would do, changing nothing. */
  planRestoreBackup(id: string, body: BackupRestore, options?: RequestOptions): Promise<Plan>;

  /**
   * Download the export of a backup.
   *
   * What the instance gave just before the backup, no longer encrypted. The answer is cut when the backup is damaged.
   */
  downloadBackupExport(id: string, options?: RequestOptions): Promise<Uint8Array>;

  /**
   * List a directory of a backup.
   *
   * Of a container only. The paths are those that it has. A backup made before
   * VirtualFleet kept the list of the files is `unread`: `POST` reads it to its end.
   */
  listBackupFiles(id: string, options?: RequestOptions & { path?: string }): Promise<BackupFiles>;

  /**
   * Read a backup to its end, to know its files.
   *
   * It goes on in the background. A server that stops meanwhile forgets it.
   */
  readBackupFiles(id: string, options?: RequestOptions): Promise<BackupFiles>;

  /**
   * Download a file of a backup, or a directory in a tar archive.
   *
   * No longer encrypted. The answer is cut when the backup is damaged.
   */
  downloadBackupFile(id: string, options?: RequestOptions & { path?: string }): Promise<Uint8Array>;

  /**
   * Read a backup again, to make sure that it is not damaged.
   *
   * In the background. `checked_at` and `error` then say what was found.
   */
  checkBackup(id: string, options?: RequestOptions): Promise<Backup>;

  /** List where the backups go. */
  listBackupDestinations(options?: RequestOptions): Promise<BackupDestinationList>;

  /**
   * Make a directory of the node or an S3 storage ready for the backups.
   *
   * A directory must exist, and may be where a NAS is mounted. A bucket must exist too:
   * VirtualFleet writes, reads, lists and deletes a small file there, and says what is
   * refused. It then leaves a file in either, and saves nothing if it does not find it
   * later: the disk is then not mounted. The backups that are already there come back in
   * the list.
   *
   * On a name that is already an S3 storage, this changes its address, its keys and its
   * limit. The new address must have the same backups.
   */
  addBackupDestination(name: string, body: BackupDestinationCreate, options?: RequestOptions): Promise<BackupDestination>;

  /** Forget a destination, and leave its files. */
  deleteBackupDestination(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteBackupDestination would do, changing nothing. */
  planDeleteBackupDestination(name: string, options?: RequestOptions): Promise<Plan>;

  /** Look for the backups that VirtualFleet does not know. */
  scanBackupDestination(name: string, options?: RequestOptions): Promise<BackupScan>;

  /** List what makes backups at fixed times. */
  listBackupSchedules(options?: RequestOptions): Promise<BackupScheduleList>;

  /** Add a schedule, or replace the one of this name. */
  setBackupSchedule(name: string, body: BackupScheduleChange, options?: RequestOptions): Promise<BackupSchedule>;

  /** Delete a schedule, and keep its backups. */
  deleteBackupSchedule(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteBackupSchedule would do, changing nothing. */
  planDeleteBackupSchedule(name: string, options?: RequestOptions): Promise<Plan>;

  /** Make the backups of a schedule now. */
  runBackupSchedule(name: string, options?: RequestOptions): Promise<void>;

  /**
   * Get the key that opens the backups, to keep it elsewhere.
   *
   * Without it, nobody can read them once the node is lost. An API token cannot do this.
   */
  takeBackupKey(options?: RequestOptions): Promise<BackupKey>;

  /**
   * Download the state of VirtualFleet.
   *
   * What VirtualFleet knows, its keys and its certificate, in a file that only the key of the
   * backups opens. `vfctl restore-state` puts it back. A file that was cut does not open.
   */
  downloadState(options?: RequestOptions): Promise<Uint8Array>;

  /** Save the state of VirtualFleet in a destination. */
  backUpState(body: StateBackupCreate, options?: RequestOptions): Promise<Backup>;

  /** List the projects with their apps. */
  listProjects(options?: RequestOptions): Promise<ProjectList>;

  /**
   * Create a project.
   *
   * A project gathers the apps that work together. Its instances are in the group
   * that has its name. With `vm`, they are all inside a VM of its own, named after
   * it.
   */
  createProject(body: ProjectCreate, options?: RequestOptions): Promise<Project>;

  /** Describe one project. */
  getProject(name: string, options?: RequestOptions): Promise<Project>;

  /** Change the description or the rights of a project. */
  changeProject(name: string, body: ProjectChange, options?: RequestOptions): Promise<Project>;

  /** Delete a project that has no app, with its VM. */
  deleteProject(name: string, options?: RequestOptions): Promise<void>;

  /**
   * Deploy a repository.
   *
   * Records an app, then builds the last commit of its branch from its Dockerfile
   * and puts it online, in a container that has the name of the app. With
   * `compose`, each service of the file has its container, named after the app and
   * the service, and they share a network of their own. With `script`, each version
   * has a VM of its own, which the script sets up as root.
   */
  createApp(name: string, body: AppCreate, options?: RequestOptions): Promise<App>;

  /**
   * Install an app of the catalog.
   *
   * Records an app that needs no repository, with new passwords, and puts it
   * online. Each of its services has its container, like with a file of Compose.
   * `getAppAccess` gives the passwords.
   */
  installApp(name: string, body: Installation, options?: RequestOptions): Promise<App>;

  /**
   * List the apps that can be installed.
   *
   * They come with VirtualFleet, and so do their new versions.
   */
  listCatalog(options?: RequestOptions): Promise<Catalog>;

  /**
   * List where the alerts are told.
   *
   * Their secrets never come out.
   */
  listChannels(options?: RequestOptions): Promise<ChannelList>;

  /**
   * Tell the alerts by e-mail, on Discord or to a webhook.
   *
   * It replaces the channel that has this name. When what it takes to reach it
   * changes, VirtualFleet sends a test message first, and keeps nothing if that fails.
   * A secret that is absent keeps its value.
   *
   * A webhook receives a `POST` with JSON: `node`, `sent_at`, `test`, `language`,
   * `link` to the web interface if it has a domain, and `alerts`, each with its
   * `id`, its `event` (`opened` or `ended`), its `kind`, a `title`, a `text`,
   * `since`, `at` and `details`. A message may come twice.
   */
  setChannel(name: string, body: ChannelChange, options?: RequestOptions): Promise<Channel>;

  /** Forget a channel. */
  deleteChannel(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteChannel would do, changing nothing. */
  planDeleteChannel(name: string, options?: RequestOptions): Promise<Plan>;

  /** Send a test message now. */
  testChannel(name: string, options?: RequestOptions): Promise<void>;

  /**
   * List the accesses to the forges.
   *
   * Their secrets never come out.
   */
  listForges(options?: RequestOptions): Promise<ForgeList>;

  /**
   * Give a token that reads the repositories of a forge.
   *
   * VirtualFleet tries the token first, and keeps nothing if that fails. It replaces the
   * one of the access that has this name. Reading is enough: `read:repository` for
   * Gitea, `read_api` and `read_repository` for GitLab, the contents of the
   * repositories for GitHub.
   */
  setForge(name: string, body: ForgeChange, options?: RequestOptions): Promise<Forge>;

  /** Forget an access that no app uses. */
  deleteForge(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteForge would do, changing nothing. */
  planDeleteForge(name: string, options?: RequestOptions): Promise<Plan>;

  /** List the repositories that an access opens. */
  listRepositories(name: string, options?: RequestOptions & { search?: string }): Promise<RepositoryList>;

  /**
   * List the accesses to the DNS providers.
   *
   * Their keys never come out.
   */
  listDNSAccesses(options?: RequestOptions): Promise<DnsAccessList>;

  /**
   * Give the keys that open domains at a DNS provider.
   *
   * VirtualFleet tries the keys first, and keeps nothing if that fails. They replace
   * those of the access that has this name, and must then open the domains that
   * it already manages. At OVH, GET, POST, PUT and DELETE on
   * `/domain/zone/example.org/*` are enough, for each domain. At Cloudflare, a
   * token with Zone Read and DNS Edit on each domain is. The keys of GoDaddy,
   * Hostinger, IONOS, Infomaniak and DigitalOcean open every domain of the
   * account.
   */
  setDNSAccess(name: string, body: DnsAccessChange, options?: RequestOptions): Promise<DnsAccess>;

  /** Forget an access that no domain uses. */
  deleteDNSAccess(name: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteDNSAccess would do, changing nothing. */
  planDeleteDNSAccess(name: string, options?: RequestOptions): Promise<Plan>;

  /** Ask the provider for the domains that an access opens. */
  listOpenedDomains(name: string, options?: RequestOptions): Promise<OpenedDomainList>;

  /** List the domains that VirtualFleet manages. */
  listDomains(options?: RequestOptions): Promise<DomainList>;

  /**
   * Let VirtualFleet manage a domain, or change how.
   *
   * VirtualFleet only touches the records that it makes. It first checks that the access
   * can write there, and that the Internet asks the servers of this provider.
   */
  setDomain(domain: string, body: DomainChange, options?: RequestOptions): Promise<Domain>;

  /**
   * Stop managing a domain.
   *
   * The domain stays at its provider.
   */
  deleteDomain(domain: string, options?: RequestOptions & { forget?: boolean }): Promise<void>;

  /** Tell what deleteDomain would do, changing nothing. */
  planDeleteDomain(domain: string, options?: RequestOptions & { forget?: boolean }): Promise<Plan>;

  /** List the names that VirtualFleet makes lead somewhere. */
  listSubdomains(options?: RequestOptions): Promise<SubdomainList>;

  /**
   * Create a subdomain, or change where it leads.
   *
   * A name that already has records that VirtualFleet did not make is refused. The answer
   * comes when the provider has the records, or after a few seconds.
   */
  setSubdomain(host: string, body: SubdomainChange, options?: RequestOptions): Promise<Subdomain>;

  /** Tell what setSubdomain would do, changing nothing. */
  planSetSubdomain(host: string, body: SubdomainChange, options?: RequestOptions): Promise<Plan>;

  /**
   * Delete a subdomain that someone asked for.
   *
   * If an entrypoint needs it, it leads where its domain does instead.
   */
  deleteSubdomain(host: string, options?: RequestOptions): Promise<void>;

  /** Tell what deleteSubdomain would do, changing nothing. */
  planDeleteSubdomain(host: string, options?: RequestOptions): Promise<Plan>;

  /** Put back what was changed at the provider, or try again what failed. */
  repairSubdomain(host: string, options?: RequestOptions): Promise<Subdomain>;

  /**
   * Prepare the creation of a GitHub App.
   *
   * The browser then sends the manifest to GitHub, in a form. GitHub sends it back
   * to the page, with a code. The App only reads the repositories that the user
   * chooses, with tokens of one hour.
   */
  registerGithubApp(body: GithubAppCreate, options?: RequestOptions): Promise<GithubAppManifest>;

  /** Keep the GitHub App that was just created. */
  finishGithubApp(body: GithubAppFinish, options?: RequestOptions): Promise<Forge>;

  /** List the branches and the tags of a repository. */
  checkRepository(body: RepositoryCheck, options?: RequestOptions): Promise<RepositoryRefs>;

  /**
   * Read what a repository offers to deploy.
   *
   * Clones the branch, and says which Dockerfiles, files of Compose and scripts for a
   * VM it has, with what each script asks for in its first comments. One
   * of the files is read: its services, the variables that it waits for, the rights
   * that it asks for, and what VirtualFleet would do in its own way. Nothing is built.
   */
  outlineRepository(body: OutlineRequest, options?: RequestOptions): Promise<Outline>;

  /** Describe one app. */
  getApp(name: string, options?: RequestOptions): Promise<App>;

  /**
   * Change how an app is built.
   *
   * Counts from the next version. The settings of its container and its entrypoint
   * are changed where they are.
   */
  changeApp(name: string, body: AppChange, options?: RequestOptions): Promise<App>;

  /** Delete an app with its container, its versions and their logs. */
  deleteApp(name: string, options?: RequestOptions & { keep_volumes?: boolean }): Promise<Operation | undefined>;

  /** Tell what deleteApp would do, changing nothing. */
  planDeleteApp(name: string, options?: RequestOptions & { keep_volumes?: boolean }): Promise<Plan>;

  /**
   * Give the address for a webhook.
   *
   * VirtualFleet looks at the repositories every minute. A webhook makes it look at once,
   * if the forge can reach this server.
   */
  getHook(name: string, options?: RequestOptions): Promise<Hook>;

  /**
   * Build a new version of an app and put it online.
   *
   * One version is built at a time on the node. The new one takes the place of
   * the one that waits, if any. The version online stays until this one is ready.
   */
  deployApp(name: string, body?: Deployment, options?: RequestOptions): Promise<Release>;

  /**
   * Give an app what its Dockerfile now asks for, or not.
   *
   * Accepts and ignores some of the `suggestions` of an app. When at least one is
   * accepted, the version that asked for it is deployed again: the container gets
   * its variables and its volumes with it, and the entrypoints follow the port.
   * What is not in the request stays suggested.
   */
  answerSuggestions(name: string, body: SuggestionAnswers, options?: RequestOptions): Promise<App>;

  /** Say how an app shows its pull requests, and which ones it shows. */
  getPreviews(name: string, options?: RequestOptions): Promise<Previews>;

  /**
   * Change how an app shows its pull requests.
   *
   * Each open pull request then has a copy of the app at an address of its own,
   * which follows its commits and goes away with it. `triggers` says what else has one:
   * the branches or the newest tag that match a pattern. A preview has none of the variables or
   * the secrets of the app, and none of its data unless `databases` asks for a copy. To turn the previews off, or to change
   * their domain, deletes those that exist, with their volumes.
   */
  changePreviews(name: string, body: PreviewsChange, options?: RequestOptions): Promise<Previews>;

  /**
   * Make the preview of a branch, of a tag or of a commit.
   *
   * Whatever the triggers say. It follows its branch, if it is one, and stays until
   * someone deletes it, or for `days` without a commit. An operator can only ask for
   * a commit that a branch, a tag or the app has: the forges also give those of the
   * strangers.
   */
  createPreview(name: string, body: PreviewStart, options?: RequestOptions): Promise<Previews>;

  /** Deploy a preview again, or make the one of a pull request. */
  startPreview(name: string, preview: string, options?: RequestOptions & { fresh?: boolean }): Promise<Previews>;

  /**
   * Delete a preview, with its volumes.
   *
   * The next commit brings it back, unless someone had asked for it by hand.
   */
  deletePreview(name: string, preview: string, options?: RequestOptions): Promise<void>;

  /**
   * Give the password of the previews.
   *
   * It opens all the previews of the project, and nothing else.
   */
  getPreviewsPassword(name: string, options?: RequestOptions): Promise<PreviewsPassword>;

  /**
   * Change the password of the previews.
   *
   * Those who had opened a preview must give the new one.
   */
  setPreviewsPassword(name: string, body: PreviewsPassword, options?: RequestOptions): Promise<PreviewsPassword>;

  /**
   * Go to a new version of an app of the catalog.
   *
   * Makes a backup of what holds its data first, which stays for 30 days. When it
   * fails, nothing changes.
   */
  updateApp(name: string, body?: AppUpdateStart, options?: RequestOptions): Promise<Release>;

  /**
   * Give the passwords of an app of the catalog.
   *
   * For the administrators, and written in the audit log.
   */
  getAppAccess(name: string, options?: RequestOptions): Promise<AppAccess>;

  /**
   * List the users of a database of the catalog, and its roles.
   *
   * For a PostgreSQL or a MariaDB of the catalog, which must be running. The database
   * is asked each time: whoever was added by hand is there too.
   */
  listDatabaseUsers(name: string, options?: RequestOptions): Promise<DatabaseUsers>;

  /**
   * Add a user to a database.
   *
   * VirtualFleet makes its password, and keeps it in a secret of the project, which
   * `secret` names. An app takes it with the `user` of its link.
   */
  createDatabaseUser(name: string, body: DatabaseUserCreate, options?: RequestOptions): Promise<DatabaseUser>;

  /**
   * Change what a user of a database may do, or disable it.
   *
   * A user that is disabled keeps its rights and its password, and its connections are
   * cut. The main user and those of the database itself cannot change.
   */
  changeDatabaseUser(name: string, user: string, body: DatabaseUserChange, options?: RequestOptions): Promise<DatabaseUser>;

  /**
   * Delete a user of a database, with its secret.
   *
   * Refused while an app uses it. Its connections are cut.
   */
  deleteDatabaseUser(name: string, user: string, options?: RequestOptions & { give_to?: string }): Promise<void>;

  /**
   * Give a new password to a user of a database.
   *
   * The former one stops working at once for new connections. The secret of the project
   * has the new one, and `relaunchSecret` gives it to the apps that use it.
   */
  renewDatabasePassword(name: string, user: string, options?: RequestOptions): Promise<DatabaseUser>;

  /** Add a role to a database, which gives its rights to several users. */
  createDatabaseRole(name: string, body: DatabaseRoleCreate, options?: RequestOptions): Promise<DatabaseUser>;

  /** Change what the users of a role may do. */
  changeDatabaseRole(name: string, user: string, body: DatabaseRoleChange, options?: RequestOptions): Promise<DatabaseUser>;

  /**
   * Delete a role of a database.
   *
   * Its users stay, without what it gave them.
   */
  deleteDatabaseRole(name: string, user: string, options?: RequestOptions & { give_to?: string }): Promise<void>;

  /** List the versions of an app. */
  listReleases(name: string, options?: RequestOptions): Promise<ReleaseList>;

  /**
   * Put an earlier version back online.
   *
   * Makes a new version from the image of the earlier one, which is only built
   * again if it is gone. The settings of the container stay as they are today,
   * and so does its data.
   */
  restoreRelease(name: string, number: number, options?: RequestOptions): Promise<Release>;

  /** Give up a version that waits or that is being built. */
  cancelRelease(name: string, number: number, options?: RequestOptions): Promise<Release>;

  /**
   * Read the log of a version.
   *
   * Holds the clone, the build and what happened when it went online. The secrets
   * of the build are hidden. With `follow`, answers with a server-sent event
   * stream: each `log` event holds a LogLine, and an `end` event comes once
   * nothing more will. The id of an event is the time of its line, for
   * `Last-Event-ID`.
   */
  getReleaseLog(name: string, number: number, options?: RequestOptions): Promise<LogList>;

  /** Read the same lines as getReleaseLog, then the next ones as they come. */
  followReleaseLog(name: string, number: number, options?: RequestOptions): AsyncGenerator<LogLine, void, undefined>;

  /**
   * Ask which images have a newer version.
   *
   * Downloads nothing. The registries learn which images the node has.
   */
  checkImages(options?: RequestOptions): Promise<StoredImageList>;

  /**
   * Suggest images for a new instance.
   *
   * For a container, searches Docker Hub: `ng` finds nginx, and `nginx:` its
   * latest tags. What is typed is sent to Docker Hub. An image of another
   * registry gives no suggestion, but can still be used.
   * For a VM, filters the catalog of the server.
   */
  listImages(options: RequestOptions & { type: InstanceType; q?: string }): Promise<ImageList>;

  /**
   * List what deserves a look.
   *
   * An alert ends by itself, once its cause is gone. The alerts that were
   * seen come last.
   */
  listAlerts(options?: RequestOptions): Promise<AlertList>;

  /**
   * Tell that an alert is known.
   *
   * It is shown again if the problem changes, or comes back after it ended.
   */
  hideAlert(id: string, options?: RequestOptions): Promise<Alert>;

  /** Show an alert again. */
  showAlert(id: string, options?: RequestOptions): Promise<Alert>;

  /** Tell what the alerts watch and how long the load is remembered. */
  getSettings(options?: RequestOptions): Promise<Settings>;

  /**
   * Change some settings.
   *
   * A shorter history erases at once the measures that are older.
   */
  changeSettings(body: SettingsChange, options?: RequestOptions): Promise<Settings>;

  /**
   * Tell what the node is exposed to, and what should be corrected.
   *
   * It looks at the ports that programs listen on, at the firewalls and at the
   * settings of VirtualFleet, and changes nothing. From where a port can be reached is
   * deduced from the node: a router or the firewall of a provider may refuse
   * before it, or send it ports.
   */
  getSecurity(options?: RequestOptions): Promise<Security>;

  /**
   * Live with a point that should be corrected.
   *
   * It comes back among the others once its situation changes.
   */
  acceptRisk(id: string, body: AcceptRiskBody, options?: RequestOptions): Promise<SecurityPoint>;

  /** Put a point back among those to correct. */
  reopenRisk(id: string, options?: RequestOptions): Promise<SecurityPoint>;

  /**
   * Tell which version runs, and whether a newer one was published.
   *
   * It says what the last look found, and asks nobody.
   */
  getUpdates(options?: RequestOptions): Promise<Updates>;

  /**
   * Look for a new version now.
   *
   * The node reads the public list of the versions on `apt.virtualfleet.fr`, and
   * sends nothing about itself. It works even without the daily look. When the list
   * cannot be read, `error` says why. Nothing is installed.
   */
  checkUpdates(options?: RequestOptions): Promise<Updates>;

  /**
   * Install the last version that was published.
   *
   * For an administrator who is logged in with their account: neither an API token nor
   * the script of a routine can. They give their password again, and a code if their
   * account has the double authentication. The node takes the version from
   * `apt.virtualfleet.fr` only, then the server starts again: it does not answer for a
   * while, and `attempt` in `GET /updates` says how it goes. When the new version does
   * not answer after 5 minutes, the node goes back to the old one.
   *
   * It is refused while something works that a restart would interrupt: `busy` in the
   * details of the error says what. During an update, every other change is refused.
   */
  installUpdate(body: UpdateInstall, options?: RequestOptions): Promise<Updates>;

  /** Tell what installUpdate would do, changing nothing. */
  planInstallUpdate(body: UpdateInstall, options?: RequestOptions): Promise<Plan>;

  /**
   * Tell what this node sends to the project.
   *
   * Nothing leaves without the agreement of an administrator. `report` is exactly what
   * the weekly statistics would hold now, and `problem` shows what an error looks like.
   */
  getSharing(options?: RequestOptions): Promise<Sharing>;

  /** Agree to send the statistics or the errors, or stop. */
  changeSharing(body: SharingChange, options?: RequestOptions): Promise<Sharing>;

  /**
   * Prepare a report about a problem.
   *
   * It holds the last lines of the log of VirtualFleet, and its last crash. The
   * addresses, the names and the secrets that are recognized are hidden. Read it before
   * you send it: nothing can find them all. Nothing leaves the node.
   */
  draftReport(options?: RequestOptions): Promise<ReportDraft>;

  /** Send a report about a problem to the project. */
  sendReport(body: Report, options?: RequestOptions): Promise<void>;

  /**
   * Follow changes as they happen.
   *
   * A server-sent event stream. Each `data` line holds an Event. Nothing is
   * replayed: list the instances after connecting.
   */
  streamEvents(options?: RequestOptions): AsyncGenerator<Event, void, undefined>;
}
